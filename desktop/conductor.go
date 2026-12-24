package desktop

import (
	"fmt"
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/groove"
)

type conductorPanel struct {
	length  *widget.Select
	status  *widget.Label
	faders  [4]*widget.Slider
	buttons map[groove.ConductorCue]*widget.Button
	syncing bool
	dropDue float64 // the downbeat of a Drop that is queued, or 0
}

var conductorKeys = []struct {
	cue groove.ConductorCue
	key fyne.KeyName
}{
	{groove.Strip, fyne.KeyU}, {groove.Build, fyne.KeyI}, {groove.Rise, fyne.KeyO}, {groove.Break, fyne.KeyP}, {groove.Drop, fyne.KeyX},
}

// conductorBars are the lengths a move can have.
var conductorBars = []int{1, 4, 8, 16, groove.ConductorLongest}

func (u *UI) conductorControls() fyne.CanvasObject {
	c := &u.conductor
	lengths := []string{}
	for _, bars := range conductorBars {
		lengths = append(lengths, fmt.Sprintf("%d bar%s", bars, plural(bars)))
	}
	c.length = widget.NewSelect(lengths, nil)
	c.length.SetSelectedIndex(2)
	c.status = widget.NewLabel("")
	c.status.Truncation = fyne.TextTruncateEllipsis
	title := widget.NewLabelWithStyle("Conductor", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	c.buttons = map[groove.ConductorCue]*widget.Button{}
	u.auto.conductor = widget.NewButton("Auto", u.toggleAutoConductor)
	pads := container.NewHBox(title, u.auto.conductor, u.paceSelect(&u.auto.cues, func() { u.auto.next = 0 }), widget.NewLabel("Transition"), c.length)
	for _, item := range conductorKeys {
		b := widget.NewButton(fmt.Sprintf("%s  [%s]", item.cue, item.key), func() { u.cueConductor(item.cue) })
		c.buttons[item.cue] = b
		pads.Add(u.withLamp(b, b))
	}
	help := u.helpButton("A button in Perform pulses on the beat while its move waits for its bar, and is solid while the move runs. Those that Auto presses do the same.\n\nAuto makes a move by itself every 50 to 90 bars or so while Jam is on, then drops back to the groove. Wild moves more often. Gentle moves less often and never takes the kick out. Cue a move or drag a fader and Auto leaves that one to you. ×2 to ×4 make it move up to that many times more often, and ×3 and ×4 also take half as long over each move.\n\nPlay a pattern and cue a move for the next bar. Tap again before launch to cancel. Strip thins the groove. Build adds layers. Rise opens filters and rolls snares and claps, then leaves the kick out. Break takes out the kick. Drop returns to the current pattern on the next bar and brings back parts dropped by Jam.\n\nMove a fader to take over on the next bar. Energy changes velocity and synth cutoff, Density shapes offbeats and hats, Tension adds rolls and Evolution shifts accents and octaves. Hold protects a track. Auto Jam waits until Drop, so it makes no changes during a long move. Keep last captures these changes in Song.")
	faders := container.NewGridWithColumns(4)
	for i, name := range []string{"Energy", "Density", "Tension", "Evolution"} {
		s := widget.NewSlider(0, 100)
		s.Step = 1
		c.faders[i] = s
		s.OnChanged = func(float64) {
			if c.syncing {
				return
			}
			var target groove.ConductorLevels
			for j, f := range c.faders {
				target[j] = f.Value
			}
			if u.jam.cue == dropAll {
				u.jam.cue = ""
			}
			u.stopConducting()
			u.player.QueueConductor(groove.Manual, 1, target)
			u.syncConductor()
		}
		faders.Add(container.NewBorder(nil, nil, widget.NewLabel(name), nil, s))
	}
	u.syncConductor()
	return container.NewVBox(container.NewBorder(nil, nil, pads, help, c.status), faders)
}

// cueConductor is a move the user asked for, which ends any Auto is making.
func (u *UI) cueConductor(cue groove.ConductorCue) {
	u.stopConducting()
	u.cue(cue, conductorBars[u.conductor.length.SelectedIndex()])
}

// cue queues a move over some bars for the next downbeat, or cancels it if it
// is already queued.
func (u *UI) cue(cue groove.ConductorCue, bars int) {
	if !u.player.Playing() || u.player.SongMode() {
		u.status.SetText("Play a pattern to use Conductor")
		return
	}
	active, queued := u.player.Conductor()
	if cue == groove.Drop && active.Cue == "" && queued.Cue == "" {
		u.queueJam(dropAll)
		return
	}
	if queued.Cue == cue {
		u.player.CancelConductor()
		if cue == groove.Drop && u.jam.cue == dropAll {
			u.jam.cue = ""
		}
	} else {
		if cue == groove.Drop && len(u.jam.state.Dropped) > 0 {
			u.jam.cue = ""
			u.queueJam(dropAll)
		} else if u.jam.cue == dropAll {
			u.jam.cue = ""
		}
		u.player.QueueConductor(cue, bars, groove.ConductorLevels{})
	}
	u.updateJam()
	u.syncConductor()
}

func (u *UI) conducting() bool {
	active, queued := u.player.Conductor()
	return active.Cue != "" || queued.Cue != ""
}

func (u *UI) syncConductor() {
	c := &u.conductor
	if c.status == nil {
		return
	}
	ready := u.player.Playing() && !u.player.SongMode()
	active, queued := u.player.Conductor()
	hint := "Ready · cue a move"
	switch {
	case !ready:
		hint = "Play a pattern to begin"
	case queued.Cue != "":
		hint = string(queued.Cue) + " → next bar"
	case active.Waiting:
		hint = "Kick out · X to drop"
	case active.Cue == groove.Manual:
		hint = "Manual · X to reset"
	case active.Cue != "":
		hint = fmt.Sprintf("%s · bar %d / %d", active.Cue, active.Bar, active.Bars)
	}
	if auto := u.autoConductorHint(active, queued); ready && auto != "" {
		hint = auto
	}
	setLabel(c.status, hint)
	switch clock := u.player.BarClock(); { // a Drop is over as soon as it lands
	case !ready:
		c.dropDue = 0
	case queued.Cue == groove.Drop:
		c.dropDue = math.Floor(clock) + 1
	case c.dropDue > 0:
		if active.Cue == "" && clock > c.dropDue-jamLead/2 { // it was not cancelled
			u.landed(dropAll, c.dropDue)
		}
		c.dropDue = 0
	}
	for _, b := range c.buttons {
		setButtonEnabled(b, ready)
	}
	levels := active.Levels
	if queued.Cue == groove.Manual {
		levels = queued.Levels
	}
	c.syncing = true
	for i, f := range c.faders {
		if ready == f.Disabled() {
			if ready {
				f.Enable()
			} else {
				f.Disable()
			}
		}
		if v := math.Round(levels[i]); f.Value != v {
			f.SetValue(v)
		}
	}
	c.syncing = false
}
