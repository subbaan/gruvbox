package desktop

import (
	"image/color"
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	fynetheme "fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/groove"
	"github.com/subbaan/gruvbox/theme"
)

// lampState is what a button that cues something shows (alpha.88), whether the
// user pressed it or one of the Auto buttons did the same. There is one rule for
// all of them: it pulses on the beat until its move begins, and is solid while
// the move lasts. Only colours change: nothing may move or resize.
type lampState int

const (
	lampIdle lampState = iota
	lampCued
	lampRunning
)

const (
	lampSteps = 8  // of brightness; every step is a redraw
	lampAhead = 1. // bars before a move of Auto's that its button pulses
	lampStays = .5 // bars that a move which is over at once stays lit; the user's choice
)

type lamp struct {
	glow *canvas.Rectangle // over the button, so that hovering does not hide it
	cued bool
	step int // of brightness that is drawn; 0 = dark
}

// withLamp lays a glow over a button. It takes no clicks and no room.
func (u *UI) withLamp(object fyne.CanvasObject, button *widget.Button) fyne.CanvasObject {
	glow := canvas.NewRectangle(color.Transparent)
	glow.CornerRadius, glow.StrokeColor = fynetheme.InputRadiusSize(), color.Transparent
	if u.lamps == nil {
		u.lamps = map[*widget.Button]*lamp{}
	}
	u.lamps[button] = &lamp{glow: glow}
	return container.NewStack(object, glow)
}

// setLamp shows the state of a button that is plain when idle.
func (u *UI) setLamp(b *widget.Button, state lampState) {
	importance := widget.MediumImportance
	if b == nil {
		return
	}
	if b.Disabled() {
		state = lampIdle
	}
	if state == lampRunning {
		importance = widget.HighImportance
	}
	if b.Importance != importance {
		b.Importance = importance
		b.Refresh()
	}
	u.cueLamp(b, state == lampCued)
}

// cueLamp starts or ends the pulse, for buttons with colours of their own.
func (u *UI) cueLamp(b *widget.Button, cued bool) {
	l := u.lamps[b]
	if l == nil || l.cued == cued {
		return
	}
	if l.cued = cued; !cued {
		l.step = 0
		l.glow.FillColor, l.glow.StrokeColor, l.glow.StrokeWidth = color.Transparent, color.Transparent, 0
		l.glow.Refresh()
	}
}

func (u *UI) cued(b *widget.Button) bool { return u.lamps[b] != nil && u.lamps[b].cued }

// drawLamps sets every lamp but those of the mute pads and pattern pads, which
// have colours of their own, and moves the pulse on. It is brightest on the beat
// that is heard, and never dark, so that a glance between beats sees it too.
func (u *UI) drawLamps() {
	for cue, b := range u.conductor.buttons {
		u.setLamp(b, u.conductorLamp(cue))
	}
	for _, b := range u.jam.controls {
		u.setLamp(b, u.jamLamp(b.Text))
	}
	for i, b := range u.performanceActions {
		u.setLamp(b, u.performanceLamp(groove.DrumFill+groove.PerformanceKind(i)))
	}
	u.setLamp(u.mix.nowButton, u.mixLamp())
	u.setLamp(u.vox.drop, u.voxLamp())
	u.lightPads()
	step := lampSteps
	if u.player.Playing() {
		beat := u.player.AudibleBarClock(u.tempo()) * 4
		step = 1 + int(math.Round((.5+.5*math.Cos(2*math.Pi*beat))*(lampSteps-1)))
	}
	roles := u.scheme.Roles()
	for _, l := range u.lamps {
		if !l.cued || l.step == step {
			continue
		}
		l.step = step
		share := .35 + .65*float64(step)/lampSteps
		l.glow.FillColor = translucent(roles.Focus, uint8(255*share*glowShare(roles)))
		l.glow.StrokeColor = translucent(roles.Focus, uint8(255*share))
		l.glow.StrokeWidth = 2
		l.glow.Refresh()
	}
}

// glowShare is how much of the accent can lie over a button, text and all, up to
// half, with the text still at 4.5:1, the usual minimum for reading. A theme
// whose text is dim to begin with must not lose much more.
func glowShare(r theme.Roles) float64 {
	least := min(4.5, .9*theme.Contrast(r.Text, r.Panel))
	for share := .5; share > .1; share -= .05 {
		if theme.Contrast(mixHex(r.Text, r.Focus, share), mixHex(r.Panel, r.Focus, share)) >= least {
			return share
		}
	}
	return .1
}

// landed keeps a move that is over at once lit for a moment.
func (u *UI) landed(name string, bar float64) {
	u.jam.landed, u.jam.landedAt, u.jam.did = name, bar, ""
}

// jamLamp is the state of one of Jam's moves. Auto Jam's own changes show on
// Jam move. Drop is the Conductor's too, and shows the same in both places.
func (u *UI) jamLamp(name string) lampState {
	clock := u.player.BarClock()
	_, queued := u.player.Conductor()
	switch {
	case !u.player.Playing() || u.player.SongMode():
		return lampIdle
	case u.jam.cue == name, name == dropAll && queued.Cue == groove.Drop:
		return lampCued
	case name == oneMove && u.jam.cue == "" && u.jam.on && u.jam.next > 0 && u.jam.next-clock <= lampAhead:
		return lampCued
	case u.jam.landed != name || clock >= u.jam.landedAt+lampStays || clock < u.jam.landedAt-lampAhead:
		return lampIdle
	case clock < u.jam.landedAt: // made just before the bar
		return lampCued
	}
	return lampRunning
}

func (u *UI) conductorLamp(cue groove.ConductorCue) lampState {
	active, queued := u.player.Conductor()
	switch cue {
	case groove.Drop:
		return u.jamLamp(dropAll)
	case queued.Cue:
		return lampCued
	case active.Cue: // until something else takes over
		return lampRunning
	}
	return lampIdle
}

func (u *UI) performanceLamp(kind groove.PerformanceKind) lampState {
	switch kind {
	case u.player.QueuedPerformance():
		return lampCued
	case u.player.RunningPerformance():
		return lampRunning
	}
	return lampIdle
}

func (u *UI) mixLamp() lampState {
	m := &u.mix
	switch {
	case m.run != nil:
		return lampRunning
	case m.now, u.jam.on && m.plan != nil && m.next > 0 && m.next-u.player.BarClock() <= lampAhead:
		return lampCued
	}
	return lampIdle
}

func (u *UI) voxLamp() lampState {
	v := &u.vox
	switch {
	case v.want, v.sent != nil && !v.noted:
		return lampCued
	case v.sent != nil:
		return lampRunning
	}
	return lampIdle
}

// touchPads are the Hold FX pads that do what a touch does, or nearly. The gap
// has none.
var touchPads = map[groove.TouchKind]groove.LiveEffect{
	groove.BassDip: groove.LowCut, groove.BassKill: groove.LowCut, groove.FilterRide: groove.LowCut,
	groove.RollUp: groove.LoopRoll, groove.EchoOut: groove.EchoCut,
}

// lightPads shows on the Hold FX pads which is held and what Auto does.
func (u *UI) lightPads() {
	clock := u.player.BarClock()
	run, sent := u.touchUp()
	for _, pad := range u.surface.fx {
		state := lampIdle
		switch {
		case u.surface.held != nil:
			if pad == u.surface.held {
				state = lampRunning
			}
		case run == nil || touchPads[run.Kind] != pad.effect:
		case sent && clock >= run.Start() && clock < run.End:
			state = lampRunning
		case clock >= run.Start()-lampAhead && clock < run.Start():
			state = lampCued
		}
		u.setLamp(&pad.Button, state)
	}
}
