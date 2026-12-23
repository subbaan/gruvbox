package groove

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func TestLiveBusBypassGestureReleaseAndAllocations(t *testing.T) {
	b := new(liveBus)
	// At 120 BPM, 11025 frames are one eighth. Use a deterministic ramp
	// with distinct left/right channels so swapping channels is observable.
	dry := make([]float32, 2*SampleRate)
	for i := range dry {
		dry[i] = float32(i%997)/2000 - .25
	}
	block := slices.Clone(dry)
	b.process(block, 120, 0)
	if !slices.Equal(block, dry) {
		t.Fatal("dry mix changed")
	}
	for fx := Stutter; fx <= TapeStop; fx++ {
		b.reset()
		b.request.Store(uint32(Dry))
		copy(block, dry)
		b.process(block, 120, 0)
		b.request.Store(uint32(fx))
		copy(block, dry)
		b.process(block, 120, 0)
		if slices.Equal(block, dry) {
			t.Fatalf("effect %d unchanged", fx)
		}
		for _, sample := range block {
			if math.IsNaN(float64(sample)) || math.Abs(float64(sample)) > 1 {
				t.Fatal("unstable effect")
			}
		}
		if fx == BeatRepeat || fx == Stutter {
			n := 11025
			if fx == Stutter {
				n = 2756
			}
			if !slices.Equal(block[n*2:n*4], block[n*4:n*6]) {
				t.Fatal("slice not tempo synced")
			}
		}
		if fx == TapeStop && block[len(block)-1] != 0 {
			t.Fatal("tape did not stop")
		}
		if n := testing.AllocsPerRun(20, func() { b.process(block[:512], 120, 0) }); n != 0 {
			t.Fatalf("effect %d allocated %v", fx, n)
		}
		b.request.Store(uint32(Dry))
		copy(block, dry)
		b.process(block, 120, 0)
		if fx == EchoThrow {
			if slices.Equal(block, dry) {
				t.Fatal("missing echo tail")
			}
			for range 7 {
				copy(block, dry)
				b.process(block, 120, 0)
			}
		}
		if !slices.Equal(block[fadeFrames*2:], dry[fadeFrames*2:]) {
			t.Fatalf("effect %d stuck", fx)
		}
	}
}

func TestLiveBeatDeadlineAndStop(t *testing.T) {
	p := NewProject()
	p.BPM = 120
	p.Tracks[0].Patterns[0].Steps[0].Active = true
	player := NewPlayer()
	player.EnableLiveBus()
	player.Publish(p)
	player.SetPlaying(true)
	player.Render(make([]float32, 2))
	p.Tracks[0].Mute = true
	player.PublishAtBeat(p, 1)
	player.Render(make([]float32, SampleRate-2))
	if player.active.project.Tracks[0].Mute || player.LivePeak() == 0 {
		t.Fatal("early mute or silent meter")
	}
	player.Render(make([]float32, 2))
	if !player.active.project.Tracks[0].Mute {
		t.Fatal("missed beat")
	}
	player.HoldEffect(FilterSweep)
	buf := make([]float32, BlockSize*2)
	if n := testing.AllocsPerRun(20, func() { player.Render(buf) }); n != 0 {
		t.Fatal("render allocated", n)
	}
	player.SetPlaying(false)
	player.Render(buf)
	if player.bus.mode != Dry || player.LivePeak() != 0 || player.bus.valid != 0 {
		t.Fatal("live state survived stop")
	}
}

func TestMacroRoutesRoundTrip(t *testing.T) {
	p := NewProject()
	p.Tracks[0].Routes = []MacroRoute{{0, "cutoff", -.27}, {6, "pan", .8}}
	copy := p.Clone()
	copy.Tracks[0].Routes[0].Depth = 2
	if copy.Validate() == nil || p.Tracks[0].Routes[0].Depth != -.27 {
		t.Fatal("route validation or clone")
	}
	path := filepath.Join(t.TempDir(), "routes.gruvbox3")
	if err := Save(path, p); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	q, err := Decode(f)
	if err != nil || !reflect.DeepEqual(p.Tracks[0].Routes, q.Tracks[0].Routes) {
		t.Fatal("route loss", err)
	}
}
