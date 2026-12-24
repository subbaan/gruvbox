package desktop

import (
	"math"
	"testing"

	"fyne.io/fyne/v2/test"
	"github.com/subbaan/gruvbox/groove"
)

// jamChanges plays on and returns the bars on which Jam made its changes.
func jamChanges(u *UI, bars float64, each func()) (at []float64) {
	last := u.jam.landedAt
	playBars(u, bars, func() {
		if u.jam.landedAt != last {
			if last = u.jam.landedAt; u.jam.landed == oneMove { // not a Drop
				at = append(at, last)
			}
		}
		if each != nil {
			each()
		}
	})
	return
}

func TestJamHoldsOnFor64Bars(t *testing.T) {
	u := mixUI(t, 1)
	u.jam.every, u.jam.state.Amount = 64, groove.JamEvolving
	u.setJam(true)
	u.togglePlay()
	at := jamChanges(u, 136, nil)
	if len(at) != 2 || at[0] != 64 || at[1] != 128 {
		t.Fatal("changes at", at)
	}
	// A move of the user's holds up the change at bar 192. It comes soon after.
	playBars(u, 50, nil)
	u.cueConductor(groove.Break)
	playBars(u, 12, nil)
	if n := u.jam.tries; n != 2 {
		t.Fatal(n, "changes during a Conductor move")
	}
	u.cueConductor(groove.Drop)
	if at = jamChanges(u, 12, nil); len(at) != 1 || math.Mod(at[0], 8) != 0 {
		t.Fatal("after the Drop, changes at", at)
	}
}

// Everything that lands on Jam's changes has other places to go when those are
// minutes apart, and a quick Auto Conductor leaves room for Jam.
func TestAutoKeepsBusyBetweenLongChanges(t *testing.T) {
	u := voxUI(t, 4, someLines...)
	u.jam.every, u.jam.state.Amount = 64, groove.JamEvolving
	u.touch.on, u.touch.pace = true, groove.AutoPaces
	u.vox.on, u.vox.pace = true, groove.AutoPaces
	u.setJam(true)
	u.togglePlay()
	touches, lines := 0, 0
	var touch *groove.Touch
	var line *groove.Vox
	watch := func() {
		if run := u.touch.run; u.touch.sent && run != touch {
			if touch = run; !u.touch.drop && math.Mod(run.End, 8) != 0 {
				t.Errorf("%s ends at bar %.2f", run.Name(), run.End)
			}
			touches++
		}
		if s := u.vox.sent; s != nil && s != line {
			line = s
			lines++
		}
	}
	if at := jamChanges(u, 200, watch); len(at) != 3 {
		t.Error("changes at", at)
	}
	if touches < 5 || lines < 5 {
		t.Errorf("%d touches and %d lines in 200 bars", touches, lines)
	}
	u.auto.conduct, u.auto.cues = true, groove.AutoPaces
	moves := 0
	var move *groove.Gesture
	at := jamChanges(u, 280, func() {
		if g := u.auto.gesture; g != nil && g != move {
			move = g
			moves++
		}
		watch()
	})
	if len(at) < 3 || len(at) > 5 || moves < 6 {
		t.Errorf("changes at %v, %d Conductor moves", at, moves)
	}
	for i := 1; i < len(at); i++ {
		if gap := at[i] - at[i-1]; gap < 56 || gap > 96 {
			t.Errorf("%.0f bars between changes", gap)
		}
	}
}

func TestAMixCountsAsAChange(t *testing.T) {
	u := mixUI(t, 2)
	u.jam.every, u.mix.from, u.mix.every = 64, mixNew, 128
	u.setJam(true)
	u.togglePlay()
	mixed := 0.
	at := jamChanges(u, 230, func() {
		if u.mix.run != nil && mixed == 0 {
			mixed = u.mix.start
		}
	})
	if len(at) != 2 || mixed == 0 || at[1]-mixed < 64 || at[1]-mixed > 88 {
		t.Fatalf("mixed at %.0f, changes at %v", mixed, at)
	}
}

func TestLongLengthsAreOffered(t *testing.T) {
	u := mixUI(t, 3)
	u.jam.every = 64
	u.saveJamSettings()
	u.jam.every = 8
	u.loadJamSettings()
	if u.jam.every != 64 {
		t.Fatal("64 bars was not remembered")
	}
	u.editorTabs.SelectIndex(4)
	u.togglePlay()
	playBars(u, 1, nil)
	u.conductor.length.SetSelected("32 bars")
	test.Tap(u.conductor.buttons[groove.Build])
	playBars(u, 20, nil)
	if active, _ := u.player.Conductor(); active.Bars != 32 || active.Bar < 18 || active.Levels[groove.Density] >= 80 {
		t.Fatalf("%+v after 20 bars", active)
	}
	playBars(u, 15, nil)
	if active, _ := u.player.Conductor(); active.Bar != 32 || active.Levels[groove.Density] != 85 {
		t.Fatalf("%+v at the end", active)
	}
}
