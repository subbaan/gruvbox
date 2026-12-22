package desktop

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"

	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/groove"
)

// autoMode moves the Perform faders and cues the Conductor while Jam is on
// (alpha.75). Fader movement is never an edit: it is laid over the project on
// its way to the player (u.heard), so undo and saved files do not see it.
type autoMode struct {
	faders, conduct bool                    // the two Auto buttons
	still           [groove.MacroCount]bool // faders Auto leaves alone
	readOnly        bool                    // jam.json could not be read, so do not write over it

	drift  groove.Drift
	values groove.MacroValues // where the faders are, as published
	step   float64            // the last driftSteps-th of a bar handled; -1 before the first

	gesture *groove.Gesture // the Conductor move Auto is making, or nil
	drop    float64         // bar clock of its Drop
	next    float64         // bar clock of the next move; 0 = not scheduled
	waited  int             // phrases waited for the jam to turn

	macros, conductor *widget.Button
	hint              *widget.Label
}

// driftSteps is how many times a bar moving faders are updated. Over the 8
// bars of the quickest glide that is 64 small steps.
const driftSteps = 8

// heard is the project as it sounds: the session's, with the faders where
// Auto has them.
func (u *UI) heard() groove.Project { return u.auto.values.Over(u.session.Project) }

// publish sends what is heard to the player, at a beat (see PublishAtBeat).
// Session changes go through it so that they never lose the faders' movement.
func (u *UI) publish(beat uint64) { u.player.PublishAtBeat(u.heard(), beat) }

func (u *UI) autoTick() {
	u.driftTick()
	u.conductTick()
}

func (u *UI) driftTick() {
	a := &u.auto
	on := u.jam.on && a.faders
	if !u.player.Playing() || u.player.SongMode() {
		a.step = -1
		// Songs play their own sound; stopped with Auto on, the faders wait.
		if !on || u.player.SongMode() {
			u.clearDrift()
		}
		return
	}
	if !on && a.values == (groove.MacroValues{}) {
		a.drift.Clear()
		a.step = -1
		return
	}
	step := math.Floor(u.player.BarClock() * driftSteps)
	if step == a.step || u.player.QueuedPattern() >= 0 {
		return
	}
	bars := 1. / driftSteps
	if a.step >= 0 && step > a.step {
		bars = (step - a.step) / driftSteps
	}
	a.step = step
	var ready [groove.MacroCount]bool
	for i, m := range u.jam.macros {
		ready[i] = on && !a.still[i] && len(m.targets) > 0 && u.liveSlider != m.slider
	}
	if a.drift.Rand == nil {
		a.drift.Rand = newRand()
	}
	a.drift.Advance(bars, u.jam.state.Amount, u.jam.state.Rising(), ready)
	if values := a.drift.Values(); values != a.values {
		a.values = values
		u.publish(0)
		if u.performing() {
			for _, m := range u.jam.macros {
				u.drawMacro(m)
			}
		}
	}
}

func newRand() *rand.Rand { return rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())) }

// clearDrift puts every fader back at once.
func (u *UI) clearDrift() {
	a := &u.auto
	a.drift.Clear()
	if a.values == (groove.MacroValues{}) {
		return
	}
	a.values = groove.MacroValues{}
	u.publish(0)
	for _, m := range u.jam.macros {
		u.drawMacro(m)
	}
}

// takeMacro gives a fader to the user, whose drag now moves the project's
// own controls from where the handle stood.
func (u *UI) takeMacro(slot int) {
	u.auto.drift.Take(slot)
	u.auto.values[slot] = 0
}

// conductTick cues a Conductor move now and then, at the top or bottom of
// Jam's wave if one comes soon, and drops back to the groove after it.
func (u *UI) conductTick() {
	a := &u.auto
	if !u.player.Playing() || u.player.SongMode() {
		u.stopConducting()
		return
	}
	on := u.jam.on && a.conduct
	clock := u.player.BarClock()
	if a.gesture != nil {
		if on && clock < a.drop-jamLead {
			return
		}
		a.gesture, a.next = nil, 0
		if u.conducting() {
			u.cue(groove.Drop, 1)
		}
		return
	}
	if !on || u.conducting() { // off, or the user is conducting
		a.next = 0
		return
	}
	if u.jam.rand == nil {
		u.jam.rand = newRand()
	}
	amount := u.jam.state.Amount
	if a.next == 0 || clock > a.next+1 {
		phrase := math.Floor((clock + jamLead) / groove.GesturePhrase)
		a.next, a.waited = phrase*groove.GesturePhrase+float64(groove.GestureGap(u.jam.rand, amount)), 0
	}
	if clock < a.next-jamLead {
		return
	}
	busy := u.liveSlider != nil || len(u.modals) > 0 || u.player.QueuedPattern() >= 0 || u.jam.cue != ""
	if busy || !u.jam.state.Turning() && a.waited < 3 {
		a.next += groove.GesturePhrase
		a.waited++
		return
	}
	building := u.jam.state.Rising()
	if u.jam.state.Turning() {
		building = !building // the wave it has just finished
	}
	g := groove.PickGesture(u.jam.rand, amount, building)
	a.gesture, a.drop = &g, a.next+float64(g.Bars+g.Hold)
	u.cue(g.Cue, g.Bars)
}

// stopConducting forgets Auto's move and leaves the Conductor as it is.
func (u *UI) stopConducting() { u.auto.gesture, u.auto.next = nil, 0 }

// resetAuto is for a new project, which starts with Jam off.
func (u *UI) resetAuto() {
	u.auto.drift.Clear()
	u.auto.values, u.auto.step = groove.MacroValues{}, -1
	u.stopConducting()
}

func (u *UI) toggleAutoMacros() {
	u.auto.faders = !u.auto.faders
	u.autoChanged("Live macros", u.auto.faders)
}

func (u *UI) toggleAutoConductor() {
	u.auto.conduct = !u.auto.conduct
	u.autoChanged("Conductor", u.auto.conduct)
}

func (u *UI) autoChanged(what string, on bool) {
	u.window.Canvas().Unfocus()
	u.saveJamSettings()
	text := what + " · Auto off"
	if on {
		text = what + " · Auto on"
		if !u.jam.on {
			text += ": it starts when Jam does (J)"
		}
	}
	u.status.SetText(text)
	u.drawAuto()
	u.syncConductor()
}

// drawAuto shows which Auto buttons are on and what they wait for.
func (u *UI) drawAuto() {
	a := &u.auto
	for _, b := range []struct {
		button *widget.Button
		on     bool
	}{{a.macros, a.faders}, {a.conductor, a.conduct}} {
		importance := widget.MediumImportance
		if b.on {
			importance = widget.HighImportance
		}
		if b.button != nil && b.button.Importance != importance {
			b.button.Importance = importance
			b.button.Refresh()
		}
	}
	if a.hint == nil {
		return
	}
	hint := "Click a name to map · H protects a track"
	if a.faders {
		hint = "Moving with Jam · drag a fader to take it over"
		if !u.jam.on {
			hint = "Auto waits for Jam · press J"
		}
	}
	setLabel(a.hint, hint)
}

// autoConductorHint says what Auto's Conductor move is up to, or "".
func (u *UI) autoConductorHint(active, queued groove.ConductorFrame) string {
	if u.auto.gesture == nil {
		return ""
	}
	if queued.Cue != "" {
		return fmt.Sprintf("Auto · %s → next bar", queued.Cue)
	}
	bars := max(1, int(math.Ceil(u.auto.drop-u.player.BarClock())))
	what := string(active.Cue)
	if active.Waiting {
		what = "Kick out"
	}
	return fmt.Sprintf("Auto · %s · drop in %d bar%s", what, bars, plural(bars))
}

// jamSettings is jam.json, beside the favourites: how Jam was last set up.
// Jam itself always starts switched off.
type jamSettings struct {
	Every         int    `json:"every_bars"`
	Amount        string `json:"amount"`
	AutoMacros    bool   `json:"auto_macros"`
	AutoConductor bool   `json:"auto_conductor"`
	StillMacros   []int  `json:"still_macros,omitempty"`
	ThemeEvery    int    `json:"theme_every_changes,omitempty"` // 0 = never
}

func (u *UI) jamSettingsFile() string { return filepath.Join(u.dataRoot(), "jam.json") }

// loadJamSettings runs while the window is built, before the Perform tab.
func (u *UI) loadJamSettings() {
	u.auto.step = -1
	u.jam.every, u.jam.state.Amount = 8, groove.JamEvolving
	data, err := os.ReadFile(u.jamSettingsFile())
	if os.IsNotExist(err) {
		return
	}
	var s jamSettings
	if err == nil {
		err = json.Unmarshal(data, &s)
	}
	if err != nil {
		u.auto.readOnly = true
		return
	}
	if slices.Contains(jamChoices, s.Every) {
		u.jam.every = s.Every
	}
	if i := slices.Index(groove.JamAmounts, s.Amount); i >= 0 {
		u.jam.state.Amount = groove.JamAmount(i)
	}
	if slices.Contains(themeChoices, s.ThemeEvery) {
		u.jam.state.Return = s.ThemeEvery
	}
	u.auto.faders, u.auto.conduct = s.AutoMacros, s.AutoConductor
	for _, slot := range s.StillMacros {
		if slot >= 0 && slot < groove.MacroCount {
			u.auto.still[slot] = true
		}
	}
}

func (u *UI) saveJamSettings() {
	if u.auto.readOnly {
		u.status.SetText("Jam settings are not being remembered: jam.json could not be read")
		return
	}
	s := jamSettings{Every: u.jam.every, Amount: groove.JamAmounts[u.jam.state.Amount], AutoMacros: u.auto.faders, AutoConductor: u.auto.conduct, ThemeEvery: u.jam.state.Return}
	for slot, still := range u.auto.still {
		if still {
			s.StillMacros = append(s.StillMacros, slot)
		}
	}
	if err := writeJSONFile(u.jamSettingsFile(), s); err != nil {
		u.status.SetText("Jam settings could not be remembered: " + err.Error())
	}
}
