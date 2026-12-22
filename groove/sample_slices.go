package groove

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"sort"
)

// MaxSlices is how many slices a sample can have: one per step of the
// longest pattern, on notes C2 upwards.
const MaxSlices = 64

// SliceRoot is the note that plays the first slice.
const SliceRoot = 36

// Slice playback modes (the sampler's "slicing" parameter).
const (
	SlicingOff  = 0 // notes play the trimmed region at their pitch
	SlicingOn   = 1 // notes pick a slice, which stops where the next begins
	SlicingThru = 2 // notes pick a slice and playing runs on past its end
)

var samplerChoices = map[string][]string{
	"mode":    {"One-shot", "Gate", "Loop", "Gated loop"},
	"slicing": {"Off", "Slices", "Slices, play on"},
	"sync":    {"Off", "Repitch", "Stretch"},
}

// Slices returns the slice markers: ascending frames strictly inside the file.
func (s *Sample) Slices() []int { return append([]int(nil), s.slices...) }

// WithSlices is the same audio with other slice markers. They are sorted;
// duplicates, frames outside the audio and any past MaxSlices are dropped.
func (s *Sample) WithSlices(frames []int) *Sample {
	list := append([]int(nil), frames...)
	sort.Ints(list)
	list = slices.Compact(list)
	list = slices.DeleteFunc(list, func(f int) bool { return f <= 0 || f >= s.Frames() })
	if len(list) == 0 {
		list = nil
	}
	copy := *s
	copy.slices = list[:min(len(list), MaxSlices)]
	return &copy
}

// region turns the trim fractions into frames, at least one long.
func (s *Sample) region(start, end float64) (int, int) {
	frames := s.Frames()
	first := min(frames-1, int(start*float64(frames)))
	return first, min(frames, max(first+1, int(end*float64(frames))))
}

// The trimmed region's slices run from its start to the first marker, then
// marker to marker, then to its end. These two are used by Render: they
// neither allocate nor search more than MaxSlices markers.
func (s *Sample) sliceCount(start, end int) int {
	n := 1
	for _, f := range s.slices {
		if f > start && f < end {
			n++
		}
	}
	return min(n, MaxSlices)
}
func (s *Sample) sliceBounds(start, end, index int) (int, int) {
	from, n := start, 0
	for _, f := range s.slices {
		if f <= start || f >= end {
			continue
		}
		if n == index {
			return from, f
		}
		from = f
		n++
	}
	return from, end
}

// SampleRegion is a sampler track's trimmed region in frames.
func SampleRegion(t Track) (start, end int) {
	if t.Sample == nil {
		return 0, 0
	}
	return t.Sample.region(t.Parameters["start"], t.Parameters["end"])
}

// SetSlices replaces the markers inside the track's region, leaving any
// outside it, and turns slice playback on so notes and pads use them.
func SetSlices(t *Track, frames []int) error {
	if t.Kind != Sampler || t.Sample == nil {
		return fmt.Errorf("load a sample first")
	}
	start, end := SampleRegion(*t)
	list := slices.DeleteFunc(t.Sample.Slices(), func(f int) bool { return f > start && f < end })
	for _, f := range frames {
		if f > start && f < end {
			list = append(list, f)
		}
	}
	if len(list) > MaxSlices {
		return fmt.Errorf("a sample can have %d slices", MaxSlices)
	}
	t.Sample = t.Sample.WithSlices(list)
	if len(frames) > 0 && t.Parameters["slicing"] == SlicingOff {
		t.Parameters["slicing"] = SlicingOn
	}
	return nil
}

// SliceStarts lists the frame each playable slice begins at. A region with no
// markers inside it is one slice.
func SliceStarts(t Track) []int {
	if t.Sample == nil {
		return nil
	}
	start, end := SampleRegion(t)
	list := make([]int, t.Sample.sliceCount(start, end))
	for i := range list {
		list[i], _ = t.Sample.sliceBounds(start, end, i)
	}
	return list
}

// Sliced reports whether the track's notes pick slices rather than pitches.
func Sliced(t Track) bool {
	return t.Kind == Sampler && t.Parameters["slicing"] >= SlicingOn && len(SliceStarts(t)) > 1
}

// EqualSlices divides [start, end) into n equal parts and returns the n-1
// markers between them.
func EqualSlices(start, end, n int) []int {
	var list []int
	for i := 1; i < min(n, MaxSlices); i++ {
		if f := start + int(math.Round(float64(i)*float64(end-start)/float64(n))); f > start && f < end {
			list = append(list, f)
		}
	}
	return list
}

// Transients finds where sounds begin in [start, end). Sensitivity runs from
// 0 (only the hardest hits) to 1 (soft ones too). Each onset is moved back to
// the quiet moment before the attack, so slices start cleanly.
//
// It compares the high-frequency energy of 2.5 ms hops with the few before
// them: a drum hit is a sudden rise, whatever its level.
func (s *Sample) Transients(start, end int, sensitivity float64) []int {
	start, end = max(0, start), min(s.Frames(), end)
	hop := max(16, s.rate/400)
	hops := (end - start) / hop
	if hops < 8 {
		return nil
	}
	mono := func(frame int) float64 {
		if s.channels == 2 {
			return float64(s.data[frame*2]+s.data[frame*2+1]) / 2
		}
		return float64(s.data[frame])
	}
	energy := make([]float64, hops)
	loudest, last := 0., mono(start)
	for h := range energy {
		sum := 0.
		for f := start + h*hop; f < start+(h+1)*hop; f++ {
			v := mono(f)
			d := v - .95*last
			last = v
			sum += d * d
		}
		energy[h] = sum
		loudest = max(loudest, sum)
	}
	if loudest == 0 {
		return nil
	}
	const memory = 6 // hops an attack is compared with: 15 ms
	floor := loudest * 1e-5
	rise := make([]float64, hops)
	for h := range rise {
		before, n := 0., 0
		for k := max(0, h-memory); k < h; k++ {
			before += energy[k]
			n++
		}
		if n > 0 {
			rise[h] = math.Log((energy[h] + floor) / (before/float64(n) + floor))
		}
	}
	sensitivity = max(0, min(1, sensitivity))
	threshold := 3.2 - 2.6*sensitivity
	quietest := loudest * math.Pow(10, -1.5-2.5*sensitivity)
	gap := 24 - int(14*sensitivity) // hops: 60 ms down to 25 ms
	type onset struct {
		frame    int
		strength float64
	}
	var found []onset
	for h := 1; h < hops; h++ {
		if rise[h] < threshold || energy[h] < quietest && energy[min(hops-1, h+1)] < quietest {
			continue
		}
		peak := true
		for k := max(0, h-gap/2); k < min(hops, h+gap/2) && peak; k++ {
			peak = rise[k] < rise[h] || k >= h && rise[k] == rise[h]
		}
		if !peak {
			continue
		}
		frame := s.attackStart(start, start+h*hop, hop, mono)
		if frame-start < s.rate/100 || len(found) > 0 && frame-found[len(found)-1].frame < gap*hop/2 {
			continue // the region's own start is the first slice
		}
		found = append(found, onset{frame, rise[h]})
	}
	if len(found) > MaxSlices-1 {
		sort.SliceStable(found, func(i, j int) bool { return found[i].strength > found[j].strength })
		found = found[:MaxSlices-1]
	}
	list := make([]int, len(found))
	for i, o := range found {
		list[i] = o.frame
	}
	sort.Ints(list)
	return list
}

// attackStart refines an onset found at hop resolution: the first frame that
// reaches a tenth of the attack's peak and stands clear of what was ringing
// before it, then back to a zero crossing.
func (s *Sample) attackStart(start, around, hop int, mono func(int) float64) int {
	from, to := max(start, around-hop), min(s.Frames(), around+2*hop)
	peak := 0.
	for f := from; f < to; f++ {
		peak = max(peak, math.Abs(mono(f)))
	}
	ringing := 0.
	for f := max(start, from-hop); f < from; f++ {
		ringing = max(ringing, math.Abs(mono(f)))
	}
	level := max(peak*.1, min(ringing*1.3, peak*.5))
	frame := from
	for frame < to-1 && math.Abs(mono(frame)) < level {
		frame++
	}
	for f := frame; f > max(start, frame-hop); f-- {
		if a, b := mono(f-1), mono(f); a == 0 || a < 0 != (b < 0) {
			return f
		}
	}
	return frame
}

// NearestZero is the zero crossing closest to frame, looking up to 10 ms each
// way, or frame itself if there is none.
func (s *Sample) NearestZero(frame int) int {
	frame = max(0, min(s.Frames(), frame))
	level := func(f int) float32 {
		if s.channels == 2 {
			return s.data[f*2] + s.data[f*2+1]
		}
		return s.data[f]
	}
	crosses := func(f int) bool {
		if f <= 0 || f >= s.Frames() {
			return f == 0 || f == s.Frames()
		}
		a, b := level(f-1), level(f)
		return b == 0 || a < 0 != (b < 0)
	}
	for d := 0; d <= s.rate/100; d++ {
		if crosses(frame - d) {
			return frame - d
		}
		if crosses(frame + d) {
			return frame + d
		}
	}
	return frame
}

// GuessBeats is the length in beats (a power of two) that puts a loop's own
// tempo closest to bpm.
func GuessBeats(frames, rate int, bpm float64) int {
	if frames <= 0 || rate <= 0 || bpm <= 0 {
		return 4
	}
	beats := float64(frames) / float64(rate) * bpm / 60
	return int(math.Exp2(max(0, min(6, math.Round(math.Log2(beats))))))
}

// LoopBPM is the tempo at which the track's region lasts its set number of
// beats.
func LoopBPM(t Track) float64 {
	start, end := SampleRegion(t)
	if end <= start {
		return 0
	}
	return t.Parameters["beats"] * 60 * float64(t.Sample.Rate()) / float64(end-start)
}

// SliceSteps writes a pattern that plays the track's slices back in their
// original places: each on the step nearest to where it falls in the region,
// which lasts the track's "beats". It turns slice playback on if it was off.
func SliceSteps(t *Track, slot int) error {
	starts := SliceStarts(*t)
	if len(starts) < 2 {
		return fmt.Errorf("slice the sample first")
	}
	pattern := NewPattern()
	pattern.State = t.Patterns[slot].State
	pattern.Resolution = t.Patterns[slot].Resolution
	first, end := SampleRegion(*t)
	perBeat := pattern.Resolution / 4
	exact := int(t.Parameters["beats"]) * perBeat
	length := min(64, exact)
	pattern.Steps = make([]Step, length)
	for i := range pattern.Steps {
		pattern.Steps[i] = DefaultStep()
	}
	for i, frame := range starts {
		at := int(math.Round(float64(frame-first) / float64(end-first) * float64(exact)))
		if at >= length || pattern.Steps[at].Active {
			continue // past the longest pattern, or closer together than a step
		}
		pattern.Steps[at].Active, pattern.Steps[at].Note, pattern.Steps[at].Velocity = true, SliceRoot+i, 1
	}
	holdUntilNext(pattern.Steps)
	t.Patterns[slot] = pattern
	if t.Parameters["slicing"] == SlicingOff {
		t.Parameters["slicing"] = SlicingOn
	}
	return nil
}

// holdUntilNext gives every note the length to the next one, for the gated
// playback modes.
func holdUntilNext(steps []Step) {
	next := len(steps)
	for i := len(steps) - 1; i >= 0; i-- {
		if steps[i].Active {
			steps[i].Length = next - i
			next = i
		}
	}
}

// chopSteps rearranges a sample: it keeps the downbeats, and elsewhere picks
// slices that come from the same part of a beat, so a chopped break still
// sounds like a break. The last beat of a bar may roll or run backwards.
// Without slices it jumps between sixteenths of the region instead.
func chopSteps(t *Track, pattern *Pattern, r *rand.Rand) {
	sliced := Sliced(*t)
	count := 16
	if sliced {
		count = len(SliceStarts(*t))
	}
	beat := max(1, pattern.Resolution/4)
	half := max(1, beat/2)
	for i := range pattern.Steps {
		step := DefaultStep()
		home := i * count / len(pattern.Steps) % count
		switch {
		case i%(beat*4) == 0:
			step.Active = true
		case i%beat == 0:
			step.Active = r.Float64() < .85
		case i%half == 0:
			step.Active = r.Float64() < .7
		default:
			step.Active = r.Float64() < .22
		}
		if !step.Active {
			pattern.Steps[i] = step
			continue
		}
		pick := home
		if i%(beat*4) != 0 && r.Float64() < .55 {
			// Slices a whole number of beats away share the metre.
			perBeat := max(1, count*beat/len(pattern.Steps))
			pick = (home + perBeat*(1+r.IntN(max(1, count/perBeat)))) % count
		}
		step.Velocity = .85 + .15*r.Float64()
		if sliced {
			step.Note = SliceRoot + pick
		} else {
			step.Locks = map[string]float64{"offset": float64(pick) / float64(count)}
		}
		if lastBeat := i%(beat*4) >= beat*3; lastBeat && r.Float64() < .35 {
			if step.Locks == nil {
				step.Locks = map[string]float64{}
			}
			if r.Float64() < .7 {
				step.Locks["repeats"] = float64(2 + r.IntN(3))
			} else {
				step.Locks["reverse"] = 1
			}
		}
		pattern.Steps[i] = step
	}
	holdUntilNext(pattern.Steps)
}
