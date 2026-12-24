package desktop

import (
	"fmt"
	"math"

	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/groove"
)

// touchMode makes a DJ's touches while Jam is on (alpha.81). Each ends on the
// downbeat of one of Jam's changes or of Auto Conductor's Drop, so that the
// bass and the change arrive together. If Jam's changes are far apart, the start
// of a phrase will do.
type touchMode struct {
	on     bool
	pace   int           // 1 to groove.AutoPaces
	next   float64       // bar clock from which another may end; 0 = not scheduled
	run    *groove.Touch // chosen or playing, or nil
	drop   bool          // it ends on the Conductor's Drop
	sent   bool          // the player has it
	noted  bool          // it is in the track list
	last   *groove.Touch
	button *widget.Button
}

func (u *UI) toggleAutoTouches() {
	u.touch.on = !u.touch.on
	u.touch.next = 0
	u.autoChanged("DJ touches", u.touch.on)
}

// touchingAt reports whether the touch that is playing goes on past a bar.
// Mixes and Auto Conductor let it finish.
func (u *UI) touchingAt(bar float64) bool { return u.touch.sent && u.touch.run.End > bar }

func (u *UI) touchTick() {
	t := &u.touch
	clock := u.player.BarClock()
	if !t.on || !u.jam.on || !u.player.Playing() || u.player.SongMode() {
		u.dropTouch()
		t.next = 0
		return
	}
	if u.jam.rand == nil {
		u.jam.rand = newRand()
	}
	gap := func(from float64) float64 {
		return from + groove.TouchGap(u.jam.rand, u.jam.state.Amount, t.pace)
	}
	if t.next == 0 || t.next > clock+200 { // 200: the clock has started again
		t.next = gap(math.Floor(clock))
	}
	if t.run != nil {
		switch {
		case clock >= t.run.End:
			t.next = gap(t.run.End)
			t.run, t.sent = nil, false
		case !u.touchFits(clock) || t.run.Start() > clock+2*groove.TouchLongest:
			u.dropTouch()
			t.next = max(t.next, math.Floor(clock)+groove.GesturePhrase)
		case !t.sent && clock >= t.run.Start()-jamLead:
			t.sent, t.noted = true, false
			u.player.SetTouch(t.run)
		case t.sent && !t.noted && clock >= t.run.Start():
			t.noted = true
			u.noteSet(t.run.Start(), "Touch · "+t.run.Name(), true)
		}
		return
	}
	end, drop := u.touchEnd()
	room, due := end-clock-2*jamLead, t.next
	if drop { // better a little early on the Drop than just after it
		due -= groove.GesturePhrase
	}
	if end < due || room > groove.TouchLongest+.5 || u.liveSlider != nil { // .5: so that the longest still fits
		return
	}
	touch := groove.PickTouch(u.jam.rand, u.jam.state.Amount, t.last, end, room, drop)
	if touch == nil {
		return
	}
	t.run, t.drop, t.last = touch, drop, touch
	if !u.touchFits(clock) {
		t.run = nil
		t.next = math.Floor(clock) + groove.GesturePhrase
	}
}

// touchEnd is the first downbeat on which the next touch may end, or 0.
func (u *UI) touchEnd() (end float64, drop bool) {
	if u.auto.gesture != nil {
		return u.auto.drop, true
	}
	if u.jam.next == 0 {
		return 0, false
	}
	return u.jamLanding(max(u.touch.next, u.player.BarClock()+1)), false
}

// touchFits reports whether nothing is in the way of the touch that is chosen
// or playing.
func (u *UI) touchFits(clock float64) bool {
	t := &u.touch
	if u.surface.held != nil {
		return false
	}
	if t.sent && clock >= t.run.End-2*jamLead { // what is next is already cued for its last downbeat
		return true
	}
	if u.mix.run != nil || u.player.QueuedPattern() >= 0 {
		return false
	}
	if m := u.mix.next; m > 0 && !t.sent && m < t.run.End+groove.GesturePhrase { // a mix is a touch of its own
		return false
	}
	if t.drop {
		return u.auto.gesture != nil && u.auto.drop == t.run.End
	}
	return !u.conducting()
}

// dropTouch lets everything back in at once.
func (u *UI) dropTouch() {
	t := &u.touch
	if t.sent {
		u.player.SetTouch(nil)
	}
	t.run, t.sent = nil, false
}

// touchHint counts down to the end of a touch that is playing, or is "".
func (u *UI) touchHint(clock float64) string {
	t, sent := u.touchUp()
	if !sent || clock < t.Start() || clock >= t.End {
		return ""
	}
	beats := int(math.Ceil((t.End - clock) * 4))
	return fmt.Sprintf("%s · back in %d beat%s", t.Name(), beats, plural(beats))
}
