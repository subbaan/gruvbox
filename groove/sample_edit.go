package groove

import (
	"encoding/binary"
	"fmt"
	"math"
)

// SampleEdit is a change to a sample's audio. Each works on the trimmed
// region and makes a new Sample, so undo and other users of the old one
// (stored patterns, presets) are unaffected.
type SampleEdit string

const (
	CropSample      SampleEdit = "Crop"
	CutSample       SampleEdit = "Cut"
	SilenceSample   SampleEdit = "Silence"
	ReverseSample   SampleEdit = "Reverse"
	NormaliseSample SampleEdit = "Normalise"
	FadeInSample    SampleEdit = "Fade in"
	FadeOutSample   SampleEdit = "Fade out"
	DoubleSample    SampleEdit = "Double"
	MonoSample      SampleEdit = "Mono"
)

// SampleEdits is the order of the editor's buttons.
var SampleEdits = []SampleEdit{CropSample, CutSample, SilenceSample, DoubleSample, ReverseSample, NormaliseSample, FadeInSample, FadeOutSample, MonoSample}

// EditSample applies op to the track's trimmed region. Slice markers move
// with the audio they mark.
func EditSample(t *Track, op SampleEdit) error {
	if t == nil || t.Kind != Sampler || t.Sample == nil {
		return fmt.Errorf("load a sample first")
	}
	s := t.Sample
	start, end := SampleRegion(*t)
	frames, ch := s.Frames(), s.channels
	data := append([]float32(nil), s.data...)
	part := data[start*ch : end*ch]
	marks := s.slices
	move := func(f func(int) int) { // f returns 0 to drop a marker
		moved := make([]int, 0, len(marks))
		for _, m := range marks {
			if to := f(m); to > 0 {
				moved = append(moved, to)
			}
		}
		marks = moved
	}
	ramp := func(level func(position float64) float64) {
		n := end - start
		for f := 0; f < n; f++ {
			gain := float32(level(float64(f) / float64(max(1, n-1))))
			for c := 0; c < ch; c++ {
				part[f*ch+c] *= gain
			}
		}
	}
	newStart, newEnd := start, end
	switch op {
	case CropSample:
		if start == 0 && end == frames {
			return fmt.Errorf("move Start or End to choose what to keep")
		}
		data = part
		move(func(m int) int { return min(m, end) - start })
		newStart, newEnd = 0, end-start
	case CutSample:
		if start == 0 && end == frames {
			return fmt.Errorf("move Start or End to choose what to cut")
		}
		data = append(data[:start*ch], data[end*ch:]...)
		move(func(m int) int {
			switch {
			case m <= start:
				return m
			case m < end:
				return 0
			}
			return m - (end - start)
		})
		newStart, newEnd = 0, frames-(end-start)
	case SilenceSample:
		clear(part)
	case ReverseSample:
		for a, b := 0, end-start-1; a < b; a, b = a+1, b-1 {
			for c := 0; c < ch; c++ {
				part[a*ch+c], part[b*ch+c] = part[b*ch+c], part[a*ch+c]
			}
		}
		move(func(m int) int {
			if m > start && m < end {
				return start + end - m
			}
			return m
		})
	case NormaliseSample:
		peak := float32(0)
		for _, v := range part {
			peak = max(peak, v, -v)
		}
		if peak == 0 {
			return fmt.Errorf("this part is silent")
		}
		gain := .95 / float64(peak)
		for i, v := range part {
			part[i] = float32(float64(v) * gain)
		}
	case FadeInSample:
		ramp(func(x float64) float64 { return x })
	case FadeOutSample:
		ramp(func(x float64) float64 { return 1 - x })
	case DoubleSample:
		joined := make([]float32, 0, len(data)+len(part))
		joined = append(append(append(joined, data[:end*ch]...), part...), data[end*ch:]...)
		data = joined
		var twice []int
		for _, m := range marks {
			if m < end {
				twice = append(twice, m)
			} else {
				twice = append(twice, m+end-start)
			}
			if m > start && m < end {
				twice = append(twice, m+end-start)
			}
		}
		if len(marks) > 0 {
			twice = append(twice, end)
		}
		marks = twice
		newEnd = end + end - start
	case MonoSample:
		if ch == 1 {
			return fmt.Errorf("this sample is already mono")
		}
		mono := make([]float32, frames)
		for f := range mono {
			mono[f] = (data[f*2] + data[f*2+1]) / 2
		}
		data, ch = mono, 1
	default:
		return fmt.Errorf("unknown sample edit %q", op)
	}
	edited, err := newSample(s.name, data, s.rate, ch, s.format, s.bits)
	if err != nil {
		return err
	}
	t.Sample = edited.WithSlices(marks)
	t.Parameters["start"], t.Parameters["end"] = frameFraction(newStart, edited.Frames()), frameFraction(newEnd, edited.Frames())
	if op == DoubleSample {
		t.Parameters["beats"] = min(64, t.Parameters["beats"]*2)
	}
	return nil
}

// SampleClip is a sampler track's trimmed region as a sample of its own, with
// the direction, level and fades it plays with, for saving to a WAV. Pitch,
// slices, filter and effects are left out; Resample renders those. A clip
// that would pass full scale is turned down instead of clipping, by lowered dB.
func SampleClip(t Track, name string) (clip *Sample, lowered float64, err error) {
	if t.Kind != Sampler || t.Sample == nil {
		return nil, 0, fmt.Errorf("load a sample first")
	}
	s := t.Sample
	start, end := SampleRegion(t)
	// The voice's own level and fades, so the file matches what plays.
	v := sampleVoice{sample: s, start: start, end: end, speed: 1}
	for _, id := range []string{"gain_db", "normalize", "fade_in", "fade_out"} {
		v.parameter(id, t.Parameters[id])
	}
	from, step := start, 1
	if t.Parameters["reverse"] >= .5 {
		v.speed, from, step = -1, end-1, -1
	}
	ch, level, peak := s.channels, v.sampleLevel(), 0.
	mixed := make([]float64, 0, (end-start)*ch)
	for n, f := 0, from; n < end-start; n, f = n+1, f+step {
		gain := level * v.fadeEnvelope(float64(f))
		for _, value := range s.data[f*ch : (f+1)*ch] {
			mixed = append(mixed, float64(value)*gain)
			peak = max(peak, math.Abs(float64(value)*gain))
		}
	}
	scale := 1.
	if peak > 1 {
		scale, lowered = 1/peak, 20*math.Log10(peak)
	}
	data := make([]float32, len(mixed))
	for i, value := range mixed {
		data[i] = float32(value * scale)
	}
	clip, err = newSample(name, data, s.rate, ch, s.format, s.bits)
	return clip, lowered, err
}

// frameFraction is the trim fraction that region reads back as frame. The
// half frame keeps rounding from landing on the frame before.
func frameFraction(frame, frames int) float64 {
	if frame <= 0 || frames <= 0 {
		return 0
	}
	if frame >= frames {
		return 1
	}
	return (float64(frame) + .5) / float64(frames)
}

// SetSampleRegion trims a sampler track to frames [start, end), keeping the
// region inside the sample and at least one frame long.
func SetSampleRegion(t *Track, start, end int) {
	if t.Sample == nil {
		return
	}
	frames := t.Sample.Frames()
	start = max(0, min(frames-1, start))
	end = max(start+1, min(frames, end))
	t.Parameters["start"], t.Parameters["end"] = frameFraction(start, frames), frameFraction(end, frames)
}

// ScaleSampleRegion halves or doubles the region from its start, with its
// length in beats, for working down to a loop. Doubling stops at the file end.
func ScaleSampleRegion(t *Track, double bool) error {
	start, end := SampleRegion(*t)
	length, beats := (end-start)/2, t.Parameters["beats"]/2
	if double {
		length, beats = (end-start)*2, t.Parameters["beats"]*2
		if t.Sample == nil || start+length > t.Sample.Frames() {
			return fmt.Errorf("not enough audio after the loop to double it")
		}
	}
	if length < 32 {
		return fmt.Errorf("the loop is as short as it can be")
	}
	SetSampleRegion(t, start, start+length)
	t.Parameters["beats"] = max(1, min(64, math.Round(beats)))
	return nil
}

// ShiftSampleRegion moves the region by its own length: to the next or
// previous part of a longer recording.
func ShiftSampleRegion(t *Track, direction int) error {
	start, end := SampleRegion(*t)
	length := end - start
	to := start + direction*length
	if t.Sample == nil || to < 0 || to+length > t.Sample.Frames() {
		return fmt.Errorf("no more audio in that direction")
	}
	SetSampleRegion(t, to, to+length)
	return nil
}

// newSample builds a Sample from audio, encoded in the given WAV format so an
// edited file keeps its bit depth.
func newSample(name string, data []float32, rate, channels, format, bits int) (*Sample, error) {
	width := bits / 8
	if len(data) == 0 || width == 0 {
		return nil, fmt.Errorf("nothing would be left of the sample")
	}
	size := len(data) * width
	header := 44
	if header+size+size%2 > MaxSampleBytes {
		return nil, fmt.Errorf("the result would exceed the 16 MiB sample limit")
	}
	wav := make([]byte, header+size+size%2)
	put32, put16 := binary.LittleEndian.PutUint32, binary.LittleEndian.PutUint16
	copy(wav, "RIFF")
	put32(wav[4:], uint32(len(wav)-8))
	copy(wav[8:], "WAVEfmt ")
	put32(wav[16:], 16)
	put16(wav[20:], uint16(format))
	put16(wav[22:], uint16(channels))
	put32(wav[24:], uint32(rate))
	put32(wav[28:], uint32(rate*channels*width))
	put16(wav[32:], uint16(channels*width))
	put16(wav[34:], uint16(bits))
	copy(wav[36:], "data")
	put32(wav[40:], uint32(size))
	stored := make([]float32, len(data))
	for i, v := range data {
		v = max(-1, min(1, v))
		b := wav[header+i*width:]
		if format == 3 {
			put32(b, math.Float32bits(v))
			stored[i] = v
			continue
		}
		scale := math.Exp2(float64(bits - 1))
		n := int64(math.Round(float64(v) * scale))
		n = max(-int64(scale), min(int64(scale)-1, n))
		switch bits {
		case 8:
			b[0] = byte(n + 128)
		case 16:
			put16(b, uint16(n))
		case 24:
			b[0], b[1], b[2] = byte(n), byte(n>>8), byte(n>>16)
		case 32:
			put32(b, uint32(n))
		}
		stored[i] = float32(float64(n) / scale) // what loading the file gives
	}
	s := &Sample{name: name, wav: wav, data: stored, rate: rate, channels: channels, format: format, bits: bits}
	s.analyse()
	return s, nil
}
