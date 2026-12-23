package groove

import "math/rand/v2"

// DJ touches (alpha.81): the moves a DJ makes with the whole mix, so that the
// next change lands harder. Each ends on a downbeat, where everything is back
// at once. A Touch is worked out beforehand and never changed: Render only
// follows it, by bar, and plays the mix as it is before and after.

type TouchKind int

const (
	BassDip    TouchKind = iota // the lows thin out
	BassKill                    // the lows are gone
	FilterRide                  // a low cut climbs, then snaps open
	EchoOut                     // the last beat is cut and rings on
	RollUp                      // the last bar repeats in shorter and shorter pieces
	Gap                         // a beat of silence
)

var TouchNames = []string{"Bass dip", "Bass kill", "Filter ride", "Echo out", "Loop roll", "The gap"}

const (
	bassKillHz   = 260 // takes 28 dB off a 50 Hz kick
	touchRelease = 256 // frames before the downbeat at which it lets go, so that the kick is whole
	TouchLongest = 8   // bars
)

type Touch struct {
	Kind      TouchKind
	Bars, End float64    // its length, and the downbeat it ends on by the bar clock
	effect    LiveEffect // Dry if it is only a low cut
	low       lane       // of the low cut, in bars from the end; empty for none
}

func (t *Touch) Start() float64 { return t.End - t.Bars }
func (t *Touch) Name() string   { return TouchNames[t.Kind] }

// NewTouch makes a touch that ends on a downbeat. The bars are for the first
// three kinds; the others have their own length.
func NewTouch(kind TouchKind, bars, end float64) *Touch {
	t := &Touch{Kind: kind, Bars: bars, End: end}
	cut := func(points ...[2]float64) {
		for _, p := range points {
			t.low = append(t.low, ridePoint{p[0], 1, p[1], openHigh})
		}
	}
	switch kind {
	case BassDip:
		cut([2]float64{-bars, openLow + 5}, [2]float64{-bars + .5, 110})
	case BassKill:
		cut([2]float64{-bars, bassKillHz})
	case FilterRide:
		cut([2]float64{-bars, openLow + 5}, [2]float64{-bars * .6, 140}, [2]float64{0, 1100})
	case EchoOut:
		t.Bars, t.effect = .25, EchoCut
	case RollUp: // of the last bar's first beat
		t.Bars, t.effect = .75, LoopRoll
		cut([2]float64{-.75, openLow + 5}, [2]float64{0, 420})
	case Gap:
		t.Bars, t.effect = .25, silence
	}
	return t
}

// SetTouch hands over the next touch, in place of any there is. Nil ends it.
// A touch is also over when the transport starts again.
func (p *Player) SetTouch(t *Touch) {
	if p.bus != nil {
		p.bus.touch.Store(t)
	}
}

type touchChoice struct {
	kind   TouchKind
	bars   []float64
	weight [3]int // by JamAmount
	drop   int    // weight before a Conductor's Drop, where the kick is out already
}

var touchChoices = []touchChoice{
	{BassDip, []float64{2, 4}, [3]int{1, 2, 0}, 1},
	{BassKill, []float64{2, 4}, [3]int{0, 3, 2}, 2},
	{FilterRide, []float64{8}, [3]int{0, 2, 2}, 0},
	{EchoOut, []float64{.25}, [3]int{0, 2, 2}, 3},
	{RollUp, []float64{.75}, [3]int{0, 0, 3}, 3},
	{Gap, []float64{.25}, [3]int{0, 0, 2}, 3},
}

// PickTouch chooses a touch that ends on a downbeat, no more than room bars
// from now, or nil if none fits. It is never the last one again, unless the
// amount has no other.
func PickTouch(r *rand.Rand, amount JamAmount, last *Touch, end, room float64, drop bool) *Touch {
	a := max(0, min(2, int(amount)))
	fits := func(repeat bool) (options []*Touch) {
		for _, c := range touchChoices {
			weight := c.weight[a]
			if drop && weight > 0 {
				weight = c.drop
			}
			if !repeat && last != nil && last.Kind == c.kind {
				continue
			}
			bars := []float64{}
			for _, b := range c.bars {
				if b <= room {
					bars = append(bars, b)
				}
			}
			if len(bars) == 0 {
				continue
			}
			for range weight {
				options = append(options, NewTouch(c.kind, bars[r.IntN(len(bars))], end))
			}
		}
		return
	}
	options := fits(false)
	if len(options) == 0 && amount == JamGentle {
		options = fits(true)
	}
	if len(options) == 0 {
		return nil
	}
	return options[r.IntN(len(options))]
}

// TouchGap is how many bars to leave from one touch to the next: about 64 on
// Evolving, fewer on Wild and more on Gentle, divided by the pace.
func TouchGap(r *rand.Rand, amount JamAmount, pace int) float64 {
	phrases := [3]int{11, 7, 4}[max(0, min(2, int(amount)))] + r.IntN(3)
	return float64(max(1, phrases/clampPace(pace)) * GesturePhrase)
}
