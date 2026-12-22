package groove

import (
	"context"
	"fmt"
	"math"
)

// Resample renders the current pattern, or one track of it, to a loop:
// effects and mixer settings included, tails wrapped into the start, before
// the master bus. It uses its own offline engine, so playback carries on.
func Resample(ctx context.Context, project Project, trackID string) (Grab, error) {
	p := project.Clone()
	name := "Pattern " + SlotName(p.Pattern)
	if trackID != "" {
		found := false
		for i := range p.Tracks {
			t := &p.Tracks[i]
			t.Solo = t.ID == trackID
			if t.Solo {
				t.Mute, found, name = false, true, t.Name
			}
		}
		if !found {
			return Grab{}, fmt.Errorf("choose a track to resample")
		}
		// Only this track's length matters.
		for i := range p.Tracks {
			if p.Tracks[i].ID == trackID {
				p.Tracks = []Track{p.Tracks[i]}
				break
			}
		}
		p.Song = nil
	}
	size, err := exportLength(p, false, 4, TailWrap)
	if err != nil {
		return Grab{}, err
	}
	if size.frames*4+44 > MaxSampleBytes {
		return Grab{}, fmt.Errorf("this pattern is too long for one sample")
	}
	player := newOfflinePlayer()
	player.Publish(p)
	player.SetPlaying(true)
	data := make([]float32, 0, size.frames*2)
	skip := size.warm
	err = player.renderBlocks(ctx, size, nil, func(out []float32) error {
		drop := min(skip, int64(len(out)/2))
		skip -= drop
		data = append(data, out[drop*2:]...)
		return nil
	}, nil)
	if err != nil {
		return Grab{}, err
	}
	beats := float64(size.frames) * p.BPM / (60 * SampleRate)
	sample, level, err := loopSample(fmt.Sprintf("%s %.0f BPM.wav", name, p.BPM), data)
	return Grab{sample, math.Round(beats*16) / 16, level}, err
}

// AddLoopTrack appends a sampler track holding a grabbed or resampled loop,
// cut into sixteenths, and returns its ID. With play set, one step of the
// pattern in slot plays the whole loop, which stretches if the tempo changes.
// Otherwise the pattern stays empty and the slices are ready on the pads.
func AddLoopTrack(p *Project, slot int, g Grab, name string, play bool) string {
	t := NewTrack(Sampler, len(p.Tracks))
	t.Name, t.Sample, t.Level = name, g.Sample, g.Level
	whole := g.Beats == math.Trunc(g.Beats) && g.Beats >= 1 && g.Beats <= 64
	t.Parameters["beats"] = max(1, min(64, math.Round(g.Beats)))
	if parts := g.Beats * 4; whole {
		t.Sample = t.Sample.WithSlices(EqualSlices(0, t.Sample.Frames(), int(min(MaxSlices, parts))))
	}
	pattern := &t.Patterns[slot]
	steps, resolution := loopSteps(g.Beats)
	pattern.Steps, pattern.Resolution = make([]Step, steps), resolution
	for i := range pattern.Steps {
		pattern.Steps[i] = DefaultStep()
	}
	if play {
		pattern.Steps[0].Active, pattern.Steps[0].Velocity, pattern.Steps[0].Length = true, 1, steps
		if whole { // an odd length has no exact number of beats to keep to
			t.Parameters["sync"] = 2
		}
	} else {
		t.Parameters["slicing"] = SlicingOn
	}
	p.Tracks = append(p.Tracks, t)
	return t.ID
}

// loopSteps is a pattern as long as the loop: in sixteenths if it can be,
// with longer or shorter steps for loops that do not fit those.
func loopSteps(beats float64) (steps, resolution int) {
	for _, resolution := range []int{16, 8, 4, 32, 64} {
		n := beats * float64(resolution) / 4
		if n == math.Trunc(n) && n >= 1 && n <= 64 {
			return int(n), resolution
		}
	}
	return max(1, min(64, int(math.Round(beats)))), 4
}
