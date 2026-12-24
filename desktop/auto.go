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
	pace, cues      int                     // how quick each is, 1 to groove.AutoPaces
	still           [groove.MacroCount]bool // faders Auto leaves alone
	readOnly        bool                    // jam.json could not be read, so do not write over it

	drift  groove.Drift
	values groove.MacroValues // where the faders are, as published
	step   float64            // the last update's number since Play; -1 before the first

	gesture *groove.Gesture // the Conductor move Auto is making, or nil
	drop    float64         // bar clock of its Drop
	next    float64         // bar clock of the next move; 0 = not scheduled
	waited  int             // phrases waited for the jam to turn
	turn    int             // jam.tries at the last move, as Jam gets a turn in between

	macros, conductor *widget.Button
	hint              *widget.Label
}

// driftSteps is how many times a bar moving faders are updated, multiplied by
// their pace. The quickest glide, 8 bars at ×1 and 2 at ×4, has 64 small steps.
const driftSteps = 8

// heard is the project as it sounds: the session's, with the faders where
// Auto has them and at the tempo that is playing.
func (u *UI) heard() groove.Project {
	p := u.auto.values.Over(u.session.Project)
	p.BPM = u.tempo()
	return p
}

// publish sends what is heard to the player, at a beat (see PublishAtBeat).
// Session changes go through it so that they never lose the faders' movement.
func (u *UI) publish(beat uint64) { u.player.PublishAtBeat(u.heard(), beat) }

func (u *UI) autoTick() {
	u.driftTick()
	u.conductTick()
	u.touchTick()
	u.voxTick()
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
	rate := float64(driftSteps * a.pace)
	step := math.Floor(u.player.BarClock() * rate)
	if step == a.step || u.player.QueuedPattern() >= 0 {
		return
	}
	bars := 1 / rate
	if a.step >= 0 && step > a.step {
		bars = (step - a.step) / rate
	}
	a.step = step
	var ready [groove.MacroCount]bool
	for i, m := range u.jam.macros {
		ready[i] = on && !a.still[i] && len(m.targets) > 0 && u.liveSlider != m.slider
	}
	if a.drift.Rand == nil {
		a.drift.Rand = newRand()
	}
	a.drift.Advance(bars, u.jam.state.Amount, a.pace, u.jam.state.Rising(), ready)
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
	if !on || u.conducting() || u.mix.run != nil { // off, or the user is conducting
		a.next = 0
		return
	}
	if u.jam.rand == nil {
		u.jam.rand = newRand()
	}
	amount := u.jam.state.Amount
	if a.next == 0 || clock > a.next+1 {
		phrase := math.Floor((clock + jamLead) / groove.GesturePhrase)
		a.next, a.waited = phrase*groove.GesturePhrase+float64(groove.GestureGap(u.jam.rand, amount, a.cues)), 0
		if a.next-clock < groove.GesturePhrase { // it dropped late in a phrase
			a.next += groove.GesturePhrase
		}
	}
	if clock < a.next-jamLead {
		return
	}
	busy := u.liveSlider != nil || len(u.modals) > 0 || u.player.QueuedPattern() >= 0 || u.jam.cue != "" || u.touchingAt(a.next)
	turn := a.turn == u.jam.tries // Jam has had none since
	if u.jam.every >= jamLong {   // it makes up for a change that is held up, so only let one go first
		turn = u.jam.next <= a.next
	}
	if turn || u.mix.next > 0 && u.mix.next < a.next+mixPrepare+groove.GesturePhrase {
		a.next += groove.GesturePhrase
		return
	}
	if busy || !u.jam.state.Turning() && a.waited < groove.GestureWait(a.cues) {
		a.next += groove.GesturePhrase
		a.waited++
		return
	}
	building := u.jam.state.Rising()
	if u.jam.state.Turning() {
		building = !building // the wave it has just finished
	} else if a.cues > 1 { // quicker than the wave, so mix both kinds
		building = u.jam.rand.IntN(2) == 0
	}
	g := groove.PickGesture(u.jam.rand, amount, a.cues, building)
	a.gesture, a.drop, a.turn = &g, a.next+float64(g.Bars+g.Hold), u.jam.tries
	u.cue(g.Cue, g.Bars)
}

// stopConducting forgets Auto's move and leaves the Conductor as it is.
func (u *UI) stopConducting() { u.auto.gesture, u.auto.next = nil, 0 }

// resetAuto is for a new project, which starts with Jam off.
func (u *UI) resetAuto() {
	u.auto.drift.Clear()
	u.auto.values, u.auto.step = groove.MacroValues{}, -1
	u.stopConducting()
	u.dropTouch()
	u.touch.next = 0
}

func (u *UI) toggleAutoMacros() {
	u.auto.faders = !u.auto.faders
	u.autoChanged("Live macros", u.auto.faders)
}

func (u *UI) toggleAutoConductor() {
	u.auto.conduct = !u.auto.conduct
	u.autoChanged("Conductor", u.auto.conduct)
}

// paceSelect sits beside an Auto button and sets how quick it is.
func (u *UI) paceSelect(pace *int, changed func()) *keySelect {
	names := []string{}
	for n := range groove.AutoPaces {
		names = append(names, fmt.Sprintf("×%d", n+1))
	}
	s := newSelect(names, nil)
	s.PlaceHolder = names[0]
	s.SetSelectedIndex(*pace - 1)
	s.OnChanged = func(string) {
		*pace = s.SelectedIndex() + 1
		changed()
		u.saveJamSettings()
	}
	return s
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
	}{{a.macros, a.faders}, {a.conductor, a.conduct}, {u.touch.button, u.touch.on}, {u.vox.button, u.vox.on}, {u.vox.hooks, !u.vox.plain}} {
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
	Every         int      `json:"every_bars"`
	Amount        string   `json:"amount"`
	AutoMacros    bool     `json:"auto_macros"`
	AutoConductor bool     `json:"auto_conductor"`
	MacroPace     int      `json:"auto_macros_pace,omitempty"` // 0 = 1, from before alpha.77
	ConductorPace int      `json:"auto_conductor_pace,omitempty"`
	AutoTouches   bool     `json:"auto_touches,omitempty"`
	TouchPace     int      `json:"auto_touches_pace,omitempty"`
	AutoVocals    bool     `json:"auto_vocals,omitempty"`
	VocalPace     int      `json:"auto_vocals_pace,omitempty"`
	VocalLevel    string   `json:"vocals_volume,omitempty"` // "" = medium; "vocals_level", in alpha.84 to 86, was 4 LU louder
	VocalsPlain   bool     `json:"vocal_hooks_off,omitempty"`
	VocalsOff     []string `json:"vocal_folders_off,omitempty"`
	StillMacros   []int    `json:"still_macros,omitempty"`
	ThemeEvery    int      `json:"theme_every_changes,omitempty"` // 0 = never
	MixFrom       string   `json:"mix_from,omitempty"`            // "" = off
	MixEvery      int      `json:"mix_every_bars,omitempty"`
	MixAnyStyle   bool     `json:"mix_any_style,omitempty"`
	MixVaried     bool     `json:"mix_varied,omitempty"`
	PerformSeen   bool     `json:"perform_seen,omitempty"`
}

// firstJam is for someone with no jam.json yet: the setup the user of alpha.98
// had arrived at for Live mix, but at the Lively pace. Mix itself stays off, or Jam would replace a
// groove that someone is working on. A setting that is missing from an existing
// file still means what it meant when the file was written.
var firstJam = jamSettings{
	Every: paces[0].jam, Amount: groove.JamAmounts[groove.JamEvolving], ThemeEvery: 24, MixEvery: paces[0].mix, MixVaried: true,
	AutoMacros: true, MacroPace: 3, AutoConductor: true, ConductorPace: 4, AutoTouches: true, TouchPace: 4,
	AutoVocals: true, VocalPace: 4, VocalLevel: "loud",
}

func (u *UI) jamSettingsFile() string { return filepath.Join(u.dataRoot(), "jam.json") }

// loadJamSettings runs while the window is built, before the Perform tab.
func (u *UI) loadJamSettings() {
	u.auto.step, u.auto.pace, u.auto.cues, u.touch.pace = -1, 1, 1, 1
	u.vox.pace, u.vox.level = 1, voxMedium
	u.jam.every, u.jam.state.Amount = 8, groove.JamEvolving
	u.mix.every, u.mix.fresh = mixChoices[0], true
	var s jamSettings
	data, err := os.ReadFile(u.jamSettingsFile())
	if os.IsNotExist(err) {
		s, err = firstJam, nil
	} else if err == nil {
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
	if slices.Contains(mixChoices, s.MixEvery) {
		u.mix.every = s.MixEvery
	}
	u.mix.from, u.mix.any = mixFrom(max(0, slices.Index(mixFroms, s.MixFrom))), s.MixAnyStyle
	u.mix.vary = s.MixVaried
	u.auto.faders, u.auto.conduct = s.AutoMacros, s.AutoConductor
	u.auto.pace, u.auto.cues = max(1, min(groove.AutoPaces, s.MacroPace)), max(1, min(groove.AutoPaces, s.ConductorPace))
	u.touch.on, u.touch.pace = s.AutoTouches, max(1, min(groove.AutoPaces, s.TouchPace))
	u.vox.on, u.vox.pace = s.AutoVocals, max(1, min(groove.AutoPaces, s.VocalPace))
	u.vox.off, u.vox.plain = s.VocalsOff, s.VocalsPlain
	u.dj.seen = s.PerformSeen
	if i := slices.Index(groove.VoxLevelNames, s.VocalLevel); i >= 0 {
		u.vox.level = i
	}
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
	own := u.ownMixSetup() // not what Live mix has lent
	s := jamSettings{Every: u.jam.every, Amount: groove.JamAmounts[u.jam.state.Amount], AutoMacros: own.faders, AutoConductor: own.conduct, MacroPace: u.auto.pace, ConductorPace: u.auto.cues, AutoTouches: own.touches, TouchPace: u.touch.pace, AutoVocals: u.vox.on, VocalPace: u.vox.pace, VocalsOff: u.vox.off, VocalsPlain: u.vox.plain, ThemeEvery: u.jam.state.Return, MixEvery: u.mix.every, MixAnyStyle: u.mix.any, MixVaried: own.varied, PerformSeen: u.dj.seen}
	if u.vox.level != voxMedium {
		s.VocalLevel = groove.VoxLevelNames[u.vox.level]
	}
	if own.from != mixOff {
		s.MixFrom = mixFroms[own.from]
	}
	for slot, still := range u.auto.still {
		if still {
			s.StillMacros = append(s.StillMacros, slot)
		}
	}
	if err := writeJSONFile(u.jamSettingsFile(), s); err != nil {
		u.status.SetText("Jam settings could not be remembered: " + err.Error())
	}
}
