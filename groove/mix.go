package groove

import (
	"cmp"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
)

// Auto-mix (alpha.78): a jam moves on to another groove of a similar style, as
// a DJ would, over sixteen bars. The new drums fade in while the old ones fade
// out, the kick, bass and key change together on one downbeat, and the rest
// fades in last. The tempo stands still throughout. See TRACK_BUILDER_PLAN.md.

// MixSource is a groove to mix into.
type MixSource struct {
	Groove GrooveSnapshot
	Name   string // the project file's or favourite's
	ID     string // to tell sources apart: a path, or a snapshot's ID
	New    bool   // just generated, and saved nowhere
}

const (
	mixTempoRange = .1  // how far from its own tempo, as a share, a groove may be played
	mixTempoNear  = .06 // closer than this is preferred
	mixTempoClose = 6.  // BPM within which grooves of unknown style go together
	mixMostTracks = 40  // tracks shared with other pads stay, so stop somewhere
)

// mixParts are the parts of a snapshot a mix brings in: those that sound,
// except samplers, whose audio a snapshot does not hold.
func (s GrooveSnapshot) mixParts() (playing int) {
	solo := slices.ContainsFunc(s.Parts, func(part SnapshotPart) bool { return part.Mix != nil && part.Mix.Solo })
	for _, part := range s.Parts {
		if part.Kind != Sampler && hasNotes(part.Pattern) && !part.silent(solo) {
			playing++
		}
	}
	return
}

func (part SnapshotPart) silent(solo bool) bool {
	return part.Mix != nil && (part.Mix.Mute || solo && !part.Mix.Solo)
}

// MixFits reports whether a jam on p could mix into a groove: near enough in
// tempo and, unless any style will do, of the same style.
func MixFits(p Project, s GrooveSnapshot, any bool) bool {
	if s.mixParts() < 2 || s.BPM < p.BPM*(1-mixTempoRange) || s.BPM > p.BPM*(1+mixTempoRange) {
		return false
	}
	if any || s.Style == p.Style && s.Style != "" {
		return true
	}
	return (s.Style == "" || p.Style == "") && math.Abs(s.BPM-p.BPM) <= mixTempoClose
}

// related reports whether two keys share most of their notes, so that a move
// from one to the other sounds like the same piece going on.
func related(a, b *Key) bool {
	if a == nil || b == nil {
		return false
	}
	notes := func(k *Key) map[int]bool {
		set := map[int]bool{}
		for _, n := range scaleNotes(k.Scale) {
			set[(k.Root+n)%12] = true
		}
		return set
	}
	x, y := notes(a), notes(b)
	shared := 0
	for n := range x {
		if y[n] {
			shared++
		}
	}
	return shared >= min(len(x), len(y))-1
}

// PickMix chooses among sources that fit, leaving out those played recently
// (latest last) while there are others, and preferring related keys and tempos
// near the one playing.
func PickMix(r *rand.Rand, p Project, sources []MixSource, recent []string, any bool) (MixSource, bool) {
	fits := []MixSource{}
	for _, s := range sources {
		if MixFits(p, s.Groove, any) {
			fits = append(fits, s)
		}
	}
	if len(fits) == 0 {
		return MixSource{}, false
	}
	age := func(s MixSource) int { return slices.Index(recent, s.ID) } // -1 = not lately
	slices.SortStableFunc(fits, func(a, b MixSource) int { return cmp.Compare(age(a), age(b)) })
	fits = slices.DeleteFunc(fits, func(s MixSource) bool { return age(s) > age(fits[0]) })
	weight := func(s MixSource) float64 {
		near := 1 + 2*max(0, 1-math.Abs(s.Groove.BPM/p.BPM-1)/mixTempoNear)
		if related(p.Key, s.Groove.Key) {
			return 3 * near
		}
		return near
	}
	total := 0.
	for _, s := range fits {
		total += weight(s)
	}
	x := r.Float64() * total
	for _, s := range fits {
		if x -= weight(s); x < 0 {
			return s, true
		}
	}
	return fits[len(fits)-1], true
}

// NewMixGroove makes a groove a jam on p can mix into: in its style (or any
// that is played near its tempo), and in a related key if one turns up soon.
func NewMixGroove(r *rand.Rand, p Project, any bool) MixSource {
	low, high := math.Ceil(p.BPM*(1-mixTempoRange)), math.Floor(p.BPM*(1+mixTempoRange))
	style, ok := StyleNamed(p.Style)
	if any || !ok {
		near := slices.DeleteFunc(slices.Clone(GrooveStyles), func(s GrooveStyle) bool { return s.bpm[1] < low || s.bpm[0] > high })
		if len(near) == 0 {
			near = GrooveStyles
		}
		style = near[r.IntN(len(near))]
	}
	q := NewGrooveInStyle(style, r)
	for tries := 0; tries < 5 && !related(p.Key, q.Key); tries++ {
		q = NewGrooveInStyle(style, r)
	}
	q.BPM = max(low, min(high, q.BPM))
	Balance(&q, func(Track) bool { return true })
	s := CaptureGroove(q, GrooveInfo(style.Name, q))
	return MixSource{Groove: s, Name: "New groove", ID: s.ID, New: true}
}

// MixBars is how long a mix takes, and mixStages the bars, counted from its
// start, on whose downbeats something changes. Kick, bass and key change at
// MixSwap; MixFill is the bar before it, for a drum fill.
const (
	MixBars = 16
	MixSwap = 8
	MixFill = MixSwap - 1
)

var mixStages = [...]int{0, 4, MixSwap, 12, MixBars}

// Mix is one move from the groove in a pattern to another. PlanMix prepares it
// aside, as that takes a moment, and Step then makes the changes one by one,
// while the Ride moves the faders.
type Mix struct {
	Source   MixSource
	Slot     int
	BPM      float64         // the new groove's own tempo; once begun, the project's if a track is held
	Key      *Key            // the key it arrives in; likewise with a held synth
	stage    int             // how many stages are done
	parts    []Track         // the new groove's tracks, with their notes in Slot
	leaving  map[string]bool // the old groove's tracks, by ID
	emptied  map[string]bool // of those, the ones that have had their last note
	early    string          // the new part that comes in under the old groove, if their keys go together
	channels map[string]int  // every track's, for the ride
}

// PlanMix prepares a mix from the groove in p's selected pattern, at the tempo
// it is playing at. It matches the new groove's loudness to the old one's, near
// enough: a groove keeps up to mixLoudnessRoom of its own level.
func PlanMix(p Project, source MixSource, state JamState) (*Mix, error) {
	m := &Mix{Source: source, Slot: p.Pattern, BPM: source.Groove.BPM, Key: source.Groove.Key}
	q := NewProject()
	q.Tracks, q.Pattern = nil, p.Pattern
	unmixed := false
	solo := slices.ContainsFunc(source.Groove.Parts, func(part SnapshotPart) bool { return part.Mix != nil && part.Mix.Solo })
	groove := source.Groove
	groove.Parts = nil
	for i, part := range source.Groove.Parts {
		if part.Kind == Sampler {
			continue
		}
		t := NewTrack(part.Kind, i)
		t.Name = part.Name
		if m := part.Mix; m != nil {
			t.Level, t.Pan, t.Colour, t.Mute = m.Level, m.Pan, m.Colour, part.silent(solo)
		} else {
			unmixed = true
		}
		q.Tracks = append(q.Tracks, t)
		groove.Parts = append(groove.Parts, part)
	}
	if _, err := RestoreGroove(&q, groove); err != nil {
		return nil, err
	}
	if err := q.Validate(); err != nil {
		return nil, err
	}
	if unmixed { // a favourite from before they held levels
		Balance(&q, func(Track) bool { return true })
	}
	q.BPM = p.BPM // as it will be heard
	old := p.Clone()
	for i := range old.Tracks {
		if t := &old.Tracks[i]; state.Dropped[t.ID] {
			t.Mute = false
		}
	}
	loud := [2]float64{}
	alongside(2, func(i int) { loud[i] = grooveLoudness([2]Project{old, q}[i]) })
	if was, now := loud[0], loud[1]; was > silentLoudness && now > silentLoudness {
		by := max(was-mixLoudnessRoom, min(was+mixLoudnessRoom, now)) - now
		for i := range q.Tracks {
			t := &q.Tracks[i]
			t.Trim = math.Round(max(-maxTrim, min(maxTrim, t.Trim+by))*10) / 10
		}
	}
	m.parts = q.Tracks
	return m, nil
}

const mixLoudnessRoom = 1.5

// grooveLoudness is the loudest moment, in LUFS before the master bus, of the
// first two bars of the selected pattern, without samplers.
func grooveLoudness(p Project) float64 {
	p.Tracks = slices.DeleteFunc(slices.Clone(p.Tracks), func(t Track) bool { return t.Kind == Sampler })
	player := newOfflinePlayer()
	player.Publish(p)
	player.SetPlaying(true)
	audio := make([]float32, int(2*240/p.BPM*SampleRate)*2)
	for done := 0; done < len(audio); done += BlockSize * 2 {
		player.renderTracks(audio[done:min(len(audio), done+BlockSize*2)], nil)
	}
	return loudestMoment(audio)
}

// Blocked says why a mix cannot start on p now, or "".
func (m *Mix) Blocked(p Project) string {
	switch {
	case slices.ContainsFunc(p.Tracks, func(t Track) bool { return t.Solo }):
		return "waits while a track is soloed"
	case len(p.Tracks)+len(m.parts) > mixMostTracks:
		return fmt.Sprintf("needs a project with fewer than %d tracks", mixMostTracks-len(m.parts))
	}
	return ""
}

// NextBar is the bar, counted from the mix's start, of the next Step.
func (m *Mix) NextBar() int { return mixStages[min(m.stage, len(mixStages)-1)] }

// Done reports whether every Step has been made.
func (m *Mix) Done() bool { return m.stage >= len(mixStages) }

// Leaving reports whether a track has had its last note and is only ringing out.
func (m *Mix) Leaving(id string) bool { return m.emptied[id] }

// In reports whether any of the new groove's tracks are in p.
func (m *Mix) In(p Project) bool {
	return slices.ContainsFunc(m.parts, func(t Track) bool { return p.Track(t.ID) != nil })
}

// Replaces finds the new groove's track that takes over from one that has gone,
// or nil: the first of the same kind.
func (m *Mix) Replaces(p Project, gone Track) *Track {
	for _, part := range m.parts {
		if t := p.Track(part.ID); t != nil && t.Kind == gone.Kind {
			return t
		}
	}
	return nil
}

// The stages a part can arrive at. All of the old groove leaves at the drop, as
// by then what is not its kick or bass has faded away.
const (
	mixTops  = iota // hats and cymbals
	mixBacks        // snare and clap; a melody, if it goes with the old one
	mixDrop         // kick, bass or lead, tom, and the key
	mixRest         // the new groove's other synths
	mixClear        // what is left of the old tracks
)

// The channels of a mix. The old kick and the new kick and toms need none.
const (
	oldDrums = 1 + iota
	oldMelody
	oldBass
	newTops
	newBacks
	newBass
	newMelody
	newRest
)

// mixDark is how far, in Hz, the high cut has closed on the bass at the drop,
// and mixThin where the low cut keeps an early melody out of the old bass.
const (
	mixDark = 1400
	mixThin = 280
)

var mixLanes = [rideChannels + 1]lane{
	oldDrums:  {{4, 1, openLow, openHigh}, {8, 0, openLow, openHigh}},
	oldMelody: {{2, 1, openLow, openHigh}, {8, .25, openLow, mixDark}, {12, 0, openLow, mixDark}},
	oldBass:   {{4, 1, openLow, openHigh}, {8, 1, openLow, mixDark}, {12, 0, openLow, mixDark}},
	newTops:   {{0, 0, openLow, openHigh}, {4, 1, openLow, openHigh}},
	newBacks:  {{4, 0, openLow, openHigh}, {8, 1, openLow, openHigh}},
	newBass:   {{8, 1, openLow, mixDark}, {12, 1, openLow, openHigh}},
	newMelody: {{4, 0, mixThin, openHigh}, {8, .8, mixThin, openHigh}, {9, 1, openLow, openHigh}},
	newRest:   {{12, 0, openLow, openHigh}, {16, 1, openLow, openHigh}},
}

// Ride is how the faders and filters move during the mix, from a bar on. Ask
// for it after the first Step.
func (m *Mix) Ride(bar uint64) *Ride {
	return &Ride{start: float64(bar), channels: m.channels, lanes: mixLanes}
}

// lowSynths lists the synths that hold the low end: the bass, or without one
// everything that carries the groove.
func lowSynths(tracks []Track, slot int) map[string]bool {
	main := mainSynths(tracks, slot)
	low := map[string]bool{}
	for _, t := range tracks {
		if main[t.ID] && t.Role == "bass" {
			low[t.ID] = true
		}
	}
	if len(low) == 0 {
		return main
	}
	return low
}

// mainSynths lists the synths that carry a groove: its bass and lead, or the
// first that plays.
func mainSynths(tracks []Track, slot int) map[string]bool {
	main := map[string]bool{}
	first := ""
	for _, t := range tracks {
		if !t.Kind.synthPart() || t.Mute || !hasNotes(t.Patterns[slot]) {
			continue
		}
		if first == "" {
			first = t.ID
		}
		if t.Role == "bass" || t.Role == "lead" {
			main[t.ID] = true
		}
	}
	if len(main) == 0 && first != "" {
		main[first] = true
	}
	return main
}

func (m *Mix) arrives(t Track, main map[string]bool) int {
	switch {
	case t.Mute || !hasNotes(t.Patterns[m.Slot]):
		return mixRest // in silence, with a sound ready
	case t.ID == m.early:
		return mixBacks
	case t.Kind.synthPart() && !main[t.ID]:
		return mixRest
	case t.Kind.synthPart() || t.Kind == Kick || t.Kind == Tom: // toms are tuned to the key
		return mixDrop
	case t.Kind == Snare || t.Kind == Clap:
		return mixBacks
	}
	return mixTops
}

// begin works out what only the start of a mix can tell.
func (m *Mix) begin(p Project) {
	m.leaving, m.emptied, m.channels = map[string]bool{}, map[string]bool{}, map[string]int{}
	old := slices.DeleteFunc(slices.Clone(p.Tracks), func(t Track) bool { return t.Hold })
	low := lowSynths(old, m.Slot)
	for _, t := range p.Tracks {
		m.leaving[t.ID] = true
		switch {
		case t.Kind == Kick:
		case low[t.ID]:
			m.channels[t.ID] = oldBass
		case t.Kind.synthPart() || t.Kind == Sampler:
			m.channels[t.ID] = oldMelody
		default:
			m.channels[t.ID] = oldDrums
		}
	}
	main, low := mainSynths(m.parts, m.Slot), lowSynths(m.parts, m.Slot)
	if heldKey(p, m.Slot) == nil && related(p.Key, m.Source.Groove.Key) {
		for _, t := range m.parts {
			// A layer doubles the lead an octave down, so it is no melody.
			if t.Kind.synthPart() && !low[t.ID] && t.Role != "layer" && !t.Mute && hasNotes(t.Patterns[m.Slot]) {
				m.early = t.ID
				break
			}
		}
	}
	for _, t := range m.parts {
		switch m.arrives(t, main) {
		case mixTops:
			m.channels[t.ID] = newTops
		case mixBacks:
			m.channels[t.ID] = newBacks
			if t.Kind.synthPart() {
				m.channels[t.ID] = newMelody
			}
		case mixDrop:
			if t.Kind.synthPart() {
				m.channels[t.ID] = newBass
			}
		default:
			m.channels[t.ID] = newRest
		}
	}
}

// Step makes the next stage's changes to p, the project the jam is playing,
// and says what they are. Held tracks stay as they are throughout. Every other
// track of the old groove stops playing notes at the drop and is removed at the
// next stage, when its echoes have died away, unless another pattern or a song
// section needs it. The parts the jam has dropped play again in those.
func (m *Mix) Step(p *Project, dropped map[string]bool) string {
	stage := m.stage
	m.stage++
	held := slices.ContainsFunc(p.Tracks, func(t Track) bool { return t.Hold })
	if stage == 0 {
		m.begin(*p)
		if held {
			m.BPM = p.BPM
		}
		p.BPM = m.BPM
	}
	inSong := map[string]bool{}
	for _, section := range p.Song {
		for id := range section.Mutes {
			inSong[id] = true
		}
	}
	needed := func(t Track) bool { return inSong[t.ID] || trackUsedOutside(t, m.Slot) }
	leave := func(t *Track) {
		quieten(t, m.Slot)
		if dropped[t.ID] {
			t.Mute = false
		}
	}
	kept := p.Tracks[:0]
	for _, t := range p.Tracks {
		switch {
		case !m.leaving[t.ID] || t.Hold:
		case m.emptied[t.ID] || stage >= mixRest && t.Kind != Sampler:
			if !needed(t) {
				continue
			}
			leave(&t)
		case stage >= mixDrop:
			if t.Kind != Sampler {
				leave(&t)
				m.emptied[t.ID] = true
			} else if needed(t) {
				leave(&t)
			} else { // your own material: silent, but not cleared
				t.Mute = true
			}
		}
		kept = append(kept, t)
	}
	p.Tracks = kept
	if stage == mixDrop {
		if !held {
			p.Swing = m.Source.Groove.Swing
		}
		if key := heldKey(*p, m.Slot); key != nil {
			m.transpose(*key)
			m.Key = key
		} else if m.Source.Groove.Key != nil {
			key := *m.Source.Groove.Key
			p.Key = &key
		}
		p.Style = m.Source.Groove.Style
	}
	main := mainSynths(m.parts, m.Slot)
	arrived := []string{}
	for i, t := range m.parts {
		if p.Track(t.ID) != nil || m.arrives(t, main) != stage {
			continue
		}
		// After the old groove, in the new one's order.
		at := len(p.Tracks)
		for _, later := range m.parts[i+1:] {
			if n := slices.IndexFunc(p.Tracks, func(t Track) bool { return t.ID == later.ID }); n >= 0 {
				at = n
				break
			}
		}
		p.Tracks = slices.Insert(p.Tracks, at, Project{Tracks: []Track{t}}.Clone().Tracks[0])
		if !t.Mute && hasNotes(t.Patterns[m.Slot]) {
			arrived = append(arrived, t.Name)
		}
	}
	if len(arrived) == 0 {
		return ""
	}
	return nameSome(arrived)
}

// quieten takes a track's notes out of a pattern.
func quieten(t *Track, slot int) {
	steps := slices.Clone(t.Patterns[slot].Steps)
	for i := range steps {
		steps[i].Active = false
	}
	t.Patterns = slices.Clone(t.Patterns)
	t.Patterns[slot].Steps = steps
}

// heldKey is the key a held synth is playing in, or nil.
func heldKey(p Project, slot int) *Key {
	for _, t := range p.Tracks {
		if t.Hold && t.Kind.synthPart() && !t.Mute && hasNotes(t.Patterns[slot]) {
			return p.Key
		}
	}
	return nil
}

// transpose moves the new groove's lines to a key: by the shorter way round,
// then each note to the nearest in the scale.
func (m *Mix) transpose(to Key) {
	from := to
	if m.Source.Groove.Key != nil {
		from = *m.Source.Groove.Key
	}
	shift := ((to.Root-from.Root)%12 + 12) % 12
	if shift > 6 {
		shift -= 12
	}
	for i := range m.parts {
		t := &m.parts[i]
		if !t.Kind.synthPart() && t.Kind != Tom {
			continue
		}
		steps := t.Patterns[m.Slot].Steps
		for n := range steps {
			steps[n].Note = nearestInKey(max(0, min(127, steps[n].Note+shift)), to)
		}
	}
}

func nearestInKey(note int, key Key) int {
	in := func(n int) bool {
		return n >= 0 && n <= 127 && slices.Contains(scaleNotes(key.Scale), ((n-key.Root)%12+12)%12)
	}
	for away := 0; away < 12; away++ {
		if in(note - away) {
			return note - away
		}
		if in(note + away) {
			return note + away
		}
	}
	return note
}
