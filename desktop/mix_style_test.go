package desktop

import (
	"math"
	"slices"
	"strings"
	"testing"

	"fyne.io/fyne/v2/test"
	"github.com/subbaan/gruvbox/groove"
)

// Each way to mix runs its course: its touch and fills come where they should,
// Keep changes sides when the old groove leaves, and the tempo stands still.
func TestEveryWayToMix(t *testing.T) {
	for i, name := range groove.MixStyleNames {
		t.Run(name, func(t *testing.T) {
			style := groove.MixStyle(i)
			u := mixUI(t, 21)
			u.editorTabs.SelectIndex(4)
			mixIn(t, u, style)
			u.mix.from = mixNew
			before := u.grooveName()
			u.togglePlay()
			test.Tap(u.mix.nowButton)
			for bars := 0; u.mix.run == nil && bars < 100; bars++ {
				playBars(u, .25, nil)
			}
			run, start, bpm := u.mix.run, u.mix.start, u.tempo()
			if run == nil || !strings.HasSuffix(u.status.Text, strings.ToLower(name)) {
				t.Fatalf("status %q", u.status.Text)
			}
			touch, pads, fills, last := u.mix.touch, map[groove.LiveEffect]bool{}, []int{}, groove.NoPerformance
			var hint string
			playBars(u, float64(run.Bars())+1.2, func() {
				clock := u.player.BarClock()
				if u.tempo() != bpm && u.mix.run != nil {
					t.Fatal("the tempo moved")
				}
				if u.mix.run != nil && math.Abs(clock-start-float64(run.Leaves())) > .2 {
					u.updateJam()
					if old := strings.HasPrefix(u.jam.indicator.Text, before); old != (clock < start+float64(run.Leaves())) {
						t.Fatalf("bar %.2f of the mix: %q", clock-start, u.jam.indicator.Text)
					}
				}
				if now := u.player.QueuedPerformance(); now != last {
					if last = now; now != groove.NoPerformance {
						fills = append(fills, int(math.Round(clock-start)))
					}
				}
				u.drawLamps()
				for _, pad := range u.surface.fx {
					if touch != nil && clock > touch.Start()+.05 && clock < touch.End-.05 && pad.Importance == u.mix.nowButton.Importance {
						pads[pad.effect] = true
						hint = u.touchHint(clock)
					}
				}
			})
			if u.mix.run != nil || !run.Done() || u.mix.touch != nil {
				t.Fatal("not finished")
			}
			if !slices.Equal(fills, run.Fills()) {
				t.Fatalf("fills in bars %v, not %v", fills, run.Fills())
			}
			want := map[groove.MixStyle]groove.LiveEffect{groove.MixBassKill: groove.LowCut, groove.MixCut: groove.EchoCut}
			if effect, ok := want[style]; ok != (touch != nil) || ok && (len(pads) != 1 || !pads[effect] || !strings.HasPrefix(hint, touch.Name())) {
				t.Fatalf("touch %v, pads %v, countdown %q", touch, pads, hint)
			}
			if touch != nil && touch.End != start+float64(run.Lands()) {
				t.Fatalf("it ends at bar %.2f of the mix", touch.End-start)
			}
		})
	}
}

// With varied mixes on, no two running are the same.
func TestVariedMixes(t *testing.T) {
	u := mixUI(t, 22)
	u.mix.from, u.mix.vary = mixNew, true
	u.togglePlay()
	made := []groove.MixStyle{}
	for range 6 {
		test.Tap(u.mix.nowButton)
		for bars := 0; u.mix.run == nil && bars < 100; bars++ {
			playBars(u, .25, nil)
		}
		if u.mix.run == nil {
			t.Fatal("no mix")
		}
		made = append(made, u.mix.run.Style)
		for u.mix.run != nil {
			playBars(u, .25, nil)
		}
	}
	t.Log(made)
	for i := range made[1:] {
		if made[i] == made[i+1] {
			t.Fatalf("the same twice running: %v", made)
		}
	}
}

// An echo that began before the mix had to wait comes again a bar later, with
// the change.
func TestACutThatHasToWait(t *testing.T) {
	u := mixUI(t, 11)
	mixIn(t, u, groove.MixCut)
	u.mix.from = mixNew
	u.togglePlay()
	test.Tap(u.mix.nowButton)
	for bars := 0; u.mix.run == nil && bars < 100; bars++ {
		playBars(u, .25, nil)
	}
	start := u.mix.start
	for u.player.BarClock() < start+3.8 {
		playBars(u, 1./32, nil)
	}
	u.liveSlider = u.swing
	playBars(u, .5, nil)
	u.liveSlider = nil
	if u.mix.start != start+1 || u.mix.touch == nil || u.mix.touch.End != start+5 || u.mix.sent {
		t.Fatalf("starts at %.0f, not %.0f, with touch %+v", u.mix.start, start+1, u.mix.touch)
	}
	sent := false
	for u.player.BarClock() < start+4.98 {
		playBars(u, 1./32, nil)
		sent = sent || u.mix.sent
	}
	if !sent || u.mix.run.NextBar() != u.mix.run.Bars() {
		t.Fatal("the echo or the change did not come")
	}
}
