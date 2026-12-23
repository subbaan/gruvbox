package groove

import (
	"encoding/binary"
	"math"
	"sync/atomic"
	"time"

	"github.com/ebitengine/oto/v3"
	"github.com/subbaan/gruvbox/dsp"
	"github.com/subbaan/gruvbox/synth"
	"github.com/subbaan/gruvbox/synth/drums"
)

const SampleRate = 44100
const BlockSize = 256
const SourceBufferFrames = SampleRate / 10 // 100 ms: cover device periods and scheduler jitter
const positionHistorySize = 256

// monoVoice is a mono synth voice driven by notes: the Dual synth and the
// SH-101. Every method is real-time safe.
type monoVoice interface {
	SetParameter(id string, value float64)
	NoteOn(note int, accent, slide bool, velocity float64)
	NoteOff()
	Reset()
	Process(output []float32)
	LFOs() [2]*dsp.LFO
	SetModulation(index, target int, enabled bool, depth float64)
}

// voice is owned exclusively by Render. Control code may retain its pointer,
// but only reads the published atomic playback position.
type voice struct {
	sampleLFOs       [2]*dsp.LFO
	routes           [2]trackRoute
	routed           bool
	controlFrame     uint8
	gateRemaining    int
	kind             Kind
	acid             *synth.TB303
	mono             monoVoice // Dual synth or SH-101
	drum             drums.DrumVoice
	buffer           [1]float32
	phase            float64
	tick             uint64
	position         atomic.Int32
	velocity         float32
	acidGate         float64 // 303 gate as a fraction of the note's length; 1 rings
	positionHistory  [positionHistorySize]atomic.Uint64
	positionSequence atomic.Uint64
	sampleVoice
}
type playTrack struct {
	resolution          int
	performancePattern  Pattern
	track               Track
	voice               *voice
	left, right         float32
	baseLeft, baseRight float32
	level               float64 // fader and trim, before panning
	soloMuted           bool
	channel             int // of the ride's, or 0
	effects             []preparedEffect
	vocal               *vocalRest // nil unless the track is tagged as a vocal
}
type playback struct {
	atBeat       uint64 // zero for a normal block-boundary edit
	jam          *jamSource
	ride         *Ride
	project      Project
	tracks       []playTrack // Audio-owned current bank.
	live         []playTrack
	banks        [PatternCount][]playTrack
	liveRevision uint64
	vocals       []*vocalRest
}

// Player prepares immutable projects and voices outside the callback. Atomic
// publication adopts the newest prepared state only at the next audio block.
type Player struct {
	conductor                                                 conductor
	ride                                                      *Ride // control thread only
	decks                                                     decks // audio thread only
	bus                                                       *liveBus
	set                                                       atomic.Pointer[setRing] // while a set is recorded
	grabbing                                                  *grabRing               // audio thread only; nil offline
	grabNext, grabDone                                        atomic.Pointer[grabRing]
	readAhead                                                 atomic.Int64 // bytes to keep queued; see SetLatency
	grabbed                                                   []float32    // control thread only: what TakeGrab has read so far
	roll                                                      atomic.Pointer[jamRoll]
	performanceGeneration                                     atomic.Uint64
	performancePending                                        atomic.Pointer[performanceTake]
	performanceVisible                                        atomic.Pointer[performanceTake]
	performanceLast                                           atomic.Pointer[performanceTake]
	performance                                               *performanceTake
	renderPattern, requestedPattern                           int
	barPhase                                                  float64
	playingSong                                               bool
	sectionMutes                                              map[string]bool
	sectionIndex, sectionBars                                 int
	songMode                                                  atomic.Bool
	currentPattern, queuedPattern, currentSection, currentBar atomic.Int32
	patternLaunch                                             atomic.Uint64
	auditionRequest                                           atomic.Pointer[sampleAudition]
	auditionPlaying                                           atomic.Bool
	voxRequest, voxPlaying                                    atomic.Pointer[Vox]
	voxNext                                                   *Vox
	vox                                                       voxPlayer
	audition                                                  *sampleAudition
	pending                                                   atomic.Pointer[playback]
	playing                                                   atomic.Bool
	restart                                                   atomic.Bool
	active                                                    *playback
	prepared                                                  *playback // control thread only; read project/revision, never tracks
	liveControls                                              bool      // audio thread only
	wasPlaying                                                bool
	cache                                                     map[string]*voice // control thread only
	fxCache                                                   map[effectKey]*effectVoice
	vocals                                                    map[string]*vocalRest // control thread only
	plainVocals                                               bool                  // offline: vocals take no rests
	random                                                    uint32
	output                                                    [BlockSize * 2]float32
	bytes                                                     [BlockSize * 4]byte
	offset                                                    int
	device                                                    *oto.Player
	renderedFrames                                            uint64 // audio thread only
	barsPlayed                                                uint64 // audio thread only; since Play
	phraseStart                                               uint64 // audio thread only; barsPlayed when every voice last began its pattern
	barClock                                                  atomic.Uint64
	readBytes                                                 atomic.Uint64
	master                                                    masterBus // audio thread only
}

func NewPlayer() *Player {
	p := &Player{cache: map[string]*voice{}, fxCache: map[effectKey]*effectVoice{}, random: 1, offset: BlockSize * 4, master: newMasterBus()}
	p.queuedPattern.Store(-1)
	p.currentSection.Store(-1)
	p.currentBar.Store(1)
	return p
}

// newOfflinePlayer is for renders that are measured, looped or arranged
// afterwards, where a tagged vocal plays every time.
func newOfflinePlayer() *Player {
	p := NewPlayer()
	p.plainVocals = true
	return p
}
func (p *Player) Publish(project Project) { p.PublishAtBar(project, 0) }

// PublishAtBar prepares a Jam edit on the control thread. A subsequent
// edit includes this one, so keep its deadline until Render takes it.
func (p *Player) PublishAtBar(project Project, bar uint64) {
	p.PublishAtBeat(project, bar*4)
}
func (p *Player) PublishAtBeat(project Project, beat uint64) {
	if next := p.pending.Load(); beat == 0 && next != nil && p.Playing() && !p.restart.Load() {
		beat = next.atBeat
	}
	state := &playback{atBeat: beat, project: project.Clone(), liveRevision: 1}
	state.jam, state.ride = prepareJamSource(state.project), p.ride
	if previous := p.prepared; previous != nil {
		state.liveRevision = previous.liveRevision
		changed := project.Pattern != previous.project.Pattern || len(project.Tracks) != len(previous.project.Tracks)
		if !changed {
			for i, track := range project.Tracks {
				if !sameLiveControls(track, previous.project.Tracks[i]) {
					changed = true
					break
				}
			}
		}
		if changed {
			state.liveRevision++
		}
	}
	nextCache := make(map[string]*voice, len(project.Tracks))
	nextFX := map[effectKey]*effectVoice{}
	nextVocals := map[string]*vocalRest{}
	for _, t := range state.project.Tracks {
		v := p.cache[t.ID]
		if v == nil || v.kind != t.Kind {
			v = &voice{kind: t.Kind}
			v.position.Store(-1)
			switch t.Kind {
			case Sampler:
				v.sampleLFOs = [2]*dsp.LFO{dsp.NewLFO(SampleRate), dsp.NewLFO(SampleRate)}
			case Acid:
				v.acid = synth.NewTB303(SampleRate, BlockSize)
			case Dual:
				v.mono = synth.NewDualSynth(SampleRate)
			case SH101:
				v.mono = synth.NewSH101(SampleRate)
			case Kick:
				v.drum = drums.NewKickDrum(SampleRate)
			case Snare:
				v.drum = drums.NewSnareDrum(SampleRate)
			case ClosedHat:
				v.drum = drums.NewHiHatClosed(SampleRate)
			case OpenHat:
				v.drum = drums.NewHiHatOpen(SampleRate)
			case Clap:
				v.drum = drums.NewClapDrum(SampleRate)
			case Rimshot:
				v.drum = drums.NewRimshotDrum(SampleRate)
			case Tom:
				v.drum = drums.NewTomDrum(SampleRate)
			case Crash:
				v.drum = drums.NewCrashDrum(SampleRate)
			}
		}
		nextCache[t.ID] = v
	}
	prepare := func(slot int, stored bool) []playTrack {
		tracks := make([]playTrack, len(state.project.Tracks))
		solo := false
		for i, track := range state.project.Tracks {
			if stored {
				track = withTrackState(track, track.Patterns[slot].State)
			}
			level := track.mixLevel() * .45
			tracks[i] = playTrack{track: track, channel: state.ride.channel(track), voice: nextCache[track.ID], level: level, baseLeft: float32(level * math.Sqrt((1-track.Pan)/2)), baseRight: float32(level * math.Sqrt((1+track.Pan)/2))}
			solo = solo || track.Solo
		}
		for i := range tracks {
			t := &tracks[i]
			t.soloMuted = solo && !t.track.Solo
			if IsVocal(t.track) {
				r := nextVocals[t.track.ID]
				if r == nil {
					if r = p.vocals[t.track.ID]; r == nil {
						r = newVocalRest()
					}
					nextVocals[t.track.ID] = r
					state.vocals = append(state.vocals, r)
				}
				t.vocal = r
			}
			t.effects = make([]preparedEffect, len(t.track.Effects))
			for n, effect := range t.track.Effects {
				key := effectKey{t.track.ID, effect.ID}
				v := nextFX[key]
				if v == nil {
					v = p.fxCache[key]
				}
				if v == nil || v.kind != effect.Kind {
					v = newEffectVoice(effect.Kind)
				}
				nextFX[key] = v
				t.effects[n] = preparedEffect{config: effect, state: v}
			}
		}
		return tracks
	}
	state.live = prepare(project.Pattern, false)
	// A slot's bank differs from the plain tracks only where a track stores
	// state in it; slots without any share one prepared bank.
	var plain []playTrack
	for slot := 0; slot < PatternCount; slot++ {
		stored := false
		for _, t := range state.project.Tracks {
			stored = stored || t.Patterns[slot].State != nil
		}
		if stored {
			state.banks[slot] = prepare(slot, true)
			continue
		}
		if plain == nil {
			plain = prepare(slot, true)
		}
		state.banks[slot] = plain
	}
	state.tracks = state.live
	p.fxCache, p.cache, p.vocals, p.prepared = nextFX, nextCache, nextVocals, state
	p.pending.Store(state)
}
func (p *Player) Position(id string) int {
	if v := p.cache[id]; v != nil {
		if p.device != nil {
			if !p.Playing() {
				return -1
			}
			return v.positionAt(p.audibleFrame())
		}
		return int(v.position.Load())
	}
	return -1
}
func (p *Player) Playing() bool { return p.playing.Load() }
func (p *Player) SetPlaying(playing bool) {
	if !playing {
		p.CancelConductor()
		p.conductor.visible.Store(nil)
		p.HoldEffect(Dry)
		p.CancelPerformance()
		p.performanceVisible.Store(nil)
		p.restart.Store(true)
	}
	p.playing.Store(playing)
}
func (p *Player) Open() error {
	ctx, ready, err := oto.NewContext(&oto.NewContextOptions{SampleRate: SampleRate, ChannelCount: 2, Format: oto.FormatSignedInt16LE, BufferSize: 20 * time.Millisecond})
	if err != nil {
		return err
	}
	<-ready
	p.device = ctx.NewPlayer(p)
	// Source buffering must cover hardware request sizes. Animation follows the
	// consumed sample timeline separately, rather than starving audio for visuals.
	p.device.SetBufferSize(SourceBufferFrames * 2 * 2) // stereo signed int16
	p.device.Play()
	return nil
}
func (p *Player) Close() {
	if p.device != nil {
		p.device.Close()
	}
}

func (v *voice) reset() {
	v.gateRemaining = 0
	v.phase, v.tick = 0, 0
	v.position.Store(-1)
	v.samplePlaying = false
	v.last, v.fall, v.repeatLeft, v.frozen, v.chopped = stereo{}, stereo{}, 0, false, false
	v.live.held, v.live.waiting, v.live.tapped, v.live.guard = false, false, false, 0
	v.live.read.Store(v.live.write.Load())
	for _, lfo := range v.lfos() {
		if lfo != nil {
			lfo.Reset()
		}
	}
	if v.acid != nil {
		v.acid.Reset()
	}
	if v.mono != nil {
		v.mono.Reset()
	}
	if v.drum != nil {
		v.drum.Reset()
	}
}
func (v *voice) setParameter(id string, value float64) {
	if v.mono != nil {
		v.mono.SetParameter(id, value)
		return
	}
	if v.kind == Sampler {
		v.sampleVoice.parameter(id, value)
		return
	}
	f := float32(value)
	if v.acid != nil {
		switch id {
		case "cutoff":
			v.acid.SetCutoff(f)
		case "resonance":
			v.acid.SetResonance(f)
		case "env":
			v.acid.SetEnvMod(f)
		case "decay":
			v.acid.SetDecay(f)
		case "accent":
			v.acid.SetAccent(f)
		case "slide":
			v.acid.SetSlideTime(f)
		case "tune":
			v.acid.SetTune(int(value))
		case "sub":
			v.acid.SetSubLevel(f)
		case "pulse":
			v.acid.SetPulseWidth(f)
		case "drive":
			v.acid.SetDrive(f)
		case "sweep":
			v.acid.SetAccentSweep(f)
		case "gate":
			v.acidGate = value
		case "blend":
			v.acid.SetBlend(f)
		case "noise":
			v.acid.SetNoise(f)
		case "filter_mode":
			v.acid.SetFilterMode(int(value + .5))
		case "square":
			if value >= .5 {
				v.acid.SetWaveform(synth.WaveformSquare)
			} else {
				v.acid.SetWaveform(synth.WaveformSaw)
			}
		}
		return
	}
	switch d := v.drum.(type) {
	case *drums.KickDrum:
		switch id {
		case "decay":
			d.SetDecay(f)
		case "drive":
			d.SetDrive(f)
		case "tune":
			d.SetTune(f)
		case "click":
			d.SetClickAmount(f)
		case "pitch_decay":
			d.SetPitchDecay(f)
		}
	case *drums.SnareDrum:
		switch id {
		case "snap":
			d.SetSnap(f)
		case "tone":
			d.SetToneMix(f)
		case "decay":
			d.SetNoiseDecay(f)
		case "tune":
			d.SetTune(f)
		case "tone_decay":
			d.SetToneDecay(f)
		}
	case *drums.ClapDrum:
		switch id {
		case "tune":
			d.SetTune(f)
		case "decay":
			d.SetDecay(f)
		case "tone":
			d.SetTone(f)
		case "drive":
			d.SetDrive(f)
		}
	case *drums.RimshotDrum:
		switch id {
		case "pitch":
			d.SetPitch(f)
		case "decay":
			d.SetDecay(f)
		case "tone":
			d.SetTone(f)
		case "snap":
			d.SetSnap(f)
		}
	case *drums.TomDrum:
		switch id {
		case "pitch":
			d.SetPitch(f)
		case "tune":
			d.SetTune(f)
		case "decay":
			d.SetDecay(f)
		case "pitch_decay":
			d.SetPitchDecay(f)
		case "tone":
			d.SetTone(f)
		case "attack":
			d.SetAttack(f)
		}
	case *drums.CrashDrum:
		switch id {
		case "decay":
			d.SetDecay(f)
		case "tone":
			d.SetTone(f)
		case "metallic":
			d.SetMetallic(f)
		}
	case *drums.HiHat:
		switch id {
		case "decay":
			d.SetDecay(f)
		case "tone":
			d.SetTone(f)
		case "noise":
			d.SetNoiseMix(f)
		}
	}
}

// Render performs no I/O, locking or heap allocation. It is also usable offline
// for timing, DSP and concurrency tests without opening an audio device.
// Render fills output with the next block: the track mix through the master
// bus (make-up gain and limiter), delayed by masterLatency frames.
func (p *Player) Render(output []float32) {
	p.renderMix(output)
	if p.bus != nil && p.wasPlaying && p.active != nil {
		bpm := p.active.project.BPM
		p.bus.process(output, bpm, p.bar()-float64(len(output)/2)*bpm/(240*SampleRate))
	}
	if p.active != nil { // after the bus, so that a line can speak into a touch's silence
		bpm := p.active.project.BPM
		p.renderVox(output, bpm, p.bar()-float64(len(output)/2)*bpm/(240*SampleRate), p.wasPlaying)
	}
	if p.grabbing != nil {
		if p.wasPlaying && p.active != nil {
			p.grabbing.record(output, p.active.project.BPM, p.barPhase)
		}
		if next := p.grabNext.Swap(nil); next != nil {
			next.bpm, next.joined = p.grabbing.bpm, true
			next.since = p.grabbing.since
			p.grabDone.Store(p.grabbing)
			p.grabbing = next
		}
	}
	p.master.process(output)
	if p.bus != nil && p.wasPlaying {
		p.bus.measure(output)
	}
	if set := p.set.Load(); set != nil {
		set.record(output, p.wasPlaying)
	}
}

func (p *Player) adoptPlayback(next *playback, restart bool) {
	reset := restart || p.active == nil
	p.remapSong(next.project)
	previous := p.active
	p.active = next
	if !reset {
		p.adoptTrackBank(previous)
	}
	p.adoptTransport(reset)
	p.configureTracks(reset, reset)
	if !reset && p.wasPlaying {
		p.joinVoices(previous)
	}
	p.decks.adopt(next.ride, p.bar())
}

// bar is the transport's position in bars since Play.
func (p *Player) bar() float64 { return float64(p.barsPlayed) + p.barPhase/4 }

// joinVoices puts tracks that were just added in step with the others, which
// have been playing since phraseStart. The step under way is left out.
func (p *Player) joinVoices(previous *playback) {
	for i := range p.active.tracks {
		t := &p.active.tracks[i]
		known := false
		for j := range previous.live {
			known = known || previous.live[j].voice == t.voice
		}
		if known {
			continue
		}
		resolution, swing := float64(p.performancePattern(t).Resolution), p.active.project.Swing
		stepFrames := SampleRate * 240 / p.active.project.BPM / resolution
		steps := (float64(p.barsPlayed-p.phraseStart)*4 + p.barPhase) * resolution / 4
		pair := math.Floor((steps*stepFrames + 1.5) / (2 * stepFrames)) // swing moves every other step
		into := max(0, steps-2*pair)
		switch {
		case into*stepFrames < 1.5: // now, give or take the frame a beat can be late
			t.voice.tick, t.voice.phase = uint64(2*pair), 0
		case into < 1+swing:
			t.voice.tick, t.voice.phase = uint64(2*pair)+1, (1+swing-into)*stepFrames
		default:
			t.voice.tick, t.voice.phase = uint64(2*pair)+2, (2-into)*stepFrames
		}
	}
}

// renderMix sums the tracks and any audition before the master bus.
func (p *Player) renderMix(output []float32) {
	p.renderTracks(output, nil)
}

func (p *Player) renderTracks(output []float32, stems []stemBlock) {
	firstFrame := p.renderedFrames
	p.renderedFrames += uint64(len(output) / 2)
	restart := p.restart.Swap(false)
	if restart && p.bus != nil {
		p.bus.reset()
	}
	next := p.pending.Load()
	if next != nil && (restart || !p.wasPlaying || !p.Playing() || next.atBeat <= p.barsPlayed*4+uint64(max(0, p.barPhase+1e-10))) && p.pending.CompareAndSwap(next, nil) {
		p.adoptPlayback(next, restart)
	} else if restart && p.active != nil {
		p.beginTransport(false)
		for i := range p.active.tracks {
			p.active.tracks[i].reset()
		}
	}
	clear(output)
	playing := p.playing.Load()
	if p.active == nil {
		p.renderAudition(output)
		return
	}
	if !playing {
		p.CancelPerformance()
		p.performance = nil
		p.performanceVisible.Store(nil)
		if p.wasPlaying {
			for i := range p.active.tracks {
				p.active.tracks[i].reset()
			}
		}
		p.wasPlaying = false
		p.renderAudition(output)
		return
	}
	if !p.wasPlaying {
		p.beginTransport(p.songMode.Load())
	}
	if !p.wasPlaying || restart {
		p.jamDownbeat(true)
		if p.grabbing != nil {
			p.grabbing.restart()
		}
	}
	p.wasPlaying = true
	for i := range p.active.tracks {
		if v := p.active.tracks[i].voice; v.kind == Sampler {
			v.beginLive()
		}
	}
	project := &p.active.project
	// Check the atomic queue at beat edges, including edges inside a block.
	edge := int(p.barPhase) + 1
	if p.barPhase >= 4-1e-10 {
		edge = 4
	}
	for frame := 0; frame < len(output)/2; frame++ {
		if p.barPhase >= float64(edge)-1e-10 {
			if next := p.pending.Load(); next != nil && next.atBeat > 0 && next.atBeat <= p.barsPlayed*4+uint64(edge) && p.pending.CompareAndSwap(next, nil) {
				p.adoptPlayback(next, false)
				project = &p.active.project
			}
			if edge == 4 {
				p.barPhase -= 4
				p.advanceBar()
				edge = 1
			} else {
				edge++
			}
		}
		for i := range p.active.tracks {
			t := &p.active.tracks[i]
			v := t.voice
			pattern := p.performancePattern(t)
			if v.kind == Sampler && (v.live.held || v.live.waiting || v.live.guard > 0) {
				p.playPads(t, project)
			}
			if v.phase <= 0 {
				v.gateRemaining--
				for _, lfo := range v.lfos() {
					if lfo != nil {
						lfo.StepTrigger()
					}
				}
				index := int(v.tick % uint64(len(pattern.Steps)))
				step := &pattern.Steps[index]
				var altered Step
				if f := p.conductor.frame; f != nil && !t.track.Hold {
					altered = f.step(t.track.Kind, *step, int(v.tick), pattern.Resolution)
					step = &altered
				}
				v.position.Store(int32(index))
				v.recordPatternPosition(firstFrame+uint64(frame), index, p.renderPattern)
				for id, value := range t.track.Parameters {
					v.parameter(id, p.conductor.parameter(t, id, value))
				}
				t.resolution = pattern.Resolution
				t.effectParameters(project.BPM)
				for _, f := range t.effects {
					for _, lfo := range f.state.lfos {
						lfo.StepTrigger()
					}
				}
				for id, value := range step.Locks {
					t.parameter(id, value, project.BPM)
				}
				p.random = p.random*1664525 + 1013904223
				probability := float64(p.random) / float64(math.MaxUint32)
				loop := v.tick / uint64(len(pattern.Steps))
				if v.kind == Sampler {
					v.setTempo(project.BPM)
					v.stepFrames = SampleRate * 240 / project.BPM / float64(pattern.Resolution)
				}
				due := t.vocal == nil || t.vocal.step(p, t, pattern, index)
				if v.kind == Sampler && v.live.busy() {
					// A pad has the track; its pattern comes back afterwards.
				} else if due && step.Active && probability < step.Probability && (step.Every <= 1 || loop%uint64(step.Every) == 0) {
					for _, f := range t.effects {
						for _, lfo := range f.state.lfos {
							lfo.Trigger()
						}
					}
					v.gateRemaining = step.GateSteps()
					v.velocity = float32(step.Velocity)
					for _, lfo := range v.lfos() {
						if lfo != nil {
							lfo.Trigger()
						}
					}
					if v.acid != nil {
						v.acid.NoteOnFor(step.Note, step.Accent, step.Slide, acidGateSamples(v.acidGate, project.BPM, pattern, index))
					} else if v.mono != nil {
						v.mono.NoteOn(step.Note, step.Accent, step.Slide, step.Velocity)
					} else if v.drum != nil {
						velocity := v.velocity
						if step.Accent {
							velocity = min(1, velocity*1.25)
						}
						if tom, ok := v.drum.(*drums.TomDrum); ok {
							tom.SetNote(step.Note)
						}
						v.drum.Trigger(velocity)
					} else if v.kind == Sampler {
						v.live.tapped = false
						v.sampleVoice.trigger(t.track, *step)
					}
				} else if v.acid != nil && v.gateRemaining <= 0 {
					v.acid.NoteOff()
				} else if v.mono != nil && v.gateRemaining <= 0 {
					v.mono.NoteOff()
				} else if mode := t.track.Parameters["mode"]; v.kind == Sampler && (mode == 1 || mode == 3 || v.live.tapped) && v.gateRemaining <= 0 {
					v.noteOff()
				}
				duration := float64(SampleRate) * 60 / project.BPM * 4 / float64(pattern.Resolution)
				if v.tick%2 == 0 {
					duration *= 1 + project.Swing
				} else {
					duration *= 1 - project.Swing
				}
				v.phase += duration
				v.tick++
			}
			v.phase--
			left, right := t.renderSample()
			if stems != nil {
				stems[i][frame*2], stems[i][frame*2+1] = left, right
			}
			if t.channel != 0 && p.decks.ride != nil {
				p.decks.sums[t.channel][0] += left
				p.decks.sums[t.channel][1] += right
				continue
			}
			output[frame*2] += left
			output[frame*2+1] += right
		}
		if p.decks.ride != nil {
			both := p.decks.mix(p.bar())
			output[frame*2] += both[0]
			output[frame*2+1] += both[1]
		}
		p.barPhase += project.BPM / (60 * SampleRate)
	}
	for i := range p.active.tracks {
		if v := p.active.tracks[i].voice; v.kind == Sampler {
			v.endLive(firstFrame)
		}
	}
	p.barClock.Store(p.barsPlayed<<16 | uint64(min(65535, p.barPhase/4*65536)))
	p.renderAudition(output)
}
func (p *Player) Read(out []byte) (int, error) {
	// Keep the source reservoir large, but refill it in DSP-sized pieces. Oto
	// accepts short reads and keeps filling; this avoids 100 ms render bursts and
	// lets live parameter snapshots be adopted between blocks. Reading nothing
	// makes it ask again in a millisecond.
	if p.device != nil && p.farEnough(p.device.BufferedSize()) {
		return 0, nil
	}
	out = out[:min(len(out), len(p.bytes))]
	for n := 0; n < len(out); {
		if p.offset >= len(p.bytes) {
			p.Render(p.output[:])
			for i, sample := range p.output {
				binary.LittleEndian.PutUint16(p.bytes[i*2:], uint16(int16(sample*32767)))
			}
			p.offset = 0
		}
		count := copy(out[n:], p.bytes[p.offset:])
		n += count
		p.offset += count
	}
	p.readBytes.Add(uint64(len(out)))
	return len(out), nil
}

// acidGateSamples is how long a 303 note sounds before its quick release:
// Gate × its length in steps. A note that slides into the next step is held,
// as is every note when Gate is 1 (0 means ring).
func acidGateSamples(gate, bpm float64, pattern *Pattern, index int) int {
	if gate >= 1 || gate <= 0 {
		return 0
	}
	next := pattern.Steps[(index+1)%len(pattern.Steps)]
	step := pattern.Steps[index]
	if next.Active && next.Slide && step.GateSteps() <= 1 {
		return 0
	}
	stepSamples := float64(SampleRate) * 60 / bpm * 4 / float64(pattern.Resolution)
	return max(1, int(gate*stepSamples*float64(step.GateSteps())))
}
