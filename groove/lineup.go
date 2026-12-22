package groove

import (
	"fmt"
	"math/rand/v2"
)

// RandomiseLineup generates a new set of tracks for the selected slot.
// Projects share tracks between slots, so only tracks exclusive to this
// slot can be replaced. Held tracks, samples and section references survive.
func RandomiseLineup(p *Project, r *rand.Rand) string {
	return RerollOptions{}.Lineup(p, r)
}

func (o RerollOptions) Lineup(p *Project, r *rand.Rand) string {
	style := o.style(r)
	steps := o.steps(style, r)
	layout := style.chooseLayout(r, steps)
	// Some grooves have a third or fourth voice. Repeated Duals use
	// different roles, so a pad can sit underneath a stab or melody.
	for _, kind := range []Kind{Dual, Dual, SH101}[:r.IntN(4)] {
		layout = append(layout, layoutPart{kind, true})
	}

	slot := p.Pattern
	protected := map[string]bool{}
	for _, section := range p.Song {
		for id := range section.Mutes {
			protected[id] = true
		}
	}
	kept := make([]Track, 0, len(p.Tracks))
	playing := map[Kind]int{}
	for _, t := range p.Tracks {
		if t.Hold || t.Kind == Sampler || protected[t.ID] || trackUsedOutside(t, slot) {
			kept = append(kept, t)
			if hasNotes(t.Patterns[slot]) && !t.Mute {
				playing[t.Kind]++
			}
		}
	}
	add := layout[:0]
	for _, part := range layout {
		if playing[part.kind] > 0 {
			playing[part.kind]--
		} else {
			add = append(add, part)
		}
	}
	removed := len(p.Tracks) - len(kept)
	p.Tracks = kept
	fresh := len(kept) == 0 && len(p.Song) == 0
	if fresh && !o.KeepTempo {
		p.BPM = float64(int(style.bpm.pick(r)))
	}
	if fresh && !o.KeepSwing {
		p.Swing = float64(int(style.swing.pick(r)*100)) / 100
	}
	if p.Key == nil || (fresh && !o.KeepKey) {
		key := RandomKey(r, style.scales)
		p.Key = &key
	}
	p.Style = style.Name
	appendLayout(p, style, add, steps, r)
	return fmt.Sprintf("%s · %d tracks added, %d removed", GrooveInfo(style.Name, *p), len(add), removed)
}

func trackUsedOutside(t Track, slot int) bool {
	for i, pattern := range t.Patterns {
		if i != slot && !pattern.blank() {
			return true
		}
	}
	return false
}
