package desktop

import (
	"math"
	"os"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/groove"
)

func touchUI(t *testing.T, seed uint64, amount groove.JamAmount) *UI {
	t.Helper()
	u := mixUI(t, seed)
	u.jam.every, u.jam.state.Amount = 8, amount
	u.editorTabs.SelectIndex(4)
	if !u.touch.on { // remembered from another window of the same test
		test.Tap(u.touch.button)
	}
	u.setJam(true)
	u.togglePlay()
	return u
}

// watchTouches plays on and returns the touches that were made. It fails if
// one comes where it should not.
func watchTouches(t *testing.T, u *UI, bars float64, each func()) (made []*groove.Touch) {
	t.Helper()
	var now *groove.Touch
	tries, onDrop := 0, false
	playBars(u, bars, func() {
		clock := u.player.BarClock()
		if run := u.touch.run; u.touch.sent && run != now {
			now, tries, onDrop = run, u.jam.tries, u.touch.drop // by the end, the next may be chosen
			made = append(made, run)
			if math.Abs(clock-run.Start()) > 2*jamLead {
				t.Fatalf("%s from bar %.2f was sent at %.2f", run.Name(), run.Start(), clock)
			}
		}
		if now != nil && clock >= now.Start() && clock < now.End {
			if u.mix.run != nil {
				t.Fatalf("%s in a mix", now.Name())
			}
			if text := u.surface.countdown.Text; text != "" && !strings.HasPrefix(text, now.Name()) {
				u.drawLiveClock()
				if text = u.surface.countdown.Text; !strings.HasPrefix(text, now.Name()) && !strings.HasPrefix(text, "Drop") {
					t.Fatalf("the countdown says %q", text)
				}
			}
		}
		if now != nil && clock >= now.End && clock < now.End+.2 {
			if u.touch.sent && u.touch.run == now && clock > now.End+.1 {
				t.Fatalf("%s is still there at %.2f", now.Name(), clock)
			}
			if tries == u.jam.tries && !onDrop && !u.conducting() {
				t.Fatalf("%s ended at bar %.0f, where nothing changes", now.Name(), now.End)
			}
		}
		if each != nil {
			each()
		}
	})
	return
}

func TestTouchesLandOnJamChanges(t *testing.T) {
	for i, amount := range []groove.JamAmount{groove.JamGentle, groove.JamEvolving, groove.JamWild} {
		u := touchUI(t, uint64(i+1), amount)
		u.touch.pace = groove.AutoPaces
		made := watchTouches(t, u, 96, nil)
		if len(made) < 3 {
			t.Fatalf("%s: %d touches in 96 bars", groove.JamAmounts[amount], len(made))
		}
		for n, touch := range made {
			if math.Mod(touch.End, 8) != 0 {
				t.Errorf("one ends at bar %.2f", touch.End)
			}
			if n > 0 && touch.End-made[n-1].End < 8 {
				t.Errorf("one %.0f bars after the last", touch.End-made[n-1].End)
			}
			if n > 0 && amount != groove.JamGentle && touch.Kind == made[n-1].Kind {
				t.Errorf("%s twice running", touch.Name())
			}
		}
	}
}

func TestTouchesAreSparing(t *testing.T) {
	u := touchUI(t, 5, groove.JamEvolving)
	if n := len(watchTouches(t, u, 160, nil)); n < 1 || n > 3 {
		t.Fatalf("%d touches in 160 bars", n)
	}
}

func TestTouchesWithEverythingOn(t *testing.T) {
	u := touchUI(t, 3, groove.JamWild)
	u.auto.faders, u.auto.conduct = true, true
	u.auto.cues, u.touch.pace = groove.AutoPaces, groove.AutoPaces
	u.mix.from, u.mix.every = mixNew, 64
	drops, mixes := 0, 0
	var last *groove.Mix
	var landed *groove.Touch
	dropped := 0. // the last Drop without a touch
	watchTouches(t, u, 220, func() {
		if u.touch.sent && u.touch.drop && u.touch.run != landed {
			landed = u.touch.run
			drops++
		}
		if g := u.auto.gesture; g != nil {
			dropped = u.auto.drop
			if u.touch.run != nil && u.touch.drop {
				dropped = -100
			}
		} else if run := u.touch.run; run != nil && run.End > dropped && run.End < dropped+4 {
			t.Fatalf("%s ends %.0f bars after a Drop that had none", run.Name(), run.End-dropped)
		}
		if u.mix.run != nil && u.mix.run != last {
			last = u.mix.run
			mixes++
		}
	})
	if drops == 0 || mixes < 2 {
		t.Fatalf("%d touches before a Drop, %d mixes", drops, mixes)
	}
}

// playToTouch plays on until a touch is under way.
func playToTouch(t *testing.T, u *UI) {
	t.Helper()
	for range 200 {
		playBars(u, .25, nil)
		if u.touch.sent && u.player.BarClock() >= u.touch.run.Start() {
			return
		}
	}
	t.Fatal("no touch")
}

func TestTouchesGiveWay(t *testing.T) {
	for name, act := range map[string]func(u *UI){
		"Auto off":  func(u *UI) { test.Tap(u.touch.button) },
		"Jam off":   func(u *UI) { u.setJam(false) },
		"Stop":      func(u *UI) { u.togglePlay() },
		"Hold FX":   func(u *UI) { u.pressEffect(u.surface.fx[0], true) },
		"Conductor": func(u *UI) { u.cueConductor(groove.Break) },
		"Pattern":   func(u *UI) { u.selectPattern(3) },
		"New":       func(u *UI) { u.replaceProject(u.session.Project.Clone(), "") },
	} {
		t.Run(name, func(t *testing.T) {
			u := touchUI(t, 2, groove.JamGentle) // the touches are 2 bars or more
			u.touch.pace = groove.AutoPaces
			playToTouch(t, u)
			act(u)
			playBars(u, .1, nil)
			if u.touch.run != nil || u.touch.sent {
				t.Fatal("it went on")
			}
		})
	}
}

func TestTouchesWaitForJamAndAreRemembered(t *testing.T) {
	u := mixUI(t, 1)
	u.editorTabs.SelectIndex(4)
	test.Tap(u.touch.button)
	if u.touch.button.Importance != widget.HighImportance || !strings.Contains(u.status.Text, "starts when Jam does") {
		t.Fatal(u.status.Text)
	}
	paceOf(t, u, u.touch.button).SetSelectedIndex(2)
	u.togglePlay()
	playBars(u, 40, func() {
		if u.touch.run != nil {
			t.Fatal("a touch without Jam")
		}
	})
	data, err := os.ReadFile(u.jamSettingsFile())
	if err != nil || !strings.Contains(string(data), `"auto_touches": true`) || !strings.Contains(string(data), `"auto_touches_pace": 3`) {
		t.Fatalf("%s %v", data, err)
	}
	u.touch = touchMode{button: u.touch.button}
	u.loadJamSettings()
	if !u.touch.on || u.touch.pace != 3 {
		t.Fatal("forgotten")
	}
}

func TestTouchesInTheTrackList(t *testing.T) {
	u := touchUI(t, 2, groove.JamGentle)
	u.touch.pace = groove.AutoPaces
	path := recordTo(t, u, "set")
	playToTouch(t, u)
	playBars(u, 1, u.setTick)
	u.closeSet()
	if list := trackList(t, path); strings.Count(list, "      Touch · Bass dip\n") != 1 {
		t.Fatalf("track list:\n%s", list)
	}
}

func TestDJPadsAndKeys(t *testing.T) {
	u, _ := redesignUI(t)
	u.editorTabs.SelectIndex(4)
	u.togglePlay()
	if len(u.surface.fx) != 8 {
		t.Fatalf("%d pads", len(u.surface.fx))
	}
	for i, want := range []struct {
		key    fyne.KeyName
		text   string
		effect groove.LiveEffect
	}{{fyne.KeyZ, "Low cut   [Z]", groove.LowCut}, {fyne.KeyC, "Loop roll   [C]", groove.LoopRoll}, {fyne.KeyV, "Echo out   [V]", groove.EchoCut}} {
		pad := u.surface.fx[5+i]
		u.key(want.key)
		if u.surface.held != pad || pad.Text != want.text || pad.effect != want.effect {
			t.Fatalf("%s holds %v", want.key, u.surface.held)
		}
		u.effectKeyUp(&fyne.KeyEvent{Name: want.key})
		if u.surface.held != nil {
			t.Fatalf("%s is stuck", want.key)
		}
	}
}
