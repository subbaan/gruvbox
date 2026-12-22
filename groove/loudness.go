package groove

import (
	"math"
	"runtime"
	"sync"
)

// Loudness matching: how loud a part sounds, measured offline, so a change of
// sound can keep the part where it sits in the mix.

// loudnessWindow is 400 ms, the "momentary" window of ITU-R BS.1770 (LUFS).
const loudnessWindow = SampleRate * 4 / 10

// silentLoudness is what a part that makes no sound measures.
const silentLoudness = -120.

// kFilter is one channel of BS.1770's K-weighting: a high shelf for the way
// the head lifts treble, then a high-pass, since deep bass sounds quieter
// than its level suggests.
type kFilter struct{ shelf, high biquad }

type biquad struct{ b0, b1, b2, a1, a2, z1, z2 float64 }

func (q *biquad) next(x float64) float64 {
	y := q.b0*x + q.z1
	q.z1 = q.b1*x - q.a1*y + q.z2
	q.z2 = q.b2*x - q.a2*y
	return y
}

// newKFilter works the standard's filters out for SampleRate (its published
// coefficients are for 48 kHz).
func newKFilter() kFilter {
	const shelfQ, highQ = 0.7071752369554196, 0.5003270373238773
	k := math.Tan(math.Pi * 1681.974450955533 / SampleRate)
	vh := math.Pow(10, 3.999843853973347/20)
	vb := math.Pow(vh, 0.4996667741545416)
	a0 := 1 + k/shelfQ + k*k
	shelf := biquad{b0: (vh + vb*k/shelfQ + k*k) / a0, b1: 2 * (k*k - vh) / a0, b2: (vh - vb*k/shelfQ + k*k) / a0,
		a1: 2 * (k*k - 1) / a0, a2: (1 - k/shelfQ + k*k) / a0}
	k = math.Tan(math.Pi * 38.13547087602444 / SampleRate)
	a0 = 1 + k/highQ + k*k
	high := biquad{b0: 1, b1: -2, b2: 1, a1: 2 * (k*k - 1) / a0, a2: (1 - k/highQ + k*k) / a0}
	return kFilter{shelf, high}
}

func (f *kFilter) next(x float64) float64 { return f.high.next(f.shelf.next(x)) }

// loudestMoment is the highest momentary loudness of interleaved stereo, in
// LUFS, taken every 100 ms.
func loudestMoment(audio []float32) float64 {
	const hop = loudnessWindow / 4
	blocks := make([]float64, len(audio)/2/hop+1)
	meter := func(channel int, gain float64) {
		f := newKFilter()
		for i := channel; i < len(audio); i += 2 {
			v := f.next(float64(audio[i]))
			blocks[i/2/hop] += v * v * gain
		}
	}
	mono := true
	for i := 0; mono && i+1 < len(audio); i += 2 {
		mono = audio[i] == audio[i+1]
	}
	if mono { // most parts are: filter them once
		meter(0, 2)
	} else {
		meter(0, 1)
		meter(1, 1)
	}
	loudest := 0.
	for i := range blocks {
		sum := 0.
		for _, b := range blocks[max(0, i-3) : i+1] {
			sum += b
		}
		loudest = max(loudest, sum/loudnessWindow)
	}
	if loudest <= 0 {
		return silentLoudness
	}
	return max(silentLoudness, -.691+10*math.Log10(loudest))
}

// maxTrim bounds Track.Trim in dB. The built-in sounds of one instrument are
// up to 16 dB apart.
const maxTrim = 18.

// mixLevel is the track's gain before panning: its fader and trim.
func (t Track) mixLevel() float64 {
	if t.Trim == 0 {
		return t.Level
	}
	return t.Level * math.Pow(10, t.Trim/20)
}

// partLoudness is how loud a track's part in slot gets at its own level, in
// LUFS before the master bus: the bar numbered bar (or, if that is silent, the
// first with a note), rendered alone with its effects and every hit played. A
// part with no notes is judged on plain hits. It runs on the control thread.
func partLoudness(p *Project, t *Track, slot, bar int) float64 {
	pattern := t.Patterns[slot]
	size := pattern.Resolution
	first := -1
	for i, s := range pattern.Steps {
		if s.Active && (first < 0 || i/size == bar) {
			first = i / size
		}
	}
	if first < 0 {
		return hitLoudness(p, t, slot)
	}
	steps := append([]Step(nil), pattern.Steps[first*size:min(len(pattern.Steps), (first+1)*size)]...)
	return stepsLoudness(p, t, steps, size, float64(len(steps))*240/p.BPM/float64(size))
}

// hitLoudness judges a track on one hit, the hardest in slot, which takes a
// fifth of the time and is enough to compare two sounds playing the same part.
func hitLoudness(p *Project, t *Track, slot int) float64 {
	hit := DefaultStep()
	for _, s := range t.Patterns[slot].Steps {
		if s.Active && (!hit.Active || s.Accent && !hit.Accent || s.Accent == hit.Accent && s.Velocity > hit.Velocity) {
			hit = s
		}
	}
	hit.Active = true
	rest := DefaultStep()
	return stepsLoudness(p, t, []Step{hit, rest, rest, rest}, 4, float64(loudnessWindow)/SampleRate)
}

func stepsLoudness(p *Project, t *Track, steps []Step, resolution int, seconds float64) float64 {
	if t.Level == 0 {
		return silentLoudness
	}
	for i := range steps {
		steps[i].Probability, steps[i].Every = 1, 1
	}
	probe := NewTrack(t.Kind, 0)
	probe.Parameters, probe.LFOs, probe.Sample = t.Parameters, t.LFOs, t.Sample
	probe.Effects, probe.EffectsBypassed = t.Effects, t.EffectsBypassed
	probe.Level, probe.Trim = t.Level, t.Trim
	probe.Patterns[0] = Pattern{Steps: steps, Resolution: resolution}
	player := newOfflinePlayer()
	player.Publish(Project{FormatVersion: FormatVersion, BPM: p.BPM, Swing: p.Swing, Key: p.Key, Tracks: []Track{probe}})
	player.SetPlaying(true)
	audio := make([]float32, int(seconds*SampleRate)*2)
	for done := 0; done < len(audio); done += BlockSize * 2 {
		player.renderTracks(audio[done:min(len(audio), done+BlockSize*2)], nil)
	}
	return loudestMoment(audio)
}

// soundLoudness is the quicker measure for comparing sounds: one hit of a
// drum, the first bar with a note of a synth or sampler, whose sound depends
// on the line.
func soundLoudness(p *Project, t *Track, slot int) float64 {
	if t.Kind.synthPart() || t.Kind == Sampler {
		return partLoudness(p, t, slot, 0)
	}
	return hitLoudness(p, t, slot)
}

// matchLoudness trims a track whose sound changed so it is as loud as it was
// (a soundLoudness). The fader stays where it is.
func matchLoudness(p *Project, t *Track, slot int, was float64) {
	t.Trim = 0
	trimBy(t, was, soundLoudness(p, t, slot))
}

// trimBy moves the trim to bring a track from one loudness to another.
func trimBy(t *Track, want, now float64) {
	if want > silentLoudness && now > silentLoudness {
		t.Trim = math.Round(max(-maxTrim, min(maxTrim, t.Trim+want-now))*10) / 10
	}
}

// mixPlaces is where each part of a generated groove sits, in LUFS before the
// master bus, measured by partLoudness at the level its style gives it. They
// are the middle of what the styles' own recipes make (160 grooves, alpha.73),
// except for toms, which used to come out as loud as the kick. Dual and SH-101
// parts go by role.
var mixPlaces = map[Kind]float64{Kick: -27.5, Snare: -40, Clap: -40, ClosedHat: -47, OpenHat: -41, Rimshot: -38, Tom: -36, Crash: -38}

var rolePlaces = map[string]float64{"lead": -33, "bass": -33, "second": -35, "melody": -36, "pad": -38, "layer": -38, "counter": -39, "stab": -41, "arp": -41, "sequence": -41}

const (
	mixRoomDB  = 3.  // how far from its place a part may sit, so grooves still differ
	kickRoomDB = 1.5 // everything else is heard against the kick
	maxLiftDB  = 10. // a very short or dark sound is quiet by nature
)

// Balance trims newly generated parts that came out much louder or quieter
// than such a part usually is. It leaves faders alone and works from the level
// a style gives the part, so a fader you moved still counts. Tracks that chosen
// rejects, samplers and synths with no notes yet stay as they are.
func Balance(p *Project, chosen func(Track) bool) {
	var wait sync.WaitGroup
	// Half the processors, as this can run while a groove plays.
	slots := make(chan struct{}, max(1, runtime.GOMAXPROCS(0)/2))
	for i := range p.Tracks {
		t := &p.Tracks[i]
		place, ok := mixPlaces[t.Kind]
		if t.Kind.synthPart() {
			place, ok = rolePlaces[t.Role]
			ok = ok && hasNotes(t.Patterns[p.Pattern])
		}
		if !ok || !chosen(*t) {
			continue
		}
		wait.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wait.Done() }()
			room := mixRoomDB
			if t.Kind == Kick {
				room = kickRoomDB
			}
			probe := *t
			probe.Level, probe.Trim = styleLevel(p.Style, *t), 0
			now := partLoudness(p, &probe, p.Pattern, 0)
			t.Trim = 0
			if want := max(place-room, min(place+room, now)); want != now {
				trimBy(t, min(want, now+maxLiftDB), now)
			}
		}()
	}
	wait.Wait()
}

// styleLevel is the fader level a new groove gives a part.
func styleLevel(name string, t Track) float64 {
	if style, ok := StyleNamed(name); ok {
		if x, ok := style.extra(t.Kind); ok {
			return x.level
		}
	}
	if t.Kind == Dual || t.Kind == SH101 {
		for _, recipe := range []partRecipe{dualCounter, dualStab, dualPad, dualLayer, dualMelody, sh101Arp, sh101Sequence} {
			if recipe.role == t.Role && recipe.level > 0 {
				return recipe.level
			}
		}
	}
	return .7
}
