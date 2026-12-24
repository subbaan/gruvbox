package groove

import "sync/atomic"

// Conductor levels run from 0 to 100. Energy and Density are neutral at 50.
type ConductorLevels [4]float64

const (
	Energy = iota
	Density
	Tension
	Evolution
)

type ConductorCue string

const (
	Strip  ConductorCue = "Strip"
	Build  ConductorCue = "Build"
	Rise   ConductorCue = "Rise"
	Drop   ConductorCue = "Drop"
	Break  ConductorCue = "Break"
	Manual ConductorCue = "Manual"
)

func NeutralLevels() ConductorLevels { return ConductorLevels{50, 50, 0, 0} }

type ConductorFrame struct {
	Cue       ConductorCue
	Levels    ConductorLevels
	Bar, Bars int
	Waiting   bool
}

// ConductorLongest is how many bars a move can take.
const ConductorLongest = 32

// Prepare every bar on the control thread. The audio thread only swaps pointers.
// The final frame is held until another gesture, including the post-rise break.
type conductorRun struct {
	frames [ConductorLongest + 1]ConductorFrame
	count  int
}
type conductor struct {
	queued  atomic.Pointer[conductorRun]
	visible atomic.Pointer[ConductorFrame]
	run     *conductorRun // Render only
	index   int
	frame   *ConductorFrame
}

func (p *Player) Conductor() (current, queued ConductorFrame) {
	current.Levels = NeutralLevels()
	if frame := p.conductor.visible.Load(); frame != nil {
		current = *frame
	}
	if run := p.conductor.queued.Load(); run != nil {
		queued = run.frames[0]
	}
	return
}

func (p *Player) QueueConductor(cue ConductorCue, bars int, target ConductorLevels) {
	if !p.Playing() || p.SongMode() {
		return
	}
	current, _ := p.Conductor()
	switch cue {
	case Strip:
		target = ConductorLevels{18, 8, 0, 0}
	case Build:
		target = ConductorLevels{80, 85, 35, 30}
	case Rise:
		target = ConductorLevels{100, 100, 100, 65}
	case Break:
		target = ConductorLevels{32, 35, 10, 15}
	case Drop:
		bars, target = 1, NeutralLevels()
	case Manual:
		bars = 1
		for _, v := range target {
			if !inRange(v, 0, 100) {
				return
			}
		}
	default:
		return
	}
	bars = max(1, min(ConductorLongest, bars))
	r := &conductorRun{count: bars}
	for i := range bars {
		f := ConductorFrame{Cue: cue, Bar: i + 1, Bars: bars}
		for j, v := range current.Levels {
			f.Levels[j] = v + (target[j]-v)*float64(i+1)/float64(bars)
		}
		r.frames[i] = f
	}
	if cue == Manual && (current.Waiting || current.Cue == Break && current.Bar == current.Bars) {
		r.frames[0].Waiting = true
	}
	if cue == Rise {
		r.frames[bars] = ConductorFrame{Cue: Rise, Levels: ConductorLevels{90, 65, 45, 20}, Bar: bars, Bars: bars, Waiting: true}
		r.count++
	}
	p.conductor.queued.Store(r)
}
func (p *Player) CancelConductor() { p.conductor.queued.Store(nil) }

func (c *conductor) reset() {
	c.run, c.frame = nil, nil
	c.visible.Store(nil)
}
func (c *conductor) advance(song bool) {
	next := c.queued.Swap(nil)
	if song || (next != nil && next.frames[0].Cue == Drop) {
		c.reset()
		return
	}
	if next != nil {
		c.run, c.index = next, 0
	}
	if c.run != nil && c.index < c.run.count {
		c.frame = &c.run.frames[c.index]
		c.index++
		c.visible.Store(c.frame)
	}
}

// Apply the same musical decisions to the live voice and to Keep last.
// Step locks still override the underlying filter setting.
func (f *ConductorFrame) cutoff(value float64) float64 {
	offset := (f.Levels[Energy] - 50) / 50
	if offset < 0 {
		return value * (1 + .85*offset)
	}
	return value + (1-value)*offset
}

func (f *ConductorFrame) step(kind Kind, s Step, tick, res int) Step {
	pos := tick % res
	beat := res / 4
	density, tension := f.Levels[Density], f.Levels[Tension]
	// A repeatable choice per offbeat keeps a phrase recognisable across a ramp.
	choice := (tick*37 + 13) % 100
	if kind == Kick {
		if f.Waiting || f.Cue == Break && f.Bar == f.Bars || f.Cue == Rise && f.Bar == f.Bars && pos >= 3*beat {
			s.Active = false
		}
	} else if density < 50 {
		if (kind == ClosedHat || kind == OpenHat || kind == Rimshot || kind == Crash || kind == Tom) && density < 20 ||
			pos%beat != 0 && float64(choice) >= density*2 {
			s.Active = false
		}
	}
	if !s.Active && (kind == ClosedHat || kind == OpenHat) && density > 50 {
		interval := max(1, beat/2)
		if density > 80 && kind == ClosedHat {
			interval = max(1, beat/4)
		}
		if pos%interval == 0 && pos%beat != 0 && (kind == ClosedHat || pos%beat == beat/2) {
			s = DefaultStep()
			s.Active, s.Velocity = true, .24+.004*(density-50)
		}
	}
	if (kind == Snare || kind == Clap) && tension >= 25 {
		// Backbeat pickup, eighths, then sixteenths over the final half bar.
		interval := beat
		if tension >= 50 {
			interval = max(1, beat/2)
		}
		if tension >= 80 {
			interval = max(1, beat/4)
		}
		if pos >= 3*beat || tension >= 65 && pos >= 2*beat {
			if pos%interval == 0 && !s.Active {
				s = DefaultStep()
				s.Active, s.Velocity = true, .28+.003*tension+.22*float64(pos)/float64(res)
			}
		}
	}
	if s.Active {
		if pos%beat != 0 && float64(choice) < f.Levels[Evolution] {
			s.Accent = !s.Accent
			if kind.synthPart() && s.Note <= 115 {
				s.Note += 12
			}
		}
		s.Velocity = min(1, s.Velocity*(.55+.009*f.Levels[Energy]))
	}
	return s
}

func (c *conductor) parameter(t *playTrack, id string, v float64) float64 {
	if c.frame != nil && !t.track.Hold && id == "cutoff" && t.track.Kind.synthPart() {
		return c.frame.cutoff(v)
	}
	return v
}
