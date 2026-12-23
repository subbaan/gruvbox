package groove

import (
	"math/rand/v2"
	"testing"
)

// The app keeps the toms it chooses under tomCeiling, in every way it chooses
// them, and leaves one that was set by hand.
func TestTomsStayUnderTheCeiling(t *testing.T) {
	t.Parallel()
	check := func(what string, tom *Track, root float64) {
		t.Helper()
		if root*tomTuning(tom) > tomCeiling+1e-9 {
			t.Errorf("%s: a tom at %.0f Hz, tune %+.0f", what, root, tom.Parameters["tune"])
		}
	}
	all := func(what string, p Project) (toms int) {
		t.Helper()
		for i := range p.Tracks {
			tom := &p.Tracks[i]
			if tom.Kind != Tom {
				continue
			}
			toms++
			check(what, tom, tom.Parameters["pitch"])
			for _, pattern := range tom.Patterns {
				for _, step := range pattern.Steps {
					if pitch, ok := step.Locks["pitch"]; ok {
						check(what+", locked", tom, pitch)
					}
				}
			}
		}
		return
	}
	const seeds = 32
	toms := [seeds]int{}
	alongside(seeds, func(seed int) {
		r := rand.New(rand.NewPCG(uint64(seed), 89))
		p, _ := NewGroove(r)
		toms[seed] = all("a new groove", p)
		state := JamState{Amount: JamWild}
		for range 6 {
			Jam(&p, r, &state)
		}
		all("a jam", p)
	})
	sum := 0
	for _, n := range toms {
		sum += n
	}
	if sum < 8 {
		t.Fatalf("only %d toms", sum)
	}
	r := rand.New(rand.NewPCG(1, 89))
	for _, tune := range []float64{-12, 0, 7, 12} {
		p := NewProject()
		p.Tracks = []Track{NewTrack(Tom, 0)}
		tom := &p.Tracks[0]
		for range 60 {
			tom.Parameters["tune"] = tune
			tom.Patterns = NewTrack(Tom, 0).Patterns // the last sound's runs had their own ceiling
			RandomiseSoundFrom(tom, r)
			for _, action := range []string{"Toms", "Fill"} {
				Generate(tom, 0, action)
				all(action, p)
			}
			tom.Patterns[1] = fillPattern(*tom, clonePattern(tom.Patterns[0]))
			all("a drum fill", p)
		}
	}
	high := NewTrack(Tom, 0)
	high.Parameters["pitch"] = 240
	if a, b := tomRun(&high, 1.5, 1.5), tomRun(&high, .8, 1.5); a != 240 || b >= a*.6 {
		t.Fatalf("a tom set to 240 Hz by hand rolls from %.0f to %.0f", a, b)
	}
	low := NewTrack(Tom, 0)
	low.Parameters["pitch"] = 90
	if got := tomRun(&low, 1.25, 1.5); got != 112.5 {
		t.Fatalf("a low tom's roll changed: %.1f", got)
	}
}
