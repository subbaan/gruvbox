package groove

import "math"

// Mixing decks (alpha.79). While one groove mixes into another, their tracks
// run through channels like those of a DJ's mixer: a fader, a low cut and a
// high cut each. A Ride says where these are at every bar. It is worked out
// beforehand and never changed, so Render only follows it.

const (
	rideChannels = 9     // 0 stands for none
	openLow      = 20.   // Hz: a low cut at or under this is out of the way
	openHigh     = 20000 // Hz: likewise a high cut at or over this
	stripFrames  = 32    // frames between looks at the ride
	stripFade    = 1. / 256
)

// ridePoint is where a channel's controls are at a bar.
type ridePoint struct {
	bar       float64
	gain      float64
	low, high float64 // cuts, in Hz
}

// lane is a channel's movement: straight lines between its points, the cuts
// by octaves. It stands still before the first and after the last.
type lane []ridePoint

func (l lane) at(bar float64) ridePoint {
	if len(l) == 0 {
		return ridePoint{gain: 1, low: openLow, high: openHigh}
	}
	if bar <= l[0].bar {
		return l[0]
	}
	for i := 1; i < len(l); i++ {
		a, b := l[i-1], l[i]
		if bar < b.bar {
			x := (bar - a.bar) / (b.bar - a.bar)
			return ridePoint{bar, a.gain + (b.gain-a.gain)*x, a.low * math.Pow(b.low/a.low, x), a.high * math.Pow(b.high/a.high, x)}
		}
	}
	return l[len(l)-1]
}

// Ride moves the channels. Its bars count from start, on the bar clock.
type Ride struct {
	start    float64
	channels map[string]int // by track ID; a track that is not here goes straight to the mix
	lanes    [rideChannels + 1]lane
	from     *Ride // the ride this is a change to, or nil
}

// Release is a ride that lets go of every control, quickly but without a click.
func (r *Ride) Release() *Ride {
	if r == nil {
		return nil
	}
	return &Ride{channels: r.channels, from: r.first()}
}

// Later is the same ride some bars later, for when a mix has to wait.
func (r *Ride) Later(bars float64) *Ride {
	return &Ride{start: r.start + bars, channels: r.channels, lanes: r.lanes, from: r.first()}
}

func (r *Ride) first() *Ride {
	if r == nil || r.from == nil {
		return r
	}
	return r.from
}

// SetRide hands over a ride, which starts with the next Publish. It ends when
// the transport starts again.
func (p *Player) SetRide(r *Ride) { p.ride = r }

func (r *Ride) channel(t Track) int {
	if r == nil || t.Hold {
		return 0
	}
	return r.channels[t.ID]
}

// cutFilter is a 12 dB/octave filter that fades in and out of the path, so
// that switching it does not click. With a mix of 0 it does nothing.
type cutFilter struct {
	on         bool
	mix        float32
	a1, a2, a3 float32
	one, two   stereo
}

func (c *cutFilter) tune(hz float64, on bool) {
	if c.on = on; !on {
		return
	}
	g := math.Tan(math.Pi * min(hz, SampleRate*.49) / SampleRate)
	a1 := 1 / (1 + g*(g+math.Sqrt2))
	c.a1, c.a2, c.a3 = float32(a1), float32(g*a1), float32(g*g*a1)
}

func (c *cutFilter) process(x stereo, highs bool) stereo {
	if c.on {
		c.mix = min(1, c.mix+stripFade)
	} else if c.mix > 0 {
		if c.mix -= stripFade; c.mix <= 0 {
			c.mix, c.one, c.two = 0, stereo{}, stereo{}
		}
	}
	if c.mix == 0 {
		return x
	}
	for ch, in := range x {
		v3 := in - c.two[ch]
		band := c.a1*c.one[ch] + c.a2*v3
		out := c.two[ch] + c.a2*c.one[ch] + c.a3*v3
		c.one[ch], c.two[ch] = 2*band-c.one[ch], 2*out-c.two[ch]
		if highs {
			out = in - math.Sqrt2*band - out
		}
		x[ch] = in + (out-in)*c.mix
	}
	return x
}

// strip is one channel at work. Only Render touches it.
type strip struct {
	gain, target float32
	low, high    cutFilter
}

func (s *strip) set(p ridePoint) {
	s.target = float32(p.gain)
	s.low.tune(p.low, p.low > openLow)
	s.high.tune(p.high, p.high < openHigh)
}

// jump puts the controls where they are going at once.
func (s *strip) jump(p ridePoint) {
	*s = strip{}
	s.set(p)
	s.gain = s.target
	if s.low.on {
		s.low.mix = 1
	}
	if s.high.on {
		s.high.mix = 1
	}
}

func (s *strip) process(x stereo) stereo {
	if s.gain < s.target {
		s.gain = min(s.target, s.gain+stripFade)
	} else if s.gain > s.target {
		s.gain = max(s.target, s.gain-stripFade)
	}
	x = s.high.process(s.low.process(x, true), false)
	x[0] *= s.gain
	x[1] *= s.gain
	return x
}

// decks follows the ride. Only Render touches it.
type decks struct {
	ride, over *Ride // over has ended with the transport and stays so
	strips     [rideChannels + 1]strip
	sums       [rideChannels + 1]stereo
	wait       int // frames to the next look at the ride
}

// adopt takes the ride a project was published with.
func (d *decks) adopt(r *Ride, bar float64) {
	if r.first() == d.over {
		r = nil
	}
	if r == d.ride {
		return
	}
	if r != nil && r.first() != d.ride.first() { // else it carries on from where the controls are
		for i := range d.strips {
			d.strips[i].jump(r.lanes[i].at(bar - r.start))
		}
	}
	d.ride, d.wait = r, 0
}

// end drops the ride for good.
func (d *decks) end(r *Ride) { d.ride, d.over = nil, r.first() }

// mix takes what the tracks have put in the channels for one frame.
func (d *decks) mix(bar float64) (out stereo) {
	if d.wait == 0 {
		d.wait = stripFrames
		for i := range d.strips {
			d.strips[i].set(d.ride.lanes[i].at(bar - d.ride.start))
		}
	}
	d.wait--
	for i := 1; i < len(d.strips); i++ {
		x := d.strips[i].process(d.sums[i])
		out[0] += x[0]
		out[1] += x[1]
		d.sums[i] = stereo{}
	}
	return
}
