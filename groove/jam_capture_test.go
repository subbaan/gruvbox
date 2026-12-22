package groove

import (
	"math/rand/v2"
	"reflect"
	"testing"
)

func TestJamCaptureDownbeatsAndUndo(t *testing.T) {
	p := NewProject()
	p.BPM = 300
	p.Song = []SongSection{NewSongSection(1)}
	p.Tracks[0].Patterns[2].Steps[0].Velocity = .25 // no hits, but edited
	p.Tracks[0].Patterns[0].Steps[0].Active = true
	player := NewPlayer()
	player.ResetJamCapture()
	player.Publish(p)
	player.SetPlaying(true)
	player.Render(make([]float32, 2))
	if player.JamBars() != 0 {
		t.Fatal("incomplete first bar retained")
	}
	block := make([]float32, 2*SampleRate*240/300)
	p.Tracks[0].Mute = true
	player.Publish(p)
	player.Render(block)
	player.Render(block)
	if err := player.QueuePerformance(p, DrumFill, ""); err != nil {
		t.Fatal(err)
	}
	player.Render(block)
	player.Render(block)
	player.SetPlaying(false)
	if player.JamBars() != 4 {
		t.Fatalf("got %d bars", player.JamBars())
	}
	s := NewSession(p)
	if err := s.Do("capture", func(q *Project) error { _, err := player.AppendJam(q, 16); return err }); err != nil {
		t.Fatal(err)
	}
	song := s.Project.Song
	if len(song) != 4 || song[1].Pattern != 3 || song[2].Pattern != 3 || song[2].Repeats != 2 || song[3].Pattern != 4 || song[3].Name != DrumFill.Name() {
		t.Fatalf("wrong sections %+v", song)
	}
	if song[1].Mutes[p.Tracks[0].ID] || !song[2].Mutes[p.Tracks[0].ID] || !s.Project.Tracks[2].Patterns[4].Steps[15].Active {
		t.Fatal("mute or cue lost")
	}
	if !s.Undo() || !reflect.DeepEqual(p, s.Project) {
		t.Fatal("capture should undo in one edit")
	}
	player.ResetJamCapture()
	if player.JamBars() != 0 {
		t.Fatal("roll survived reset")
	}
}

func TestJamCapturePhaseWindowAndSafety(t *testing.T) {
	p := NewProject()
	p.Tracks = p.Tracks[:1]
	seq := &p.Tracks[0].Patterns[0]
	seq.Steps = append(seq.Steps, NewPattern().Steps...)
	seq.Steps[16].Active = true
	seq.Steps[16].Every = 2
	player := NewPlayer()
	player.ResetJamCapture()
	player.Publish(p)
	player.active = player.prepared
	player.jamDownbeat(true)
	if n := testing.AllocsPerRun(19, func() { player.jamDownbeat(false) }); n != 0 {
		t.Fatalf("allocated %v", n)
	}
	if player.JamBars() != 16 {
		t.Fatal("window not bounded")
	}
	recent := player.recentBars(4)
	for i, b := range recent {
		pat := b.pattern((*b.source)[0])
		if b.offset != uint64(16+i) || pat.Steps[0].Active != (i == 1) || pat.Steps[0].Every != 0 {
			t.Fatalf("wrong phase at %d", b.offset)
		}
	}
	for slot := range p.Tracks[0].Patterns {
		p.Tracks[0].Patterns[slot].Steps[0].Active = true
	}
	before := p.Clone()
	if _, err := player.AppendJam(&p, 4); err == nil || !reflect.DeepEqual(before, p) {
		t.Fatal("full bank overwritten")
	}
}

func TestJamLayerRespectsHeldKickAndManualMutes(t *testing.T) {
	p := NewProject()
	for i := range p.Tracks {
		p.Tracks[i].Patterns[0].Steps[0].Active = true
		p.Tracks[i].Hold = true
	}
	p.Tracks[1].Hold = false
	p.Tracks[2].Hold = false
	p.Tracks[3].Hold = false
	p.Tracks[3].Mute = true
	state := JamState{}
	r := rand.New(rand.NewPCG(1, 2))
	if JamLayer(&p, r, &state, false) == "" || !p.Tracks[1].Mute || JamLayer(&p, r, &state, false) != "" {
		t.Fatal("wrong part dropped")
	}
	if JamLayer(&p, r, &state, true) == "" || p.Tracks[1].Mute || !p.Tracks[3].Mute || p.Tracks[2].Mute {
		t.Fatal("wrong part restored")
	}
}

func TestRerollOptionsAndLineupHistory(t *testing.T) {
	p := NewProject()
	key := Key{Root: 2, Scale: PhraseMinor}
	p.Key = &key
	r := rand.New(rand.NewPCG(8, 33))
	opts := RerollOptions{Style: "Hypnotic", Bars: 2, KeepTempo: true, KeepSwing: true, KeepKey: true}
	for i := 0; i < 4; i++ {
		if i%2 == 0 {
			opts.Lineup(&p, r)
		} else {
			opts.Parts(&p, r, AllParts)
		}
		if p.Style != opts.Style || p.BPM != 126 || p.Swing != 0 || *p.Key != key {
			t.Fatal("locks ignored")
		}
		for _, track := range p.Tracks {
			if len(track.Patterns[0].Steps) != 32 {
				t.Fatal("wrong length")
			}
		}
	}
	p.Tracks = append(p.Tracks, NewTrack(Dual, 4), NewTrack(Dual, 5))
	p.Tracks[0].Pan = .33
	p.Tracks[1].Mute = true
	snap := CaptureGroove(p, "test")
	restored, err := NewFromGroove(snap)
	if err != nil {
		t.Fatal(err)
	}
	for i, track := range restored.Tracks {
		original := p.Tracks[i]
		original.ID = track.ID
		if len(original.Effects) == 0 {
			original.Effects = nil
		}
		if !reflect.DeepEqual(original, track) {
			t.Fatalf("track %d (%s) changed", i, track.Name)
		}
	}
}

func TestStoredSamplesCannotOverflowSaveBudget(t *testing.T) {
	p := NewProject()
	t1 := NewTrack(Sampler, 0)
	t1.Sample = pcmSample(t, 1, 44100, 1, 2)
	t1.Sample.wav = make([]byte, MaxSampleBytes)
	p.Tracks = []Track{t1}
	s := NewSession(p)
	err := s.Do("store twice", func(q *Project) error {
		for i := 0; i < 2; i++ {
			if err := StorePatternState(q, i, ""); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil || s.Dirty() {
		t.Fatal("accepted oversized edit")
	}
}

func TestJamDownbeatPublication(t *testing.T) {
	p := NewProject()
	p.BPM = 300
	player := NewPlayer()
	player.Publish(p)
	player.SetPlaying(true)
	player.Render(make([]float32, 2))
	p.Tracks[0].Mute = true
	player.PublishAtBar(p, 1)
	p.Tracks[1].Mute = true
	player.Publish(p)
	player.Render(make([]float32, 2*(SampleRate*240/300-1)))
	if player.active.tracks[0].track.Mute {
		t.Fatal("early mute")
	}
	player.Render(make([]float32, 2))
	if !player.active.tracks[0].track.Mute || !player.active.tracks[1].track.Mute {
		t.Fatal("missed downbeat")
	}
}

// The control thread can take a snapshot as the audio thread wraps the
// ring. Every returned slice must still be consecutive.
func TestConcurrentJamCapture(t *testing.T) {
	player := NewPlayer()
	player.ResetJamCapture()
	player.Publish(NewProject())
	player.active = player.prepared
	player.jamDownbeat(true)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 4096; i++ {
			player.jamDownbeat(false)
		}
	}()
	for {
		bars := player.recentBars(JamWindow)
		for i, b := range bars {
			if b.source == nil || b.offset != bars[0].offset+uint64(i) {
				t.Fatal("inconsistent capture")
			}
		}
		select {
		case <-done:
			return
		default:
		}
	}
}
