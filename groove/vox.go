package groove

import (
	"fmt"
	"math"
	"math/rand/v2"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/subbaan/gruvbox/effects"
)

// Vocal drops (alpha.84): now and then a spoken line over the whole mix. They
// belong to no track, so a mix into another groove does not cut them off. The
// line and its effect are rendered beforehand; Render only adds the result to
// the output, from an exact beat.

type VoxEffect int

const (
	VoxClose VoxEffect = iota // nearly as recorded
	VoxDub                    // a tape echo in time
	VoxRadio                  // thin and driven
	VoxDeep                   // slower and lower
	VoxFar                    // mostly reverb
	VoxChop                   // its first sound repeated, a beat ahead of it
	VoxRise                   // a swell that runs into its first sound
)

var VoxEffectNames = []string{"close", "dub echo", "radio", "deep", "far away", "chopped", "swell"}

// VoxShape is how a line comes and goes (alpha.87). One that is heard once and
// is gone seems to come from nowhere; one that returns belongs to the music.
type VoxShape int

const (
	VoxOnce     VoxShape = iota
	VoxRecede            // two answers follow it, each fainter and further away
	VoxApproach          // it is heard twice from far off first, for a Drop
	VoxVerse             // a line with pauses: each sentence begins on a downbeat
	VoxTease             // the pieces of a hook: see vox_hook.go
	VoxBridge
	VoxArrive
	VoxCallback
)

const (
	voxLongest = 30.  // seconds; anything longer is no spoken line
	voxTail    = 5.   // seconds that an echo or reverb may ring on
	voxRelease = 1764 // frames in which one is let go: 40 ms
	voxLowCut  = 130  // Hz, to leave the lows to the kick and bass
	voxPause   = .35  // seconds of quiet that part two sentences
	voxAnswer  = 2    // bars between a line and its answer
)

// VoxLevels are in LU against the loudest moment of the groove. The user found
// -8 right and -4 a bit loud.
var VoxLevels = []float64{-12, -8, -5}
var VoxLevelNames = []string{"soft", "medium", "loud"}

// Vox is a line ready to play. It is never changed: At makes a copy.
type Vox struct {
	Line   string
	Effect VoxEffect
	Shape  VoxShape
	Start  float64 // bar clock of its first word, where it is nearest
	Lead   float64 // bars of it that come before that
	Voice  float64 // bars that its words take, without answers
	Bars   float64 // from Start until it has rung out
	audio  []float32
	lead   int // frames
}

func (v *Vox) At(bar float64) *Vox {
	next := *v
	next.Start = bar
	return &next
}

// NewVox renders a line with an effect and a shape, in time with a tempo and at
// a loudness in LUFS before the master bus. A line with pauses is always a verse.
func NewVox(line string, s *Sample, effect VoxEffect, shape VoxShape, bpm, loudness float64) (*Vox, error) {
	if s == nil || s.Frames() == 0 || bpm <= 0 {
		return nil, fmt.Errorf("no vocal")
	}
	if seconds := float64(s.Frames()) / float64(s.rate); seconds > voxLongest {
		return nil, fmt.Errorf("%.0f seconds is too long for a vocal drop", seconds)
	}
	speed := 1.
	if effect == VoxDeep {
		speed = .8 // nearly four semitones
	}
	voice := voxVoice(s, speed)
	if len(voice) == 0 {
		return nil, fmt.Errorf("it is silent")
	}
	beat := int(60*SampleRate/bpm + .5)
	bar := beat * 4
	sentences := voxSentences(voice)
	if shape.Hook() {
		voice = voxHookSentence(sentences)
	} else if len(sentences) > 1 {
		shape = VoxVerse
	} else if shape == VoxVerse {
		shape = VoxOnce
	}

	var parts []voxPart
	words, start := len(voice), 0 // frames of the words, and where they begin
	// Answers keep their place in the bar, so they are whole bars away, and at
	// least a beat after the words.
	away := bar * voxAnswer * ((words+beat-1)/(bar*voxAnswer) + 1)
	switch shape {
	case VoxVerse:
		at := 0
		for i, sentence := range sentences {
			parts = append(parts, voxPart{voice: sentence, at: at, effect: effect, swell: i == 0, throw: i == len(sentences)-1})
			words = at + len(sentence)
			at = (words + beat/2 + bar - 1) / bar * bar
		}
	case VoxRecede:
		last := voxEnding(voice)
		parts = []voxPart{{voice: voice, effect: effect, swell: true},
			{voice: voice, at: away, effect: VoxFar, level: -4},
			// The ending goes where it was in the whole line.
			{voice: last, at: 2*away + len(voice) - len(last), effect: VoxFar, level: -8, throw: true}}
	case VoxApproach:
		start = 2 * away
		parts = []voxPart{{voice: voice, effect: VoxFar, level: -8, swell: true},
			{voice: voice, at: away, effect: VoxFar, level: -4},
			{voice: voice, at: start, effect: effect, swell: true, throw: true}}
	case VoxTease, VoxBridge, VoxCallback:
		parts, words, start = voxHookParts(voice, shape, effect, beat)
	default:
		parts = []voxPart{{voice: voice, effect: effect, swell: true, throw: true}}
	}

	lead, end := 0, 0
	for i := range parts {
		p := &parts[i]
		p.render(beat)
		loud := loudestMoment(p.audio)
		if loud <= silentLoudness {
			return nil, fmt.Errorf("it is silent")
		}
		p.gain = float32(math.Pow(10, (loudness+p.level-loud)/20))
		lead = max(lead, p.lead-p.at)
		end = max(end, p.at-p.lead+len(p.audio)/2)
	}
	audio := make([]float32, (lead+end)*2)
	peak := float32(0)
	for _, p := range parts {
		from := (lead + p.at - p.lead) * 2
		for i, x := range p.audio {
			audio[from+i] += x * p.gain
			peak = max(peak, audio[from+i], -audio[from+i])
		}
	}
	if peak > .9 {
		for i := range audio {
			audio[i] *= .9 / peak
		}
	}
	lead += start
	bars := func(frames int) float64 { return float64(frames) / float64(bar) }
	return &Vox{Line: line, Effect: effect, Shape: shape, Lead: bars(lead), Voice: bars(words), Bars: bars(len(audio)/2 - lead), audio: audio, lead: lead}, nil
}

// voxSentences parts a voice at its pauses. It leaves out the pauses.
func voxSentences(voice []float32) (sentences [][]float32) {
	const hop = SampleRate / 100
	least := int(voxPause * 100)
	from, quiet := 0, 0
	for i := 0; i+hop <= len(voice); i += hop {
		if voxLoud(voice[i:i+hop]) > .02 {
			if quiet >= least && i-from > (quiet+20)*hop { // 200 ms of words at least
				end := i - quiet*hop
				sentences = append(sentences, voxTrim(voice, from, end))
				from = i
			}
			quiet = 0
		} else {
			quiet++
		}
	}
	return append(sentences, voxTrim(voice, from, len(voice)))
}

// voxTrim cuts a piece with 10 ms on both sides, faded.
func voxTrim(voice []float32, from, to int) []float32 {
	const margin = SampleRate / 100
	piece := slices.Clone(voice[max(0, from-margin):min(len(voice), to+margin)])
	for i := range min(margin, len(piece)/2) {
		piece[i] *= float32(i) / margin
		piece[len(piece)-1-i] *= float32(i) / margin
	}
	return piece
}

// voxEnding is the last word or two, if a gap shows where they begin, or else
// all of it.
func voxEnding(voice []float32) []float32 {
	const hop = SampleRate / 100
	quiet := 0
	for i := len(voice) - SampleRate/4; i > max(len(voice)*3/10, len(voice)-SampleRate); i -= hop {
		if voxLoud(voice[i:i+hop]) > .03 {
			quiet = 0
		} else if quiet++; quiet == 4 {
			return voxTrim(voice, i+4*hop, len(voice))
		}
	}
	return voice
}

func voxLoud(x []float32) float64 {
	sum := 0.
	for _, v := range x {
		sum += float64(v) * float64(v)
	}
	return math.Sqrt(sum / float64(len(x)))
}

// voxPart is one time that a voice is heard.
type voxPart struct {
	voice        []float32
	at           int // frames from the first part's first word to this one's
	effect       VoxEffect
	level        float64 // LU against the line's own
	swell, throw bool    // something runs into it, or echoes on after it

	audio []float32 // interleaved stereo
	lead  int       // frames of it before the first word
	gain  float32
}

// render makes the audio. Render mixes the parts, so an effect may do anything.
func (p *voxPart) render(beat int) {
	voice, effect := p.voice, p.effect
	lead := 0
	switch {
	case effect == VoxChop:
		lead = beat
	case effect == VoxRise || p.swell:
		lead = beat * 2
	}
	frames := lead + len(voice) + int(voxTail*SampleRate)
	left, right := make([]float32, frames), make([]float32, frames)
	put := func(gain float32) {
		for i, x := range voice {
			left[lead+i] += x * gain
			right[lead+i] += x * gain
		}
	}
	// send feeds a buffer to an effect for each side and adds what comes out.
	send := func(in []float32, gain float32, sides [2]voxUnit) {
		for ch, out := range [][]float32{left, right} {
			wet := slices.Clone(in)
			sides[ch].Process(wet)
			for i, x := range wet {
				out[i] += x * gain
			}
		}
	}
	// swell is the reverb of the opening, turned round: it grows into the word.
	swell := func(gain float32) {
		opening := make([]float32, lead)
		n := min(len(voice), lead/3)
		for i := range n {
			opening[i] = voice[n-1-i] * min(1, float32(i)/220)
		}
		for ch, room := range voxRooms(2.5, lead) {
			wet := slices.Clone(opening)
			room.Process(wet)
			slices.Reverse(wet)
			out := [][]float32{left, right}[ch]
			for i, x := range wet {
				t := float32(i) / float32(lead)
				out[i] += x * gain * t * t
			}
		}
	}
	dry := make([]float32, frames)
	copy(dry[lead:], voice)
	switch effect {
	case VoxClose:
		put(1)
		send(dry, .16, voxEchoes(beat, .3, .5))
		send(dry, .3, voxRooms(.7, frames))
	case VoxDub:
		put(1)
		send(dry, .6, voxEchoes(beat, .58, .35))
		send(dry, .25, voxRooms(1.2, frames))
	case VoxRadio:
		voice = slices.Clone(voice)
		voxRadio(voice)
		copy(dry[lead:], voice)
		put(1)
		send(dry, .22, voxEchoes(beat/2, .25, .6))
	case VoxDeep:
		put(1)
		send(dry, .55, voxRooms(2, frames))
		send(dry, .2, voxEchoes(beat, .4, .2))
	case VoxFar:
		put(.35)
		send(dry, 1.6, voxRooms(3.5, frames))
	case VoxChop:
		slice := beat / 4
		for n := range 4 {
			for i := range min(slice, len(voice)) {
				edge := min(1, float32(min(i, slice-1-i))/220) // 5 ms
				x := voice[i] * edge * (.4 + .15*float32(n))
				pan := .25 * float32(1-n%2*2)
				left[n*slice+i] += x * (1 - pan)
				right[n*slice+i] += x * (1 + pan)
			}
		}
		put(1)
		send(dry, .35, voxEchoes(beat, .45, .5))
	case VoxRise:
		swell(2)
		put(1)
		send(dry, .5, voxRooms(1.8, frames))
	}
	if p.swell && effect != VoxChop && effect != VoxRise {
		swell(.8)
	}
	if p.throw && effect != VoxDub { // as a DJ throws the last word into a delay
		last := make([]float32, frames)
		n := min(len(voice), SampleRate*6/10)
		for i, x := range voice[len(voice)-n:] {
			last[lead+len(voice)-n+i] = x * min(1, float32(i)/2205)
		}
		send(last, .4, voxEchoes(beat, .62, .35))
	}
	audio := make([]float32, frames*2)
	for i := range frames {
		gain := min(1, float32(frames-1-i)/SampleRate)
		audio[i*2], audio[i*2+1] = left[i]*gain, right[i]*gain
	}
	// The ring of a short line is not worth keeping when it cannot be heard.
	end := len(audio)
	for end > (lead+len(voice))*2 && max(audio[end-1], -audio[end-1], audio[end-2], -audio[end-2]) < .0005 {
		end -= 2
	}
	p.audio, p.lead = audio[:end], lead
}

type voxUnit interface{ Process([]float32) }

// voxVoice is a sample as mono at SampleRate, without silence at either end or
// lows, and with a peak of 1.
func voxVoice(s *Sample, speed float64) []float32 {
	mono := make([]float32, s.Frames())
	peak := float32(0)
	for i := range mono {
		for ch := range s.channels {
			mono[i] += s.data[i*s.channels+ch] / float32(s.channels)
		}
		peak = max(peak, mono[i], -mono[i])
	}
	if peak < .0001 {
		return nil
	}
	quiet := func(x float32) bool { return max(x, -x) < peak*.02 }
	from, to := 0, len(mono)
	for from < to && quiet(mono[from]) {
		from++
	}
	for to > from && quiet(mono[to-1]) {
		to--
	}
	margin := s.rate / 100 // 10 ms, so that no breath or consonant is clipped
	mono = mono[max(0, from-margin):min(len(mono), to+margin)]
	step := speed * float64(s.rate) / SampleRate
	at := func(i int) float32 { return mono[max(0, min(len(mono)-1, i))] }
	out := make([]float32, int(float64(len(mono))/step))
	var cut cutFilter
	cut.tune(voxLowCut, true)
	cut.mix = 1
	loudest := float32(0)
	for i := range out {
		position := float64(i) * step
		n := int(position)
		t := float32(position - float64(n))
		a, b, c, d := at(n-1), at(n), at(n+1), at(n+2)
		x := b + .5*t*(c-a+t*(2*a-5*b+4*c-d+t*(3*(b-c)+d-a))) // Catmull-Rom
		out[i] = cut.process(stereo{x}, true)[0] * min(1, float32(i)/88, float32(len(out)-1-i)/441)
		loudest = max(loudest, out[i], -out[i])
	}
	if loudest == 0 {
		return nil
	}
	for i := range out {
		out[i] /= loudest
	}
	return out
}

// voxRadio leaves the middle of the voice and drives it.
func voxRadio(voice []float32) {
	var low, low2, high cutFilter
	for f, hz := range map[*cutFilter]float64{&low: 450, &low2: 450, &high: 2800} {
		f.tune(hz, true)
		f.mix = 1
	}
	for i, x := range voice {
		y := high.process(low2.process(low.process(stereo{x}, true), true), false)[0]
		voice[i] = float32(math.Tanh(float64(y) * 5))
	}
}

// voxEchoes are a dotted eighth on the left and a quarter on the right.
func voxEchoes(beat int, feedback, tone float32) (sides [2]voxUnit) {
	for ch, beats := range []float32{.75, 1} {
		e := effects.NewTapeEcho(SampleRate, 2)
		e.SetDelayTime(float32(beat) * beats / SampleRate)
		e.SetFeedback(feedback)
		e.SetTone(tone)
		e.SetWow(.25)
		sides[ch] = e
	}
	return
}

// voxRoom is a reverb of a darkened voice. The reverb's own damping would
// shorten its tail and not darken it.
type voxRoom struct {
	*effects.Reverb
	dark cutFilter
}

func (r *voxRoom) Process(buffer []float32) {
	for i, x := range buffer {
		buffer[i] = r.dark.process(stereo{x}, false)[0]
	}
	r.Reverb.Process(buffer)
}

// voxRooms are two reverbs that differ enough to sound wide. They ring for a
// number of seconds.
func voxRooms(seconds float64, frames int) (sides [2]voxUnit) {
	const loop = 1367. / 44100 // of the comb filters, on average
	feedback := math.Pow(10, -3*loop/seconds)
	for ch := range sides {
		r := &voxRoom{Reverb: effects.NewReverb(SampleRate*(1+.023*float32(ch)), frames)}
		r.SetRoomSize(float32((feedback - .84) / .14))
		r.SetDamping(float32(max(0, 2*(1-feedback/.84)))) // for less than its smallest room
		r.dark.tune(4200, true)
		r.dark.mix = 1
		sides[ch] = r
	}
	return
}

// GrooveLoudness is what vocals are measured against. Grooves are usually from
// -26 to -21 LUFS; the limits are for one that is nearly silent or far too loud.
func GrooveLoudness(p Project) float64 { return max(-34, min(-14, grooveLoudness(p))) }

// PickVoxEffect chooses an effect for a line of some seconds, never the last.
func PickVoxEffect(r *rand.Rand, last VoxEffect, seconds float64) VoxEffect {
	options := []VoxEffect{}
	for effect, weight := range []int{1, 3, 2, 2, 2, 2, 2} {
		e := VoxEffect(effect)
		if e == last || e == VoxDeep && seconds > 3 && seconds < 5 || e == VoxChop && seconds > 2 { // over 5 is a verse, in sentences
			continue
		}
		for range weight {
			options = append(options, e)
		}
	}
	return options[r.IntN(len(options))]
}

var voxTake = regexp.MustCompile(`([ _.-]+(\d+|[a-z]|take\d*|slow|fast|v\d+))+$`)

// VoxLine is what a file says, going by its name, so that other takes of a
// line are known to be the same: "vox_film_none-of-us_cold-woman_slow_7132.wav"
// and "none of us 2.wav" are both "none of us".
func VoxLine(file string) string {
	name := strings.ToLower(strings.TrimSuffix(filepath.Base(file), filepath.Ext(file)))
	if parts := strings.Split(name, "_"); len(parts) >= 5 && VocalByName(parts[0]) {
		name = parts[2]
	} else if short := voxTake.ReplaceAllString(name, ""); short != "" {
		name = short
	}
	return strings.Join(strings.FieldsFunc(name, func(r rune) bool { return r == '-' || r == '_' || r == ' ' }), " ")
}

// PickVox chooses a file from one of several pools, such as folders. Each pool
// gets an equal turn, however many files it has. A line does not come back until
// half of the others in its pool have been heard. PickVox returns the recent
// lines with the new one added.
func PickVox(r *rand.Rand, pools [][]string, recent []string) (file string, heard []string) {
	pools = slices.DeleteFunc(slices.Clone(pools), func(files []string) bool { return len(files) == 0 })
	if len(pools) == 0 {
		return "", recent
	}
	takes, lines := map[string][]string{}, []string{}
	for _, f := range pools[r.IntN(len(pools))] {
		line := VoxLine(f)
		if takes[line] == nil {
			lines = append(lines, line)
		}
		takes[line] = append(takes[line], f)
	}
	fresh := slices.Clone(lines)
	for i := len(recent) - 1; i >= 0 && len(fresh) > max(1, len(lines)/2); i-- {
		if n := slices.Index(fresh, recent[i]); n >= 0 {
			fresh = slices.Delete(fresh, n, n+1)
		}
	}
	line := fresh[r.IntN(len(fresh))]
	return takes[line][r.IntN(len(takes[line]))], append(slices.Clone(recent[max(0, len(recent)-voxRemember):]), line)
}

const voxRemember = 500 // lines

// VoxGap is how many bars to leave between two lines: 64 to 128, or two to
// four minutes, divided by the pace.
func VoxGap(r *rand.Rand, pace int) float64 {
	return float64(max(1, (8+r.IntN(9))/clampPace(pace)) * GesturePhrase)
}

// voxPlayer belongs to Render.
type voxPlayer struct {
	now, last voxHead
}
type voxHead struct {
	vox  *Vox
	pos  int
	fade int // frames of its release left, or -1
}

// SetVox hands over the next line, in place of any that has not begun. One
// that is playing is let go when the next begins. Nil lets go of both.
func (p *Player) SetVox(v *Vox) {
	if v == nil {
		v = &Vox{}
	}
	p.voxRequest.Store(v)
}

// renderVox adds the lines to a block that begins at a bar.
func (p *Player) renderVox(out []float32, bpm, bar float64, playing bool) {
	if v := p.voxRequest.Swap(nil); v != nil {
		p.voxNext = v
		if len(v.audio) == 0 {
			p.voxNext = nil
			p.vox.now.release()
		}
	}
	if !playing {
		p.voxNext = nil
		p.vox.now.release()
	}
	if v := p.voxNext; v != nil {
		first := int(math.Round((v.Start-bar)*240*SampleRate/bpm)) - v.lead
		if first < len(out)/2 {
			p.voxNext = nil
			p.vox.now.release()
			p.vox.last, p.vox.now = p.vox.now, voxHead{vox: v, pos: -max(0, first), fade: -1}
		}
	}
	p.vox.last.add(out)
	p.vox.now.add(out)
	p.voxPlaying.Store(p.vox.now.vox)
}
func (h *voxHead) release() {
	if h.vox != nil && h.fade < 0 {
		h.fade = voxRelease
	}
}
func (h *voxHead) add(out []float32) {
	if h.vox == nil {
		return
	}
	audio := h.vox.audio
	for i := 0; i+1 < len(out); i += 2 {
		if h.pos*2 >= len(audio) || h.fade == 0 {
			h.vox = nil
			return
		}
		if h.pos >= 0 {
			gain := float32(1)
			if h.fade > 0 {
				gain = float32(h.fade) / voxRelease
			}
			out[i] += audio[h.pos*2] * gain
			out[i+1] += audio[h.pos*2+1] * gain
		}
		if h.fade > 0 {
			h.fade--
		}
		h.pos++
	}
}

// Speaking is the line that can be heard, or nil.
func (p *Player) Speaking() *Vox { return p.voxPlaying.Load() }
