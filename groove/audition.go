package groove

import (
	"fmt"
	"math"
)

type sampleAudition struct {
	voice       sampleVoice
	left, right float32
}

// Audition prepares a private one-shot voice on the control thread. It neither
// advances the sequencer nor changes its voices, effects or project history.
func (p *Player) Audition(track Track) error { return p.auditionNote(track, SliceRoot, false) }

// AuditionPad previews one note of a sampler track, as its pads would play it.
func (p *Player) AuditionPad(track Track, note int) error { return p.auditionNote(track, note, true) }

func (p *Player) auditionNote(track Track, note int, sliced bool) error {
	if track.Kind != Sampler || track.Sample == nil {
		return fmt.Errorf("load a sample to audition")
	}
	t := track
	t.Parameters = make(map[string]float64, len(track.Parameters))
	for id, value := range track.Parameters {
		t.Parameters[id] = value
	}
	t.Parameters["mode"], t.Parameters["scramble"] = 0, 0
	if !sliced {
		t.Parameters["slicing"], t.Parameters["offset"], t.Parameters["repeats"] = SlicingOff, 0, 1
	}
	a := &sampleAudition{voice: sampleVoice{sample: t.Sample}}
	for id, value := range t.Parameters {
		a.voice.parameter(id, value)
	}
	if p.prepared != nil {
		a.voice.setTempo(p.prepared.project.BPM)
		a.voice.stepFrames = SampleRate * 15 / p.prepared.project.BPM
	}
	step := DefaultStep()
	step.Note, step.Velocity = note, 1
	a.voice.trigger(t, step)
	a.left = float32(.35 * t.mixLevel() * math.Sqrt((1-t.Pan)/2))
	a.right = float32(.35 * t.mixLevel() * math.Sqrt((1+t.Pan)/2))
	p.auditionRequest.Store(a)
	return nil
}
func (p *Player) StopAudition()     { p.auditionRequest.Store(&sampleAudition{}) }
func (p *Player) Auditioning() bool { return p.auditionPlaying.Load() }
func (p *Player) renderAudition(output []float32) {
	if a := p.auditionRequest.Swap(nil); a != nil {
		p.audition = a
	}
	a := p.audition
	if a == nil {
		return
	}
	for i := 0; i < len(output)/2; i++ {
		left, right := a.voice.next()
		output[i*2] += left * a.left
		output[i*2+1] += right * a.right
	}
	p.auditionPlaying.Store(a.voice.samplePlaying)
}
