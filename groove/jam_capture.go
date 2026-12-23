package groove

import (
	"fmt"
	"reflect"
	"slices"
	"sync/atomic"
)

// Only the selected pattern and its live controls are needed for recall.
// The slices below point into Publish's immutable clone, never into voices.
type jamSource []Track

func prepareJamSource(p Project) *jamSource {
	src := make(jamSource, len(p.Tracks))
	for i, t := range p.Tracks {
		t.Patterns = []Pattern{t.Patterns[p.Pattern]}
		t.Patterns[0].State = nil
		src[i] = t
	}
	return &src
}

const JamWindow = 16

// Render is the sole writer. The extra cell lets it prepare the next bar
// without overwriting any of the last 16 completed bars. Readers check the
// publication count again before using their copies.
type jamCell struct {
	conductor atomic.Pointer[ConductorFrame]
	source    atomic.Pointer[jamSource]
	cue       atomic.Pointer[performanceTake]
	offset    atomic.Uint64
	resting   atomic.Uint64
}

type jamRoll struct {
	bars  [JamWindow + 1]jamCell
	count atomic.Uint64
	// Audio thread only, until the next downbeat completes this bar.
	conductor      *ConductorFrame
	source         *jamSource
	cue            *performanceTake
	offset, launch uint64
}

// ResetJamCapture starts a fresh rolling window for pattern playback.
// Detached windows are never used by a subsequent project.
func (p *Player) ResetJamCapture() { p.roll.Store(&jamRoll{}) }

func (p *Player) jamDownbeat(start bool) {
	r := p.roll.Load()
	if r == nil {
		return
	}
	if !start && r.source != nil {
		n := r.count.Load()
		cell := &r.bars[n%uint64(len(r.bars))]
		cell.conductor.Store(r.conductor)
		cell.source.Store(r.source)
		cell.cue.Store(r.cue)
		cell.offset.Store(r.offset)
		cell.resting.Store(p.restingVocals())
		r.count.Store(n + 1)
	}
	launch := p.patternLaunch.Load()
	if start || launch != r.launch || r.cue != nil || p.performance != nil && !p.performance.flows {
		r.offset = 0
	} else {
		r.offset++
	}
	r.launch, r.cue = launch, p.performance
	r.source = nil
	if !p.playingSong && p.renderPattern == p.active.project.Pattern {
		r.source = p.active.jam
		r.conductor = p.conductor.frame
	}
}

func (p *Player) JamBars() int {
	if r := p.roll.Load(); r != nil {
		return int(min(r.count.Load(), JamWindow))
	}
	return 0
}

type jamBar struct {
	conductor *ConductorFrame
	source    *jamSource
	cue       *performanceTake
	offset    uint64
	resting   uint64
}

func (p *Player) recentBars(limit int) []jamBar {
	r := p.roll.Load()
	if r == nil || limit < 1 {
		return nil
	}
	for {
		end := r.count.Load()
		n := min(end, uint64(limit), JamWindow)
		bars := make([]jamBar, n)
		for i := range bars {
			cell := &r.bars[(end-n+uint64(i))%uint64(len(r.bars))]
			bars[i] = jamBar{cell.conductor.Load(), cell.source.Load(), cell.cue.Load(), cell.offset.Load(), cell.resting.Load()}
		}
		if r.count.Load() == end {
			return bars
		}
	}
}

// sameLineup reports whether a bar was played by the project's tracks.
func (b jamBar) sameLineup(project Project) bool {
	return b.source != nil && slices.EqualFunc(*b.source, project.Tracks, func(a, b Track) bool { return a.ID == b.ID })
}

// lineupBars are the most recent bars since the tracks last changed. Earlier
// ones cannot join them in a song.
func (p *Player) lineupBars(project Project, limit int) []jamBar {
	bars := p.recentBars(limit)
	first := len(bars)
	for first > 0 && bars[first-1].sameLineup(project) {
		first--
	}
	return bars[first:]
}

// JamBarsOf is how many of the last bars AppendJam can use.
func (p *Player) JamBarsOf(project Project) int { return len(p.lineupBars(project, JamWindow)) }

// Slice a bar at the correct phase, including non-bar-length sequences.
// Resolve every-N conditions before the song section resets the step clock.
func (b jamBar) pattern(t Track) Pattern {
	src := t.Patterns[0]
	if b.cue != nil {
		if take, ok := b.cue.patterns[t.ID]; ok {
			src = take
		}
	}
	dst := Pattern{Resolution: src.Resolution, Steps: make([]Step, src.Resolution), State: CaptureTrackState(t)}
	if b.conductor != nil && !t.Hold && t.Kind.synthPart() {
		dst.State.Parameters["cutoff"] = b.conductor.cutoff(t.Parameters["cutoff"])
	}
	dst.State.Mute = false // stored separately in the song section
	for i := range dst.Steps {
		tick := int(b.offset)*src.Resolution + i
		s := src.Steps[tick%len(src.Steps)]
		if b.conductor != nil && !t.Hold {
			s = b.conductor.step(t.Kind, s, tick, src.Resolution)
		}
		if s.Every > 1 && tick/len(src.Steps)%s.Every != 0 {
			s.Active = false
		}
		s.Every = 0
		s.Locks = cloneMap(s.Locks)
		dst.Steps[i] = s
	}
	prunePatternFXLocks(&dst, t.Effects)
	return dst
}

// AppendJam adds a phrase to a session edit. Reuse identical bars even
// when mutes differ, and reserve every slot the existing song references.
func (p *Player) AppendJam(project *Project, limit int) (string, error) {
	bars := p.lineupBars(*project, limit)
	if len(bars) == 0 && p.JamBars() > 0 {
		return "", fmt.Errorf("the tracks have just changed; play a complete bar with them first")
	}
	if len(bars) == 0 {
		return "", fmt.Errorf("play a complete bar in Pattern mode first")
	}
	var busy [PatternCount]bool
	busy[project.Pattern] = true
	for _, s := range project.Song {
		busy[s.Pattern] = true
	}
	free := []int{}
	for i := 1; i < PatternCount; i++ {
		slot := (project.Pattern + i) % PatternCount
		if busy[slot] {
			continue
		}
		blank := true
		for _, t := range project.Tracks {
			if !t.Patterns[slot].blank() {
				blank = false
				break
			}
		}
		if blank {
			free = append(free, slot)
		}
	}
	var unique [][]Pattern
	var sections []SongSection
	for i, b := range bars {
		row := make([]Pattern, len(project.Tracks))
		mutes := map[string]bool{}
		for j, t := range *b.source {
			row[j] = b.pattern(t)
			if t.Mute || b.resting>>j&1 != 0 {
				mutes[t.ID] = true
			}
		}
		index := 0
		for index < len(unique) && !reflect.DeepEqual(unique[index], row) {
			index++
		}
		if index == len(free) {
			return "", fmt.Errorf("not enough unused patterns; try a shorter capture")
		}
		if index == len(unique) {
			unique = append(unique, row)
		}
		slot := free[index]
		if n := len(sections); n > 0 && sections[n-1].Pattern == slot && reflect.DeepEqual(sections[n-1].Mutes, mutes) {
			sections[n-1].Repeats++
			continue
		}
		s := NewSongSection(slot)
		s.Name, s.Repeats, s.Mutes = fmt.Sprintf("Jam %02d", i+1), 1, mutes
		if b.cue != nil {
			s.Name = b.cue.kind.Name()
		}
		sections = append(sections, s)
	}
	if len(project.Song)+len(sections) > 256 {
		return "", fmt.Errorf("capture would exceed 256 song sections")
	}
	for i, row := range unique {
		for j, pattern := range row {
			project.Tracks[j].Patterns[free[i]] = pattern
		}
	}
	project.Song = append(project.Song, sections...)
	return fmt.Sprintf("%d bars added to Song · %d patterns from %s", len(bars), len(unique), SlotName(free[0])), nil
}
