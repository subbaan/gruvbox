package groove

import (
	"math"
	"math/rand/v2"
	"slices"
)

// MixStyle is a way to get from one groove to the next (alpha.89). A mix always
// has the same stages in the same order; a style says on which bar each comes,
// which parts arrive in it and how the faders move.
type MixStyle int

const (
	MixBlend     MixStyle = iota // parts fade across, and the basses swap in the middle
	MixBassKill                  // the same, with the lows out for the two bars before that
	MixCut                       // the old groove echoes out and the new one lands whole
	MixBreakdown                 // the drums fall away, a new melody comes in alone, then its kick and bass
)

var MixStyleNames = []string{"Blend", "Bass-kill blend", "Echo-out cut", "Breakdown mix"}

func (s MixStyle) Name() string { return MixStyleNames[s] }

// mixForm is the timing and the faders of a style. Bars count from its start.
type mixForm struct {
	stages [mixClear + 1]int // the bar on whose downbeat each stage comes; several may share one
	lands  int               // the bar the new kick and bass come in on
	fills  []int             // bars that end in a drum fill, after which every loop starts from the top
	lanes  [rideChannels + 1]lane
}

var mixForms = [...]mixForm{
	MixBlend: {stages: [...]int{0, 4, 8, 12, 16}, lands: 8, fills: []int{7}, lanes: [rideChannels + 1]lane{
		oldDrums:  {{4, 1, openLow, openHigh}, {8, 0, openLow, openHigh}},
		oldMelody: {{2, 1, openLow, openHigh}, {8, .25, openLow, mixDark}, {12, 0, openLow, mixDark}},
		oldBass:   {{4, 1, openLow, openHigh}, {8, 1, openLow, mixDark}, {12, 0, openLow, mixDark}},
		newTops:   {{0, 0, openLow, openHigh}, {4, 1, openLow, openHigh}},
		newBacks:  {{4, 0, openLow, openHigh}, {8, 1, openLow, openHigh}},
		newBass:   {{8, 1, openLow, mixDark}, {12, 1, openLow, openHigh}},
		newMelody: {{4, 0, mixThin, openHigh}, {8, .8, mixThin, openHigh}, {9, 1, openLow, openHigh}},
		newRest:   {{12, 0, openLow, openHigh}, {16, 1, openLow, openHigh}},
	}},
	// With its lows gone, the old bass keeps its highs, or little of it is left.
	// The new bass lands open, as the change is meant to be heard.
	MixBassKill: {stages: [...]int{0, 4, 8, 12, 16}, lands: 8, fills: []int{7}, lanes: [rideChannels + 1]lane{
		oldDrums:  {{4, 1, openLow, openHigh}, {8, 0, openLow, openHigh}},
		oldMelody: {{4, 1, openLow, openHigh}, {8, .4, openLow, openHigh}, {12, 0, openLow, openHigh}},
		oldBass:   {{8, 1, openLow, openHigh}, {12, 0, openLow, mixDark}},
		newTops:   {{0, 0, openLow, openHigh}, {4, 1, openLow, openHigh}},
		newBacks:  {{4, 0, openLow, openHigh}, {8, 1, openLow, openHigh}},
		newMelody: {{4, 0, mixThin, openHigh}, {8, .8, mixThin, openHigh}, {9, 1, openLow, openHigh}},
		newRest:   {{12, 0, openLow, openHigh}, {16, 1, openLow, openHigh}},
	}},
	// The old parts close once the echo has taken its last beat, so that nothing
	// of them is left when it lets go just before the downbeat.
	MixCut: {stages: [...]int{0, 4, 4, 4, 8}, lands: 4, fills: []int{3}, lanes: [rideChannels + 1]lane{
		oldKick:   mixShut,
		oldDrums:  mixShut,
		oldMelody: mixShut,
		oldBass:   mixShut,
	}},
	MixBreakdown: {stages: [...]int{0, 4, 8, 12, 16}, lands: 12, fills: []int{7, 11}, lanes: [rideChannels + 1]lane{
		oldDrums:  {{0, 1, openLow, openHigh}, {4, 0, openLow, openHigh}},
		oldMelody: {{4, 1, openLow, openHigh}, {8, .5, openLow, 2 * mixDark}, {12, 0, openLow, mixDark}},
		oldBass:   {{4, 1, openLow, openHigh}, {8, .8, openLow, 2 * mixDark}, {12, 0, openLow, mixDark}},
		newMelody: {{8, .6, openLow, openHigh}, {9, 1, openLow, openHigh}, {11, 1, openLow, openHigh}, {12, 1, openLow, openHigh}}, // see lanes
		newTops:   {{9, 0, openLow, openHigh}, {12, 1, openLow, openHigh}},
		newBacks:  {{11.7, 0, openLow, openHigh}, {11.75, 1, openLow, openHigh}}, // the fill, then all of it
		newRest:   {{12, 0, openLow, openHigh}, {16, 1, openLow, openHigh}},
	}},
}

var mixShut = lane{{3.78, 1, openLow, openHigh}, {3.9, 0, openLow, openHigh}}

// mixWeights is how often each style is chosen if the keys go together, and if
// they do not. A blend then has no melody to overlap; the other two have more to
// offer.
var mixWeights = [...][2]int{MixBlend: {3, 2}, MixBassKill: {3, 2}, MixCut: {1, 8}, MixBreakdown: {2, 3}}

const mixCutGap = 3 // other mixes between two cuts, at least: one in four

// PickMixStyle chooses how to mix the groove in p's selected pattern into
// another. Last holds the styles so far, the latest at the end: none comes twice
// running.
func PickMixStyle(r *rand.Rand, p Project, source MixSource, last []MixStyle) MixStyle {
	apart := 1
	if heldKey(p, p.Pattern) != nil || related(p.Key, source.Groove.Key) {
		apart = 0
	}
	options := []MixStyle{}
	for style, weight := range mixWeights {
		if n := len(last); n > 0 && last[n-1] == MixStyle(style) {
			continue
		}
		if style == int(MixCut) {
			if slices.Contains(last[max(0, len(last)-mixCutGap):], MixCut) {
				continue
			}
		}
		for range weight[apart] {
			options = append(options, MixStyle(style))
		}
	}
	return options[r.IntN(len(options))]
}

// mixBareDB is how far under its groove, in LU, a melody that is alone may be,
// and mixMostLift the most it is turned up for that, in dB. A second part is
// made to sit well under the lead, and by itself would leave a hole. A lead that
// is the bass as well waits for the landing with its lows: it is cut at mixBareHz
// and turned up by mixBareLead, a gain, to make up for them.
const (
	mixBareDB   = 7
	mixMostLift = 14
	mixBareHz   = 150
	mixBareLead = 2
)

// bareMelody gets the new groove q ready for a breakdown: it finds the melody
// that comes in alone, or else takes the lead, and works out its lift. A groove
// without either is blended in.
func (m *Mix) bareMelody(q Project) {
	if m.Style != MixBreakdown {
		return
	}
	if m.early = m.melody(); m.early == "" {
		main := mainSynths(m.parts, m.Slot)
		i := slices.IndexFunc(m.parts, func(t Track) bool { return main[t.ID] })
		if i < 0 {
			m.Style = MixBlend
			return
		}
		m.early, m.lift = m.parts[i].ID, mixBareLead
		return
	}
	loud := [2]float64{}
	alongside(2, func(i int) {
		if i == 0 {
			loud[i] = grooveLoudness(q)
		} else {
			loud[i] = partLoudness(&q, q.Track(m.early), m.Slot, 0)
		}
	})
	m.lift = math.Pow(10, max(0, min(mixMostLift, loud[0]-mixBareDB-loud[1]))/20)
}

// lanes are the style's, with a melody that is alone turned up until the rest
// lands.
func (m *Mix) lanes() [rideChannels + 1]lane {
	lanes := m.form().lanes
	if m.Style == MixBreakdown {
		low := lowSynths(m.parts, m.Slot)[m.early]
		lanes[newMelody] = slices.Clone(lanes[newMelody])
		for i := range lanes[newMelody] {
			if p := &lanes[newMelody][i]; p.bar < float64(m.Lands()) {
				p.gain *= m.lift
				if low {
					p.low = mixBareHz
				}
			}
		}
	}
	return lanes
}

func (m *Mix) form() *mixForm { return &mixForms[m.Style] }

// Bars is how long the mix takes.
func (m *Mix) Bars() int { return m.form().stages[mixClear] }

// Leaves is the bar, counted from its start, on which what is left of the old
// groove stops and the key changes.
func (m *Mix) Leaves() int { return m.form().stages[mixDrop] }

// Lands is the bar the new kick and bass come in on. In a breakdown mix the old
// groove has left by then.
func (m *Mix) Lands() int { return m.form().lands }

// Fills are the bars that end in a drum fill; see Player.QueueMixFill.
func (m *Mix) Fills() []int { return m.form().fills }

// Touch is the DJ's touch that belongs to a mix that starts at a bar, or nil.
func (m *Mix) Touch(start float64) *Touch {
	switch lands := start + float64(m.Lands()); m.Style {
	case MixBassKill:
		return NewTouch(BassKill, 2, lands)
	case MixCut:
		return NewTouch(EchoOut, 0, lands)
	}
	return nil
}
