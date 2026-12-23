package desktop

import (
	"image/color"
	"math"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/groove"
	"github.com/subbaan/gruvbox/theme"
)

// lampOf is what can be seen on a button.
func lampOf(t *testing.T, u *UI, b *widget.Button) lampState {
	t.Helper()
	l := u.lamps[b]
	if l == nil {
		t.Fatalf("%q has no lamp", b.Text)
	}
	_, _, _, alpha := l.glow.StrokeColor.RGBA()
	switch glows, solid := alpha > 0, b.Importance == widget.HighImportance; {
	case glows && solid:
		t.Fatalf("%q is cued and running at once", b.Text)
	case glows:
		return lampCued
	case solid:
		return lampRunning
	}
	return lampIdle
}

func lampTick(u *UI) { u.updatePlaybackLabel(); u.muteTick(); u.drawLiveClock(); u.drawLamps() }

// watch plays on and returns the states a button goes through, with the bars it
// was in each of them.
func watch(t *testing.T, u *UI, b *widget.Button, bars float64) (states []lampState, lasted []float64) {
	t.Helper()
	playBars(u, bars, func() {
		lampTick(u)
		state := lampOf(t, u, b)
		if len(states) == 0 || states[len(states)-1] != state {
			states, lasted = append(states, state), append(lasted, 0)
		}
		lasted[len(lasted)-1] += 1. / 32
	})
	return
}

// cuedThenRunning checks that a button pulsed for some of a bar and was then
// solid for about as long as it should be.
func cuedThenRunning(t *testing.T, name string, states []lampState, lasted []float64, least, most float64) {
	t.Helper()
	for i, s := range states {
		if s != lampCued {
			continue
		}
		if i+1 >= len(states) || states[i+1] != lampRunning {
			break
		}
		if i+2 < len(states) && states[i+2] != lampIdle || lasted[i+1] < least || lasted[i+1] > most {
			t.Errorf("%s: %v for %.2f bars", name, states, lasted)
		}
		return
	}
	t.Errorf("%s was not cued and then running: %v for %.2f bars", name, states, lasted)
}

func buttonStarting(t *testing.T, u *UI, text string) *widget.Button {
	t.Helper()
	for b := range u.lamps {
		if strings.HasPrefix(b.Text, text) {
			return b
		}
	}
	t.Fatalf("no lamp on %q", text)
	return nil
}

func lampUI(t *testing.T, seed uint64) *UI {
	t.Helper()
	u := voxUI(t, seed, someLines...)
	u.jam.every = 8
	u.togglePlay()
	playBars(u, .3, nil)
	lampTick(u)
	for b := range u.lamps {
		if state := lampOf(t, u, b); state != lampIdle && b != u.patternPads[0] {
			t.Errorf("%q is %d to begin with", b.Text, state)
		}
	}
	return u
}

func TestLampsOfCues(t *testing.T) {
	u := lampUI(t, 21)
	for _, c := range []struct {
		name        string
		least, most float64
	}{{"Fill drums", .9, 1.1}, {"Vary whole groove", .9, 1.1}, {"Jam move", .4, .6}, {"Thin out", .4, .6}, {"Drop one", .5, 14}} {
		b := buttonStarting(t, u, c.name)
		test.Tap(b)
		if lampTick(u); lampOf(t, u, b) != lampCued {
			t.Fatalf("%s is not cued: %q", c.name, u.status.Text)
		}
		states, lasted := watch(t, u, b, 16)
		cuedThenRunning(t, c.name, states, lasted, c.least, c.most)
		test.Tap(b)
		lampTick(u)
		if c.name == "Drop one" {
			continue
		}
		if test.Tap(b); c.name == "Fill drums" || c.name == "Vary whole groove" {
			test.Tap(u.performanceCancel)
		}
		if lampTick(u); lampOf(t, u, b) != lampIdle {
			t.Errorf("%s was cancelled, but still shows", c.name)
		}
	}
}

func TestLampsOfTheConductor(t *testing.T) {
	u := lampUI(t, 22)
	strip, build, drop := u.conductor.buttons[groove.Strip], u.conductor.buttons[groove.Build], u.conductor.buttons[groove.Drop]
	alsoDrop := (*widget.Button)(nil)
	for _, b := range u.jam.controls {
		if b.Text == dropAll {
			alsoDrop = b
		}
	}
	test.Tap(strip)
	if lampTick(u); lampOf(t, u, strip) != lampCued {
		t.Fatal("Strip is not cued")
	}
	playBars(u, 2, nil)
	if lampTick(u); lampOf(t, u, strip) != lampRunning {
		t.Fatal("Strip is not running")
	}
	// The one that runs and the one that is next both show.
	test.Tap(build)
	if lampTick(u); lampOf(t, u, strip) != lampRunning || lampOf(t, u, build) != lampCued {
		t.Fatal("Build is not cued while Strip runs")
	}
	playBars(u, 1, nil)
	if lampTick(u); lampOf(t, u, strip) != lampIdle || lampOf(t, u, build) != lampRunning {
		t.Fatal("Build did not take over")
	}
	test.Tap(drop) // and take it back
	test.Tap(drop)
	playBars(u, 2, nil)
	if lampTick(u); lampOf(t, u, drop) != lampIdle || lampOf(t, u, build) != lampRunning {
		t.Fatal("a Drop that was cancelled shows")
	}
	test.Tap(drop)
	if lampTick(u); lampOf(t, u, drop) != lampCued || lampOf(t, u, alsoDrop) != lampCued {
		t.Fatal("Drop is not cued in both places")
	}
	same := true
	states, lasted := []lampState{}, []float64{}
	playBars(u, 3, func() {
		lampTick(u)
		state := lampOf(t, u, drop)
		same = same && lampOf(t, u, alsoDrop) == state
		if len(states) == 0 || states[len(states)-1] != state {
			states, lasted = append(states, state), append(lasted, 0)
		}
		lasted[len(lasted)-1] += 1. / 32
	})
	cuedThenRunning(t, "Drop", states, lasted, .4, .6)
	if !same || lampOf(t, u, build) != lampIdle {
		t.Error("the two Drops differ, or Build still shows")
	}
}

// TestLampsShowWhatAutoDoes is the point of it: Auto plays the desk.
func TestLampsShowWhatAutoDoes(t *testing.T) {
	u := lampUI(t, 23)
	u.setJam(true)
	move := buttonStarting(t, u, "Jam move")
	states, lasted := watch(t, u, move, 11)
	cuedThenRunning(t, "Jam move", states, lasted, .4, .6)
	for i, s := range states {
		if s == lampCued && lasted[i] > 1.1 {
			t.Errorf("cued for %.1f bars", lasted[i])
		}
	}

	pads := map[string]*widget.Button{}
	for _, pad := range u.surface.fx {
		pads[strings.TrimSpace(pad.Text[:strings.Index(pad.Text, "[")])] = &pad.Button
	}
	u.touch.on = true
	for kind, name := range map[groove.TouchKind]string{groove.BassDip: "Low cut", groove.BassKill: "Low cut", groove.FilterRide: "Low cut", groove.RollUp: "Loop roll", groove.EchoOut: "Echo out"} {
		u.jam.every = 1000 // no change of Jam's in between
		u.jam.next = 0
		end := math.Floor(u.player.BarClock()) + 12
		u.touch.run, u.touch.sent, u.touch.drop = groove.NewTouch(kind, 2, end), false, false
		length := u.touch.run.Bars
		states, lasted := watch(t, u, pads[name], 14)
		cuedThenRunning(t, groove.TouchNames[kind], states, lasted, length-.1, length+.1)
	}
	// The gap has no pad, and holding one shows only that.
	u.touch.run = groove.NewTouch(groove.Gap, 0, math.Floor(u.player.BarClock())+3)
	playBars(u, 4, func() {
		lampTick(u)
		for name, b := range pads {
			if lampOf(t, u, b) != lampIdle {
				t.Fatalf("%s shows during the gap", name)
			}
		}
	})
	stutter := u.surface.fx[0]
	stutter.MouseDown(&desktop.MouseEvent{Button: desktop.MouseButtonPrimary})
	if lampOf(t, u, &stutter.Button) != lampRunning {
		t.Fatal("not lit at once when held")
	}
	stutter.MouseUp(nil)
	if lampOf(t, u, &stutter.Button) != lampIdle {
		t.Fatal("still lit when let go")
	}
}

func TestLampOfAMix(t *testing.T) {
	u := lampUI(t, 24)
	test.Tap(u.mix.nowButton)
	if lampTick(u); lampOf(t, u, u.mix.nowButton) != lampCued {
		t.Fatal("not cued")
	}
	states, lasted := watch(t, u, u.mix.nowButton, 24)
	cuedThenRunning(t, "Mix now", states, lasted, groove.MixBars-.5, groove.MixBars+.5)

	// One that Jam starts by itself pulses for the last bar only.
	u.mix.from, u.mix.every = mixNew, mixChoices[0]
	u.setJam(true)
	var pulse float64
	for bars := 0; u.mix.run == nil; bars++ {
		playBars(u, 1./32, func() {
			if lampTick(u); lampOf(t, u, u.mix.nowButton) == lampCued {
				pulse += 1. / 32
			}
		})
		if bars > 200*32 {
			t.Fatal("no mix")
		}
	}
	if pulse < .7 || pulse > 1.3 {
		t.Errorf("pulsed for %.2f bars", pulse)
	}
	lampTick(u)
	test.Tap(u.mix.nowButton)
	if !strings.Contains(u.status.Text, "Already mixing") || u.mix.run == nil {
		t.Errorf("status %q", u.status.Text)
	}
}

func TestLampsOfPads(t *testing.T) {
	u := lampUI(t, 25)
	id := u.session.Project.Tracks[1].ID
	pad := func() *widget.Button { return u.surface.pads[id] }
	test.Tap(pad())
	if lampTick(u); lampOf(t, u, pad()) != lampCued || !strings.HasPrefix(pad().Text, "→ Mute") {
		t.Fatalf("%q is not cued", pad().Text)
	}
	playBars(u, 1.2, func() { lampTick(u) })
	if lampOf(t, u, pad()) != lampIdle || pad().Importance != widget.DangerImportance {
		t.Fatalf("%q, importance %d", pad().Text, pad().Importance)
	}
	// Lamps go with their pads.
	before := len(u.lamps)
	u.edit("Remove", func(p *groove.Project) error { p.Tracks = p.Tracks[:len(p.Tracks)-1]; return nil })
	u.syncMutePads()
	if len(u.lamps) != before-1 {
		t.Errorf("%d lamps, then %d", before, len(u.lamps))
	}
	// Another pattern waits for the bar too.
	u.selectPattern(2)
	playBars(u, 1./32, nil)
	if lampTick(u); lampOf(t, u, u.patternPads[2]) != lampCued || u.patternPads[2].Text != "→3" {
		t.Fatalf("pattern pad %q is not cued", u.patternPads[2].Text)
	}
	playBars(u, 1.2, func() { lampTick(u) })
	if lampOf(t, u, u.patternPads[2]) != lampRunning {
		t.Fatal("the pattern is not lit")
	}
}

// TestLampsKeepStill: a user who lost a button that came and went must not see
// one move. The pulse follows the beat and stops with the music.
func TestLampsKeepStill(t *testing.T) {
	u := lampUI(t, 26)
	places := func() map[*widget.Button]fyne.Position {
		found := map[*widget.Button]fyne.Position{}
		for _, o := range test.LaidOutObjects(u.window.Content()) {
			switch b := o.(type) {
			case *widget.Button:
				if !b.Visible() { // Fyne's own, for tabs that do not fit
					continue
				}
				found[b] = fyne.CurrentApp().Driver().AbsolutePositionForObject(b).AddXY(b.Size().Width*1000, b.Size().Height*1000)
			case *effectPad:
				found[&b.Button] = fyne.CurrentApp().Driver().AbsolutePositionForObject(b).AddXY(b.Size().Width*1000, b.Size().Height*1000)
			}
		}
		return found
	}
	b := buttonStarting(t, u, "Fill drums")
	was, text := places(), b.Text
	test.Tap(b)
	bright, dim := 0, 0
	playBars(u, .6, func() {
		lampTick(u)
		if !u.cued(b) {
			return
		}
		beat := math.Mod(u.player.AudibleBarClock(u.tempo())*4, 1)
		switch step := u.lamps[b].step; {
		case step == lampSteps:
			bright++
			if beat > .25 && beat < .75 {
				t.Errorf("brightest at %.2f of a beat", beat)
			}
		case step == 1:
			dim++
		case step < 1:
			t.Error("dark while cued")
		}
	})
	if bright == 0 || dim == 0 {
		t.Errorf("no pulse: %d bright, %d dim", bright, dim)
	}
	now := places()
	for button, place := range was {
		if now[button] != place {
			t.Errorf("%q moved from %v to %v", button.Text, place, now[button])
		}
	}
	if b.Text != text {
		t.Errorf("it now says %q", b.Text)
	}
	u.togglePlay()
	lampTick(u)
	for b := range u.lamps {
		if lampOf(t, u, b) == lampCued {
			t.Errorf("%q still pulses when stopped", b.Text)
		}
	}
	if u.lamps[b].glow.FillColor != color.Transparent {
		t.Error("the glow was left on")
	}
}

func TestGlowKeepsTextReadable(t *testing.T) {
	for name, scheme := range theme.Bundled() {
		r := scheme.Roles()
		share := glowShare(r)
		before, after := theme.Contrast(r.Text, r.Panel), theme.Contrast(mixHex(r.Text, r.Focus, share), mixHex(r.Panel, r.Focus, share))
		if after < min(4.5, .9*before) && share > .11 {
			t.Errorf("%s: contrast %.1f, then %.1f", name, before, after)
		}
		t.Logf("%-24s %.2f of the accent, contrast %.1f → %.1f", name, share, before, after)
	}
}
