package desktop

import (
	"testing"

	"github.com/subbaan/gruvbox/groove"
)

// Every way of making new parts leaves them balanced: balancing them again
// changes nothing, and some needed it.
func TestNewPartsAreBalanced(t *testing.T) {
	u, _ := redesignUI(t)
	trimmed := 0
	check := func(what string, p groove.Project, chosen func(groove.Track) bool) {
		t.Helper()
		again := p.Clone()
		groove.Balance(&again, chosen)
		for i, track := range p.Tracks {
			if track.Trim != again.Tracks[i].Trim {
				t.Errorf("%s: %s has a %.1f dB trim, balanced is %.1f", what, track.Name, track.Trim, again.Tracks[i].Trim)
			}
			if track.Trim != 0 {
				trimmed++
			}
		}
	}
	all := func(groove.Track) bool { return true }
	p, _ := randomStartup()
	check("startup", p, all)
	u.randomiseGroove()
	check("Randomise all", u.session.Project, all)
	u.randomiseLineup()
	check("Randomise lineup", u.session.Project, all)
	u.addTrackOf(groove.Tom)
	check("Add track", u.session.Project, func(t groove.Track) bool { return t.ID == u.selected })
	if u.selectedTrack().Kind != groove.Tom {
		t.Fatal("the new track is not selected")
	}
	if trimmed == 0 {
		t.Fatal("nothing was ever trimmed")
	}
}
