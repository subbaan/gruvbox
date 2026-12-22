package groove

import (
	"math/rand/v2"
	"reflect"
	"testing"
)

func TestRandomiseLineupPreservesSharedTracksAndCanLayerDuals(t *testing.T) {
	p := NewProject()
	p.Pattern = 9
	p.Tracks[0].Hold = true
	p.Tracks[1].Patterns[2].Steps[0].Locks = map[string]float64{"cutoff": .5}
	p.Tracks = append(p.Tracks, NewTrack(Sampler, 0))
	section := NewSongSection(2)
	section.Mutes = map[string]bool{p.Tracks[2].ID: true}
	p.Song = []SongSection{section}
	before := p.Clone()
	multipleDuals := false
	for seed := uint64(0); seed < 20; seed++ {
		p = before.Clone()
		RandomiseLineup(&p, rand.New(rand.NewPCG(seed, 3)))
		if err := p.Validate(); err != nil {
			t.Fatal(err)
		}
		for _, i := range []int{0, 1, 2, 6} {
			track := before.Tracks[i]
			if !reflect.DeepEqual(p.Track(track.ID), &track) {
				t.Fatalf("protected track %s changed", track.Name)
			}
		}
		if p.Track(before.Tracks[3].ID) != nil || !reflect.DeepEqual(p.Song, before.Song) || p.BPM != before.BPM {
			t.Fatal("lineup did not replace eligible tracks or preserve song timing")
		}
		roles := map[string]bool{}
		for _, track := range p.Tracks {
			if track.Kind == Dual && hasNotes(track.Patterns[p.Pattern]) {
				roles[track.Role] = true
			}
			if before.Track(track.ID) == nil && trackUsedOutside(track, p.Pattern) {
				t.Fatal("generated material outside the selected pattern")
			}
		}
		multipleDuals = multipleDuals || len(roles) >= 2
	}
	if !multipleDuals {
		t.Fatal("no generated lineup used two different Dual parts")
	}
}
