package desktop

import (
	"fmt"
	"image/color"
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/groove"
)

// Pads and held gestures of the Sampler tab. The keys below work while that
// tab is open, in place of their usual meanings.
const padKeys, holdKeys = "QWERTYUIASDFGHJK", "ZXCV"

const padsPerBank = len(padKeys)

// A grid is lines per bar, as groove.PadDown takes it.
var (
	quantiseNames = []string{"Off", "1/32", "1/16", "1/8", "1/4", "1 bar"}
	quantiseGrids = []int{0, 32, 16, 8, 4, 1}
	rollNames     = []string{"Off", "1/4", "1/8", "1/8 triplet", "1/16", "1/16 triplet", "1/32"}
	rollGrids     = []int{0, 4, 8, 12, 16, 24, 32}
)

// heldPad is the note now held down, by mouse (no key) or keyboard.
type heldPad struct {
	track    string
	pad      int
	key      fyne.KeyName
	recorded bool
	slot     int
	step     int
	clock    float64
}

// pressPad is a pad that acts when pressed and when let go. Unlike a button
// it never takes keyboard focus, so the pad keys keep working after a click.
type pressPad struct {
	widget.BaseWidget
	background  *canvas.Rectangle
	title, hint *canvas.Text
	down, up    func()
	face        padFace
}

// padFace is everything a pad shows, so an unchanged pad is not redrawn.
type padFace struct{ title, hint, fill, ink, border string }

func newPressPad(down, up func()) *pressPad {
	p := &pressPad{down: down, up: up, background: canvas.NewRectangle(color.Transparent), title: canvas.NewText("", color.Black), hint: canvas.NewText("", color.Black)}
	p.background.CornerRadius = 3
	p.background.StrokeWidth = 1
	p.title.TextStyle.Bold = true
	p.title.TextSize, p.hint.TextSize = 13, 11
	p.hint.TextStyle.Monospace = true
	p.ExtendBaseWidget(p)
	return p
}
func (p *pressPad) show(f padFace) {
	if p.face == f {
		return
	}
	resized := p.face.title != f.title || p.face.hint != f.hint
	p.face = f
	p.background.FillColor, p.background.StrokeColor = colour(f.fill), colour(f.border)
	p.title.Text, p.title.Color = f.title, colour(f.ink)
	p.hint.Text, p.hint.Color = f.hint, colour(f.ink)
	if resized {
		p.Refresh()
		return
	}
	p.background.Refresh()
	p.title.Refresh()
	p.hint.Refresh()
}
func (p *pressPad) MouseDown(ev *desktop.MouseEvent) {
	if ev.Button == desktop.MouseButtonPrimary {
		p.down()
	}
}
func (p *pressPad) MouseUp(*desktop.MouseEvent)    { p.up() }
func (p *pressPad) MouseIn(*desktop.MouseEvent)    {}
func (p *pressPad) MouseMoved(*desktop.MouseEvent) {}
func (p *pressPad) MouseOut()                      { p.up() }
func (p *pressPad) MinSize() fyne.Size             { p.ExtendBaseWidget(p); return fyne.NewSize(56, 42) }
func (p *pressPad) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.NewStack(p.background, container.NewCenter(container.NewHBox(p.title, p.hint))))
}

// padCount is how many pads do something: one per slice, or every note from
// the sample's root up.
func padCount(t *groove.Track) int {
	if t == nil || t.Sample == nil {
		return 0
	}
	if groove.Sliced(*t) {
		return len(groove.SliceStarts(*t))
	}
	return 128 - groove.SliceRoot
}

// padDown plays a pad: live through the track while playing, or as a preview
// while stopped.
func (u *UI) padDown(pad int, key fyne.KeyName) {
	s := &u.sampler
	t := u.samplerTrack()
	if pad < 0 || pad >= padCount(t) || len(u.modalOrder) > 0 {
		return
	}
	u.padUp()
	s.down = &heldPad{track: t.ID, pad: pad, key: key}
	note := groove.SliceRoot + pad
	if !u.player.Playing() {
		if u.audioError != nil {
			u.status.SetText("Audio unavailable: " + u.audioError.Error())
		} else if err := u.player.AuditionPad(*t, note); err != nil {
			u.showError(err)
		}
		u.drawPads()
		return
	}
	u.player.PadDown(t.ID, note, 1, quantiseGrids[s.grid], rollGrids[s.roll])
	if !u.audibleTrack(t) {
		u.status.SetText(t.Name + " is muted, so its pads are silent")
	}
	if s.record {
		u.recordPad(s.down, 1)
	}
	u.drawPads()
}
func (u *UI) audibleTrack(t *groove.Track) bool {
	if t.Mute {
		return false
	}
	for _, other := range u.session.Project.Tracks {
		if other.Solo {
			return t.Solo
		}
	}
	return true
}

// padUp lets the held pad go. A recorded hit then takes the length it was
// held for.
func (u *UI) padUp() {
	d := u.sampler.down
	if d == nil {
		return
	}
	u.sampler.down = nil
	u.player.PadUp(d.track)
	t := u.session.Project.Track(d.track)
	if t != nil && !u.player.Playing() && t.Parameters["mode"] > 0 {
		u.player.StopAudition()
	}
	if t != nil && d.recorded && u.player.Playing() {
		pattern := t.Patterns[d.slot]
		held := int(math.Round((u.player.BarClock() - d.clock) * float64(pattern.Resolution)))
		u.recordPad(d, max(1, min(len(pattern.Steps), held)))
	}
	u.drawPads()
}
func (u *UI) padMouseUp() {
	if d := u.sampler.down; d != nil && d.key == "" {
		u.padUp()
	}
}

// recordPad writes a hit held for a number of steps into the pattern now
// playing. The hits of one take undo together.
func (u *UI) recordPad(d *heldPad, held int) {
	s := &u.sampler
	if !d.recorded {
		slot, step, ok := u.player.NearestStep(d.track)
		if !ok || slot != u.session.Project.Pattern || u.player.SongMode() {
			u.status.SetText("Pads record into the pattern you are editing, in Pattern playback")
			return
		}
		d.recorded, d.slot, d.step, d.clock = true, slot, step, u.player.BarClock()
	}
	roll, reversed := rollGrids[s.roll], s.hold == groove.HoldReverse
	u.editMerged("Record pads", fmt.Sprintf("pads %d", s.take), func(p *groove.Project) error {
		t := p.Track(d.track)
		if t == nil || d.step >= len(t.Patterns[d.slot].Steps) {
			return nil
		}
		writeHit(t, d.slot, d.step, held, groove.SliceRoot+d.pad, roll, reversed)
		return nil
	})
}

// writeHit puts a played note into a pattern. A roll becomes one step for
// every few it spans, each repeating its note as often as the roll did.
func writeHit(t *groove.Track, slot, step, held, note, roll int, reversed bool) {
	pattern := &t.Patterns[slot]
	every, repeats := held, 1
	if roll > 0 {
		for every = 1; every*roll%pattern.Resolution != 0; every++ {
		}
		repeats = every * roll / pattern.Resolution
	}
	for at := 0; at < held; at += every {
		hit := groove.DefaultStep()
		hit.Active, hit.Note, hit.Velocity, hit.Length = true, note, 1, min(64, every)
		locks := map[string]float64{}
		if repeats > 1 {
			locks["repeats"] = float64(min(16, repeats))
		}
		if reversed {
			locks["reverse"] = 1 - math.Round(t.Parameters["reverse"])
		}
		if len(locks) > 0 {
			hit.Locks = locks
		}
		pattern.Steps[(step+at)%len(pattern.Steps)] = hit
	}
}

func (u *UI) setPadRecord(on bool) {
	s := &u.sampler
	if on && !s.record {
		s.take++
	}
	s.record = on
	if on && !u.player.Playing() {
		u.status.SetText("Recording pads: press Space to start playback, then play")
	}
	u.syncSampler()
}

// holdDown applies a gesture until holdUp.
func (u *UI) holdDown(hold groove.SampleHold, key fyne.KeyName) {
	t := u.samplerTrack()
	if t == nil || len(u.modalOrder) > 0 {
		return
	}
	if !u.player.Playing() {
		u.status.SetText("Start playback to use the hold pads")
		return
	}
	u.holdUp()
	s := &u.sampler
	s.hold, s.holdKey, s.holdTrack = hold, key, t.ID
	u.player.HoldSample(t.ID, hold)
	u.drawPads()
}
func (u *UI) holdUp() {
	s := &u.sampler
	if s.hold == groove.HoldNothing {
		return
	}
	u.player.HoldSample(s.holdTrack, groove.HoldNothing)
	s.hold = groove.HoldNothing
	u.drawPads()
}

// releaseSampler lets go of everything: on leaving the tab or window, when a
// card opens or playback stops.
func (u *UI) releaseSampler() {
	u.padUp()
	u.holdUp()
	clear(u.sampler.keys)
}

// samplerKey handles the Sampler tab's own keys and reports whether it did.
func (u *UI) samplerKey(key fyne.KeyName) bool {
	if !u.sampling() || len(key) != 1 || u.samplerTrack() == nil {
		return false
	}
	s := &u.sampler
	pad, hold := indexKey(padKeys, key), indexKey(holdKeys, key)
	if pad < 0 && hold < 0 && key != fyne.KeyL {
		return false
	}
	if s.keys[key] {
		return true // the keyboard repeating a held key
	}
	if s.keys == nil {
		s.keys = map[fyne.KeyName]bool{}
	}
	s.keys[key] = true
	switch {
	case pad >= 0:
		u.padDown(s.bank*padsPerBank+pad, key)
	case hold >= 0:
		u.holdDown(groove.SampleHold(hold+1), key)
	default:
		u.setPadRecord(!s.record)
	}
	return true
}
func indexKey(keys string, key fyne.KeyName) int {
	for i := range keys {
		if keys[i:i+1] == string(key) {
			return i
		}
	}
	return -1
}
func (u *UI) samplerKeyUp(key fyne.KeyName) {
	s := &u.sampler
	delete(s.keys, key)
	if s.down != nil && s.down.key == key {
		u.padUp()
	}
	if s.hold != groove.HoldNothing && s.holdKey == key {
		u.holdUp()
	}
}

// drawPads colours the pads: what is held, what is sounding, what is free.
func (u *UI) drawPads() {
	s := &u.sampler
	t := u.samplerTrack()
	if !u.sampling() || t == nil || len(s.pads) == 0 {
		return
	}
	roles := u.scheme.Roles()
	idle := padFace{fill: roles.Panel, ink: roles.Text, border: roles.Border}
	lit := func(fill string) padFace {
		return padFace{fill: fill, ink: u.scheme.TextOn(fill), border: fill}
	}
	sliced, count := groove.Sliced(*t), padCount(t)
	sounding := -1
	if s.wave != nil && s.wave.playing >= 0 && sliced {
		sounding = s.wave.sliceAt(s.wave.playing)
	}
	for i, pad := range s.pads {
		index := s.bank*padsPerBank + i
		f := idle
		switch {
		case s.down != nil && s.down.track == t.ID && s.down.pad == index:
			f = lit(roles.Accent)
		case index >= count:
			f.ink, f.fill = roles.Disabled, roles.Background
		case index == sounding:
			f = lit(roles.Success)
		}
		f.title, f.hint = fmt.Sprint(index+1), padKeys[i:i+1]
		if !sliced && index < count {
			f.title = noteName(groove.SliceRoot + index)
		}
		pad.show(f)
	}
	for i, pad := range s.holds {
		f := idle
		if s.hold == groove.SampleHold(i+1) {
			f = lit(roles.Accent)
		}
		f.title, f.hint = holdNames[i], holdKeys[i:i+1]
		pad.show(f)
	}
}

var holdNames = []string{"Reverse", "Half speed", "Freeze", "Scramble"}
