package groove

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// tone is how loud a sine comes out of a strip, in dB.
func tone(s *strip, hz float64) float64 {
	in, out := 0., 0.
	for i := range SampleRate / 2 {
		v := float32(.5 * math.Sin(2*math.Pi*hz*float64(i)/SampleRate))
		x := s.process(stereo{v, v})
		if i > SampleRate/4 {
			in += float64(v) * float64(v)
			out += float64(x[1]) * float64(x[1])
		}
	}
	return 10 * math.Log10(out/in)
}

func TestStripCutsLowsAndHighs(t *testing.T) {
	for _, c := range []struct {
		p        ridePoint
		hz       float64
		from, to float64 // dB
	}{
		{ridePoint{gain: 1, low: 250, high: openHigh}, 50, -30, -26},
		{ridePoint{gain: 1, low: 250, high: openHigh}, 4000, -.1, .1},
		{ridePoint{gain: 1, low: openLow, high: 1000}, 8000, -45, -34},
		{ridePoint{gain: 1, low: openLow, high: 1000}, 60, -.1, .1},
		{ridePoint{gain: .5, low: openLow, high: openHigh}, 440, -6.1, -5.9},
	} {
		var s strip
		s.jump(c.p)
		if db := tone(&s, c.hz); db < c.from || db > c.to {
			t.Errorf("%+v: %.0f Hz comes out at %.1f dB", c.p, c.hz, db)
		}
	}
}

func TestFlatStripChangesNothing(t *testing.T) {
	var s strip
	s.jump(ridePoint{gain: .2, low: 400, high: 900})
	flat := lane(nil).at(0)
	s.set(flat)
	last, step := stereo{}, 0.
	for i := range 4000 {
		v := float32(.5 * math.Sin(2*math.Pi*110*float64(i)/SampleRate))
		x := s.process(stereo{v, -v})
		if i > 0 {
			step = max(step, math.Abs(float64(x[0]-last[0])))
		}
		last = x
		if i > 600 && x != (stereo{v, -v}) {
			t.Fatalf("frame %d: %v is not %v", i, x[0], v)
		}
	}
	if step > .02 {
		t.Fatalf("letting go jumped by %.3f", step)
	}
}

func TestLaneMovesBetweenItsPoints(t *testing.T) {
	l := lane{{4, 1, 20, 20000}, {8, 0, 80, 20000}}
	for bar, want := range map[float64]ridePoint{0: l[0], 4: l[0], 6: {6, .5, 40, 20000}, 8: l[1], 90: l[1]} {
		got := l.at(bar)
		if math.Abs(got.gain-want.gain) > 1e-9 || math.Abs(got.low-want.low) > 1e-9 || got.high != want.high {
			t.Errorf("bar %.0f: %+v", bar, got)
		}
	}
}

func render(player *Player, blocks int) (audio []float32) {
	block := make([]float32, BlockSize*2)
	for range blocks {
		player.renderTracks(block, nil)
		audio = append(audio, block...)
	}
	return
}

// A ride that is over, let go of or left behind by the transport is not heard.
func TestRideEnds(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 3))
	p, _ := NewGroove(r)
	plain := NewPlayer()
	plain.Publish(p)
	plain.SetPlaying(true)
	want := render(plain, 400)

	closed := &Ride{channels: map[string]int{}, lanes: [rideChannels + 1]lane{1: {{0, 0, openLow, openHigh}}}}
	for _, track := range p.Tracks {
		closed.channels[track.ID] = 1
	}
	player := NewPlayer()
	player.SetRide(closed)
	player.Publish(p)
	player.SetPlaying(true)
	if peak := slices.Max(render(player, 40)); peak == 0 {
		t.Fatal("a ride from before Play was followed")
	}
	next := &Ride{channels: closed.channels, lanes: closed.lanes}
	player.SetRide(next)
	player.Publish(p)
	if peak := slices.Max(render(player, 40)); peak != 0 {
		t.Fatal("the faders are down, but there is sound")
	}
	player.SetRide(next.Release())
	player.Publish(p)
	render(player, 40)
	if peak := slices.Max(render(player, 100)); peak == 0 {
		t.Fatal("let go, but there is no sound")
	}
	player.SetPlaying(false)
	render(player, 1)
	player.random = plain.random
	player.SetPlaying(true)

	// Held tracks are left alone.
	for i := range p.Tracks {
		p.Tracks[i].Hold = true
	}
	held := NewPlayer()
	held.Publish(p)
	held.SetPlaying(true)
	first := render(held, 1)
	held.SetRide(&Ride{channels: closed.channels, lanes: closed.lanes})
	held.Publish(p)
	if got := append(first, render(held, 399)...); !slices.Equal(got, want) {
		t.Fatal("a held track was moved")
	}
}

func TestRideDoesNotAllocate(t *testing.T) {
	p, m, _ := mixPair(t, 2)
	player := NewPlayer()
	player.Publish(p)
	player.SetPlaying(true)
	render(player, 2)
	m.Step(&p, nil)
	player.SetRide(m.Ride(0))
	player.Publish(p)
	block := make([]float32, BlockSize*2)
	player.renderTracks(block, nil)
	player.QueueMixFill(p)
	if n := testing.AllocsPerRun(2000, func() { player.renderTracks(block, nil) }); n != 0 {
		t.Fatalf("%v allocations", n)
	}
}

// The fill at a mix's middle must not send the melody back to its start. The
// loops start from the top after it, wherever they were.
func TestMixFillKeepsTheLoopsGoing(t *testing.T) {
	p := NewProject()
	p.BPM, p.Swing = 240, .2
	for i := range p.Tracks {
		p.Tracks[i].Patterns[0] = Pattern{Steps: make([]Step, 48), Resolution: 16}
	}
	snare := slices.IndexFunc(p.Tracks, func(t Track) bool { return t.Kind == Snare })
	player := NewPlayer()
	player.Publish(p)
	player.SetPlaying(true)
	block := make([]float32, 64)
	until := func(bar float64) {
		for player.bar() < bar {
			player.renderTracks(block, nil)
		}
	}
	step := func(i int) int { return int((player.active.tracks[i].voice.tick - 1) % 48) }
	until(.9)
	player.QueueMixFill(p)
	until(1.03)
	if step(0) != 16 || step(snare) != 16 {
		t.Fatalf("in the fill the lead is at step %d and the snare at %d, not 16", step(0), step(snare))
	}
	if hit := player.performancePattern(&player.active.tracks[snare]).Steps[31]; !hit.Active || player.performancePattern(&player.active.tracks[0]).Steps[31].Active {
		t.Fatal("the fill is not on the snare alone")
	}
	until(2.03)
	if step(0) != 0 || step(snare) != 0 || player.phraseStart != 2 {
		t.Fatalf("after the fill the loops are at %d and %d", step(0), step(snare))
	}
	if player.HasPerformanceTake() {
		t.Fatal("offered to keep a mix's fill")
	}
}
