package groove

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"runtime"
	"strings"
	"sync"
)

// Theme and variations (alpha.76): a jam that has wandered off can bring back
// the notes it set out from, synths first and drums at the change after, and
// then vary them again. Sounds, effects and faders stay where the jam took
// them. See TRACK_BUILDER_PLAN.md.

// Theme is the notes a jam set out from: every track's part in one pattern.
// It is never changed in place, so undo steps share it.
type Theme struct {
	Slot  int
	parts map[string]Pattern // by track ID, without stored sounds
}

// NewTheme makes the selected pattern, as it is now, the theme.
func NewTheme(p Project) *Theme {
	th := &Theme{Slot: p.Pattern, parts: map[string]Pattern{}}
	for _, t := range p.Tracks {
		th.parts[t.ID] = themePart(t.Patterns[p.Pattern])
	}
	return th
}

func themePart(p Pattern) Pattern {
	p.State = nil
	return clonePattern(p)
}

// with is the theme with some parts replaced.
func (th *Theme) with(parts map[string]Pattern) *Theme {
	if len(parts) == 0 {
		return th
	}
	next := &Theme{Slot: th.Slot, parts: maps.Clone(th.parts)}
	maps.Copy(next.parts, parts)
	return next
}

// Renew takes parts that were just generated or restored into the theme as
// they are. Randomised drums leave the theme's melody alone.
func (th *Theme) Renew(p Project, part GroovePart) *Theme {
	if th == nil || th.Slot != p.Pattern {
		return th
	}
	if part == AllParts {
		return NewTheme(p)
	}
	parts := map[string]Pattern{}
	for _, t := range p.Tracks {
		if part.Rerolled(t) {
			parts[t.ID] = themePart(t.Patterns[th.Slot])
		}
	}
	return th.with(parts)
}

// themeTouch is the most steps an edit may change and still be a touch to a
// part. A touch goes into the theme step by step, so the jam's variations
// around it do not. Anything bigger is a new part.
const themeTouch = 4

// follow takes an edit by the user into the theme.
func (th *Theme) follow(before, after Project) *Theme {
	if th == nil {
		return nil
	}
	parts := map[string]Pattern{}
	for _, t := range after.Tracks {
		now := t.Patterns[th.Slot]
		part, known := th.parts[t.ID]
		old := before.Track(t.ID)
		if !known || old == nil {
			parts[t.ID] = themePart(now)
		} else if was := old.Patterns[th.Slot]; !samePart(was, now) {
			parts[t.ID] = touchPart(part, was, now)
		}
	}
	return th.with(parts)
}

// touchPart is a theme's part after an edit turned was into now.
func touchPart(part, was, now Pattern) Pattern {
	n := len(now.Steps)
	if n != len(was.Steps) || n != len(part.Steps) || now.Resolution != was.Resolution || now.Resolution != part.Resolution {
		return themePart(now)
	}
	changed, hits, kept := 0, 0, 0
	for i, s := range was.Steps {
		same := sameNote(s, now.Steps[i])
		if !same {
			changed++
		}
		if s.Active {
			hits++
			if same {
				kept++
			}
		}
	}
	// Clearing or rewriting a part with a few hits changes a few steps too,
	// and a part the jam brought in becomes the user's once they edit it.
	if changed > themeTouch || kept*2 < hits || changed > 0 && !hasNotes(now) || hits > 0 && !hasNotes(part) {
		return themePart(now)
	}
	part = clonePattern(part)
	for i, s := range now.Steps {
		switch {
		case !sameNote(was.Steps[i], s):
			part.Steps[i] = s
			part.Steps[i].Locks = cloneMap(s.Locks)
		case !maps.Equal(was.Steps[i].Locks, s.Locks):
			part.Steps[i].Locks = cloneMap(s.Locks)
		}
	}
	return part
}

// sameNote compares two steps, except for their locks.
func sameNote(a, b Step) bool {
	return a.Active == b.Active && a.Note == b.Note && a.Velocity == b.Velocity && a.Length == b.Length &&
		a.Accent == b.Accent && a.Slide == b.Slide && a.Probability == b.Probability && a.Every == b.Every
}

func samePart(a, b Pattern) bool {
	if len(a.Steps) != len(b.Steps) || a.Resolution != b.Resolution {
		return false
	}
	for i := range a.Steps {
		if !sameNote(a.Steps[i], b.Steps[i]) || !maps.Equal(a.Steps[i].Locks, b.Steps[i].Locks) {
			return false
		}
	}
	return true
}

// strayed reports whether the jam has moved a track's part off the theme, by
// changing its notes or dropping it.
func (th *Theme) strayed(t Track, state JamState) bool {
	part, known := th.parts[t.ID]
	return known && (t.Mute && state.Dropped[t.ID] || !samePart(part, t.Patterns[th.Slot]))
}

// Restart counts changes from here, as after a new theme.
func (s *JamState) Restart() { s.Since, s.drums = 0, false }

// returning reports whether the jam owes a return to the theme.
func (s JamState) returning() bool { return s.drums || s.Return > 0 && s.Since >= s.Return }

// Due says which parts, if any, the jam's next change brings back.
func (th *Theme) Due(p Project, state JamState) (part GroovePart, due bool) {
	if th == nil || th.Slot != p.Pattern || !state.returning() {
		return 0, false
	}
	for _, part := range []GroovePart{SynthParts, DrumParts} {
		if part == SynthParts && state.drums {
			continue
		}
		for _, t := range p.Tracks {
			if part.Rerolled(t) && th.strayed(t, state) {
				return part, true
			}
		}
	}
	return 0, false
}

// Recall takes the next step back to the theme: the synths, or the drums if
// the synths are back already or never strayed. It returns "" when the groove
// is on its theme.
func (th *Theme) Recall(p *Project, state *JamState) string {
	drums := state.drums
	state.Since, state.drums = 0, false
	if !drums {
		if info := th.Return(p, state, SynthParts); info != "" {
			state.drums = true
			return info
		}
	}
	return th.Return(p, state, DrumParts)
}

// JamTheme is Jam for a groove with a theme: once state.Return changes have
// been made, the next ones go back to it.
func JamTheme(p *Project, r *rand.Rand, state *JamState, th *Theme) string {
	if state.returning() {
		if info := th.Recall(p, state); info != "" {
			return info
		}
	}
	return Jam(p, r, state)
}

// Return brings parts of the theme back in one go. Tracks the jam dropped
// play again, parts it added to silent tracks go, and held tracks and those
// the user muted stay as they are. As the sounds may have moved on, a part
// that would now jump out of the mix is turned down, as for any jam move.
func (th *Theme) Return(p *Project, state *JamState, part GroovePart) string {
	if th == nil || th.Slot != p.Pattern {
		return ""
	}
	slot := th.Slot
	back, out := []string{}, []string{}
	type loudness struct {
		t        *Track
		old      Track
		was, now float64
	}
	measure := []*loudness{}
	for i := range p.Tracks {
		t := &p.Tracks[i]
		if !part.Rerolled(*t) || !th.strayed(*t, *state) {
			continue
		}
		notes, old := th.parts[t.ID], Project{Tracks: []Track{*t}}.Clone().Tracks[0]
		if t.Mute && state.Dropped[t.ID] {
			t.Mute = false
			delete(state.Dropped, t.ID)
		}
		if !samePart(notes, t.Patterns[slot]) {
			fresh := clonePattern(notes)
			fresh.State = t.Patterns[slot].State
			t.Patterns[slot] = fresh
			prunePatternFXLocks(&t.Patterns[slot], t.Effects)
			if hasNotes(notes) && hasNotes(old.Patterns[slot]) {
				measure = append(measure, &loudness{t: t, old: old})
			}
		}
		if hasNotes(notes) {
			back = append(back, t.Name)
		} else {
			out = append(out, t.Name)
		}
	}
	if len(back)+len(out) == 0 {
		return ""
	}
	alongside(2*len(measure), func(i int) {
		m := measure[i/2]
		loud := jamMeasure(m.old.Patterns[slot], m.t.Patterns[slot])
		if i%2 == 0 {
			m.was = loud(p, &m.old, slot)
		} else {
			m.now = loud(p, m.t, slot)
		}
	})
	for _, m := range measure {
		keepSteady(m.t, m.was, m.now)
	}
	info := map[GroovePart]string{SynthParts: "theme returns", DrumParts: "theme drums return", AllParts: "whole theme returns"}[part]
	if len(back) > 0 {
		info += " · " + nameSome(back)
	}
	if len(out) > 0 {
		info += " · without " + nameSome(out)
	}
	return info
}

// nameSome lists names, cut short to fit the status line.
func nameSome(names []string) string {
	const most = 4
	if len(names) > most+1 {
		return strings.Join(names[:most], ", ") + fmt.Sprintf(" +%d", len(names)-most)
	}
	return strings.Join(names, ", ")
}

// alongside runs work for 0 to n-1 and waits for it all. It uses half the
// processors, as this can happen while a groove plays.
func alongside(n int, work func(int)) {
	var wait sync.WaitGroup
	slots := make(chan struct{}, max(1, runtime.GOMAXPROCS(0)/2))
	for i := range n {
		wait.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wait.Done() }()
			work(i)
		}()
	}
	wait.Wait()
}
