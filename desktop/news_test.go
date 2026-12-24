package desktop

import (
	"regexp"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/groove"
)

// TestNewsOfALiveMix listens to one as a new user would hear it. Every part
// must be mentioned, and nothing may come and go too fast to read.
func TestNewsOfALiveMix(t *testing.T) {
	heard, digits := map[string]bool{}, regexp.MustCompile("[0-9]+ (bars?|beats?)")
	for _, seed := range []uint64{3, 6} {
		u := voxUI(t, seed, "one more time", "stay with me")
		u.jam.every, u.mix.every, u.mix.vary = newUserJam.Every, newUserJam.MixEvery, true
		u.auto.faders, u.auto.pace, u.auto.conduct, u.auto.cues = true, 3, true, 4
		u.touch.on, u.touch.pace, u.vox.on, u.vox.pace = true, 4, true, 4
		if !strings.HasPrefix(u.news(), "Press Live mix") {
			t.Fatalf("before it starts: %q", u.news())
		}
		u.toggleLiveMix()
		last, since, short, changes := "", 0., 0, 0
		playBars(u, 110, func() {
			u.syncConductor()
			text, now := digits.ReplaceAllString(u.news(), "…"), u.player.BarClock()
			if text == "" || strings.Contains(text, "%!") || strings.Contains(text, "in in") || len([]rune(text)) > 110 {
				t.Fatalf("says %q", text)
			}
			if text != last {
				brief := strings.HasPrefix(last, "Hold FX lets") || strings.HasPrefix(last, "Hold FX leaves") // a beat, announced a bar ahead
				if changes++; last != "" && !brief && now-since < .8 {
					short++
				}
				last, since = text, now
			}
			for _, part := range []string{"Hold FX", "Mix: ", "Conductor", "Vocals", "Jam has", "Live macros", "Keep above"} {
				if strings.Contains(text, part) {
					heard[part] = true
				}
			}
			if (u.mix.run != nil) != strings.HasPrefix(text, "Mix: ") && !strings.HasPrefix(text, "Hold FX") && !strings.HasPrefix(text, "Mix: the next") {
				t.Fatalf("mixing %v, but it says %q", u.mix.run != nil, text)
			}
		})
		if short*5 > changes {
			t.Errorf("%d of %d sentences were shown for less than a bar", short, changes)
		}
		u.togglePlay()
		if !strings.HasPrefix(u.news(), "Paused") {
			t.Fatalf("paused, it says %q", u.news())
		}
	}
	if len(heard) != 7 {
		t.Fatalf("only heard of %v", heard)
	}
}

func TestNewsOfYourOwnMoves(t *testing.T) {
	u := mixUI(t, 3)
	u.editorTabs.SelectIndex(4)
	u.togglePlay()
	playBars(u, 1, nil)
	says := func(when, want string) {
		t.Helper()
		u.drawLiveClock()
		if !strings.HasPrefix(u.pace.label.Text, want) {
			t.Fatalf("%s: %q", when, u.pace.label.Text)
		}
	}
	says("playing without Jam", "Press Live mix")
	u.pressEffect(u.surface.fx[1], false)
	says("holding a pad", "Hold FX: Beat repeat, until you let go")
	u.releaseEffect()
	u.cueConductor(groove.Rise)
	playBars(u, 2, nil)
	says("a Rise", "Conductor is raising the tension with a drum roll. Press Drop")
	u.cueConductor(groove.Drop)
	says("a Drop is cued", "Conductor: the groove drops back in 1 beat")
	playBars(u, 1.5, u.syncConductor) // as the real app does
	says("after it", "The groove is back in full")
	if err := u.session.Do("song", func(p *groove.Project) error {
		p.Song = []groove.SongSection{{ID: "a", Name: "A", Repeats: 4}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	u.setSongMode(true)
	says("Song mode", "The song plays")
}

func TestEveryMoveHasWords(t *testing.T) {
	for kind := range groove.TouchNames {
		if touchWords[groove.TouchKind(kind)] == "" {
			t.Errorf("no words for %s", groove.TouchNames[kind])
		}
	}
	for _, cue := range []groove.ConductorCue{groove.Strip, groove.Build, groove.Rise, groove.Break, groove.Manual} {
		if conductorWords[cue] == "" {
			t.Errorf("no words for %s", cue)
		}
	}
	// The line is cut short in a narrow window and never makes it wider.
	u, _ := redesignUI(t)
	if u.pace.label.Truncation != fyne.TextTruncateEllipsis || u.pace.label.Importance != widget.MediumImportance {
		t.Error("the line is not a plain one that can be cut")
	}
}
