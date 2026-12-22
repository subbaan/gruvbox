package groove

import (
	"bytes"
	"encoding/json"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
)

// rampScale leaves room for long ramps below full scale.
const rampScale = 100000

// rampSample is mono and its frame n holds (n+1)/rampScale, so positions can
// be read back from the audio.
func rampSample(t *testing.T, frames int) *Sample {
	t.Helper()
	data := make([]float32, frames)
	for i := range data {
		data[i] = float32(i+1) / rampScale
	}
	s, err := newSample("ramp.wav", data, SampleRate, 1, 3, 32)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func samplerTrack(s *Sample) Track {
	t := NewTrack(Sampler, 0)
	t.Sample = s
	return t
}

// drumLoop is a loop of n equally spaced noisy hits with a quick decay.
func drumLoop(t testing.TB, hits, spacing int) *Sample {
	t.Helper()
	r := rand.New(rand.NewPCG(1, 2))
	data := make([]float32, hits*spacing)
	for h := 0; h < hits; h++ {
		level := .9
		if h%2 == 1 {
			level = .35
		}
		for i := 0; i < spacing; i++ {
			data[h*spacing+i] = float32(level * math.Exp(-float64(i)/1800) * (.6*math.Sin(float64(i)*.05) + .4*(r.Float64()*2-1)))
		}
	}
	s, err := newSample("loop.wav", data, SampleRate, 1, 1, 16)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestEditedSamplesReloadExactly(t *testing.T) {
	data := []float32{0, .5, -.5, .25, -1, 1, .123, -.77}
	for _, f := range [][2]int{{1, 8}, {1, 16}, {1, 24}, {1, 32}, {3, 32}} {
		for _, channels := range []int{1, 2} {
			s, err := newSample("x.wav", data, 48000, channels, f[0], f[1])
			if err != nil {
				t.Fatal(err)
			}
			again, err := LoadSample("x.wav", bytes.NewReader(s.wav))
			if err != nil {
				t.Fatalf("%v: %v", f, err)
			}
			if !reflect.DeepEqual(s, again) {
				t.Fatalf("format %v, %d channels: an edited sample changes when it is reloaded", f, channels)
			}
		}
	}
	if _, err := newSample("big", make([]float32, MaxSampleBytes/2), 44100, 1, 1, 16); err == nil {
		t.Fatal("oversized edit accepted")
	}
}

func TestSampleEditsKeepMarkersOnTheirAudio(t *testing.T) {
	marks := []int{10, 30, 50, 70}
	for _, c := range []struct {
		op         SampleEdit
		frames     int
		marks      []int
		start, end int
	}{
		{CropSample, 40, []int{10, 30}, 0, 40},
		{CutSample, 60, []int{10, 30}, 0, 60},
		{SilenceSample, 100, marks, 20, 60},
		{ReverseSample, 100, []int{10, 30, 50, 70}, 20, 60},
		{DoubleSample, 140, []int{10, 30, 50, 60, 70, 90, 110}, 20, 100},
		{FadeInSample, 100, marks, 20, 60},
	} {
		track := samplerTrack(rampSample(t, 100).WithSlices(marks))
		SetSampleRegion(&track, 20, 60)
		original := track.Sample
		before := append([]float32(nil), original.data...)
		if err := EditSample(&track, c.op); err != nil {
			t.Fatalf("%s: %v", c.op, err)
		}
		start, end := SampleRegion(track)
		if track.Sample.Frames() != c.frames || !slices.Equal(track.Sample.slices, c.marks) || start != c.start || end != c.end {
			t.Fatalf("%s: %d frames, slices %v, region %d-%d", c.op, track.Sample.Frames(), track.Sample.slices, start, end)
		}
		if !slices.Equal(original.data, before) || !slices.Equal(original.slices, marks) {
			t.Fatalf("%s changed the sample that undo keeps", c.op)
		}
		p := Project{FormatVersion: FormatVersion, BPM: 120, Tracks: []Track{track}}
		if err := p.Validate(); err != nil {
			t.Fatalf("%s: %v", c.op, err)
		}
	}
	track := samplerTrack(rampSample(t, 100).WithSlices(marks))
	SetSampleRegion(&track, 20, 60)
	EditSample(&track, CropSample)
	if track.Sample.data[0] != float32(21)/rampScale || track.Sample.data[39] != float32(60)/rampScale {
		t.Fatal("crop kept the wrong audio")
	}
	EditSample(&track, NormaliseSample)
	if math.Abs(float64(track.Sample.peak)-.95) > 1e-6 {
		t.Fatal("normalise")
	}
	if EditSample(&track, CropSample) == nil || EditSample(&track, CutSample) == nil || EditSample(&track, MonoSample) == nil {
		t.Fatal("an edit with nothing to do should explain itself")
	}
}

func TestRegionToolsRoundTripEveryFrame(t *testing.T) {
	for _, frames := range []int{1, 2, 7, 999, 44101} {
		track := samplerTrack(rampSample(t, frames))
		for n := 0; n < min(frames, 300); n++ {
			SetSampleRegion(&track, n, n+1)
			if a, b := SampleRegion(track); a != n || b != n+1 {
				t.Fatalf("%d frames: asked for %d, got %d-%d", frames, n, a, b)
			}
		}
	}
	track := samplerTrack(rampSample(t, 1000))
	SetSampleRegion(&track, 200, 600)
	track.Parameters["beats"] = 8
	if err := ScaleSampleRegion(&track, false); err != nil || track.Parameters["beats"] != 4 {
		t.Fatal("halve", err)
	}
	if err := ShiftSampleRegion(&track, 1); err != nil {
		t.Fatal(err)
	}
	if a, b := SampleRegion(track); a != 400 || b != 600 {
		t.Fatalf("shifted to %d-%d", a, b)
	}
	if ShiftSampleRegion(&track, 3) == nil {
		t.Fatal("shifted past the end")
	}
}

func TestTransientsFindDrumHits(t *testing.T) {
	const spacing = 5512
	s := drumLoop(t, 16, spacing)
	found := s.Transients(0, s.Frames(), .5)
	if len(found) != 15 {
		t.Fatalf("found %d of the 15 hits after the first: %v", len(found), found)
	}
	for i, f := range found {
		if d := f - (i+1)*spacing; d < -120 || d > 40 {
			t.Fatalf("hit %d is %d frames off", i+1, d)
		}
	}
	if n := len(s.Transients(0, s.Frames(), 0)); n >= 15 || n == 0 {
		t.Fatalf("low sensitivity found %d; it should skip the soft hits only", n)
	}
	swell := make([]float32, 40000)
	for i := range swell { // a pad fading up from an audible level
		swell[i] = float32((.1 + .8*float64(i)/40000) * math.Sin(float64(i)*.05))
	}
	pad, _ := newSample("pad", swell, SampleRate, 1, 1, 16)
	if got := pad.Transients(0, 40000, 1); len(got) != 0 {
		t.Fatalf("found hits in a swelling tone: %v", got)
	}
	silent, _ := newSample("s", make([]float32, 20000), SampleRate, 1, 1, 16)
	if silent.Transients(0, 20000, 1) != nil {
		t.Fatal("found hits in silence")
	}
	if n := len(EqualSlices(0, 1600, 16)); n != 15 {
		t.Fatalf("16 equal slices need 15 markers, got %d", n)
	}
}

func TestSlicesSaveUndoAndReadInOrder(t *testing.T) {
	s := rampSample(t, 1000).WithSlices([]int{500, 250, 250, 0, 1000, -4, 750, 2000})
	if !slices.Equal(s.Slices(), []int{250, 500, 750}) {
		t.Fatalf("markers %v", s.Slices())
	}
	track := samplerTrack(s)
	track.Parameters["slicing"] = 1
	SetSampleRegion(&track, 300, 900)
	if got := SliceStarts(track); !slices.Equal(got, []int{300, 500, 750}) {
		t.Fatalf("a trimmed region's slices start at %v", got)
	}
	p := NewProject()
	p.Tracks = append(p.Tracks, track)
	data, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if got := loaded.Track(track.ID).Sample.Slices(); !slices.Equal(got, s.Slices()) {
		t.Fatalf("slices reloaded as %v", got)
	}
	many := make([]int, 200)
	for i := range many {
		many[i] = i + 1
	}
	track.Sample = s.WithSlices(many)
	SetSampleRegion(&track, 0, 1000)
	if n := len(SliceStarts(track)); n != MaxSlices {
		t.Fatalf("%d slices, more than there are pads", n)
	}
}

func TestSliceStepsPutHitsBackInPlace(t *testing.T) {
	track := samplerTrack(drumLoop(t, 16, 5512))
	track.Sample = track.Sample.WithSlices(track.Sample.Transients(0, track.Sample.Frames(), .5))
	if err := SliceSteps(&track, 0); err != nil {
		t.Fatal(err)
	}
	if len(track.Patterns[0].Steps) != 16 || track.Parameters["slicing"] != SlicingOn {
		t.Fatal("wrong length, or slices left off")
	}
	for i, s := range track.Patterns[0].Steps {
		if !s.Active || s.Note != SliceRoot+i {
			t.Fatalf("step %d plays %v note %d", i, s.Active, s.Note)
		}
	}
	chopped := map[int]bool{}
	for range 20 {
		Generate(&track, 0, "Chop")
		for _, s := range track.Patterns[0].Steps {
			if s.Active {
				chopped[s.Note] = true
			}
		}
		if !track.Patterns[0].Steps[0].Active {
			t.Fatal("chop lost the downbeat")
		}
		if err := (Project{FormatVersion: FormatVersion, BPM: 120, Tracks: []Track{track}}).Validate(); err != nil {
			t.Fatal(err)
		}
	}
	if len(chopped) < 10 {
		t.Fatalf("chop only used %d slices", len(chopped))
	}
	plain := samplerTrack(rampSample(t, 1000))
	if SliceSteps(&plain, 0) == nil {
		t.Fatal("wrote slices for a sample without any")
	}
	Generate(&plain, 0, "Chop") // jumps by start offset instead
	if err := (Project{FormatVersion: FormatVersion, BPM: 120, Tracks: []Track{plain}}).Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestPadTakesShareOneUndoStep(t *testing.T) {
	p := NewProject()
	s := NewSession(p)
	hit := func(step int, key string) {
		if err := s.DoMerged("Pads", key, func(p *Project) error { p.Tracks[0].Patterns[0].Steps[step].Active = true; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	active := func() (n int) {
		for _, step := range s.Project.Tracks[0].Patterns[0].Steps {
			if step.Active {
				n++
			}
		}
		return
	}
	hit(0, "take 1")
	hit(1, "take 1")
	hit(1, "take 1") // no change
	hit(2, "take 1")
	s.Do("Mute", func(p *Project) error { p.Tracks[1].Mute = true; return nil })
	hit(3, "take 1")
	hit(4, "take 2")
	for _, want := range []int{4, 3, 3, 0} {
		if !s.Undo() || active() != want {
			t.Fatalf("undo left %d hits, want %d", active(), want)
		}
	}
	if s.Undo() {
		t.Fatal("extra undo steps")
	}
}

func TestUndoForgetsAudioBeforeMemoryRunsOut(t *testing.T) {
	s := NewSession(Project{FormatVersion: FormatVersion, BPM: 120, Tracks: []Track{samplerTrack(rampSample(t, 10))}})
	for i := range 6 {
		s.Do("Load", func(p *Project) error {
			// Claims a large size without using it.
			p.Tracks[0].Sample = &Sample{name: "x", data: make([]float32, 1+i), wav: make([]byte, 0, 0), rate: 44100, channels: 1}
			return nil
		})
	}
	if len(s.undo) != 6 {
		t.Fatalf("small samples should not cost undo steps: %d", len(s.undo))
	}
}

func TestSampleClipIsWhatPlays(t *testing.T) {
	loop := drumLoop(t, 4, 6000)
	stereoData := make([]float32, 0, loop.Frames()*2)
	for i, v := range loop.data {
		stereoData = append(stereoData, v*.5, float32(math.Sin(float64(i)*.03))*.4)
	}
	wide, err := newSample("wide.wav", stereoData, SampleRate, 2, 1, 24)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []*Sample{loop, wide} {
		for _, reverse := range []float64{0, 1} {
			track := samplerTrack(s)
			SetSampleRegion(&track, 3000, 17001)
			for id, v := range map[string]float64{"gain_db": -3, "normalize": 1, "fade_in": 20, "fade_out": 90, "reverse": reverse} {
				track.Parameters[id] = v
			}
			clip, lowered, err := SampleClip(track, "clip.wav")
			if err != nil || lowered != 0 {
				t.Fatal(lowered, err)
			}
			if clip.Frames() != 14001 || clip.channels != s.channels || clip.bits != s.bits || clip.rate != s.rate || clip.name != "clip.wav" {
				t.Fatalf("clip is %d frames, %d channels, %d bits", clip.Frames(), clip.channels, clip.bits)
			}
			voice := sampleVoice{sample: s}
			for id, v := range track.Parameters {
				voice.parameter(id, v)
			}
			step := DefaultStep()
			step.Note, step.Velocity = SliceRoot, 1
			voice.trigger(track, step)
			for f := 0; f < clip.Frames()-1; f++ {
				left, right := voice.next()
				if math.Abs(float64(left-clip.data[f*clip.channels])) > 1e-4 || math.Abs(float64(right-clip.data[f*clip.channels+clip.channels-1])) > 1e-4 {
					t.Fatalf("reverse %v: frame %d is %v, plays as %v", reverse, f, clip.data[f*clip.channels], left)
				}
			}
			if track.Sample != s || s.Frames() == clip.Frames() {
				t.Fatal("saving changed the track's sample")
			}
		}
	}
}

func TestSampleClipTurnsDownInsteadOfClipping(t *testing.T) {
	track := samplerTrack(drumLoop(t, 2, 4000))
	track.Parameters["gain_db"], track.Parameters["normalize"] = 12, 1
	clip, lowered, err := SampleClip(track, "loud.wav")
	if err != nil {
		t.Fatal(err)
	}
	if want := 12 + 20*math.Log10(.95); math.Abs(lowered-want) > .01 || clip.peak < .999 {
		t.Fatalf("lowered %.2f dB (want %.2f), peak %v", lowered, want, clip.peak)
	}
	loudest := 0
	for _, v := range clip.data {
		if v > .999 || v < -.999 {
			loudest++
		}
	}
	if loudest > 2 {
		t.Fatalf("%d samples sit at full scale", loudest)
	}
	if _, _, err := SampleClip(NewTrack(Sampler, 0), "x.wav"); err == nil {
		t.Fatal("saved an empty sampler")
	}
}
