package groove

import "math"

// tomCeiling is where a tom's root pitch, with its tune, begins to stand out of
// a groove (alpha.89, the user's ear). The app stays under it when it chooses a
// pitch itself. A pitch set by hand is left alone.
const tomCeiling = 150. // Hz

func tomTuning(t *Track) float64 { return math.Exp2(t.Parameters["tune"] / 12) }

// lowerTom takes a tom that has just been given a sound down by octaves until
// it is under the ceiling. Its other controls, and so its character, stay.
func lowerTom(t *Track) {
	if t.Kind != Tom {
		return
	}
	for t.Parameters["pitch"]*tomTuning(t) >= tomCeiling {
		t.Parameters["pitch"] = max(40, t.Parameters["pitch"]/2)
	}
}

// tomRun is the pitch of one hit of a run down the toms: share times the root,
// where the run's highest hit is at top times the root. Near the ceiling the
// whole run moves down, so that it falls just as far.
func tomRun(t *Track, share, top float64) float64 {
	root := t.Parameters["pitch"]
	highest := min(300, root*top, max(root, tomCeiling/tomTuning(t)))
	return max(40, highest*share/top)
}
