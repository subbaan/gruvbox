package groove

import (
	"slices"
	"testing"
)

func squareRoute(kind Kind, name string, phase float64) LFO {
	l := DefaultLFOs()[0]
	l.Enabled, l.Target, l.Waveform, l.Depth, l.Phase = true, slices.Index(LFOTargets(kind), name), 2, 1, phase
	l.Sync, l.Rate = 0, .01
	return l
}

func TestPanEveryTrack(t *testing.T) {
	for _, kind := range Kinds {
		t.Run(string(kind), func(t *testing.T) {
			p := NewProject()
			tr := NewTrack(kind, 0)
			tr.Patterns[0].Steps[0].Active = true
			if kind == Sampler {
				tr.Sample = pcmSample(t, 1, SampleRate, 16000, 16000)
				tr.Parameters["mode"] = 2
			}
			tr.LFOs[1] = squareRoute(kind, "Pan", 0)
			if !kind.synthPart() {
				tr.LFOs[0] = squareRoute(kind, "Volume", .75)
				tr.LFOs[0].Depth = 0
			}
			p.Tracks = []Track{tr}
			if err := p.Validate(); err != nil {
				t.Fatal(err)
			}
			play := func() [512]float32 {
				player := NewPlayer()
				player.Publish(p)
				player.SetPlaying(true)
				var out [512]float32
				player.renderTracks(out[:], nil)
				return out
			}
			for side := 0; side < 2; side++ {
				p.Tracks[0].LFOs[1].Phase = float64(side) * .75
				out := play()
				audible := false
				for i := 0; i < len(out); i += 2 {
					if out[i+side] != 0 {
						t.Fatalf("channel %d not silent", side)
					}
					audible = audible || out[i+1-side] != 0
				}
				if !audible {
					t.Fatal("pan silenced both channels")
				}
			}
			if !kind.synthPart() {
				p.Tracks[0].LFOs[0].Depth = 1
				if play() != ([512]float32{}) {
					t.Fatal("volume trough did not silence source")
				}
			}
			p.Tracks[0].Mute = true
			p.Tracks[0].LFOs[0].Depth = 0
			if play() != ([512]float32{}) {
				t.Fatal("pan bypassed mute")
			}
		})
	}
}

func TestSynthTrackRoutes(t *testing.T) {
	for _, kind := range []Kind{Acid, Dual, SH101} {
		for _, dest := range trackDestinations[kind] {
			if dest.id == "" || dest.id == "pan" {
				continue
			}
			t.Run(string(kind)+"/"+dest.id, func(t *testing.T) {
				p := NewProject()
				tr := NewTrack(kind, 0)
				tr.Patterns[0].Steps[0].Active = true
				tr.Patterns[0].Steps[0].Accent = true
				tr.LFOs[0] = squareRoute(kind, dest.name, 0)
				p.Tracks = []Track{tr}
				play := func(depth float64) [4096]float32 {
					p.Tracks[0].LFOs[0].Depth = depth
					player := NewPlayer()
					player.Publish(p)
					player.SetPlaying(true)
					var out [4096]float32
					player.renderTracks(out[:2048], nil)
					if kind != Acid {
						player.active.tracks[0].voice.mono.NoteOff()
					}
					player.renderTracks(out[2048:], nil)
					return out
				}
				if play(0) == play(.5) {
					t.Fatal("route had no effect")
				}
			})
		}
	}
}

func TestTrackLFOLocksAndLiveEdits(t *testing.T) {
	p := NewProject()
	tr := NewTrack(Acid, 0)
	tr.Patterns[0].Steps[0].Active = true
	tr.Patterns[0].Steps[0].Locks = map[string]float64{"decay": .25}
	for i := range tr.LFOs {
		tr.LFOs[i] = squareRoute(Acid, "Decay", 0)
		tr.LFOs[i].Depth = .25
	}
	p.Tracks = []Track{tr}
	player := NewPlayer()
	player.Publish(p)
	player.SetPlaying(true)
	var out [64]float32
	player.Render(out[:])
	v := player.active.tracks[0].voice
	if v.acid.GetDecay() != .5 {
		t.Fatal("routes failed to sum around lock", v.acid.GetDecay())
	}
	if n := testing.AllocsPerRun(20, func() { player.Render(out[:]) }); n != 0 {
		t.Fatalf("render allocated %g", n)
	}
	p.Tracks[0].LFOs[0] = squareRoute(Acid, "Pan", 0)
	p.Tracks[0].LFOs[1].Enabled = false
	player.Publish(p)
	player.Render(out[:])
	if v.acid.GetDecay() != .25 {
		t.Fatal("rerouting lost decay lock")
	}
}
