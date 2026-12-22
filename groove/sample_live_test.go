package groove

import (
	"context"
	"math"
	"slices"
	"testing"
)

func triggerAt(t Track, note int, set map[string]float64) *sampleVoice {
	v := &sampleVoice{sample: t.Sample, bpm: 120, stepFrames: 5512.5}
	for id, value := range t.Parameters {
		v.parameter(id, value)
	}
	for id, value := range set {
		v.parameter(id, value)
	}
	step := DefaultStep()
	step.Note, step.Velocity = note, 1
	v.trigger(t, step)
	return v
}

// heard is the source frame of a rampSample behind an output value.
func heard(v float32) int { return int(math.Round(float64(v)*rampScale)) - 1 }

func TestDefaultsPlayAsBefore(t *testing.T) {
	// Every control added in alpha.70 is off by default: the voice reads
	// frame after frame with no fades, smoothing or filter.
	for _, mode := range []float64{0, 1, 2} {
		track := samplerTrack(rampSample(t, 100))
		track.Parameters["mode"] = mode
		v := triggerAt(track, SliceRoot, nil)
		for i := range 100 {
			if l, r := v.next(); heard(l) != i || l != r || l != float32(i+1)/rampScale {
				t.Fatalf("mode %v: frame %d played as %v", mode, i, l)
			}
		}
		l, _ := v.next()
		if looping := heard(l) == 0; looping != (mode == 2) {
			t.Fatalf("mode %v after its end: %v", mode, l)
		}
	}
}

func TestNotesPickSlices(t *testing.T) {
	track := samplerTrack(rampSample(t, 900).WithSlices([]int{300, 600}))
	track.Parameters["slicing"] = SlicingOn
	first := func(note int, set map[string]float64) int {
		l, _ := triggerAt(track, note, set).next()
		return heard(l)
	}
	for note, want := range map[int]int{36: 0, 37: 300, 38: 600, 39: 0, 35: 600} {
		if got := first(note, nil); got != want {
			t.Fatalf("note %d starts at %d, want %d", note, got, want)
		}
	}
	if got := first(36, map[string]float64{"slice_shift": 2}); got != 600 {
		t.Fatalf("shifted to %d", got)
	}
	v := triggerAt(track, 37, nil)
	n := 0
	for ; v.samplePlaying; n++ {
		v.next()
	}
	if n < 295 || n > 305 {
		t.Fatalf("the slice lasted %d frames, not 300", n)
	}
	track.Parameters["slicing"] = SlicingThru
	v = triggerAt(track, 37, nil)
	for n = 0; v.samplePlaying; n++ {
		v.next()
	}
	if n < 595 || n > 605 {
		t.Fatalf("playing on lasted %d frames, not 600", n)
	}
	// Reverse can be locked on a step and starts from the slice's end.
	track.Parameters["slicing"] = SlicingOn
	v = &sampleVoice{sample: track.Sample}
	step := DefaultStep()
	step.Note, step.Locks = 37, map[string]float64{"reverse": 1}
	v.trigger(track, step)
	if v.cursor != 599 || v.speed != -1 {
		t.Fatalf("reversed slice starts at %v, speed %v", v.cursor, v.speed)
	}
}

func TestSliceEdgesDoNotClick(t *testing.T) {
	// A loud low tone cut anywhere jumps far more than it moves per frame.
	data := make([]float32, 20000)
	for i := range data {
		data[i] = float32(.9 * math.Cos(float64(i)*.01))
	}
	s, _ := newSample("tone", data, SampleRate, 1, 3, 32)
	track := samplerTrack(s.WithSlices([]int{5000, 10000, 15000}))
	track.Parameters["slicing"] = SlicingOn
	v := triggerAt(track, 36, nil)
	last, worst := float32(0), 0.
	step := DefaultStep()
	step.Velocity = 1
	for i := range 40000 {
		if i%3100 == 3000 { // cut slices short as well as letting them end
			step.Note = 36 + i/3100%4
			v.trigger(track, step)
		}
		l, _ := v.next()
		if i > 0 {
			worst = max(worst, math.Abs(float64(l-last)))
		}
		last = l
	}
	if worst > 1.0 { // starting at full level is the attack; stopping is not
		t.Fatalf("largest jump %v", worst)
	}
	v = triggerAt(track, 36, nil)
	for v.samplePlaying {
		last, _ = v.next()
	}
	if math.Abs(float64(last)) > .05 {
		t.Fatalf("the slice ended at level %v", last)
	}
}

func TestDecayRepeatsOffsetAndRelease(t *testing.T) {
	flat := make([]float32, SampleRate)
	for i := range flat {
		flat[i] = .5
	}
	s, _ := newSample("flat", flat, SampleRate, 1, 3, 32)
	track := samplerTrack(s)
	v := triggerAt(track, 36, map[string]float64{"decay": 0})
	at := func(v *sampleVoice, frames int) (l float32) {
		for range frames {
			l, _ = v.next()
		}
		return
	}
	if l := at(v, 1); math.Abs(float64(l)-.5) > .01 {
		t.Fatalf("decay starts at %v", l)
	}
	if at(v, 1500); v.samplePlaying {
		t.Fatal("a 20 ms decay is still sounding after 34 ms")
	}
	ramp := samplerTrack(rampSample(t, 1000))
	if l, _ := triggerAt(ramp, 36, map[string]float64{"offset": .5}).next(); heard(l) != 499 {
		t.Fatalf("half-way offset begins at %d", heard(l))
	}
	v = triggerAt(ramp, 36, map[string]float64{"repeats": 4})
	restarts, last := 0, -1.
	for range 5512 {
		v.next()
		if v.cursor < last {
			restarts++
		}
		last = v.cursor
	}
	if restarts != 3 {
		t.Fatalf("4 repeats restarted the note %d times", restarts)
	}
	track.Parameters["mode"] = 3
	v = triggerAt(track, 36, map[string]float64{"release": 100})
	at(v, 1000)
	v.noteOff()
	if l := at(v, 1000); l <= .01 || l >= .4 {
		t.Fatalf("release jumped to %v", l)
	}
	if at(v, 6000); v.samplePlaying {
		t.Fatal("release never ended")
	}
}

func TestLoopStartAndCrossfade(t *testing.T) {
	track := samplerTrack(rampSample(t, 100))
	track.Parameters["mode"] = 2
	v := triggerAt(track, 36, map[string]float64{"loop_start": .6})
	var got []int
	for range 142 {
		l, _ := v.next()
		got = append(got, heard(l))
	}
	if got[99] != 99 || got[100] != 60 || got[140] != 60 {
		t.Fatalf("loop went %d, %d … %d", got[99], got[100], got[140])
	}
	// A ramp jumps back at the loop point; a crossfade spreads the jump.
	v = triggerAt(track, 36, map[string]float64{"loop_start": .6, "loop_fade": 10. / 44.1})
	last, worst := float32(0), float32(0)
	for range 300 {
		l, _ := v.next()
		worst = max(worst, last-l)
		last = l
	}
	if worst*rampScale > 6 {
		t.Fatalf("crossfaded loop still drops %v frames at once, of 40", worst*rampScale)
	}
}

// pitchOf counts upward zero crossings per second.
func pitchOf(x []float32) float64 {
	n := 0
	for i := 1; i < len(x); i++ {
		if x[i-1] < 0 && x[i] >= 0 {
			n++
		}
	}
	return float64(n) * SampleRate / float64(len(x))
}

func TestTempoSyncRepitchesOrStretches(t *testing.T) {
	// Two seconds of 220 Hz is 4 beats at 120 BPM.
	data := make([]float32, SampleRate*2)
	for i := range data {
		data[i] = float32(.5 * math.Sin(2*math.Pi*220*float64(i)/SampleRate))
	}
	s, _ := newSample("tone", data, SampleRate, 1, 3, 32)
	track := samplerTrack(s)
	for _, c := range []struct {
		sync, bpm, semis, seconds, hz float64
	}{
		{1, 120, 0, 2, 220}, {1, 240, 0, 1, 440}, {1, 60, 0, 4, 110},
		{2, 120, 0, 2, 220}, {2, 150, 0, 1.6, 220}, {2, 80, 0, 3, 220}, {2, 120, 12, 2, 440}, {2, 100, -12, 2.4, 110},
	} {
		v := &sampleVoice{sample: s, bpm: c.bpm}
		for id, value := range track.Parameters {
			v.parameter(id, value)
		}
		v.parameter("sync", c.sync)
		v.parameter("pitch", c.semis)
		step := DefaultStep()
		step.Velocity = 1
		v.trigger(track, step)
		var out []float32
		for v.samplePlaying && len(out) < SampleRate*6 {
			l, _ := v.next()
			out = append(out, l)
		}
		if got := float64(len(out)) / SampleRate; math.Abs(got-c.seconds) > .01 {
			t.Errorf("%+v lasted %.3f s", c, got)
		}
		if got := pitchOf(out[2000 : len(out)-2000]); math.Abs(got-c.hz) > c.hz*.02 {
			t.Errorf("%+v sounded at %.1f Hz", c, got)
		}
		// Stretched grains must line up: no beating or dropouts.
		low, high := math.Inf(1), 0.
		for i := 4000; i+1000 < len(out)-4000; i += 500 {
			sum := 0.
			for _, x := range out[i : i+1000] {
				sum += float64(x * x)
			}
			low, high = min(low, sum), max(high, sum)
		}
		if low < high*.75 {
			t.Errorf("%+v: level wanders between %.2f and %.2f", c, math.Sqrt(low/1000), math.Sqrt(high/1000))
		}
	}
	// A tempo change moves a sounding loop with it.
	v := triggerAt(track, 36, map[string]float64{"sync": 2})
	for range SampleRate {
		v.next()
	}
	v.setTempo(240)
	n := SampleRate
	for ; v.samplePlaying; n++ {
		v.next()
	}
	if math.Abs(float64(n)/SampleRate-1.5) > .01 {
		t.Fatalf("one second at 120 then 240 BPM lasted %.3f s", float64(n)/SampleRate)
	}
}

func TestDJFilter(t *testing.T) {
	level := func(hz, knob, resonance float64) float64 {
		data := make([]float32, SampleRate)
		for i := range data {
			data[i] = float32(.5 * math.Sin(2*math.Pi*hz*float64(i)/SampleRate))
		}
		s, _ := newSample("tone", data, SampleRate, 1, 3, 32)
		v := triggerAt(samplerTrack(s), 36, map[string]float64{"filter": knob, "resonance": resonance})
		sum := 0.
		for i := range SampleRate / 2 {
			l, _ := v.next()
			if i > SampleRate/4 {
				sum = max(sum, math.Abs(float64(l)))
			}
		}
		return sum / .5
	}
	if a, b := level(5000, -.6, 0), level(80, -.6, 0); a > .1 || b < .7 {
		t.Fatalf("low-pass: 5 kHz at %.2f, 80 Hz at %.2f", a, b)
	}
	if a, b := level(60, .7, 0), level(9000, .7, 0); a > .1 || b < .7 {
		t.Fatalf("high-pass: 60 Hz at %.2f, 9 kHz at %.2f", a, b)
	}
	if got := level(1000, 0, 1); math.Abs(got-1) > .001 {
		t.Fatalf("centred filter changes the level to %v", got)
	}
	for _, knob := range []float64{-1, -.5, .5, 1} {
		if got := level(400, knob, 1); math.IsNaN(got) || got > 20 {
			t.Fatalf("full resonance at %v: %v", knob, got)
		}
	}
}

// slicedPlayer plays an empty sampler pattern over a four-slice ramp.
func slicedPlayer(t *testing.T, change func(*Project)) (*Player, string) {
	t.Helper()
	track := samplerTrack(rampSample(t, 9000).WithSlices([]int{2250, 4500, 6750}))
	track.Parameters["slicing"] = SlicingOn
	p := Project{FormatVersion: FormatVersion, BPM: 120, Tracks: []Track{track}}
	if change != nil {
		change(&p)
	}
	player := NewPlayer()
	player.EnableLiveBus()
	player.Publish(p)
	player.SetPlaying(true)
	return player, track.ID
}

func TestPadsPlayQuantiseRollAndYield(t *testing.T) {
	var block [BlockSize * 2]float32
	starts := func(player *Player, id string, blocks int) (frames []int) {
		// Frames at which the voice begins a slice, to block accuracy.
		v := player.cache[id]
		was := v.samplePlaying
		last := v.cursor
		for b := range blocks {
			player.Render(block[:])
			if v.samplePlaying && (!was || v.cursor < last) {
				frames = append(frames, b*BlockSize)
			}
			was, last = v.samplePlaying, v.cursor
		}
		return
	}
	player, id := slicedPlayer(t, nil)
	player.Render(block[:])
	player.PadDown(id, 38, 1, 0, 0)
	player.Render(block[:])
	if pos := player.SamplePosition(id); pos < 4500 || pos >= 4500+2*BlockSize {
		t.Fatalf("pad 3 is playing at frame %d", pos)
	}
	player.PadUp(id)
	starts(player, id, 12)
	if player.SamplePosition(id) != -1 {
		t.Fatal("the slice never ended")
	}
	// On a 1/16 grid at 120 BPM a line falls every 5512.5 frames.
	player, id = slicedPlayer(t, nil)
	player.Render(block[:])
	player.PadDown(id, 36, 1, 16, 0)
	player.PadUp(id)
	if got := starts(player, id, 60); len(got) != 1 || got[0]+BlockSize < 5512-BlockSize || got[0] > 5512 {
		t.Fatalf("a quantised pad started at %v, want 5512", got)
	}
	player, id = slicedPlayer(t, nil)
	player.Render(block[:])
	player.PadDown(id, 36, 1, 0, 32)
	if got := starts(player, id, 172); len(got) < 15 || len(got) > 17 { // half a second
		t.Fatalf("a 1/32 roll played %d notes in half a bar, want 16", len(got))
	}
	player.PadUp(id)
	starts(player, id, 12)
	if got := starts(player, id, 80); len(got) != 0 {
		t.Fatal("the roll went on after the pad was let go")
	}
	// A held pad takes the track from its pattern, which then comes back.
	busy := func(p *Project) {
		for i := range p.Tracks[0].Patterns[0].Steps {
			p.Tracks[0].Patterns[0].Steps[i].Active = true
		}
	}
	player, id = slicedPlayer(t, busy)
	if got := starts(player, id, 86); len(got) != 4 {
		t.Fatalf("pattern played %d steps", len(got))
	}
	player.PadDown(id, 37, 1, 0, 0)
	if got := starts(player, id, 86); len(got) != 1 {
		t.Fatalf("pattern cut in on a held pad: %v", got)
	}
	player.PadUp(id)
	if got := starts(player, id, 86); len(got) < 3 {
		t.Fatalf("pattern did not come back: %v", got)
	}
	player.PadDown("nothing", 36, 1, 0, 0) // unknown tracks are ignored
	for range 40 {
		player.PadDown(id, 36, 1, 0, 0) // more than the queue holds
	}
	player.Render(block[:])
}

func TestLatencyLimitsHowFarAheadIsRendered(t *testing.T) {
	player := NewPlayer()
	if player.farEnough(1 << 30) {
		t.Fatal("limited before a latency was chosen")
	}
	last := 1 << 30
	for l := range LatencyNames {
		player.SetLatency(Latency(l))
		bytes := Latency(l).frames() * 4
		if bytes >= last || player.farEnough(bytes-4) || !player.farEnough(bytes) {
			t.Fatalf("%s stops at the wrong point", LatencyNames[l])
		}
		last = bytes
	}
	if SafeLatency.frames() != SourceBufferFrames {
		t.Fatal("Safe should fill the whole buffer, as before")
	}
}

func TestSwungPadsLandOnSwungSteps(t *testing.T) {
	for _, swing := range []float64{0, .2, .5} {
		tick, phase := 0, 0.
		for i := range 32 {
			if got := gridLine(math.Mod(phase, 4), 16, swing); got != i%16 {
				t.Fatalf("swing %v: step %d is on line %d", swing, i, got)
			}
			if tick%2 == 0 {
				phase += .25 * (1 + swing)
			} else {
				phase += .25 * (1 - swing)
			}
			tick++
		}
	}
}

func TestHeldGesturesChangeAndReturn(t *testing.T) {
	loop := func(p *Project) {
		p.Tracks[0].Parameters["slicing"], p.Tracks[0].Parameters["mode"] = 0, 2
		p.Tracks[0].Patterns[0].Steps[0].Active = true
		data := make([]float32, SampleRate*4)
		for i := range data {
			data[i] = float32(.5 * math.Sin(float64(i)*.03))
		}
		p.Tracks[0].Sample, _ = newSample("tone", data, SampleRate, 1, 3, 32)
	}
	player, id := slicedPlayer(t, loop)
	var block [BlockSize * 2]float32
	run := func(n int) float64 {
		before := player.cache[id].cursor
		for range n {
			player.Render(block[:])
		}
		return (player.cache[id].cursor - before) / float64(n*BlockSize)
	}
	run(20)
	for _, c := range []struct {
		hold SampleHold
		rate float64
	}{{HoldHalf, .5}, {HoldReverse, -1}, {HoldFreeze, 1}, {HoldNothing, 1}} {
		player.HoldSample(id, c.hold)
		if got := run(10); math.Abs(got-c.rate) > .01 {
			t.Fatalf("gesture %d moves at %v, want %v", c.hold, got, c.rate)
		}
	}
	player.HoldSample(id, HoldFreeze)
	run(1)
	v := player.cache[id]
	from := v.freezeFrom
	run(30)
	if !v.frozen || v.freezeFrom != from || v.freezeAt >= v.freezeSize {
		t.Fatal("freeze did not hold its place")
	}
	if n := testing.AllocsPerRun(50, func() { player.Render(block[:]) }); n != 0 {
		t.Fatalf("freeze allocated %v", n)
	}
	player.HoldSample(id, HoldScramble)
	run(1)
	if v.frozen {
		t.Fatal("still frozen")
	}
}

func TestSamplerNeverAllocatesWithEverythingOn(t *testing.T) {
	player, id := slicedPlayer(t, func(p *Project) {
		track := &p.Tracks[0]
		track.Sample = drumLoop(t, 16, 5512)
		track.Sample = track.Sample.WithSlices(EqualSlices(0, track.Sample.Frames(), 16))
		for name, value := range map[string]float64{"sync": 2, "mode": 3, "scramble": .5, "repeats": 3, "decay": .8, "release": 50, "filter": -.3, "resonance": .5, "loop_start": .2, "loop_fade": 20, "pitch": 5, "offset": .1} {
			track.Parameters[name] = value
		}
		for i := range track.Patterns[0].Steps {
			track.Patterns[0].Steps[i].Active = i%2 == 0
		}
		track.LFOs[0] = squareRoute(Sampler, "Pitch", 0)
		track.LFOs[1] = squareRoute(Sampler, "Filter", 0)
		if err := p.Validate(); err != nil {
			t.Fatal(err)
		}
	})
	var block [BlockSize * 2]float32
	pressed := false
	if n := testing.AllocsPerRun(400, func() {
		if pressed = !pressed; pressed {
			player.PadDown(id, 40, 1, 0, 32)
		} else {
			player.PadUp(id)
		}
		player.Render(block[:])
	}); n != 0 {
		t.Fatalf("sampler allocated %v per block", n)
	}
	for _, v := range block {
		if math.IsNaN(float64(v)) || math.Abs(float64(v)) > 1 {
			t.Fatalf("output %v", v)
		}
	}
}

func TestSamplerLFOTargets(t *testing.T) {
	names := LFOTargets(Sampler)
	if !slices.Equal(names[:3], []string{"None", "Pan", "Volume"}) {
		t.Fatalf("saved LFO targets moved: %v", names)
	}
	render := func(target string) (out [4096]float32) {
		p := Project{FormatVersion: FormatVersion, BPM: 120, Tracks: []Track{samplerTrack(drumLoop(t, 4, 5512))}}
		track := &p.Tracks[0]
		track.Parameters["filter"], track.Parameters["decay"] = -.4, .6
		track.Patterns[0].Steps[0].Active = true
		if target != "" {
			track.LFOs[0] = squareRoute(Sampler, target, 0)
			track.LFOs[0].Depth = .5
		}
		if err := p.Validate(); err != nil {
			t.Fatal(err)
		}
		player := NewPlayer()
		player.Publish(p)
		player.SetPlaying(true)
		player.renderTracks(out[:], nil)
		player.renderTracks(out[:], nil)
		return
	}
	plain := render("")
	for _, target := range names[3:] {
		if target != "Start offset" && render(target) == plain { // offset acts at the trigger
			t.Errorf("%s does nothing", target)
		}
	}
}

func TestSliceEditsDoNotInterruptPlaying(t *testing.T) {
	player, id := slicedPlayer(t, func(p *Project) {
		p.Tracks[0].Sample = rampSample(t, 40000)
		p.Tracks[0].Patterns[0].Steps[0].Active = true
	})
	var block [BlockSize * 2]float32
	player.Render(block[:])
	project := player.prepared.project.Clone()
	project.Tracks[0].Sample = project.Tracks[0].Sample.WithSlices([]int{100, 20000})
	player.Publish(project)
	player.Render(block[:])
	if player.SamplePosition(id) < BlockSize {
		t.Fatal("moving a slice marker cut the sample off")
	}
	project.Tracks[0].Sample = rampSample(t, 40000)
	player.Publish(project)
	player.Render(block[:])
	if player.SamplePosition(id) != -1 {
		t.Fatal("the old sample went on after a new one was loaded")
	}
}

func TestGrabbedBarsLineUpAndPlayBackAtTheSameLevel(t *testing.T) {
	p := NewProject()
	p.BPM = 125
	for i := range p.Tracks {
		Generate(&p.Tracks[i], 0, "Clear")
	}
	p.Tracks[2].Patterns[0].Steps[0].Active = true // a kick on each downbeat
	player := NewPlayer()
	player.EnableLiveBus()
	if _, ready, _ := player.TakeGrab(1); ready {
		t.Fatal("nothing was asked for")
	}
	player.Publish(p)
	player.SetPlaying(true)
	var block [BlockSize * 2]float32
	player.Render(block[:])
	player.RequestGrab()
	player.Render(block[:])
	if _, ready, err := player.TakeGrab(4); !ready || err == nil {
		t.Fatal("grabbed bars that were never played")
	}
	bar := int(math.Round(240. / 125 * SampleRate))
	for range (2*bar + bar/3) / BlockSize {
		player.Render(block[:])
	}
	player.RequestGrab()
	if n := testing.AllocsPerRun(1, func() { player.Render(block[:]) }); n != 0 {
		t.Fatalf("handing over a grab allocated %v", n)
	}
	grab, ready, err := player.TakeGrab(4) // two whole bars are all there are
	if !ready || err != nil || grab.Beats != 8 || grab.Sample.Frames() != 2*bar {
		t.Fatalf("grab: ready %v, %v, %v beats", ready, err, grab.Beats)
	}
	for _, at := range []int{0, bar} {
		loud := func(from, n int) (peak float32) {
			for _, x := range grab.Sample.data[from*2 : (from+n)*2] {
				peak = max(peak, x, -x)
			}
			return
		}
		if loud(at, 600) < .2 {
			t.Fatalf("no kick on the downbeat at frame %d", at)
		}
		if quiet := loud(at+bar-600, 600); quiet > .02 {
			t.Fatalf("the bar before %d ends at level %v: the grab is out of line", at, quiet)
		}
	}
	// The recorder starts again after each grab, but a second one straight
	// away still reaches back past the first.
	for range bar / 4 / BlockSize {
		player.Render(block[:])
	}
	player.RequestGrab()
	player.Render(block[:])
	if again, _, err := player.TakeGrab(2); err != nil || again.Beats != 8 || !slices.Equal(again.Sample.data, grab.Sample.data) {
		t.Fatalf("a second grab of the same bars differs: %v", err)
	}
	// Stopping ends the history: old bars must not run into new ones.
	player.SetPlaying(false)
	player.Render(block[:])
	player.SetPlaying(true)
	player.Render(block[:])
	player.RequestGrab()
	player.Render(block[:])
	if _, _, err := player.TakeGrab(1); err == nil {
		t.Fatal("grabbed bars from before playback stopped")
	}
	id := AddLoopTrack(&p, 0, grab, "Grab", true)
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(p.Track(id).Patterns[0].Steps) != 32 || p.Track(id).Parameters["beats"] != 8 {
		t.Fatal("the loop's pattern does not fit its length")
	}
	render := func(p Project) (peak float32) {
		player := NewPlayer()
		player.Publish(p)
		player.SetPlaying(true)
		out := make([]float32, 8000)
		player.renderTracks(out, nil)
		for _, x := range out {
			peak = max(peak, x, -x)
		}
		return
	}
	loop, original := p.Clone(), p.Clone()
	loop.Track(id).Solo = true
	original.Track(id).Mute = true
	if a, b := render(loop), render(original); math.Abs(float64(a/b)-1) > .05 {
		t.Fatalf("the loop peaks at %v, what it recorded at %v", a, b)
	}
}

func TestResampleRendersATrackOrThePattern(t *testing.T) {
	p := NewProject()
	p.BPM = 120
	for i := range p.Tracks {
		Generate(&p.Tracks[i], 0, "Clear")
	}
	Generate(&p.Tracks[2], 0, "4 Floor")
	Generate(&p.Tracks[4], 0, "8ths")
	p.Tracks[2].Mute = true
	before := p.Clone()
	for _, id := range []string{"", p.Tracks[2].ID} {
		g, err := Resample(context.Background(), p, id)
		if err != nil {
			t.Fatal(err)
		}
		if g.Sample.Frames() != SampleRate*2 || g.Beats != 4 || g.Level <= 0 || g.Level > 1 {
			t.Fatalf("track %q: %d frames, %v beats, level %v", id, g.Sample.Frames(), g.Beats, g.Level)
		}
	}
	if len(p.Tracks) != len(before.Tracks) || !p.Tracks[2].Mute {
		t.Fatal("resampling changed the project")
	}
	if _, err := Resample(context.Background(), p, "missing"); err == nil {
		t.Fatal("resampled a track that is not there")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Resample(ctx, p, ""); err == nil {
		t.Fatal("cancel ignored")
	}
}

func TestLoopTracksFitTheirPatterns(t *testing.T) {
	for _, c := range []struct {
		beats             float64
		steps, resolution int
		sync              float64
		slices            int
	}{{4, 16, 16, 2, 16}, {16, 64, 16, 2, 64}, {32, 64, 8, 2, 64}, {1.75, 7, 16, 0, 1}, {.875, 7, 32, 0, 1}, {3, 12, 16, 2, 12}} {
		for _, play := range []bool{true, false} {
			p := NewProject()
			id := AddLoopTrack(&p, 5, Grab{rampSample(t, 6400), c.beats, .5}, "Loop", play)
			if err := p.Validate(); err != nil {
				t.Fatal(err)
			}
			track := p.Track(id)
			pattern := track.Patterns[5]
			if len(pattern.Steps) != c.steps || pattern.Resolution != c.resolution || pattern.Steps[0].Active != play || len(SliceStarts(*track)) != c.slices {
				t.Fatalf("%v beats: %d steps of 1/%d, %d slices", c.beats, len(pattern.Steps), pattern.Resolution, len(SliceStarts(*track)))
			}
			if play && track.Parameters["sync"] != c.sync {
				t.Fatalf("%v beats: sync %v", c.beats, track.Parameters["sync"])
			}
		}
	}
}

func TestLiveHitsLandOnTheNearestStep(t *testing.T) {
	player, id := slicedPlayer(t, nil) // steps are 5512.5 frames
	if _, _, ok := player.NearestStep("missing"); ok {
		t.Fatal("found a step on no track")
	}
	at := 0
	run := func(to int) int {
		player.Render(make([]float32, (to-at)*2))
		at = to
		_, step, ok := player.NearestStep(id)
		if !ok {
			t.Fatal("no step while playing")
		}
		return step
	}
	for _, c := range [][2]int{{1000, 0}, {2700, 0}, {2900, 1}, {5600, 1}, {8200, 1}, {8400, 2}, {15*5512 + 1000, 15}, {15*5512 + 4000, 0}} {
		if got := run(c[0]); got != c[1] {
			t.Fatalf("a hit at frame %d went to step %d, not %d", c[0], got, c[1])
		}
	}
	player.SetPlaying(false)
	if _, _, ok := player.NearestStep(id); ok {
		t.Fatal("found a step while stopped")
	}
}

func TestSetSlicesKeepsMarkersOutsideTheRegion(t *testing.T) {
	track := samplerTrack(rampSample(t, 1000).WithSlices([]int{100, 400, 500, 900}))
	SetSampleRegion(&track, 300, 700)
	if err := SetSlices(&track, []int{350, 800, 300}); err != nil {
		t.Fatal(err)
	}
	if got := track.Sample.Slices(); !slices.Equal(got, []int{100, 350, 900}) || track.Parameters["slicing"] != SlicingOn {
		t.Fatalf("markers %v", got)
	}
}

func TestPadAuditionWhileStopped(t *testing.T) {
	player, _ := slicedPlayer(t, nil)
	player.SetPlaying(false)
	track := player.prepared.project.Tracks[0]
	if err := player.AuditionPad(track, 38); err != nil {
		t.Fatal(err)
	}
	var block [BlockSize * 2]float32
	player.renderTracks(block[:], nil)
	if got := heard(block[0] / player.audition.left); got != 4500 {
		t.Fatalf("pad 3 auditions frame %d", got)
	}
	// The ordinary preview still plays the whole region.
	if err := player.Audition(track); err != nil {
		t.Fatal(err)
	}
	player.renderTracks(block[:], nil)
	if got := heard(block[0] / player.audition.left); got != 0 {
		t.Fatalf("preview starts at frame %d", got)
	}
}

func BenchmarkSamplerStretch(b *testing.B) {
	track := samplerTrack(drumLoop(b, 16, 5512))
	track.Parameters["mode"] = 2
	v := triggerAt(track, 36, map[string]float64{"sync": 2, "pitch": 3, "filter": -.3})
	for b.Loop() {
		v.next()
	}
}
