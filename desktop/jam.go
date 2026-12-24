package desktop

import (
	"fmt"
	"math"
	"math/rand/v2"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/groove"
)

// jamMode is the UI side of Jam: groove.Jam picks each move; this decides
// when, from the render's bar clock.
type jamMode struct {
	macros    []*macroFader
	cue       string
	due       float64
	controls  []*widget.Button
	capture   *widget.Button
	length    *keySelect
	indicator *widget.Label
	on        bool
	every     int     // bars between moves
	next      float64 // bar clock of the next move; 0 = not scheduled
	owed      float64 // the same for one that a Conductor move holds up, or 0
	state     groove.JamState
	rand      *rand.Rand
	button    *widget.Button
	amount    *keySelect
	label     *widget.Label
	themeNow  *widget.Button
	tries     int     // changes made or tried
	landed    string  // the last move that was made
	landedAt  float64 // its downbeat
	did       string  // and what it changed, in words
}

// jamLead is how early, in bars, a move is applied so it is in place for the
// next downbeat rather than landing just after it.
const jamLead = 1. / 8

var jamChoices = []int{4, 8, 16, 32, 64}

// From jamLong bars between changes, a phrase of jamPhrase bars also counts as
// a place for touches and vocals to land, and a change that something holds up
// is made soon after. Otherwise everything would wait for minutes.
const (
	jamLong   = 32
	jamPhrase = 16.
)

func (u *UI) jamPanel() fyne.CanvasObject {
	u.jam.button = widget.NewButton("Jam", func() { u.setJam(!u.jam.on) })
	options := []string{}
	for _, bars := range jamChoices {
		options = append(options, fmt.Sprintf("every %d bars", bars))
	}
	every := newSelect(options, nil)
	for i, bars := range jamChoices {
		if bars == u.jam.every {
			every.SetSelectedIndex(i)
		}
	}
	every.OnChanged = func(string) {
		u.jam.every = jamChoices[every.SelectedIndex()]
		u.jam.next, u.jam.owed = 0, 0
		u.saveJamSettings()
		u.drawPace()
		u.updateJam()
	}
	u.pace.jam = every
	amount := newSelect(groove.JamAmounts, nil)
	amount.SetSelectedIndex(int(u.jam.state.Amount))
	amount.OnChanged = func(string) {
		u.jam.state.Amount = groove.JamAmount(amount.SelectedIndex())
		u.saveJamSettings()
	}
	u.jam.amount = amount
	u.jam.label = widget.NewLabel("")
	u.jam.label.Truncation = fyne.TextTruncateEllipsis
	help := u.helpButton("J toggles automatic changes. D drops a part, B brings one back or adds a new part, N makes one change. X in Perform brings back all parts dropped by Jam. Press again to cancel. These work with Jam off too.\n\nGentle: one small move: a couple of steps of one part, a part dropped out or brought back, or a 303's cutoff, resonance, decay or envelope nudged.\n\nEvolving: one or two moves, which can also give a drum a new pattern or sound, write a new phrase into part of a 303 line (in key, keeping its opening), bring in a silent track (clap, rimshot, tom, crash…) and ride echo and reverb mixes. It builds for six changes (parts come in, filters open) then releases for six (parts drop out, it gets wetter), so it rises and falls.\n\nWild: two or three moves at a time and bigger nudges, with whole new drum sounds instead of part of the way to one.\n\nChanges keep their place in the mix: a new sound is matched to the loudness of the old one, and a part that comes in stays under the kick. Your faders do not move.\n\nEach change is prepared just before the bar, plays on the downbeat and is a normal edit, so undo steps back through them. Held tracks (H) are never touched, and Jam waits while Song mode plays or you are dragging a control.\n\nEvery 32 or 64 bars holds on to a groove for a minute or two at a time. DJ touches and vocals still come in between, at the start of a 16-bar phrase. A mix counts as a change, so with a mix every 64 bars and Jam at 64, Jam makes none of its own.")
	u.jam.controls = nil
	buttons := container.NewGridWithColumns(4)
	for _, name := range []string{layerOut, oneMove, layerIn, dropAll} {
		button := widget.NewButton(name, func() {
			if name == dropAll {
				u.cueConductor(groove.Drop)
			} else {
				u.queueJam(name)
			}
		})
		u.jam.controls = append(u.jam.controls, button)
		buttons.Add(u.withLamp(button, button))
	}
	u.jam.length = newSelect([]string{"1 bar", "4 bars", "8 bars", "16 bars"}, func(string) { u.updateJam() })
	u.jam.length.SetSelectedIndex(3)
	u.jam.capture = widget.NewButton("Append to Song", u.keepJam)
	captureHelp := u.helpButton("Pattern playback remembers the last 16 complete bars, even with Jam off. Append copies up to the selected length into unused pads and adds sections at the end of Song. Undo removes the whole capture. Starting Pattern playback again clears the window.\n\nEach bar uses the notes, fills, sound and mix at the downbeat. Mid-bar gestures and audio tails are not recorded. Probability runs again on playback.")
	u.updateJam()
	return container.NewVBox(container.NewBorder(nil, nil, container.NewHBox(u.jam.button, every, amount), help, u.jam.label),
		buttons, u.themeRow(), u.mixRow(), widget.NewSeparator(), container.NewBorder(nil, nil, container.NewHBox(widget.NewLabel("Keep last"), u.jam.length), captureHelp, u.jam.capture))
}

func (u *UI) setJam(on bool) {
	u.jam.on, u.jam.next, u.jam.owed, u.jam.cue = on, 0, 0, ""
	if !on {
		u.endLiveMix()
	}
	if on && u.jam.rand == nil {
		u.jam.rand = newRand()
	}
	u.drawAuto()
	if on {
		u.setTheme()
		u.status.SetText(fmt.Sprintf("Jam on (%s): a change every %d bars while playing", groove.JamAmounts[u.jam.state.Amount], u.jam.every))
	} else {
		u.status.SetText("Jam off")
	}
	u.updateJam()
}

func (u *UI) updateJam() {
	if u.jam.button == nil {
		return
	}
	importance := widget.MediumImportance
	text := "Off · J toggles"
	if u.jam.on {
		importance = widget.HighImportance
		switch {
		case u.player.SongMode():
			text = "On · waits while Song mode plays (choose Pattern)"
		case !u.player.Playing():
			text = "On · starts when you play"
		case u.mix.run != nil:
			text = "On · " + u.mixProgress()
		case u.conducting():
			text = "On · waiting for Conductor Drop"
			if u.auto.gesture != nil {
				text = "On · carries on after the Drop"
			}
		case u.jam.next > 0:
			bars := int(math.Ceil(u.jam.next - u.player.BarClock()))
			text = fmt.Sprintf("On · next change in %d bar%s", bars, plural(bars))
			if u.mix.next > 0 { // make room
				text = fmt.Sprintf("On · change in %d", bars)
			}
			if part, due := u.session.Theme.Due(u.session.Project, u.jam.state); due {
				text += map[groove.GroovePart]string{groove.SynthParts: " · melody returns", groove.DrumParts: " · drums return"}[part]
			} else if u.jam.state.Amount != groove.JamGentle {
				text += map[bool]string{true: " · building", false: " · releasing"}[u.jam.state.Rising()]
			}
			text += u.mixAhead()
		default:
			text = "On"
		}
	}
	if u.mix.run != nil && !u.jam.on {
		text = "Off · " + u.mixProgress()
	} else if u.mix.now {
		text = "Queued" + u.mixAhead()
	}
	if u.jam.cue != "" {
		text = "Queued · " + u.jam.cue + " · next bar"
	}
	if u.jam.indicator != nil {
		hint := u.grooveName()
		if u.mixLeaving() {
			hint = u.mix.leavingName
		}
		if u.jam.cue != "" {
			hint = u.jam.cue + " → next bar"
		} else if u.mixedInto() != "" || u.mix.run != nil { // what plays now matters more than what is next
			if u.jam.on || u.mix.run != nil {
				hint += "    Jam · " + text
			}
		} else if u.jam.on || u.mix.run != nil || u.mix.now {
			hint = "Jam · " + text + "    " + hint
		}
		if u.jam.indicator.Text != hint {
			u.jam.indicator.SetText(hint)
		}
	}
	u.drawMix()
	for _, button := range u.jam.controls {
		ready := u.player.Playing() && !u.player.SongMode() && (u.mix.run == nil || button.Text == dropAll)
		if button == u.jam.themeNow {
			ready = ready && u.hasTheme()
		}
		setButtonEnabled(button, ready)
	}
	if u.jam.capture != nil {
		bars := min(u.player.JamBarsOf(u.session.Project), u.captureLength())
		title := fmt.Sprintf("Append %d bar%s to Song", bars, plural(bars))
		if bars == 0 {
			title = "Append to Song"
		}
		if title != u.jam.capture.Text {
			u.jam.capture.SetText(title)
		}
		setButtonEnabled(u.jam.capture, bars > 0)
	}
	if u.jam.button.Importance != importance {
		u.jam.button.Importance = importance
		u.jam.button.Refresh()
	}
	if u.jam.label.Text != text {
		u.jam.label.SetText(text)
	}
}

const (
	layerOut = "Thin out  [D]"
	oneMove  = "Jam move  [N]"
	layerIn  = "Build up  [B]"
	dropAll  = "Drop  [X]"
)

func (u *UI) captureLength() int {
	switch u.jam.length.SelectedIndex() {
	case 0:
		return 1
	case 1:
		return 4
	case 2:
		return 8
	}
	return groove.JamWindow
}

func (u *UI) keepJam() {
	u.finishLiveSlider()
	preview := u.session.Project.Clone()
	info, err := u.player.AppendJam(&preview, u.captureLength())
	if err != nil {
		u.showError(err)
		return
	}
	u.edit("Keep Jam · "+info, func(p *groove.Project) error { *p = preview; return nil })
}

// A manual cue wins over the automatic move on the same bar. Pressing
// its key again cancels it without changing the automatic clock.
func (u *UI) queueJam(name string) {
	if !u.player.Playing() || u.player.SongMode() {
		u.status.SetText("Play a pattern to cue a Jam move")
		return
	}
	if u.mix.run != nil {
		u.status.SetText("Jam moves wait until the mix is done")
		return
	}
	if u.jam.cue == name {
		u.jam.cue = ""
	} else {
		u.jam.cue = name
		u.jam.due = math.Floor(u.player.BarClock()) + 1
	}
	u.updateJam()
}

func (u *UI) jamTick() {
	defer u.updateJam()
	u.mixTick()
	if !u.player.Playing() || u.player.SongMode() {
		u.jam.next, u.jam.owed, u.jam.cue = 0, 0, ""
		u.jam.landed, u.jam.did = "", "" // the clock starts again
		return
	}
	if u.jam.on && !u.hasTheme() { // another pad, or undone to before Jam
		u.setTheme()
	}
	clock := u.player.BarClock()
	automatic := false
	if u.mix.run != nil { // a change in itself
		u.jam.next, u.jam.owed = 0, 0
	} else if u.conducting() {
		if u.jam.next > 0 {
			u.jam.next, u.jam.owed = 0, u.jam.next
		}
	} else if u.jam.on {
		every := float64(u.jam.every)
		if u.jam.next == 0 || clock < u.jam.next-every-1 {
			u.jam.next = u.jamNext(clock)
		}
		automatic = clock >= u.jam.next-jamLead
		if automatic {
			u.jam.next += every
		}
	}
	manual := u.jam.cue != "" && clock >= u.jam.due-jamLead
	if !manual && !automatic {
		return
	}
	if u.liveSlider != nil || len(u.modals) > 0 || u.player.QueuedPattern() >= 0 {
		if manual {
			u.jam.due = math.Max(u.jam.due+1, math.Floor(clock)+1)
		}
		if automatic && u.jam.every >= jamLong {
			u.jam.next += groove.GesturePhrase - float64(u.jam.every)
		}
		return
	}
	cue := oneMove
	if manual {
		cue, u.jam.cue = u.jam.cue, ""
	}
	u.jamMove(cue, uint64(math.Floor(clock)+1))
}

// jamNext is when Jam makes its next change, after a pause or at the start.
func (u *UI) jamNext(clock float64) float64 {
	every, owed := float64(u.jam.every), u.jam.owed
	u.jam.owed = 0
	switch {
	case u.jam.every < jamLong:
		return nextGroup(clock, every)
	case owed > clock+every+1: // the clock has started again
	case owed > clock+jamLead:
		return owed
	case owed > 0:
		return nextGroup(clock, groove.GesturePhrase)
	}
	return nextGroup(clock, groove.GesturePhrase) - groove.GesturePhrase + every
}

// jamLanding is the first downbeat, from a bar on, for something that should
// arrive with one of Jam's changes. Jam must have one scheduled.
func (u *UI) jamLanding(bar float64) float64 {
	step, least := float64(u.jam.every), 0.
	if u.jam.every >= jamLong {
		step, least = jamPhrase, math.Inf(-1)
	}
	return u.jam.next + max(least, math.Ceil((bar-u.jam.next)/step))*step
}

func (u *UI) jamMove(cue string, bar uint64) {
	u.jam.tries++
	preview := u.session.Project.Clone()
	if u.jam.rand == nil {
		u.jam.rand = newRand()
	}
	if !u.hasTheme() {
		u.setTheme()
	}
	state := u.jam.state.Clone()
	info := ""
	if cue == returnNow {
		if u.jam.on {
			info = u.session.Theme.Recall(&preview, &state)
		} else { // no next change for the drums to wait for
			info = u.session.Theme.Return(&preview, &state, groove.AllParts)
		}
		if info == "" {
			u.status.SetText("Jam · already on its theme")
			return
		}
	} else if cue == dropAll {
		for i := range preview.Tracks {
			t := &preview.Tracks[i]
			if !t.Hold && t.Mute && state.Dropped[t.ID] {
				t.Mute = false
				delete(state.Dropped, t.ID)
				info = "Drop"
			}
		}
		state.Moves = 0
	} else if cue == oneMove {
		info = groove.JamTheme(&preview, u.jam.rand, &state, u.session.Theme)
	} else {
		info = groove.JamLayer(&preview, u.jam.rand, &state, cue == layerIn)
	}
	if info == "" {
		u.status.SetText("Jam · no eligible part for " + cue)
		return
	}
	if !u.commitEdit(bar*4, func() error {
		return u.session.DoJam("Jam · "+info, "", func(p *groove.Project) error { *p = preview; return nil })
	}) {
		return
	}
	u.regenerated = true
	u.jam.state = state
	u.noteSet(float64(bar), "Jam · "+info, true)
	u.landed(cue, float64(bar))
	u.jam.did = info
}
