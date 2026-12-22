package groove

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
)

// Grow into a track (alpha.43): the selected pattern is the peak of a track.
// The other pattern slots get parts derived from it (intro, build, riser,
// fills, breakdown, a second peak) and the song is laid out so Play in song
// mode plays a whole arrangement. See TRACK_BUILDER_PLAN.md.

// Roles of the derived slots, in the order they take the free slots.
const (
	growIntro = iota
	growBuild
	growRiser
	growFill
	growBreakdown
	growPeak2
	growFill2
	growSlots
)

// GrowRoleNames names the derived slots, in growIntro… order.
var GrowRoleNames = [growSlots]string{"Intro", "Build", "Riser", "Fill", "Breakdown", "Peak 2", "Fill 2"}

// maxRiserBars is the longest build before a drop. Finer grids have
// fewer bars available within the 64-step limit.
const maxRiserBars = 4

// GrowSlots returns the slots Grow writes, in growIntro… order: the other
// pads of the source's bank, lowest first. Each bank can hold one song.
func GrowSlots(source int) []int {
	slots := make([]int, 0, BankSize-1)
	first := BankOf(source) * BankSize
	for slot := first; slot < first+BankSize; slot++ {
		if slot != source {
			slots = append(slots, slot)
		}
	}
	return slots
}

// GrowReplaces lists the slots Grow would overwrite that hold something, and
// whether a song arrangement would be replaced.
func GrowReplaces(p Project) (slots []int, song bool) {
	for _, slot := range GrowSlots(p.Pattern)[:growSlots] {
		if !PatternEmpty(p, slot) {
			slots = append(slots, slot)
		}
	}
	return slots, len(p.Song) > 0
}

// growTrack is a track's part in the arrangement.
type growPart int

const (
	partKick growPart = iota
	partBackbeat
	partHat
	partOpen
	partPerc
	partTom
	partCrash
	partSynth
	partSampler
)

func partOf(k Kind) growPart {
	switch k {
	case Kick:
		return partKick
	case Snare, Clap:
		return partBackbeat
	case ClosedHat:
		return partHat
	case OpenHat:
		return partOpen
	case Rimshot:
		return partPerc
	case Tom:
		return partTom
	case Crash:
		return partCrash
	case Acid, Dual, SH101:
		return partSynth
	}
	return partSampler
}

// GrowTrack builds the arrangement. full doubles the long sections (about four
// minutes at 128 BPM rather than two). It returns a status line.
func GrowTrack(p *Project, r *rand.Rand, full bool) (string, error) {
	source := p.Pattern
	if source < 0 || source >= PatternCount || PatternEmpty(*p, source) {
		return "", fmt.Errorf("make or randomise a groove in this pattern first")
	}
	if silent(*p, source) {
		return "", fmt.Errorf("this pattern has no unmuted notes to grow from")
	}
	slots := GrowSlots(source)
	g := grower{
		p: p, r: r, source: source, solo: hasSolo(*p, source),
		roller: rollTrack(*p), fillTrack: fillTrack(*p),
		lead: leadSynth(*p, source), crash: firstOf(*p, Crash),
	}
	g.riserBars = growRiserBars(*p, g.roller)
	peak, long := growLengths(full)
	for i := range p.Tracks {
		t := &p.Tracks[i]
		src := t.Patterns[source]
		base := g.sound(*t)
		intro := g.intro(*t, src)
		build := g.build(*t, src, base)
		riser := g.riser(*t, src, base)
		breakdown := g.breakdown(*t, src, base)
		peak2 := g.peak2(*t, src, base)
		fill := g.fill(*t, src, peak-1)
		fill2 := g.fill(*t, peak2, peak-1)
		for role, pattern := range [growSlots]Pattern{intro, build, riser, fill, breakdown, peak2, fill2} {
			t.Patterns[slots[role]] = pattern
		}
	}
	// A slot that came out silent (say, an intro for a project with no kick
	// or hats) plays a quieter copy of the build instead.
	for _, role := range []int{growBuild, growIntro, growBreakdown} {
		if !silent(*p, slots[role]) {
			continue
		}
		fallback := slots[growBuild]
		if silent(*p, fallback) {
			fallback = source
		}
		for i := range p.Tracks {
			t := &p.Tracks[i]
			pattern := clonePattern(t.Patterns[fallback])
			for n := range pattern.Steps {
				pattern.Steps[n].Velocity *= .7
			}
			t.Patterns[slots[role]] = pattern
		}
	}
	p.Song = g.arrange(slots, peak, long)
	bars := 0
	for _, s := range p.Song {
		bars += s.Repeats
	}
	seconds := int(math.Round(float64(bars) * 4 * 60 / p.BPM))
	used := make([]string, 0, growSlots)
	for _, slot := range slots[:growSlots] {
		used = append(used, SlotName(slot))
	}
	return fmt.Sprintf("%d sections · %d bars · %d:%02d · peak is pattern %s, parts in %s", len(p.Song), bars, seconds/60, seconds%60, SlotName(source), strings.Join(used, ", ")), nil
}

type grower struct {
	p                              *Project
	r                              *rand.Rand
	source                         int
	riserBars                      int
	solo                           bool
	roller, fillTrack, lead, crash string // track IDs; "" when absent
}

func (g grower) arrange(slots []int, peak, long int) []SongSection {
	section := func(role int, name string, bars int) SongSection {
		s := NewSongSection(g.source)
		if role >= 0 {
			s.Pattern = slots[role]
		}
		s.Name, s.Repeats = name, bars
		return s
	}
	kickOnly := func(t Track) bool { return t.Kind == Kick }
	withoutKick := func(t Track) bool { return t.Kind != Kick }
	mainParts := func(t Track) bool {
		return t.ID == g.lead || t.Kind == Kick || t.Kind == ClosedHat
	}
	drums := func(t Track) bool { return !t.Kind.synthPart() && t.Kind != Sampler }
	half := long / 2
	return g.spareVocals([]SongSection{
		g.sectionMix(section(growIntro, "Intro", half), kickOnly),
		section(growIntro, "Groove in", half),
		g.sectionMix(section(growBuild, "Build", half), mainParts),
		section(growBuild, "Build layers", half),
		section(growRiser, "Riser", g.riserBars),
		section(-1, "Drop", peak-1),
		section(growFill, "Fill", 1),
		section(growBreakdown, "Breakdown", half),
		g.sectionMix(section(growBuild, "Rebuild", half), withoutKick),
		g.sectionMix(section(growRiser, "Riser 2", g.riserBars), withoutKick),
		section(growPeak2, "Drop 2", peak-1),
		section(growFill2, "Fill 2", 1),
		g.sectionMix(section(growBuild, "Outro", half), drums),
		g.sectionMix(section(growIntro, "Outro tail", half), kickOnly),
	})
}

// spareVocals keeps vocals to the drops, and there to every other eight bars,
// because nothing rests by itself in a song (see vocal.go). A drop is cut into
// pieces for it. A vocal with nothing else to be heard under it stays.
func (g grower) spareVocals(song []SongSection) []SongSection {
	cycle, sings := int64(64), false // in 1/64 notes, as for loopCycle
	for _, t := range g.p.Tracks {
		src := t.Patterns[g.source]
		if !audibleTrack(t, g.source, g.solo) || !hasNotes(src) {
			continue
		}
		sings = sings || IsVocal(t)
		cycle = lcm(cycle, int64(len(src.Steps)*64/src.Resolution))
	}
	if !sings {
		return song
	}
	// Patterns start again with each piece, so a piece holds whole loops.
	bars := int(cycle / 64)
	phrase := (8 + bars - 1) / bars * bars
	var result []SongSection
	for _, s := range song {
		if s.Name != "Drop" && s.Name != "Drop 2" {
			result = append(result, g.hush(s))
			continue
		}
		for left, hushed := s.Repeats, false; left > 0; left, hushed = left-phrase, !hushed {
			piece := CloneSection(s)
			if left < s.Repeats {
				piece.ID = NewSongSection(s.Pattern).ID
			}
			if piece.Repeats = min(left, phrase); hushed {
				piece = g.hush(piece)
			}
			result = append(result, piece)
		}
	}
	return result
}

// hush mutes a section's vocals if something else can be heard in it.
func (g grower) hush(s SongSection) SongSection {
	mutes, others := map[string]bool{}, false
	for id, muted := range s.Mutes {
		mutes[id] = muted
	}
	for _, t := range g.p.Tracks {
		heard := !mutes[t.ID] && audibleTrack(t, s.Pattern, g.solo) && hasNotes(t.Patterns[s.Pattern])
		if !IsVocal(t) {
			others = others || heard
		} else if heard {
			mutes[t.ID] = true
		}
	}
	if others && len(mutes) > 0 {
		s.Mutes = mutes
	}
	return s
}

// sectionMix applies a thinner mix when at least one retained part plays.
func (g grower) sectionMix(s SongSection, keep func(Track) bool) SongSection {
	mutes := map[string]bool{}
	playing := false
	for _, t := range g.p.Tracks {
		if !audibleTrack(t, s.Pattern, g.solo) || !hasNotes(t.Patterns[s.Pattern]) {
			continue
		}
		if keep(t) {
			playing = true
		} else {
			mutes[t.ID] = true
		}
	}
	if playing && len(mutes) > 0 {
		s.Mutes = mutes
	}
	return s
}

// sound is the sound the source slot plays: its stored state, else the
// track's own.
func (g grower) sound(t Track) Track {
	return withTrackState(t, t.Patterns[g.source].State)
}

func hasNotes(p Pattern) bool {
	for _, s := range p.Steps {
		if s.Active {
			return true
		}
	}
	return false
}
func hasSolo(p Project, slot int) bool {
	return slices.ContainsFunc(p.Tracks, func(t Track) bool {
		return withTrackState(t, t.Patterns[slot].State).Solo
	})
}

func audibleTrack(t Track, slot int, solo bool) bool {
	t = withTrackState(t, t.Patterns[slot].State)
	return !t.Mute && (!solo || t.Solo)
}

func silent(p Project, slot int) bool {
	solo := hasSolo(p, slot)
	for _, t := range p.Tracks {
		if audibleTrack(t, slot, solo) && hasNotes(t.Patterns[slot]) {
			return false
		}
	}
	return true
}

func growRiserBars(p Project, roller string) int {
	bars := maxRiserBars
	solo := hasSolo(p, p.Pattern)
	for _, t := range p.Tracks {
		src := t.Patterns[p.Pattern]
		if audibleTrack(t, p.Pattern, solo) && (hasNotes(src) || t.ID == roller) {
			bars = min(bars, 64/src.Resolution)
		}
	}
	return bars
}

// GrowBars is the length of the generated song in 4/4 bars.
func GrowBars(p Project, full bool) int {
	peak, long := growLengths(full)
	return 2*peak + 4*long + 2*growRiserBars(p, rollTrack(p))
}

func growLengths(full bool) (peak, long int) {
	if full {
		return 32, 16
	}
	return 16, 8
}

// rollTrack picks the drum that plays the riser's roll; fillTrack the one
// that plays the fill at the end of a peak.
func rollTrack(p Project) string {
	return firstOf(p, Snare, Clap, Rimshot, Tom, ClosedHat, OpenHat)
}
func fillTrack(p Project) string {
	return firstOf(p, Tom, Snare, Clap, Rimshot)
}
func firstOf(p Project, kinds ...Kind) string {
	solo := hasSolo(p, p.Pattern)
	for _, kind := range kinds {
		for _, t := range p.Tracks {
			if t.Kind == kind && audibleTrack(t, p.Pattern, solo) {
				return t.ID
			}
		}
	}
	return ""
}

// leadSynth is the first synth with notes; it alone plays the breakdown.
func leadSynth(p Project, source int) string {
	solo := hasSolo(p, source)
	for _, t := range p.Tracks {
		if t.Kind.synthPart() && audibleTrack(t, source, solo) && hasNotes(t.Patterns[source]) {
			return t.ID
		}
	}
	return ""
}

// emptied keeps a pattern's length and resolution and the source sound, with
// no notes or locks.
func emptied(src Pattern) Pattern {
	result := Pattern{Steps: make([]Step, len(src.Steps)), Resolution: src.Resolution, State: cloneTrackState(src.State)}
	for i := range result.Steps {
		result.Steps[i] = DefaultStep()
	}
	return result
}

// tiled repeats src to n steps.
func tiled(src Pattern, n int) Pattern {
	result := clonePattern(src)
	result.Steps = make([]Step, n)
	for i := range result.Steps {
		step := src.Steps[i%len(src.Steps)]
		step.Locks = cloneMap(step.Locks)
		result.Steps[i] = step
	}
	return result
}

// barAt is one bar of src: the steps that play in bar index bar (from 0) of a
// section looping src.
func barAt(src Pattern, bar int) Pattern {
	result := clonePattern(src)
	n := max(1, src.Resolution)
	result.Steps = make([]Step, min(n, 64))
	start := bar * n
	for i := range result.Steps {
		step := src.Steps[(start+i)%len(src.Steps)]
		step.Locks = cloneMap(step.Locks)
		result.Steps[i] = step
	}
	return result
}

// filtered is cutoff closed by amount (0 = as is, 1 = well closed). A
// high-pass 303 closes the other way, by thinning.
func filtered(t Track, amount float64) float64 {
	base := t.Parameters["cutoff"]
	if t.Kind == Acid && t.Parameters["filter_mode"] > 1.5 {
		return base + (.9-base)*.6*amount
	}
	return base * (1 - .6*amount)
}

// lockAll writes a lock on every step, notes or rests, so the value holds for
// the whole pattern.
func lockAll(p *Pattern, id string, value func(i int) float64) {
	for i := range p.Steps {
		locks := cloneMap(p.Steps[i].Locks)
		if locks == nil {
			locks = map[string]float64{}
		}
		locks[id] = max(0, min(1, value(i)))
		p.Steps[i].Locks = locks
	}
}

// lockValues locks each value on every step.
func lockValues(p *Pattern, values map[string]float64) {
	for id, value := range values {
		lockAll(p, id, func(int) float64 { return value })
	}
}

// intro: kick and closed hats.
func (g grower) intro(t Track, src Pattern) Pattern {
	switch partOf(t.Kind) {
	case partKick, partHat:
		return clonePattern(src)
	}
	return emptied(src)
}

// build: no snare, clap, toms or crash; synths filtered down.
func (g grower) build(t Track, src Pattern, base Track) Pattern {
	switch partOf(t.Kind) {
	case partBackbeat, partTom, partCrash:
		return emptied(src)
	case partSynth:
		result := clonePattern(src)
		lockAll(&result, "cutoff", func(int) float64 { return filtered(base, 1) })
		return result
	}
	return clonePattern(src)
}

// riser: an accelerating roll and opening filters lead to a shared
// breath before the drop. The kick steps out first.
func (g grower) riser(t Track, src Pattern, base Track) Pattern {
	n := min(64, g.riserBars*src.Resolution)
	result := tiled(src, n)
	beat := max(1, src.Resolution/4)
	bar := max(1, src.Resolution)
	switch {
	case t.ID == g.roller:
		for i := range result.Steps {
			stage := 4 * i / n // quarters, eighths, sixteenths, sixteenths
			every := [4]int{beat, max(1, beat/2), max(1, beat/4), max(1, beat/8)}[stage]
			step := DefaultStep()
			step.Active = i%every == 0
			step.Velocity = .35 + .65*math.Pow(float64(i)/float64(n-1), 1.3)
			step.Accent = stage == 3 && i%beat == 0
			if t.Kind == Tom {
				step.Note = src.Steps[i%len(src.Steps)].Note
			}
			result.Steps[i] = step
		}
	case partOf(t.Kind) == partBackbeat:
		// Other snares and claps hold back in the last bar.
		for i := n - bar; i < n; i++ {
			result.Steps[i].Active = false
		}
	case partOf(t.Kind) == partTom || partOf(t.Kind) == partCrash:
		return emptied(result)
	case partOf(t.Kind) == partKick:
		for i := n - beat; i < n; i++ {
			result.Steps[i].Active = false
		}
	case partOf(t.Kind) == partSynth:
		low, high := filtered(base, 1), filtered(base, -.25)
		lockAll(&result, "cutoff", func(i int) float64 {
			x := float64(i) / float64(n-1)
			return low + (high-low)*math.Pow(x, 1.6)
		})
	case partOf(t.Kind) == partHat && hasNotes(src):
		for i := n / 2; i < n; i += max(1, beat/2) {
			if !result.Steps[i].Active {
				step := DefaultStep()
				step.Active, step.Velocity = true, .4+.35*float64(i)/float64(n)
				result.Steps[i] = step
			}
		}
	}
	cut := n - max(1, beat/2)
	trim := t.Kind.synthPart() || t.Kind == Sampler
	for i := range result.Steps {
		step := &result.Steps[i]
		if i >= cut {
			step.Active = false
		} else if trim && step.GateSteps() > cut-i {
			step.Length = cut - i
			step.Slide = false
		}
	}
	return result
}

// fill: one bar, the one a section looping src would play at bar index bar,
// with a fill over its last beat.
func (g grower) fill(t Track, src Pattern, bar int) Pattern {
	result := barAt(src, bar)
	n := len(result.Steps)
	beat := max(1, src.Resolution/4)
	switch {
	case t.ID == g.fillTrack:
		for i := n - beat; i < n; i++ {
			x := float64(i-(n-beat)) / float64(max(1, beat-1))
			step := DefaultStep()
			step.Active = true
			step.Velocity = .75 + .25*x
			step.Accent = i >= n-2
			if t.Kind == Tom {
				// Falling toms: high to low over the beat, from 1.6× to 0.8×
				// the root pitch, clamped first so a high tom still falls.
				step.Note = result.Steps[i].Note
				high, low := max(40, min(300, t.Parameters["pitch"]*1.6)), max(40, min(300, t.Parameters["pitch"]*.8))
				if high-low < 20 {
					low = max(40, high-60)
				}
				step.Locks = map[string]float64{"pitch": high + (low-high)*x}
			}
			result.Steps[i] = step
		}
	case partOf(t.Kind) == partKick:
		for i := n - max(1, beat/2); i < n; i++ {
			result.Steps[i].Active = false
		}
	case partOf(t.Kind) == partOpen || partOf(t.Kind) == partCrash:
		for i := n - beat; i < n; i++ {
			result.Steps[i].Active = false
		}
	}
	return result
}

// breakdown: no kick, snare, clap or toms; offbeat hats; only the lead synth,
// with a longer, darker, wetter sound; a crash once at the start.
//
// Sound changes here and in peak2 are step locks rather than stored pattern
// sounds: following the song recalls a slot's stored sound into the track,
// which would carry into every slot without one. Locks stay put, and later
// edits to the track's sound still reach every section.
func (g grower) breakdown(t Track, src Pattern, base Track) Pattern {
	switch partOf(t.Kind) {
	case partKick, partBackbeat, partTom, partOpen, partSampler:
		return emptied(src)
	case partHat:
		result := clonePattern(src)
		half := max(1, src.Resolution/8)
		offbeats := 0
		for i, s := range result.Steps {
			if s.Active && i%(2*half) == half {
				offbeats++
			}
		}
		for i := range result.Steps {
			if offbeats > 0 {
				result.Steps[i].Active = result.Steps[i].Active && i%(2*half) == half
			} else {
				result.Steps[i].Active = result.Steps[i].Active && i%(4*half) == 0
			}
			result.Steps[i].Velocity *= .8
		}
		return result
	case partCrash:
		result := emptied(tiled(src, min(64, maxRiserBars*src.Resolution)))
		result.Steps[0].Active = true
		result.Steps[0].Velocity = .8
		return result
	case partSynth:
		if t.ID != g.lead {
			return emptied(src)
		}
		result := clonePattern(src)
		values := map[string]float64{"cutoff": filtered(base, .5)}
		if t.Kind == Acid {
			values["decay"] = min(.95, base.Parameters["decay"]+.25)
			values["resonance"] = min(.95, base.Parameters["resonance"]+.08)
		}
		for _, e := range base.Effects {
			switch e.Kind {
			case Delay, TapeEcho:
				values[EffectLockID(e.ID, "mix")] = min(.6, e.Parameters["mix"]+.15)
				values[EffectLockID(e.ID, "feedback")] = min(.75, e.Parameters["feedback"]+.15)
			case Reverb:
				values[EffectLockID(e.ID, "mix")] = min(.5, e.Parameters["mix"]+.1)
			}
		}
		lockValues(&result, values)
		return result
	}
	return clonePattern(src)
}

// peak2: the peak with a varied synth line, hotter synth sounds and a few
// ghost hats.
func (g grower) peak2(t Track, src Pattern, base Track) Pattern {
	result := clonePattern(src)
	switch partOf(t.Kind) {
	case partSynth:
		if !hasNotes(src) {
			return result
		}
		scratch := t
		scratch.Patterns = []Pattern{result}
		generate(&scratch, 0, "Mutate", g.p.Key, g.r)
		result = scratch.Patterns[0]
		if t.Kind == Acid {
			lockValues(&result, map[string]float64{
				"sweep":  min(1, base.Parameters["sweep"]+.3),
				"drive":  min(.8, base.Parameters["drive"]+.15),
				"accent": min(1, base.Parameters["accent"]+.1),
			})
		}
	case partHat:
		for i := range result.Steps {
			if !result.Steps[i].Active && g.r.Float64() < .2 {
				result.Steps[i].Active = true
				result.Steps[i].Velocity = .3 + .15*g.r.Float64()
				result.Steps[i].Probability = 1
			}
		}
	case partCrash:
		if t.ID == g.crash {
			result = emptied(tiled(src, min(64, maxRiserBars*src.Resolution)))
			result.Steps[0].Active = true
			result.Steps[0].Velocity = .9
		}
	}
	return result
}
