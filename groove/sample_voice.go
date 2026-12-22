package groove

import "math"

// sampleVoice plays one sampler track. All of it belongs to the render
// thread; sample storage is immutable. At default settings it does exactly
// what it did before slices, tempo sync and the filter existed: everything
// newer than alpha.69 sits behind a parameter whose default is off, and the
// clean-up that hides clicks (see smooth) is only used by those features.
type sampleVoice struct {
	sample                  *Sample
	samplePlaying           bool
	cursor, speed, pitch    float64 // cursor in source frames; speed is signed, frames per output frame
	start, end              int
	loop, gated             bool
	gain                    float32
	gainDB, fadeIn, fadeOut float64
	normalize               bool
	level, targetLevel      float64

	// Controls, set by parameter. Zero is off for each.
	shift, scramble, offset, repeats float64
	loopStart, loopFade              float64
	sync, beats                      float64
	bend                             float64 // semitones, from an LFO; follows a sounding note
	decayCoef, releaseCoef           float64 // per-frame gain; 0 is off
	filterTarget, resonance          float64

	// The sounding note.
	from               float64 // where it (re)starts
	loopFrom           int     // where loops return to
	semis              float64 // note and pitch at the trigger
	region             int     // trimmed region's length: what "beats" measures
	reversed           bool
	smooth             bool // hide clicks: slices, offsets, repeats, live pads
	env                float64
	releasing          bool
	bpm                float64
	stepFrames         float64 // length of the current step, for repeats
	repeatLeft         int
	repeatIn, repeatOf float64
	last, fall         stereo // latest output, and a cut-off note fading out

	// Time-stretch: see stretched.
	stretch   bool
	advance   float64 // source frames per output frame, whatever the pitch
	grains    [2]float64
	grainTime int

	// Filter: one knob, low-pass below zero and high-pass above.
	filterNow              float64
	filterClock            int
	filterWet              float32
	svfA1, svfA2, svfA3    float64
	svfK                   float64
	svfLow, svfBand        [2]float64
	random                 uint32
	hold                   SampleHold // the gesture now in force; see sample_live.go
	frozen, chopped        bool
	freezeFrom, freezeSize float64
	freezeAt               float64
	live                   samplePads
}

const (
	grainHop     = 1024             // output frames between grains: 23 ms
	grainSearch  = SampleRate / 100 // how far a grain may move to line up
	declickDecay = .97              // per frame: gone in about 3 ms
	sliceFade    = 64               // output frames faded at the end of a slice
)

func (v *sampleVoice) trigger(t Track, step Step) {
	if v.sample == nil {
		return
	}
	param := t.Parameters
	v.start, v.end = v.sample.region(param["start"], param["end"])
	v.region = v.end - v.start
	note := float64(step.Note - SliceRoot)
	scrambled := v.hold == HoldScramble || v.scramble > 0 && v.chance() < v.scramble
	offset := v.offset
	v.smooth = offset > 0 || v.repeats >= 1.5 || scrambled || v.live.playing
	if slicing := param["slicing"]; slicing >= SlicingOn {
		if count := v.sample.sliceCount(v.start, v.end); count > 1 {
			index := step.Note - SliceRoot + int(v.shift+.5)
			if scrambled {
				index = int(v.chance() * float64(count))
			}
			from, to := v.sample.sliceBounds(v.start, v.end, ((index%count)+count)%count)
			v.start = from
			if slicing == SlicingOn {
				v.end = to
			}
			note, scrambled, v.smooth = 0, false, true
		}
	}
	if scrambled { // no slices: jump to a sixteenth of the region
		offset = math.Floor(v.chance()*16) / 16
	}
	v.semis = note + v.pitch
	v.reversed = param["reverse"] >= .5
	if lock, ok := step.Locks["reverse"]; ok {
		v.reversed = lock >= .5
	}
	mode := param["mode"]
	v.loop, v.gated = mode == 2 || mode == 3, mode == 1 || mode == 3
	v.loopFrom = min(v.end-1, v.start+int(v.loopStart*float64(v.end-v.start)))
	v.retune()
	skip := math.Floor(offset * float64(v.end-v.start-1))
	v.from = float64(v.start) + skip
	if v.speed < 0 {
		v.from = float64(v.end-1) - skip
	}
	v.gain = float32(step.Velocity)
	if step.Accent {
		v.gain = min(1, v.gain*1.25)
	}
	v.repeatLeft = 0
	if n := int(v.repeats + .5); n > 1 && v.stepFrames > 0 {
		v.repeatLeft = n - 1
		v.repeatOf = max(1, v.stepFrames*float64(step.GateSteps())/float64(n))
		v.repeatIn = v.repeatOf
	}
	v.level = v.sampleLevel()
	v.targetLevel = v.level
	v.restart()
}

// restart begins the note again from its first frame, for a trigger or one
// of its repeats.
func (v *sampleVoice) restart() {
	if v.smooth {
		v.letGo()
	}
	v.cursor = v.from
	v.env, v.releasing = 1, false
	v.grains, v.grainTime = [2]float64{v.from, v.from}, 0
	v.samplePlaying = true
}

// retune works out the playing speed from the note, the tempo and whatever
// is being held. It runs at the trigger and again when one of them changes
// under a sounding note.
func (v *sampleVoice) retune() {
	if v.sample == nil {
		return
	}
	native := float64(v.sample.rate) / SampleRate
	v.speed = native * math.Exp2((v.semis+v.bend)/12)
	v.advance = v.speed
	if v.sync != 0 && v.beats > 0 && v.bpm > 0 && v.region > 0 {
		// How much faster than recorded the region must play to last its beats.
		ratio := float64(v.region) / float64(v.sample.rate) * v.bpm / (60 * v.beats)
		if v.sync == 1 {
			v.speed *= ratio
			v.advance = v.speed
		} else {
			v.advance = native * ratio
		}
	}
	stretch := math.Abs(v.advance-v.speed) > v.speed*1e-4
	if stretch && !v.stretch {
		v.grains, v.grainTime = [2]float64{v.cursor, v.cursor}, 0
	}
	v.stretch = stretch
	if v.hold == HoldHalf {
		v.speed, v.advance = v.speed*.5, v.advance*.5
	}
	if v.reversed != (v.hold == HoldReverse) {
		v.speed, v.advance = -v.speed, -v.advance
	}
}

func (v *sampleVoice) setTempo(bpm float64) {
	if v.bpm != bpm {
		v.bpm = bpm
		v.retune()
	}
}

// noteOff ends a gated note: at once, or over the Release time.
func (v *sampleVoice) noteOff() {
	if !v.samplePlaying || v.releasing {
		return
	}
	v.repeatLeft = 0
	if v.releaseCoef == 0 {
		v.stop()
		return
	}
	v.releasing = true
}

func (v *sampleVoice) stop() {
	if v.smooth && v.samplePlaying {
		v.letGo()
	}
	v.samplePlaying = false
}

// letGo fades out from the latest output, so cutting a note does not click.
func (v *sampleVoice) letGo() {
	for ch := range v.fall {
		v.fall[ch] += v.last[ch]
	}
	v.last = stereo{}
}

func (v *sampleVoice) next() (float32, float32) {
	if v.sample == nil {
		return 0, 0
	}
	if v.repeatLeft > 0 {
		if v.repeatIn--; v.repeatIn < 0 {
			v.repeatIn += v.repeatOf
			v.repeatLeft--
			v.restart()
		}
	}
	var out stereo
	if v.samplePlaying {
		out = v.play()
	}
	if v.hold == HoldFreeze || v.chopped {
		out = v.freeze(out)
	}
	v.last = out
	if v.fall != (stereo{}) {
		for ch := range out {
			out[ch] += v.fall[ch]
			if v.fall[ch] *= declickDecay; v.fall[ch] < 1e-6 && v.fall[ch] > -1e-6 {
				v.fall[ch] = 0
			}
		}
	}
	if v.filterTarget != 0 || v.filterNow != 0 {
		out = v.filter(out)
	}
	return out[0], out[1]
}

// play renders one frame of the sounding note and moves on.
func (v *sampleVoice) play() stereo {
	first := float64(v.start)
	if v.loop && v.speed < 0 {
		first = float64(v.loopFrom)
	}
	if v.cursor < first || v.cursor >= float64(v.end) {
		if !v.loop {
			v.stop()
			return stereo{}
		}
		from := float64(v.loopFrom)
		width := float64(v.end) - from
		v.cursor = from + math.Mod(math.Mod(v.cursor-from, width)+width, width)
	}
	var out stereo
	if v.stretch {
		out = v.stretched()
	} else {
		out = v.plain()
	}
	envelope := v.fadeEnvelope(v.cursor)
	if v.smooth && !v.loop {
		// The last moment of a slice, so it never stops mid-wave.
		left := float64(v.end-1) - v.cursor
		if v.advance < 0 {
			left = v.cursor - float64(v.start)
		}
		envelope = min(envelope, max(0, left/(sliceFade*math.Abs(v.advance))))
	}
	if v.decayCoef != 0 || v.releasing {
		if v.decayCoef != 0 {
			v.env *= v.decayCoef
		}
		if v.releasing && v.releaseCoef != 0 {
			v.env *= v.releaseCoef
		} else if v.releasing {
			v.env = 0
		}
		envelope *= v.env
		if v.env < 3e-4 {
			v.samplePlaying = false
		}
	}
	v.level += (v.targetLevel - v.level) * .005
	v.cursor += v.advance
	gain := float64(v.gain) * v.level * envelope
	return stereo{float32(float64(out[0]) * gain), float32(float64(out[1]) * gain)}
}

// plain reads at the cursor, blending into the loop's start if asked to.
func (v *sampleVoice) plain() stereo {
	i := int(v.cursor)
	j := min(i+1, v.end-1)
	if v.loop && j == i {
		j = v.loopFrom
	}
	fraction := float32(v.cursor - float64(i))
	channels := v.sample.channels
	left := v.sample.data[i*channels]*(1-fraction) + v.sample.data[j*channels]*fraction
	right := left
	if channels == 2 {
		right = v.sample.data[i*channels+1]*(1-fraction) + v.sample.data[j*channels+1]*fraction
	}
	if v.loop && v.loopFade > 0 && v.speed > 0 {
		// Fade towards the audio just before the loop start: when the cursor
		// jumps back, it carries straight on from there.
		width := v.end - v.loopFrom
		fade := min(v.loopFade*float64(v.sample.rate)/1000, float64(v.loopFrom), float64(width)/2)
		if remaining := float64(v.end) - v.cursor; remaining < fade {
			mix := float32(remaining / fade)
			before := v.raw(v.cursor - float64(width))
			left, right = left*mix+before[0]*(1-mix), right*mix+before[1]*(1-mix)
		}
	}
	return stereo{left, right}
}

// raw reads anywhere in the file; outside it is silence.
func (v *sampleVoice) raw(position float64) stereo {
	i := int(math.Floor(position))
	fraction := float32(position - float64(i))
	a, b := v.frame(i), v.frame(i+1)
	return stereo{a[0] + (b[0]-a[0])*fraction, a[1] + (b[1]-a[1])*fraction}
}
func (v *sampleVoice) frame(i int) stereo {
	if i < 0 || i >= len(v.sample.data)/v.sample.channels {
		return stereo{}
	}
	if v.sample.channels == 2 {
		return stereo{v.sample.data[i*2], v.sample.data[i*2+1]}
	}
	return stereo{v.sample.data[i], v.sample.data[i]}
}

// wrapped keeps a grain's reading position inside a loop.
func (v *sampleVoice) wrapped(position float64) float64 {
	if !v.loop {
		return position
	}
	from, width := float64(v.loopFrom), float64(v.end-v.loopFrom)
	if position >= float64(v.end) || v.advance < 0 && position < from {
		return from + math.Mod(math.Mod(position-from, width)+width, width)
	}
	return position
}

// stretched plays at one speed while moving through the sample at another
// (WSOLA). Two overlapping grains read at the note's pitch; every grainHop
// frames the older one is replaced by a grain near the cursor, moved by up to
// grainSearch so its waveform lines up with what is already sounding.
func (v *sampleVoice) stretched() stereo {
	if v.grainTime >= grainHop {
		v.grainTime = 0
		v.grains[0] = v.grains[1]
		v.grains[1] = v.align(v.grains[0], v.cursor)
	}
	mix := float32(.5 - .5*math.Cos(math.Pi*float64(v.grainTime)/grainHop))
	a, b := v.raw(v.wrapped(v.grains[0])), v.raw(v.wrapped(v.grains[1]))
	v.grains[0] += v.speed
	v.grains[1] += v.speed
	v.grainTime++
	return stereo{a[0] + (b[0]-a[0])*mix, a[1] + (b[1]-a[1])*mix}
}

// align returns the position near target whose waveform best matches the one
// playing from current: a coarse search, then a fine one around the winner.
func (v *sampleVoice) align(current, target float64) float64 {
	const points, stride = 48, 10 // compare 480 output frames, 11 ms
	var want [points]float32
	for i := range want {
		want[i] = v.frame(int(v.wrapped(current + float64(i*stride)*v.speed)))[0]
	}
	score := func(shift int) float64 {
		dot, power := 0., 1e-9
		for i := range want {
			x := v.frame(int(v.wrapped(target + float64(shift) + float64(i*stride)*v.speed)))[0]
			dot += float64(want[i] * x)
			power += float64(x * x)
		}
		return dot * math.Abs(dot) / power
	}
	best, bestScore := 0, score(0)
	try := func(from, to, by int) {
		for shift := from; shift <= to; shift += by {
			at := target + float64(shift)
			if at < float64(v.start) || at >= float64(v.end) {
				continue
			}
			if s := score(shift); s > bestScore {
				best, bestScore = shift, s
			}
		}
	}
	try(-grainSearch, grainSearch, 9)
	centre := best
	try(centre-8, centre+8, 1)
	return target + float64(best)
}

// chop is a freeze made by a vocal's turn rather than a held pad; see vocal.go.
func (v *sampleVoice) chop(on bool) {
	if on == v.chopped {
		return
	}
	v.chopped = on
	if v.hold == HoldFreeze {
		return
	}
	if v.samplePlaying || v.frozen {
		v.letGo()
		v.smooth = true
	}
	v.frozen = false
}

// freeze loops a sixteenth note from where the voice was when the gesture
// began. The note carries on silently underneath and returns on release.
func (v *sampleVoice) freeze(under stereo) stereo {
	if !v.frozen {
		if !v.samplePlaying {
			return under
		}
		v.frozen = true
		v.freezeSize = max(64, math.Abs(v.speed)*SampleRate*15/max(40, v.bpm))
		v.freezeFrom = max(0, min(v.cursor, float64(v.sample.Frames())-v.freezeSize))
		v.freezeAt = 0
	}
	out := v.raw(v.freezeFrom + v.freezeAt)
	speed := math.Abs(v.speed)
	edge := min(v.freezeAt, v.freezeSize-v.freezeAt) / (sliceFade * speed)
	gain := float32(min(1, edge) * v.level * float64(v.gain))
	if v.freezeAt += speed; v.freezeAt >= v.freezeSize {
		v.freezeAt -= v.freezeSize
	}
	return stereo{out[0] * gain, out[1] * gain}
}

// filter is a state-variable low-pass or high-pass, faded in from nothing
// around the knob's centre. Coefficients follow the smoothed knob every 16
// frames.
func (v *sampleVoice) filter(in stereo) stereo {
	if v.filterClock--; v.filterClock < 0 {
		v.filterClock = 15
		if v.filterNow += (v.filterTarget - v.filterNow) * .05; math.Abs(v.filterTarget-v.filterNow) < 1e-4 {
			v.filterNow = v.filterTarget
		}
		if v.filterNow == 0 {
			v.svfLow, v.svfBand, v.filterWet = [2]float64{}, [2]float64{}, 0
			return in
		}
		hz := 20 * math.Exp2(9*v.filterNow)
		if v.filterNow < 0 {
			hz = 19000 * math.Exp2(9*v.filterNow)
		}
		g := math.Tan(math.Pi * hz / SampleRate)
		v.svfK = 2 - 1.9*max(0, min(1, v.resonance))
		v.svfA1 = 1 / (1 + g*(g+v.svfK))
		v.svfA2 = g * v.svfA1
		v.svfA3 = g * v.svfA2
		v.filterWet = float32(min(1, math.Abs(v.filterNow)*20))
	}
	for ch := range in {
		x := float64(in[ch])
		high := x - v.svfLow[ch]
		band := v.svfA1*v.svfBand[ch] + v.svfA2*high
		low := v.svfLow[ch] + v.svfA2*v.svfBand[ch] + v.svfA3*high
		v.svfBand[ch], v.svfLow[ch] = 2*band-v.svfBand[ch], 2*low-v.svfLow[ch]
		if math.Abs(v.svfBand[ch])+math.Abs(v.svfLow[ch]) < 1e-12 {
			v.svfBand[ch], v.svfLow[ch] = 0, 0 // no denormals in the tail
		}
		wet := low
		if v.filterNow > 0 {
			wet = x - v.svfK*band - low
		}
		in[ch] += (float32(wet) - in[ch]) * v.filterWet
	}
	return in
}

// chance is a repeatable random number in [0, 1), so exports match.
func (v *sampleVoice) chance() float64 {
	if v.random == 0 {
		v.random = 0x9e3779b9
	}
	v.random ^= v.random << 13
	v.random ^= v.random >> 17
	v.random ^= v.random << 5
	return float64(v.random) / (1 << 32)
}

func (v *sampleVoice) sampleLevel() float64 {
	level := math.Pow(10, v.gainDB/20)
	if v.normalize {
		level *= v.sample.NormalizationGain()
	}
	return level
}
func (v *sampleVoice) parameter(id string, value float64) {
	switch id {
	case "pitch":
		v.pitch = value
	case "gain_db":
		v.gainDB = value
	case "normalize":
		v.normalize = value >= .5
	case "fade_in":
		v.fadeIn = value
	case "fade_out":
		v.fadeOut = value
	case "slice_shift":
		v.shift = value
	case "scramble":
		v.scramble = value
	case "offset":
		v.offset = value
	case "repeats":
		v.repeats = value
	case "decay":
		v.decayCoef = 0
		if value < 1 {
			v.decayCoef = fadeCoefficient(SampleDecay(value))
		}
	case "release":
		v.releaseCoef = 0
		if value > 0 {
			v.releaseCoef = fadeCoefficient(value / 1000)
		}
	case "filter":
		v.filterTarget = value
	case "resonance":
		v.resonance = value
	case "loop_start":
		v.loopStart = value
	case "loop_fade":
		v.loopFade = value
	case "sync", "beats", "bend":
		field := &v.sync
		if id == "beats" {
			field = &v.beats
		} else if id == "bend" {
			field = &v.bend
		}
		if *field != value {
			*field = value
			v.retune()
		}
	}
	if id == "gain_db" || id == "normalize" {
		v.targetLevel = v.sampleLevel()
	}
}

// SampleDecay is the sampler's Decay in seconds: 20 ms to 4 s, on a curve
// with room for short hits. The top of the knob is no decay at all.
func SampleDecay(value float64) float64 { return .02 * math.Pow(200, value) }

// fadeCoefficient is the per-frame gain that falls 60 dB in the given time.
func fadeCoefficient(seconds float64) float64 { return math.Exp(-6.908 / (seconds * SampleRate)) }

func (v *sampleVoice) fadeEnvelope(cursor float64) float64 {
	if v.sample == nil {
		return 1
	}
	fromStart, toEnd := cursor-float64(v.start), float64(v.end-1)-cursor
	if v.speed < 0 {
		fromStart, toEnd = toEnd, fromStart
	}
	envelope := 1.
	width := float64(v.end - v.start - 1)
	if v.fadeIn > 0 {
		frames := min(width, v.fadeIn*float64(v.sample.rate)/1000)
		if frames <= 0 {
			return 0
		}
		envelope = min(envelope, fromStart/frames)
	}
	if v.fadeOut > 0 {
		frames := min(width, v.fadeOut*float64(v.sample.rate)/1000)
		if frames <= 0 {
			return 0
		}
		envelope = min(envelope, toEnd/frames)
	}
	return max(0, min(1, envelope))
}
