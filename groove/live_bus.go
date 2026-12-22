package groove

import (
	"math"
	"sync/atomic"
)

// LiveEffect acts on the whole performance before the master limiter.
// The transport keeps running under every gesture.
type LiveEffect uint32

const (
	Dry LiveEffect = iota
	Stutter
	BeatRepeat
	EchoThrow
	FilterSweep
	TapeStop
)

type stereo [2]float32

const historyFrames = SampleRate * 2
const fadeFrames = SampleRate / 200

// Only the request and meter cross threads. The delay lines are allocated
// when the desktop player is created, never in Render or during export.
type liveBus struct {
	request                     atomic.Uint32
	meter                       atomic.Uint32
	history, echo               [historyFrames]stereo
	loop                        [SampleRate]stereo // longest slice is half a beat at 40 BPM
	write, valid                int
	mode                        LiveEffect
	fade, elapsed, length       int
	filter                      stereo
	echoPos, echoAge, echoDelay int
	peak                        float32
}

// EnableLiveBus is called before opening the audio device.
// It also starts recording for grabs (sample_live.go).
func (p *Player) EnableLiveBus() { p.bus, p.grabbing = &liveBus{}, newGrabRing() }
func (p *Player) HoldEffect(fx LiveEffect) {
	if p.bus != nil && fx <= TapeStop {
		p.bus.request.Store(uint32(fx))
	}
}
func (p *Player) LivePeak() float32 {
	if p.bus == nil {
		return 0
	}
	return math.Float32frombits(p.bus.meter.Load())
}

func (b *liveBus) reset() {
	b.mode = Dry
	b.fade, b.valid, b.write, b.echoAge, b.echoDelay = 0, 0, 0, 0, 0
	b.peak = 0
	b.meter.Store(0)
}

func (b *liveBus) begin(mode LiveEffect, beat int) {
	b.mode, b.elapsed = mode, 0
	switch mode {
	case Stutter:
		b.length = max(1, beat/8)
	case BeatRepeat:
		b.length = beat / 2
	case TapeStop:
		b.length = SampleRate * 3 / 4
	case EchoThrow:
		if b.echoDelay == 0 {
			b.echoDelay = beat * 3 / 4
			b.echoAge, b.echoPos = 0, 0
		}
	case FilterSweep:
		b.filter = stereo{}
	}
}

func (b *liveBus) back(frames int) stereo {
	if frames > b.valid {
		return stereo{}
	}
	return b.history[(b.write+historyFrames-frames)%historyFrames]
}

func (b *liveBus) process(out []float32, bpm float64) {
	want := LiveEffect(b.request.Load())
	beat := int(60*SampleRate/bpm + .5)
	for i := 0; i+1 < len(out); i += 2 {
		if b.mode != want && b.fade == 0 {
			b.begin(want, beat)
		}
		if b.mode != want {
			b.fade--
		} else if b.mode != Dry && b.fade < fadeFrames {
			b.fade++
		}
		mix := float32(b.fade) / fadeFrames
		dry := stereo{out[i], out[i+1]}
		wet := dry

		switch b.mode {
		case Stutter, BeatRepeat:
			if b.valid >= b.length {
				phase := b.elapsed % b.length
				// Copy the first pass one sample at a time. Keep recording the
				// dry signal underneath so a second gesture hears the current beat.
				if b.elapsed < b.length {
					b.loop[phase] = b.back(b.length)
				}
				wet = b.loop[phase]
				// Fade both ends of each slice to suppress clicks at the seam.
				gain := float32(min(phase, b.length-1-phase, fadeFrames)) / fadeFrames
				wet[0] *= gain
				wet[1] *= gain
			} else {
				b.elapsed = -1
				b.fade = 0
			}
		case FilterSweep:
			t := float32(min(b.elapsed, SampleRate/2)) / (SampleRate / 2)
			coefficient := .024 + .82*(1-t)*(1-t)*(1-t)
			for ch := range wet {
				b.filter[ch] += coefficient * (dry[ch] - b.filter[ch])
				wet[ch] = b.filter[ch]
			}
		case TapeStop:
			if b.elapsed >= b.length {
				wet = stereo{}
			} else {
				// Integrate a linearly slowing read head. Interpolate the two
				// surrounding samples as it falls behind the write head.
				lag := float64(b.elapsed) * float64(b.elapsed) / (2 * float64(b.length))
				n := int(lag)
				a, c := b.back(n+1), b.back(n+2)
				for ch := range wet {
					wet[ch] = (a[ch] + float32(lag-float64(n))*(c[ch]-a[ch])) * float32(min(fadeFrames, b.length-b.elapsed)) / fadeFrames
				}
			}
		}
		b.history[b.write] = dry
		b.write = (b.write + 1) % historyFrames
		b.valid = min(b.valid+1, historyFrames)
		for ch := range dry {
			out[i+ch] = (1-mix)*dry[ch] + mix*wet[ch]
		}
		if b.echoDelay > 0 {
			send := float32(0)
			if b.mode == EchoThrow {
				send = mix
				b.echoAge = 0
			} else {
				b.echoAge++
			}
			tail := stereo{}
			if b.echoPos >= b.echoDelay {
				tail = b.echo[b.echoPos%b.echoDelay]
			}
			var next stereo
			for ch := range tail {
				next[ch] = send*dry[ch] + tail[1-ch]*.54
				out[i+ch] += tail[ch] * .58
			}
			b.echo[b.echoPos%b.echoDelay] = next
			b.echoPos++
			if b.echoAge > 16*b.echoDelay {
				b.echoDelay = 0
			}
		}
		if b.mode != Dry {
			b.elapsed++
		}
	}
}

func (b *liveBus) measure(out []float32) {
	peak := b.peak * float32(math.Exp(-float64(len(out))/(2*SampleRate*.28)))
	for _, v := range out {
		peak = max(peak, v, -v)
	}
	b.peak = peak
	b.meter.Store(math.Float32bits(peak))
}
