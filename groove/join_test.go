package groove

import (
	"fmt"
	"math"
	"testing"
)

// Tracks added while a pattern plays fall in step with it, wherever they land.
func TestAddedTracksJoinInStep(t *testing.T) {
	for _, swing := range []float64{0, .3} {
		for _, at := range []float64{.4, 1.37, 2.99, 5.62} {
			t.Run(fmt.Sprintf("swing %.1f at %.2f", swing, at), func(t *testing.T) {
				p := NewProject()
				p.BPM, p.Swing = 133, swing
				for i := range p.Tracks {
					p.Tracks[i].Patterns[0] = Pattern{Steps: make([]Step, 32), Resolution: 16}
				}
				player := NewPlayer()
				player.Publish(p)
				player.SetPlaying(true)
				block := make([]float32, BlockSize*2)
				for player.BarClock() < at {
					player.Render(block)
				}
				long, short := NewTrack(Clap, 1), NewTrack(Acid, 1)
				long.Patterns[0] = Pattern{Steps: make([]Step, 32), Resolution: 16}
				short.Patterns[0] = Pattern{Steps: make([]Step, 8), Resolution: 8}
				p.Tracks = append(p.Tracks, long, short)
				player.Publish(p)
				for range 400 {
					player.Render(block)
				}
				// The first track is the reference: both must be where it is.
				first, a, b := player.active.tracks[0].voice, player.active.tracks[6].voice, player.active.tracks[7].voice
				if first.tick%32 != a.tick%32 || math.Abs(first.phase-a.phase) > 2 {
					t.Fatalf("the others are at step %d (%.0f frames to go), it is at %d (%.0f)", first.tick%32, first.phase, a.tick%32, a.phase)
				}
				if swing == 0 {
					frames := SampleRate * 240 / p.BPM / 16
					// In sixteenths from the last reset, to the next step.
					want := float64(first.tick) - first.phase/frames
					if got := (float64(b.tick) - b.phase/(2*frames)) * 2; math.Abs(want-got) > .01 {
						t.Fatalf("eighths are at %.2f sixteenths, not %.2f", got, want)
					}
				}
			})
		}
	}
}

// A tempo that moves while an echo rings must not click.
func TestEchoFollowsTheTempoWithoutClicks(t *testing.T) {
	worst := func(tempo func(bar int) float64) float64 {
		p := NewProject()
		p.Tracks = p.Tracks[:1]
		p.Tracks[0].Effects = []Effect{NewEffect(Delay)}
		p.Tracks[0].Effects[0].Parameters["mix"], p.Tracks[0].Effects[0].Parameters["feedback"] = 1, .8
		p.Tracks[0].Parameters["square"], p.Tracks[0].Parameters["cutoff"], p.Tracks[0].Parameters["resonance"] = 0, .15, 0
		steps := p.Tracks[0].Patterns[0].Steps
		for i := range steps {
			steps[i] = DefaultStep()
			steps[i].Active, steps[i].Note, steps[i].Length = i%4 == 0, 36, 4
		}
		p.BPM = tempo(0)
		player := newOfflinePlayer()
		player.Publish(p)
		player.SetPlaying(true)
		block := make([]float32, BlockSize*2)
		var last, before float64
		jump := 0.
		for bar := 0; bar < 12; {
			player.renderTracks(block, nil)
			for i := 0; i < len(block); i += 2 {
				v := float64(block[i])
				if bar >= 2 { // the sharpest corner in the wave
					jump = max(jump, math.Abs(v-2*last+before))
				}
				before, last = last, v
			}
			if now := int(player.BarClock()); now > bar {
				bar = now
				p.BPM = tempo(bar)
				player.PublishAtBar(p, uint64(bar+1))
			}
		}
		return jump
	}
	still := worst(func(int) float64 { return 128 })
	moving := worst(func(bar int) float64 { return 128 + float64(bar) })
	if moving > still*1.5 {
		t.Fatalf("the sharpest corner went from %.4f to %.4f", still, moving)
	}
}

func TestCaptureStartsWhereTheTracksLastChanged(t *testing.T) {
	p := NewProject()
	p.BPM = 300
	player := NewPlayer()
	player.ResetJamCapture()
	player.Publish(p)
	player.SetPlaying(true)
	block := make([]float32, BlockSize*2)
	play := func(to float64) {
		for player.BarClock() < to {
			player.Render(block)
		}
	}
	play(3.1)
	p.Tracks = append(p.Tracks, NewTrack(Clap, 1))
	player.PublishAtBar(p, 4)
	play(4.1)
	if n := player.JamBarsOf(p); n != 0 {
		t.Fatalf("%d bars before the tracks have played one", n)
	}
	if _, err := player.AppendJam(&p, 16); err == nil {
		t.Fatal("kept bars of other tracks")
	}
	play(6.1)
	if n := player.JamBarsOf(p); n != 2 {
		t.Fatalf("%d bars, not 2", n)
	}
	if _, err := player.AppendJam(&p, 16); err != nil {
		t.Fatal(err)
	}
	bars := 0
	for _, s := range p.Song {
		bars += s.Repeats
	}
	if bars != 2 {
		t.Fatalf("appended %d bars", bars)
	}
}
