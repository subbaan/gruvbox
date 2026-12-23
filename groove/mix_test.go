package groove

import (
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
)

func mixPair(t *testing.T, seed uint64) (Project, *Mix, *rand.Rand) {
	t.Helper()
	r := rand.New(rand.NewPCG(seed, 78))
	p, _ := NewGroove(r)
	source := NewMixGroove(r, p, false)
	if !MixFits(p, source.Groove, false) {
		t.Fatalf("seed %d: a groove made for the mix does not fit: %s %.0f into %s %.0f", seed, p.Style, p.BPM, source.Groove.Style, source.Groove.BPM)
	}
	m, err := PlanMix(p, source, JamState{})
	if err != nil {
		t.Fatal(err)
	}
	return p, m, r
}

// sounding lists the tracks that play notes in the selected pattern.
func sounding(p Project) (old []Track) {
	for _, t := range p.Tracks {
		if !t.Mute && hasNotes(t.Patterns[p.Pattern]) {
			old = append(old, t)
		}
	}
	return
}

// Two melodies may overlap if their keys go together. Two basses or kicks never.
func TestMixNeverPlaysTwoKeysAtOnce(t *testing.T) {
	t.Parallel()
	overlaps := 0
	for seed := uint64(0); seed < 30; seed++ {
		p, m, _ := mixPair(t, seed)
		goTogether := related(p.Key, m.Source.Groove.Key)
		low := lowSynths(p.Tracks, p.Pattern)
		for id := range lowSynths(m.parts, p.Pattern) {
			low[id] = true
		}
		was := map[string]bool{}
		for _, track := range p.Tracks {
			was[track.ID] = true
		}
		stages := 0
		for !m.Done() {
			m.Step(&p, nil)
			stages++
			if err := p.Validate(); err != nil {
				t.Fatalf("seed %d stage %d: %v", seed, stages, err)
			}
			oldSynth, newSynth, kicks, basses := false, false, 0, map[bool]bool{}
			for _, track := range sounding(p) {
				if track.Kind.synthPart() {
					oldSynth, newSynth = oldSynth || was[track.ID], newSynth || !was[track.ID]
				}
				if low[track.ID] {
					basses[was[track.ID]] = true
				}
				if track.Kind == Kick {
					kicks++
				}
			}
			if oldSynth && newSynth {
				overlaps++
				if !goTogether {
					t.Fatalf("seed %d stage %d: synths in %v and %v play", seed, stages, p.Key.Name(), m.Source.Groove.Key.Name())
				}
			}
			if len(basses) > 1 {
				t.Fatalf("seed %d stage %d: two basses", seed, stages)
			}
			if !oldSynth && !newSynth || kicks > 1 {
				t.Fatalf("seed %d stage %d: synths %v, %d kicks", seed, stages, oldSynth || newSynth, kicks)
			}
		}
		if p.BPM != m.Source.Groove.BPM || p.Swing != m.Source.Groove.Swing || !reflect.DeepEqual(p.Key, m.Source.Groove.Key) || p.Style != m.Source.Groove.Style {
			t.Fatalf("seed %d: arrived at %.1f BPM, %v", seed, p.BPM, p.Key)
		}
		if len(p.Tracks) != len(m.Source.Groove.Parts) {
			t.Fatalf("seed %d: %d tracks, not %d", seed, len(p.Tracks), len(m.Source.Groove.Parts))
		}
		for i, part := range m.Source.Groove.Parts {
			if track := p.Tracks[i]; was[track.ID] || track.Kind != part.Kind || !reflect.DeepEqual(track.Patterns[p.Pattern].Steps, part.Pattern.Steps) {
				t.Fatalf("seed %d: track %d is not the new groove's", seed, i+1)
			}
		}
	}
	if overlaps == 0 {
		t.Fatal("no new melody came in early")
	}
}

func TestMixLeavesOtherPadsHeldTracksAndSongAlone(t *testing.T) {
	t.Parallel()
	for seed := uint64(0); seed < 20; seed++ {
		p, m, _ := mixPair(t, seed)
		synth := slices.IndexFunc(p.Tracks, func(t Track) bool { return t.Kind.synthPart() && !t.Mute && hasNotes(t.Patterns[p.Pattern]) })
		p.Tracks[synth].Hold = true
		other := slices.IndexFunc(p.Tracks, func(t Track) bool { return t.Kind == ClosedHat })
		p.Tracks[other].Patterns[5] = clonePattern(p.Tracks[other].Patterns[p.Pattern])
		p.Tracks[other].Patterns[5].Steps[3].Active = true
		kick := slices.IndexFunc(p.Tracks, func(t Track) bool { return t.Kind == Kick })
		section := NewSongSection(5)
		section.Mutes = map[string]bool{p.Tracks[kick].ID: true}
		p.Song = append(p.Song, section)
		before := p.Clone()
		for !m.Done() {
			m.Step(&p, nil)
		}
		if got := p.Track(before.Tracks[synth].ID); got == nil || !reflect.DeepEqual(*got, before.Tracks[synth]) {
			t.Fatalf("seed %d: the held synth changed", seed)
		}
		if p.BPM != before.BPM || p.Swing != before.Swing || !reflect.DeepEqual(p.Key, before.Key) {
			t.Fatalf("seed %d: tempo, swing or key moved under a held track", seed)
		}
		for _, i := range []int{other, kick} {
			got := p.Track(before.Tracks[i].ID)
			if got == nil {
				t.Fatalf("seed %d: removed %s, which another pattern needs", seed, before.Tracks[i].Name)
			}
			if hasNotes(got.Patterns[p.Pattern]) {
				t.Fatalf("seed %d: %s still plays", seed, got.Name)
			}
			if !reflect.DeepEqual(got.Patterns[5], before.Tracks[i].Patterns[5]) {
				t.Fatalf("seed %d: %s changed in another pattern", seed, got.Name)
			}
		}
		if p.Key != nil {
			for _, track := range p.Tracks {
				if track.Hold || !track.Kind.synthPart() {
					continue
				}
				for _, step := range track.Patterns[p.Pattern].Steps {
					if step.Active && nearestInKey(step.Note, *p.Key) != step.Note {
						t.Fatalf("seed %d: %s plays outside the held key", seed, track.Name)
					}
				}
			}
		}
		if err := p.Validate(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMixMatchesLoudness(t *testing.T) {
	t.Parallel()
	worst := 0.
	for seed := uint64(0); seed < 12; seed++ {
		p, m, _ := mixPair(t, seed)
		was, bpm := grooveLoudness(p), p.BPM
		for !m.Done() {
			m.Step(&p, nil)
		}
		p.BPM = bpm // as a mix plays it
		worst = max(worst, math.Abs(grooveLoudness(p)-was))
	}
	t.Logf("furthest apart %.1f dB", worst)
	if worst > mixLoudnessRoom+.5 {
		t.Fatalf("a mix changed the loudness by %.1f dB", worst)
	}
}

// Bar by bar, a mix must neither jump out nor fall away.
func TestMixStaysLevelThroughout(t *testing.T) {
	t.Parallel()
	const seeds, lead, tail = 16, 4, 4
	rise, fall := make([]float64, seeds), make([]float64, seeds)
	at := make([]int, seeds)
	alongside(seeds, func(seed int) {
		r := rand.New(rand.NewPCG(uint64(seed), 78))
		p, _ := NewGroove(r)
		m, err := PlanMix(p, NewMixGroove(r, p, false), JamState{})
		if err != nil {
			t.Error(err)
			return
		}
		player := newOfflinePlayer()
		player.Publish(p)
		player.SetPlaying(true)
		levels := make([]float64, lead+MixBars+tail)
		block := make([]float32, BlockSize*2)
		sum, frames := 0., 0
		for bar := 0; bar < len(levels); {
			player.renderTracks(block, nil)
			for _, v := range block {
				sum += float64(v) * float64(v)
			}
			frames += len(block)
			if now := int(player.BarClock()); now > bar {
				levels[bar] = 10 * math.Log10(sum/float64(frames)+1e-12)
				sum, frames, bar = 0, 0, now
				next := bar + 1 - lead
				if next >= 0 && !m.Done() && m.NextBar() == next {
					bpm := p.BPM
					m.Step(&p, nil)
					p.BPM = bpm // the tempo stands still
					if next == 0 {
						player.SetRide(m.Ride(uint64(bar + 1)))
					}
					player.PublishAtBar(p, uint64(bar+1))
				}
				if next == MixFill {
					player.QueueMixFill(p)
				}
			}
		}
		loud := max(slices.Max(levels[:lead]), slices.Max(levels[lead+MixBars:]))
		quiet := min(slices.Min(levels[:lead]), slices.Min(levels[lead+MixBars:]))
		for i, level := range levels[lead : lead+MixBars] {
			rise[seed] = max(rise[seed], level-loud)
			if quiet-level > fall[seed] {
				fall[seed], at[seed] = quiet-level, i+1
			}
		}
	})
	t.Logf("above both grooves by up to %.1f dB, below by up to %.1f dB (bars %v)", slices.Max(rise), slices.Max(fall), at)
	if slices.Max(rise) > 2 || slices.Max(fall) > 6 {
		t.Fatalf("rises %.1f\nfalls %.1f", rise, fall)
	}
}

func TestMixMutesSamplersInsteadOfClearingThem(t *testing.T) {
	p, m, _ := mixPair(t, 3)
	s := NewTrack(Sampler, 1)
	s.Patterns[p.Pattern].Steps[0].Active = true
	p.Tracks = append(p.Tracks, s)
	for !m.Done() {
		m.Step(&p, nil)
	}
	got := p.Track(s.ID)
	if got == nil || !got.Mute || !hasNotes(got.Patterns[p.Pattern]) {
		t.Fatal("the sampler track was not simply muted")
	}
}

func TestPickMixPrefersFitsNotPlayedLately(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewPCG(1, 2))
	p, _ := NewGroove(r)
	sources := []MixSource{}
	for i := range 4 {
		s := NewMixGroove(r, p, false)
		s.ID = string(rune('a' + i))
		sources = append(sources, s)
	}
	far := NewMixGroove(r, p, false)
	far.ID, far.Groove.BPM = "far", p.BPM*1.3
	alien := NewMixGroove(r, p, false)
	alien.ID, alien.Groove.Style = "alien", "Something else"
	sources = append(sources, far, alien)
	recent := []string{}
	for n := range 40 {
		s, ok := PickMix(r, p, sources, recent, false)
		if !ok || s.ID == "far" || s.ID == "alien" {
			t.Fatalf("picked %q", s.ID)
		}
		if n >= 4 && slices.Index(recent, s.ID) != 0 {
			t.Fatalf("picked %q again before %q", s.ID, recent[0])
		}
		recent = append(slices.DeleteFunc(recent, func(id string) bool { return id == s.ID }), s.ID)
	}
	if !MixFits(p, alien.Groove, true) || MixFits(p, far.Groove, true) {
		t.Fatal("any style should widen the style and not the tempo")
	}
	alien.Groove.Style, alien.Groove.BPM = "", p.BPM+mixTempoClose
	if !MixFits(p, alien.Groove, false) {
		t.Fatal("an old file near in tempo should fit")
	}
}

func TestMixIsOneUndo(t *testing.T) {
	p, m, _ := mixPair(t, 9)
	s := NewSession(p)
	before := s.Project.Clone()
	for !m.Done() {
		if err := s.DoJam("Mix", "mix", func(p *Project) error { m.Step(p, nil); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	s.Undo()
	if !reflect.DeepEqual(s.Project, before) {
		t.Fatal("one undo did not take the whole mix back")
	}
}

// A mix is prepared in the background while the jam plays and changes. Run
// with -race.
func TestMixIsPreparedBesideTheJam(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 5))
	p, _ := NewGroove(r)
	s := NewSession(p)
	source := NewMixGroove(r, p, false)
	kept := CaptureGroove(p, "") // stands in for a favourite the window also shows
	kept.Parts = slices.Clone(source.Groove.Parts)
	for i := range kept.Parts {
		kept.Parts[i].Pattern = clonePattern(kept.Parts[i].Pattern)
	}
	player := NewPlayer()
	player.Publish(s.Project)
	player.SetPlaying(true)
	done := make(chan *Mix)
	project, state := s.Project.Clone(), JamState{}
	go func() {
		m, err := PlanMix(project, source, state)
		if err != nil {
			t.Error(err)
		}
		done <- m
	}()
	block := make([]float32, BlockSize*2)
	var m *Mix
	for m == nil {
		player.Render(block)
		if err := s.DoJam("Jam", "", func(p *Project) error { Jam(p, r, &state); return nil }); err != nil {
			t.Fatal(err)
		}
		player.Publish(s.Project)
		select {
		case m = <-done:
		default:
		}
	}
	// Moving the new lines to a held key must not change the source.
	m.transpose(Key{Root: 3, Scale: PhraseMinor})
	for i, part := range source.Groove.Parts {
		if !reflect.DeepEqual(part.Pattern, kept.Parts[i].Pattern) {
			t.Fatalf("part %d of the source changed", i+1)
		}
	}
}

// BenchmarkPrepareMix is making a new groove and matching it to the jam, which
// happens in the background once per mix.
func BenchmarkPrepareMix(b *testing.B) {
	r := rand.New(rand.NewPCG(4, 7))
	p, _ := NewGroove(r)
	for b.Loop() {
		if _, err := PlanMix(p, NewMixGroove(r, p, false), JamState{}); err != nil {
			b.Fatal(err)
		}
	}
}
