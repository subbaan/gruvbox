package groove

import (
	"math/rand/v2"
	"slices"
)

// Vocal hooks (alpha.91): now and then a line is heard at three places and not
// one, to tie together what is on both sides of a mix. It is teased, said and
// called back, each time as a Vox of its own:
//
//   - VoxTease: its first word or so, chopped, three times and further away
//   - VoxBridge: all of it from far off, then in front, up to a downbeat
//   - VoxArrive: the same without the first time, if there is no room
//   - VoxCallback: its last word or two, echoing
//
// Of a line with several sentences, one is the hook, always the same one.

// Hook reports whether a shape is a piece of a hook.
func (s VoxShape) Hook() bool { return s >= VoxTease && s <= VoxCallback }

// How says what is done to a line, for the status line and the track list.
func (v *Vox) How() string {
	how := VoxEffectNames[v.Effect]
	switch v.Shape {
	case VoxTease:
		return "hook, teased"
	case VoxBridge, VoxArrive:
		return "hook · " + how
	case VoxCallback:
		return "hook, called back · " + how
	}
	return how
}

const voxHookSeconds = 2. // a hook is best about this long

// voxHookSentence is the sentence that is nearest to a good length.
func voxHookSentence(sentences [][]float32) []float32 {
	off := func(s []float32) int { return max(len(s)-voxHookSeconds*SampleRate, voxHookSeconds*SampleRate-len(s)) }
	return slices.MinFunc(sentences, func(a, b []float32) int { return off(a) - off(b) })
}

// voxHookParts lays out one piece of a hook. The words take some frames, and
// where they are nearest comes start frames after the first part.
func voxHookParts(voice []float32, shape VoxShape, effect VoxEffect, beat int) (parts []voxPart, words, start int) {
	switch shape {
	case VoxTease:
		first := voxOpening(voice)
		// Every beat and a half, against the four of the drums.
		step := beat * 3 / 2
		step *= (len(first) + step - 1) / step
		return []voxPart{{voice: first, effect: VoxRadio, level: -2},
			{voice: first, at: step, effect: VoxRadio, level: -4},
			{voice: first, at: step * 2, effect: VoxFar, level: -5, throw: true}}, step*2 + len(first), 0
	case VoxBridge:
		away := beat * 4 * voxAnswer
		away *= (len(voice)+beat-1)/away + 1
		return []voxPart{{voice: voice, effect: VoxFar, level: -5, swell: true},
			{voice: voice, at: away, effect: effect, swell: true, throw: true}}, len(voice), away
	}
	last := voxEnding(voice)
	return []voxPart{{voice: last, effect: effect, level: -3, swell: true, throw: true}}, len(last), 0
}

// voxOpening is the first word or so: up to a gap if there is one, or else a
// piece cut short, as from a sampler.
func voxOpening(voice []float32) []float32 {
	const hop = SampleRate / 100
	quiet := 0
	for i := SampleRate / 5; i+hop <= min(len(voice), SampleRate*7/10); i += hop {
		if voxLoud(voice[i:i+hop]) > .03 {
			quiet = 0
		} else if quiet++; quiet == 4 {
			return voxTrim(voice, 0, i-3*hop)
		}
	}
	first := slices.Clone(voice[:min(len(voice), SampleRate*9/20)])
	const fade = SampleRate / 40
	for i := range min(fade, len(first)) {
		first[len(first)-1-i] *= float32(i) / fade
	}
	return first
}

// PickHookEffect chooses an effect for a piece of a hook, never the last one. The
// line itself stays at its own speed and clear, so that it is known again.
func PickHookEffect(r *rand.Rand, shape VoxShape, last VoxEffect) VoxEffect {
	options := []VoxEffect{VoxClose, VoxDub, VoxRadio, VoxRise}
	switch shape {
	case VoxTease:
		return VoxRadio
	case VoxCallback:
		options = []VoxEffect{VoxDub, VoxFar}
	}
	options = slices.DeleteFunc(options, func(e VoxEffect) bool { return e == last })
	return options[r.IntN(len(options))]
}
