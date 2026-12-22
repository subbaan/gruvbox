package groove

import (
	"math"
	"math/rand/v2"
)

// Automatic movement for a jam (alpha.75): Drift glides the Perform faders and
// PickGesture chooses Conductor moves. Neither edits the project. The desktop
// lays the fader values over what it publishes (MacroValues.Over) and queues
// the moves as if they had been pressed.

// driftFader is how one fader likes to move.
type driftFader struct {
	reach float64 // share of the amount's travel it uses
	lean  float64 // -1 to 1: how much it prefers up while the jam builds, and down while it releases
	dips  bool    // it only goes below its centre
}

var driftFaders = [MacroCount]driftFader{
	Brightness:     {reach: 1, lean: .6},
	ResonanceMacro: {reach: .6, lean: .3},
	Space:          {reach: 1, lean: -.6},
	DriveMacro:     {reach: .6, lean: .5},
	Movement:       {reach: 1},
	Percussion:     {reach: 1, lean: .7, dips: true},
	Width:          {reach: 1},
	AcidMacro:      {reach: .8, lean: .6},
}

// driftTravel is how far faders go, in percent, and driftMoving how many glide
// at once, by JamAmount. A few at a time can be heard; all eight are a blur.
var driftTravel = [3]float64{25, 45, 70}
var driftMoving = [3]int{2, 3, 3}

const (
	driftHome = 2.  // bars to ease back to the centre when a fader stops drifting
	driftRest = 16. // bars a fader is left alone after the user moves it
)

type driftLane struct {
	from, to     float64
	length, done float64 // bars; length is 0 while the fader stands still
	rest         float64 // bars before it may set off again
	homing       bool
}

func (l *driftLane) value() float64 {
	if l.length == 0 {
		return l.to
	}
	x := l.done / l.length
	return l.from + (l.to-l.from)*x*x*(3-2*x) // ease in and out
}

func (l *driftLane) glide(to, bars float64) {
	*l = driftLane{from: l.value(), to: to, length: bars}
}

// Drift is where the faders are and where they are going. The zero value is
// ready to use once Rand is set.
type Drift struct {
	Rand  *rand.Rand
	lanes [MacroCount]driftLane
	gap   float64 // bars before another fader may set off
}

func (d *Drift) Values() (values MacroValues) {
	for i := range d.lanes {
		values[i] = d.lanes[i].value()
	}
	return
}

// Take hands a fader to the user: it is at the centre again, as a drag moves
// the controls themselves, and rests before drifting on.
func (d *Drift) Take(slot int) { d.lanes[slot] = driftLane{rest: driftRest} }

// Clear puts every fader back at once.
func (d *Drift) Clear() { d.lanes, d.gap = [MacroCount]driftLane{}, 0 }

// Advance moves time on by some bars. Faders that are not ready (switched
// off, or with nothing to move) ease back to the centre.
func (d *Drift) Advance(bars float64, amount JamAmount, rising bool, ready [MacroCount]bool) {
	d.gap = max(0, d.gap-bars)
	moving := 0
	waiting := []int{}
	for i := range d.lanes {
		l := &d.lanes[i]
		if l.length > 0 {
			if l.done += bars; l.done >= l.length-1e-9 {
				*l = driftLane{to: l.to, rest: 2 + 10*d.Rand.Float64()}
			}
		} else {
			l.rest = max(0, l.rest-bars)
		}
		switch {
		case !ready[i]:
			if l.value() != 0 && !l.homing {
				l.glide(0, driftHome)
				l.homing = true
			}
		case l.length > 0:
			moving++
		case l.rest == 0:
			waiting = append(waiting, i)
		}
	}
	level := max(0, min(2, int(amount)))
	if moving >= driftMoving[level] || d.gap > 0 || len(waiting) == 0 {
		return
	}
	slot := waiting[d.Rand.IntN(len(waiting))]
	d.setOff(slot, driftTravel[level], rising)
	d.gap = 1 + float64(d.Rand.IntN(3)) // so that they do not all start together
}

// setOff starts one glide, always far enough to hear.
func (d *Drift) setOff(slot int, travel float64, rising bool) {
	l, f := &d.lanes[slot], driftFaders[slot]
	travel *= f.reach
	now := l.value()
	lean := f.lean
	if !rising {
		lean = -lean
	}
	to := travel * (.6 + .4*d.Rand.Float64())
	if d.Rand.Float64() >= .5+lean/2 {
		to = -to
	}
	if f.dips {
		to = min(0, to)
	}
	if now != 0 && d.Rand.Float64() < .35 || math.Abs(to-now) < travel*.4 {
		to = 0
	}
	if math.Abs(to-now) < travel*.4 { // it stands at, or near, the centre
		to = -travel * (.6 + .4*d.Rand.Float64())
		if now < 0 && !f.dips {
			to = -to
		}
	}
	l.glide(to, 8+float64(d.Rand.IntN(9)))
}

// Gesture is a Conductor move a jam makes by itself: the cue, how many bars it
// takes and how many it is held before the Drop.
type Gesture struct {
	Cue        ConductorCue
	Bars, Hold int
}

// The moves suit where the jam is: they build at the top of its wave and strip
// down at the bottom. Gentle ones never take the kick out.
var (
	risingGestures = [3][]Gesture{
		{{Build, 8, 4}},
		{{Rise, 8, 2}, {Rise, 8, 4}, {Build, 8, 4}},
		{{Rise, 4, 2}, {Rise, 8, 2}, {Rise, 16, 4}, {Build, 4, 4}},
	}
	fallingGestures = [3][]Gesture{
		{{Strip, 8, 4}},
		{{Break, 8, 2}, {Break, 8, 4}, {Strip, 4, 4}},
		{{Break, 4, 2}, {Break, 8, 4}, {Strip, 4, 4}},
	}
)

// PickGesture chooses a jam's next Conductor move.
func PickGesture(r *rand.Rand, amount JamAmount, rising bool) Gesture {
	list := fallingGestures
	if rising {
		list = risingGestures
	}
	choices := list[max(0, min(2, int(amount)))]
	return choices[r.IntN(len(choices))]
}

// GesturePhrase is the grid, in bars, that automatic moves start on.
const GesturePhrase = 8

// GestureGap is how many bars to leave before the next move, in whole phrases.
func GestureGap(r *rand.Rand, amount JamAmount) int {
	phrases := [3]int{9, 6, 4}[max(0, min(2, int(amount)))]
	return (phrases + r.IntN(3)) * GesturePhrase
}

// Turning reports whether the jam is at the top or bottom of its wave.
func (s JamState) Turning() bool { return s.Moves > 0 && s.Moves%(jamWave/2) == 0 }
