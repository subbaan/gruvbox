package groove

import (
	"fmt"
	"math"
	"sync/atomic"
)

// Live playing of sampler tracks: pads, held gestures, the playing position
// and grabbing the last bars as a loop. The control thread writes atomics and
// hands over ready-made buffers; the audio thread never waits, locks or
// allocates.

// SampleHold is a gesture that lasts as long as it is held.
type SampleHold uint32

const (
	HoldNothing  SampleHold = iota
	HoldReverse             // run backwards
	HoldHalf                // half speed, like a slowed tape
	HoldFreeze              // loop the last sixteenth
	HoldScramble            // every trigger picks a random slice
)

// samplePads is one track's live input. The UI is the only writer of queue
// and write; the audio thread is the only writer of read and everything else.
type samplePads struct {
	queue       [16]atomic.Uint64
	write, read atomic.Uint32
	request     atomic.Uint32 // SampleHold

	held, waiting bool // a pad is down; a press waits for its grid line
	tapped        bool // let go before it began: play one step
	playing       bool // the note being triggered came from a pad
	note          int
	velocity      float64
	grid, roll    int // per bar; 0 is at once, or no roll
	slot          int // last grid line seen
	guard         int // frames for which the pattern may not cut in

	// Where the voice was at the end of recent blocks: frame+1 above, source
	// frame+1 below (0 is silent). The UI looks up the block now audible.
	trail    [64]atomic.Uint64
	trailSeq atomic.Uint64
}

const trailBits = 25 // MaxSampleBytes is 2^24 frames at most

const (
	padDown = 1 << 40
	padUp   = 1 << 41
)

func (s *samplePads) push(event uint64) {
	write := s.write.Load()
	if write-s.read.Load() >= uint32(len(s.queue)) {
		return // the audio thread has stopped listening; drop rather than wait
	}
	s.queue[write%uint32(len(s.queue))].Store(event)
	s.write.Store(write + 1)
}

func (p *Player) samplerVoice(id string) *voice {
	if v := p.cache[id]; v != nil && v.kind == Sampler {
		return v
	}
	return nil
}

// PadDown plays note on a sampler track during playback and takes over from
// its pattern until PadUp. grid is how many lines per bar the start waits for
// (16 is the next sixteenth, 0 is now); roll, if not 0, repeats the note on
// every line of that grid while the pad is held.
func (p *Player) PadDown(id string, note int, velocity float64, grid, roll int) {
	if v := p.samplerVoice(id); v != nil && p.Playing() && note >= 0 && note < 128 && inRange(velocity, 0, 1) {
		v.live.push(padDown | uint64(note) | uint64(velocity*127+.5)<<8 | uint64(grid&255)<<16 | uint64(roll&255)<<24)
	}
}
func (p *Player) PadUp(id string) {
	if v := p.samplerVoice(id); v != nil {
		v.live.push(padUp)
	}
}

// HoldSample applies a gesture to a sampler track until it is called again
// with HoldNothing.
func (p *Player) HoldSample(id string, hold SampleHold) {
	if v := p.samplerVoice(id); v != nil {
		v.live.request.Store(uint32(hold))
	}
}

// SamplePosition is the source frame now being heard on a sampler track, or
// -1 when it is silent.
func (p *Player) SamplePosition(id string) int {
	v := p.samplerVoice(id)
	if v == nil || !p.Playing() {
		return -1
	}
	seq := v.live.trailSeq.Load()
	frame := int64(math.MaxInt64)
	if p.device != nil {
		frame = p.audibleFrame()
	}
	for n := uint64(0); n < min(seq, uint64(len(v.live.trail))); n++ {
		packed := v.live.trail[(seq-1-n)%uint64(len(v.live.trail))].Load()
		if int64(packed>>trailBits)-1 <= frame {
			return int(packed&(1<<trailBits-1)) - 1
		}
	}
	return -1
}

// beginLive takes what the UI asked for since the last block.
func (v *voice) beginLive() {
	s := &v.live
	for read := s.read.Load(); read != s.write.Load(); read = s.read.Load() {
		event := s.queue[read%uint32(len(s.queue))].Load()
		s.read.Store(read + 1)
		if event&padUp != 0 {
			if s.held && !s.waiting {
				v.padReleased()
			}
			s.held = false
			continue
		}
		s.held, s.waiting = true, true
		s.note, s.velocity = int(event&127), float64(event>>8&127)/127
		s.grid, s.roll = int(event>>16&255), int(event>>24&255)
		s.slot = -1
	}
	if hold := SampleHold(s.request.Load()); hold != v.hold {
		if v.samplePlaying || v.frozen {
			v.letGo()
			v.smooth = true
		}
		v.hold, v.frozen = hold, false
		v.retune()
	}
}

// padReleased ends what a pad was holding. One-shots play to their end.
func (v *voice) padReleased() {
	if v.loop || v.gated {
		v.noteOff()
	}
}

func (v *voice) endLive(frame uint64) {
	at := uint64(0)
	if v.samplePlaying && v.cursor >= 0 {
		at = uint64(v.cursor) + 1
	}
	seq := v.live.trailSeq.Load()
	v.live.trail[seq%uint64(len(v.live.trail))].Store((frame+1)<<trailBits | min(at, 1<<trailBits-1))
	v.live.trailSeq.Store(seq + 1)
}

// gridLine is which of grid lines per bar was passed last. Sixteenths follow
// the swing, so pads sit with the pattern.
func gridLine(phase float64, grid int, swing float64) int {
	x := phase / 4 * float64(grid)
	if grid != 16 {
		return int(x + 1e-9)
	}
	pair := math.Floor(x/2 + 1e-9)
	line := int(pair) * 2
	if x-pair*2 >= 1+swing-1e-9 {
		line++
	}
	return line
}

// playPads starts a waiting pad on its grid line, and again on each roll
// line. It runs once per frame while a pad is involved.
func (p *Player) playPads(t *playTrack, project *Project) {
	v := t.voice
	s := &v.live
	if s.guard > 0 {
		s.guard--
	}
	line := func(grid int) int {
		return int(p.barsPlayed&0xffff)*grid + gridLine(p.barPhase, grid, project.Swing)
	}
	if s.waiting {
		if s.grid > 0 {
			line := line(s.grid)
			if s.slot < 0 {
				s.slot = line
			}
			if line == s.slot {
				return
			}
		}
		s.waiting = false
	} else {
		if !s.held || s.roll == 0 {
			return
		}
		if line(s.roll) == s.slot {
			return
		}
	}
	if s.roll > 0 {
		s.slot = line(s.roll)
	}
	for id, value := range t.track.Parameters {
		v.parameter(id, value) // the last step's locks do not belong to the pad
	}
	for _, f := range t.effects {
		for _, lfo := range f.state.lfos {
			lfo.Trigger()
		}
	}
	for _, lfo := range v.lfos() {
		lfo.Trigger()
	}
	v.stepFrames = SampleRate * 15 / project.BPM
	s.guard = int(v.stepFrames * .75)
	v.gateRemaining = 1
	s.playing, s.tapped = true, !s.held
	v.trigger(t.track, Step{Note: s.note, Velocity: s.velocity})
	s.playing = false
}

// padsBusy reports whether pads hold the pattern off a track.
func (s *samplePads) busy() bool { return s.guard > 0 || s.held && !s.waiting }

// Low-latency playing. Buffering ahead protects against drop-outs, but a pad
// is only heard once the buffer in front of it has played.
type Latency int

const (
	SafeLatency Latency = iota
	FastLatency
	FastestLatency
)

var LatencyNames = []string{"Safe · 100 ms", "Fast · 40 ms", "Fastest · 20 ms"}

func (l Latency) frames() int {
	switch l {
	case FastLatency:
		return SampleRate / 25
	case FastestLatency:
		return SampleRate / 50
	}
	return SourceBufferFrames
}

// SetLatency changes how far ahead audio is rendered, during playback or not.
// The device buffer keeps its size, because oto cannot change it safely while
// playing (its reader panics); Read stops short of filling it instead.
func (p *Player) SetLatency(l Latency) {
	p.readAhead.Store(int64(l.frames() * 2 * 2)) // stereo signed int16
}

// farEnough reports whether enough audio is queued for the chosen latency.
func (p *Player) farEnough(queuedBytes int) bool {
	limit := p.readAhead.Load()
	return limit > 0 && int64(queuedBytes) >= limit
}

// grabFrames holds 4 bars and a part-played one at the slowest tempo, 40 BPM.
const grabFrames = SampleRate * 31

// GrabBars are the lengths a grab offers.
var GrabBars = []int{1, 2, 4}

// grabRing records the live mix before the master. It belongs to the audio
// thread until it is handed over; the control thread supplies the next one,
// so neither ever touches a ring the other is using.
type grabRing struct {
	data         []float32
	write, valid int
	since        int // frames written since the last downbeat
	bpm          float64
	joined       bool // carries on exactly where the ring before it ended
}

func newGrabRing() *grabRing { return &grabRing{data: make([]float32, grabFrames*2)} }

// restart forgets what was recorded: playback began again, or its tempo
// changed, so older bars no longer line up.
func (g *grabRing) restart() { g.valid, g.joined = 0, false }

func (g *grabRing) record(out []float32, bpm, barPhase float64) {
	if g.bpm != bpm {
		g.bpm = bpm
		g.restart()
	}
	for i := 0; i < len(out); i += 2 {
		g.data[g.write*2], g.data[g.write*2+1] = out[i], out[i+1]
		if g.write++; g.write == grabFrames {
			g.write = 0
		}
	}
	g.valid = min(grabFrames, g.valid+len(out)/2)
	if barPhase >= 4-1e-9 {
		barPhase = 0 // the next frame is the downbeat
	}
	g.since = int(barPhase*60*SampleRate/bpm + .5)
}

// RequestGrab asks the audio thread for what it has recorded. TakeGrab
// returns it a block later.
func (p *Player) RequestGrab() {
	p.grabDone.Store(nil)
	p.grabNext.Store(newGrabRing())
}

// Grab is a recorded loop, with the mixer level at which it plays back as
// loud as it was.
type Grab struct {
	Sample *Sample
	Beats  float64
	Level  float64
}

// TakeGrab returns the last complete bars of the live mix, live effects
// included: as many as asked for, or the most there are. ready is false until
// the audio thread has answered.
func (p *Player) TakeGrab(bars int) (grab Grab, ready bool, err error) {
	ring := p.grabDone.Load()
	if ring == nil {
		return Grab{}, false, nil
	}
	p.grabDone.Store(nil)
	// A ring begins empty, so join it to what earlier grabs returned: two
	// grabs in a row both get their full length.
	history := p.grabbed
	if !ring.joined {
		history = nil
	}
	recorded := make([]float32, 0, len(history)+ring.valid*2)
	recorded = append(recorded, history...)
	first := (ring.write - ring.valid + grabFrames) % grabFrames
	tail := min(ring.valid, grabFrames-first)
	recorded = append(recorded, ring.data[first*2:(first+tail)*2]...)
	recorded = append(recorded, ring.data[:(ring.valid-tail)*2]...)
	recorded = recorded[max(0, len(recorded)-grabFrames*2):]
	p.grabbed = recorded
	valid := len(recorded) / 2
	if ring.bpm <= 0 {
		return Grab{}, true, fmt.Errorf("play at least one bar first")
	}
	bar := 240 / ring.bpm * SampleRate
	for ; bars > 0 && int(math.Round(float64(bars)*bar))+ring.since > valid; bars /= 2 {
	}
	if bars < 1 {
		return Grab{}, true, fmt.Errorf("play at least one complete bar first")
	}
	frames := int(math.Round(float64(bars) * bar))
	from := valid - ring.since - frames
	data := append([]float32(nil), recorded[from*2:(from+frames)*2]...)
	sample, level, err := loopSample(fmt.Sprintf("Grab %d bar%s %.0f BPM.wav", bars, pluralS(bars), ring.bpm), data)
	return Grab{sample, float64(bars * 4), level}, true, err
}

func pluralS(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// loopSample turns pre-master stereo audio into a sample at a healthy level,
// with the track level that undoes the change.
func loopSample(name string, data []float32) (*Sample, float64, error) {
	peak := float32(0)
	for _, v := range data {
		peak = max(peak, v, -v)
	}
	if peak < 1e-5 {
		return nil, 0, fmt.Errorf("there was nothing to hear in those bars")
	}
	gain := .95 / peak
	for i := range data {
		data[i] *= gain
	}
	sample, err := newSample(name, data, SampleRate, 2, 1, 16)
	// A centred track plays at level × .45 × √½ (see Publish).
	return sample, min(1, float64(peak)/.95/(.45*math.Sqrt2/2)), err
}
