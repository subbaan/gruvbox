package groove

import (
	"math"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
	"time"
)

// playsTheme reports whether a track plays the notes of was.
func playsTheme(t, was *Track, slot int) bool {
	a, b := themePart(t.Patterns[slot]), themePart(was.Patterns[slot])
	prunePatternFXLocks(&b, t.Effects) // a Wild sound swap brings its own effects
	return samePart(a, b)
}

// A long jam comes back to its notes, but not to its sounds, and nothing
// jumps out of the mix when it does.
func TestThemeReturnsAfterALongJam(t *testing.T) {
	for amount, name := range JamAmounts {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p, _ := RandomGroove(rand.New(rand.NewPCG(uint64(amount), 76)))
			Balance(&p, func(Track) bool { return true })
			held, muted := -1, -1
			for i, track := range p.Tracks {
				if !track.Kind.synthPart() && track.Kind != Kick && hasNotes(track.Patterns[0]) {
					held, muted = max(held, muted), i // the last two drums
				}
			}
			p.Tracks[held].Hold, p.Tracks[muted].Mute = true, true
			start, r, state := p.Clone(), rand.New(rand.NewPCG(7, uint64(amount))), &JamState{Amount: JamAmount(amount)}
			theme := NewTheme(p)
			for range 100 {
				JamTheme(&p, r, state, theme)
			}
			moved := 0
			for i := range p.Tracks {
				if !playsTheme(&p.Tracks[i], &start.Tracks[i], 0) {
					moved++
				}
			}
			if moved < 2 || state.Since != 100 {
				t.Fatalf("%d parts moved in %d changes", moved, state.Since)
			}
			synths := map[bool]string{true: "synths", false: "drums"}
			for _, stage := range []GroovePart{SynthParts, DrumParts} {
				before := p.Clone()
				began := time.Now()
				info := theme.Recall(&p, state)
				t.Logf("%s, in %v", info, time.Since(began).Round(time.Millisecond))
				if info == "" {
					t.Fatal("nothing returned")
				}
				if err := p.Validate(); err != nil {
					t.Fatal(err)
				}
				for i := range p.Tracks {
					now, was := &p.Tracks[i], before.Tracks[i]
					if synth := now.Kind.synthPart(); synth != (stage == SynthParts) {
						if !reflect.DeepEqual(*now, was) {
							t.Fatalf("%s changed with the %s", now.Name, synths[!synth])
						}
						continue
					}
					if i != held && !playsTheme(now, &start.Tracks[i], 0) {
						t.Fatalf("%s is not back on the theme", now.Name)
					}
					if now.Mute != (i == muted) {
						t.Fatalf("%s muted: %v", now.Name, now.Mute)
					}
					sound := *now
					sound.Patterns, sound.Mute, sound.Trim = was.Patterns, was.Mute, was.Trim
					if !reflect.DeepEqual(sound, was) {
						t.Fatalf("%s lost the sound the jam gave it", now.Name)
					}
					if hasNotes(now.Patterns[0]) && hasNotes(was.Patterns[0]) {
						loud := jamMeasure(was.Patterns[0], now.Patterns[0])
						if a, b := loud(&p, &was, 0), loud(&p, now, 0); b > a+jamSteadyDB+.1 {
							t.Errorf("%s came back %.1f dB louder", now.Name, b-a)
						}
					}
				}
			}
			if !reflect.DeepEqual(p.Tracks[held], start.Tracks[held]) {
				t.Fatal("a held track changed")
			}
			if len(state.Dropped) > 0 || theme.Recall(&p, state) != "" {
				t.Fatal("something is still off the theme")
			}
		})
	}
}

func TestThemeReturnsOnTime(t *testing.T) {
	p, _ := RandomGroove(rand.New(rand.NewPCG(3, 3)))
	r, state, theme := rand.New(rand.NewPCG(8, 8)), &JamState{Amount: JamWild, Return: 6}, NewTheme(p)
	got := ""
	for range 24 {
		_, due := theme.Due(p, *state)
		moves := state.Moves
		info := JamTheme(&p, r, state, theme)
		mark := "."
		if strings.HasPrefix(info, "theme returns") {
			mark = "S"
		} else if strings.HasPrefix(info, "theme drums return") {
			mark = "D"
		}
		if due != (mark != ".") || (state.Moves == moves) != due {
			t.Fatalf("due %v, but the change was %q", due, info)
		}
		got += mark
	}
	if got != "......SD......SD......SD" {
		t.Fatal(got)
	}
	// Never means never, and a groove that has not moved is not returned to.
	still := &JamState{Return: 6, Since: 6}
	if _, due := NewTheme(p).Due(p, *still); due {
		t.Fatal("an unchanged groove is due back")
	}
	if info := JamTheme(&p, r, still, NewTheme(p)); info == "" || strings.HasPrefix(info, "theme") || still.Since != 1 {
		t.Fatalf("a change was wasted: %q, %d", info, still.Since)
	}
}

// What an edit does to the theme, and undo with it.
func TestEditsBecomePartOfTheTheme(t *testing.T) {
	fresh := func() (*Session, func(func(*Track))) {
		p := NewProject()
		for i := range p.Tracks {
			steps := p.Tracks[i].Patterns[0].Steps
			for n := range steps {
				steps[n] = DefaultStep()
				steps[n].Active = n%4 == 0
			}
		}
		s := NewSession(p)
		s.Theme = NewTheme(p)
		// The jam moves the first track's hit on step 4 to step 5.
		if err := s.DoJam("Jam", "", func(p *Project) error {
			steps := p.Tracks[0].Patterns[0].Steps
			steps[4].Active, steps[5].Active = false, true
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return s, func(fn func(*Track)) {
			t.Helper()
			if err := s.Do("Edit", func(p *Project) error { fn(&p.Tracks[0]); return nil }); err != nil {
				t.Fatal(err)
			}
		}
	}
	theme := func(s *Session) string {
		hits := ""
		for _, step := range s.Theme.parts[s.Project.Tracks[0].ID].Steps[:16] {
			hits += map[bool]string{true: "x", false: "."}[step.Active]
		}
		return hits
	}
	const start = "x...x...x...x..."
	s, edit := fresh()
	if theme(s) != start {
		t.Fatal("the jam changed its theme", theme(s))
	}
	// A touch goes in alone; the jam's change stays out.
	edit(func(t *Track) { t.Patterns[0].Steps[15].Active = true })
	if theme(s) != "x...x...x...x..x" {
		t.Fatal(theme(s))
	}
	edit(func(t *Track) { t.Patterns[0].Steps[4].Locks = map[string]float64{"cutoff": .3} })
	if part := s.Theme.parts[s.Project.Tracks[0].ID]; !part.Steps[4].Active || part.Steps[4].Locks["cutoff"] != .3 {
		t.Fatal("a lock did not reach the theme, or took the jam's rest with it")
	}
	edit(func(t *Track) { t.Level = .2 })
	s.Undo()
	s.Undo()
	s.Undo()
	if theme(s) != start {
		t.Fatal("undo left an edit in the theme", theme(s))
	}
	s.Redo()
	if theme(s) != "x...x...x...x..x" {
		t.Fatal("redo", theme(s))
	}
	// Bigger edits replace the part, however few hits it has.
	for name, change := range map[string]func(*Track){
		"rewrite": func(t *Track) {
			for n := range t.Patterns[0].Steps {
				t.Patterns[0].Steps[n].Active = n%2 == 1
			}
		},
		"clear": func(t *Track) {
			for n := range t.Patterns[0].Steps {
				t.Patterns[0].Steps[n].Active = false
			}
		},
		"longer": func(t *Track) {
			t.Patterns[0].Steps = append(t.Patterns[0].Steps, clonePattern(t.Patterns[0]).Steps...)
		},
	} {
		s, edit := fresh()
		edit(change)
		if !samePart(s.Theme.parts[s.Project.Tracks[0].ID], s.Project.Tracks[0].Patterns[0]) {
			t.Errorf("%s: %s", name, theme(s))
		}
	}
	// A live gesture is one undo, for the theme too.
	s, edit = fresh()
	s.BeginGesture()
	edit(func(t *Track) { t.Patterns[0].Steps[0].Velocity = .5 })
	edit(func(t *Track) { t.Patterns[0].Steps[0].Velocity = .3 })
	s.EndGesture()
	velocity := func() float64 { return s.Theme.parts[s.Project.Tracks[0].ID].Steps[0].Velocity }
	if velocity() != .3 {
		t.Fatal(velocity())
	}
	if s.Undo(); velocity() != DefaultStep().Velocity {
		t.Fatal("undo", velocity())
	}
	// Generated drums are new; the melody is still the theme's.
	s, _ = fresh()
	_ = s.DoJam("Jam", "", func(p *Project) error { trackOf(*p, Kick).Patterns[0].Steps[1].Active = true; return nil })
	th := s.Theme.Renew(s.Project, DrumParts)
	if part := th.parts[trackOf(s.Project, Kick).ID]; !part.Steps[1].Active || !th.parts[s.Project.Tracks[0].ID].Steps[4].Active {
		t.Fatal("randomised drums")
	}
	// Tracks added later belong to the theme.
	added := NewTrack(Clap, 1)
	if err := s.Do("Add", func(p *Project) error { p.Tracks = append(p.Tracks, added); return nil }); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Theme.parts[added.ID]; !ok {
		t.Fatal("the new track is not in the theme")
	}
}

// A part the jam adds to a silent track goes with the return, unless the user
// has worked on it.
func TestReturnTakesOutWhatTheJamAdded(t *testing.T) {
	for _, adopted := range []bool{false, true} {
		p, _ := RandomGroove(rand.New(rand.NewPCG(12, 5)))
		clap := trackOf(p, Clap)
		for i := range clap.Patterns[0].Steps {
			clap.Patterns[0].Steps[i].Active = false
		}
		id := clap.ID
		s := NewSession(p)
		s.Theme = NewTheme(p)
		_ = s.DoJam("Jam", "", func(p *Project) error {
			for _, i := range []int{4, 12} {
				p.Track(id).Patterns[0].Steps[i].Active = true
			}
			return nil
		})
		if adopted {
			_ = s.Do("Edit", func(p *Project) error { p.Track(id).Patterns[0].Steps[14].Active = true; return nil })
		}
		info := ""
		_ = s.DoJam("Jam", "", func(p *Project) error { info = s.Theme.Return(p, &JamState{}, AllParts); return nil })
		if hits := hitCount(s.Project.Track(id).Patterns[0].Steps); adopted != (hits == 3) || !adopted && (hits != 0 || !strings.Contains(info, "without")) {
			t.Fatalf("adopted %v: %d hits, %q", adopted, hits, info)
		}
	}
}

// sameNote must know every field of Step but its locks.
func TestSameNoteComparesEveryField(t *testing.T) {
	kind := reflect.TypeFor[Step]()
	for i := range kind.NumField() {
		if kind.Field(i).Name == "Locks" {
			continue
		}
		a := DefaultStep()
		b := a
		switch f := reflect.ValueOf(&b).Elem().Field(i); f.Kind() {
		case reflect.Bool:
			f.SetBool(!f.Bool())
		case reflect.Int:
			f.SetInt(f.Int() + 1)
		case reflect.Float64:
			f.SetFloat(math.Abs(f.Float() - .5))
		default:
			t.Fatal("new kind of field: ", kind.Field(i).Name)
		}
		if sameNote(a, b) {
			t.Errorf("%s is ignored", kind.Field(i).Name)
		}
	}
}
