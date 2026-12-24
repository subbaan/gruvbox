package desktop

import (
	"fmt"
	"math"
	"slices"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/groove"
)

type muteRequest struct {
	beat uint64
	mute bool
}
type liveSurface struct {
	rows             *fyne.Container // the whole of Perform
	grid             *fyne.Container
	pads             map[string]*widget.Button
	order            []string // of the pads: track IDs
	pending          map[string]muteRequest
	timing           *keySelect
	cancel           *widget.Button
	clock, countdown *widget.Label
	ticks, meter     []*canvas.Rectangle
	fx               []*effectPad
	held             *effectPad
	keyboard         bool
}

func (u *UI) performing() bool {
	return u.editorTabs != nil && u.editorTabs.Selected() != nil && u.editorTabs.Selected().Text == "Perform"
}
func (u *UI) layoutPerformance() {
	if u.workspace == nil {
		return
	}
	if u.performing() {
		for _, m := range u.jam.macros { // they are not drawn on other tabs
			u.drawMacro(m)
		}
	}
	if u.performing() && u.activeDrawer == nil {
		u.workspace.Trailing.Hide()
		u.window.Canvas().Unfocus()
	} else {
		u.workspace.Trailing.Show()
		u.releaseEffect()
	}
	u.workspace.Refresh()
}

func (u *UI) liveHeader() fyne.CanvasObject {
	l := &u.surface
	l.clock = widget.NewLabelWithStyle("Stopped", fyne.TextAlignLeading, fyne.TextStyle{Monospace: true, Bold: true})
	l.countdown = widget.NewLabel("")
	l.countdown.Importance = widget.HighImportance
	l.countdown.Truncation = fyne.TextTruncateEllipsis
	strip := func(n int, cells *[]*canvas.Rectangle) fyne.CanvasObject {
		grid := container.NewGridWithColumns(n)
		for range n {
			rect := canvas.NewRectangle(colour(u.scheme.Roles().InactiveStep))
			rect.SetMinSize(fyne.NewSize(4, 12))
			*cells = append(*cells, rect)
			grid.Add(rect)
		}
		return grid
	}
	l.ticks, l.meter = nil, nil
	beat := container.NewBorder(nil, nil, container.NewGridWrap(fyne.NewSize(162, 34), l.clock), nil, container.NewPadded(strip(16, &l.ticks)))
	peak := container.NewBorder(nil, nil, widget.NewLabel("OUT"), nil, container.NewPadded(strip(16, &l.meter)))
	return container.NewGridWithColumns(2, beat, container.NewGridWithColumns(2, l.countdown, peak))
}

func (u *UI) drawLiveClock() {
	l := &u.surface
	if !u.performing() || l.clock == nil {
		return
	}
	// A click on a menu or a fader gives it the keyboard, and then the pads' keys
	// would do nothing. While a menu is open, the focus is the menu's own.
	switch u.window.Canvas().Focused().(type) {
	case *keySelect, *keySlider:
		u.window.Canvas().Unfocus()
	}
	if l.held != nil && (len(u.modalOrder) > 0 || !u.player.Playing() || l.keyboard && !keysReach(u.window.Canvas())) {
		u.releaseEffect()
	}
	roles := u.scheme.Roles()
	playing := u.player.Playing()
	clock := u.player.BarClock()
	display := u.player.AudibleBarClock(u.tempo())
	phase := int(display*16) % 16
	title := "Stopped"
	if playing {
		title = fmt.Sprintf("Bar %03d · Beat %d", int(display)+1, phase/4+1)
	}
	setLabel(l.clock, title)
	hint := ""
	if playing {
		due := u.jam.next
		if u.jam.cue != "" {
			due = u.jam.due
		}
		if due > clock && !u.player.SongMode() {
			beats := int(math.Ceil((due - clock) * 4))
			hint = fmt.Sprintf("Jam in %d beat%s", beats, plural(beats))
		}
		if text := u.touchHint(clock); text != "" {
			hint = text
		}
		if _, queued := u.player.Conductor(); queued.Cue != "" {
			beats := int(math.Ceil((math.Floor(clock) + 1 - clock) * 4))
			hint = fmt.Sprintf("%s in %d beat%s", queued.Cue, beats, plural(beats))
		}
		earliest := uint64(0)
		for _, req := range l.pending {
			if earliest == 0 || req.beat < earliest {
				earliest = req.beat
			}
		}
		if earliest > 0 {
			beats := max(1, int(math.Ceil(float64(earliest)-clock*4)))
			hint = fmt.Sprintf("Mute pads in %d beat%s", beats, plural(beats))
		}
	}
	setLabel(l.countdown, hint)
	if u.pace.label != nil {
		setLabel(u.pace.label, u.news())
	}
	paint := func(cell *canvas.Rectangle, c string) {
		if cell.FillColor != colour(c) {
			cell.FillColor = colour(c)
			cell.Refresh()
		}
	}
	level := 0
	if playing {
		level = max(0, min(16, int(16+6*math.Log10(max(.0001, float64(u.player.LivePeak()))))))
	}
	for i, cell := range l.ticks {
		c := roles.InactiveStep
		if i%4 == 0 {
			c = roles.Border
		}
		if playing && i <= phase {
			c = roles.Accent
			if i == phase {
				c = roles.Playback
			}
		}
		paint(cell, c)
		c = roles.InactiveStep
		if i < level {
			c = roles.Success
			if i >= 12 {
				c = roles.Accent
			}
			if i == 15 {
				c = roles.Error
			}
		}
		paint(l.meter[i], c)
	}
}

func (u *UI) mutePanel() fyne.CanvasObject {
	l := &u.surface
	l.grid, l.order = container.NewGridWithColumns(6), nil
	l.pending = make(map[string]muteRequest)
	l.timing = newSelect([]string{"Immediate", "Next beat", "Next bar", "Every 4 bars"}, nil)
	l.timing.SetSelectedIndex(2)
	l.cancel = widget.NewButton("Cancel mutes", func() { clear(l.pending); u.syncMutePads() })
	l.timing.OnChanged = func(string) { clear(l.pending); u.syncMutePads() }
	help := u.helpButton("Tap a track to mute or bring it back. Tap a queued pad again to cancel. Pads on the same beat count as one undo. Use ↑ and ↓ to select a track (›), H to protect it and M to cue it. Timing applies to Pattern playback. While stopped, changes are immediate. Song has its own section mutes. Changing timing or pattern cancels waiting pads.")
	return container.NewVBox(container.NewBorder(nil, nil, container.NewHBox(widget.NewLabelWithStyle("Mute pads", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), l.timing, l.cancel), help), l.grid)
}

func (u *UI) syncMutePads() {
	l := &u.surface
	if l.grid == nil {
		return
	}
	tracks := u.session.Project.Tracks
	if run := u.mix.run; run != nil {
		tracks = slices.DeleteFunc(slices.Clone(tracks), func(t groove.Track) bool { return run.Leaving(t.ID) })
	}
	order := make([]string, len(tracks))
	for i, t := range tracks {
		order[i] = t.ID
	}
	if l.pads == nil || !slices.Equal(l.order, order) {
		for _, pad := range l.pads {
			delete(u.lamps, pad)
		}
		l.grid.Objects, l.order = nil, order
		l.pads = map[string]*widget.Button{}
		for _, t := range tracks {
			id := t.ID
			pad := widget.NewButton("", func() { u.cueMute(id) })
			l.grid.Objects = append(l.grid.Objects, u.withLamp(pad, pad))
			l.pads[id] = pad
		}
		l.grid.Refresh()
		// Fyne loses the new height if another part of the tab changes size in
		// the same frame, which leaves a gap or an overlap below the pads.
		if l.rows != nil {
			l.rows.Layout.Layout(l.rows.Objects, l.rows.Size())
		}
	}
	for id := range l.pending {
		if l.pads[id] == nil || !u.player.Playing() || u.player.SongMode() {
			delete(l.pending, id)
		}
	}
	for _, t := range tracks {
		pad := l.pads[t.ID]
		label := t.Name
		if t.Name == t.Kind.Name() && t.Role != "" {
			label += " · " + t.Role
		}
		level := widget.MediumImportance
		if n := u.vocalRest(t.ID); n > 0 {
			label = fmt.Sprintf("Rests %d · %s", n, label)
		}
		if t.Mute {
			label = "Muted · " + label
			level = widget.DangerImportance
		}
		req, waits := l.pending[t.ID]
		if waits {
			label = "→ Play · " + t.Name
			if req.mute {
				label = "→ Mute · " + t.Name
			}
			level = widget.MediumImportance
		}
		u.cueLamp(pad, waits)
		if t.Hold {
			label = "H · " + label
		}
		if t.ID == u.selected {
			label = "› " + label
		}
		if chars := []rune(label); len(chars) > 21 {
			label = string(chars[:20]) + "…"
		}
		if pad.Text != label || pad.Importance != level {
			pad.Text, pad.Importance = label, level
			pad.Refresh()
		}
		setButtonEnabled(pad, !u.player.SongMode())
	}
	setButtonEnabled(l.cancel, len(l.pending) > 0)
}

func (l *liveSurface) nextMuteBeat(now float64) uint64 {
	interval := []uint64{0, 1, 4, 16}[l.timing.SelectedIndex()]
	if interval == 0 {
		return 0
	}
	return (uint64(now)/interval + 1) * interval
}

func (u *UI) cueMute(id string) {
	l := &u.surface
	t := u.session.Project.Track(id)
	if t == nil || u.player.SongMode() {
		return
	}
	if _, ok := l.pending[id]; ok {
		delete(l.pending, id)
		u.syncMutePads()
		return
	}
	beat := l.nextMuteBeat(u.player.BarClock() * 4)
	if beat == 0 || !u.player.Playing() {
		u.toggleTrackMute(id)
		return
	}
	l.pending[id] = muteRequest{beat, !t.Mute}
	u.syncMutePads()
}

// Keep requests cancellable until shortly before launch. Only then build
// the shared immutable snapshot, so a four-bar wait never freezes edits.
func (u *UI) muteTick() {
	l := &u.surface
	pending := l.pending
	if len(pending) == 0 {
		return
	}
	if !u.player.Playing() || u.player.SongMode() {
		clear(pending)
		u.syncMutePads()
		return
	}
	if len(u.modals) > 0 || u.liveSlider != nil {
		return
	}
	now := u.player.BarClock() * 4
	var due uint64
	for _, req := range pending {
		if due == 0 || req.beat < due {
			due = req.beat
		}
	}
	if float64(due) > now+.35 {
		return
	}
	if float64(due) <= now {
		// A drag or modal can span the boundary. Wait for the same grid again.
		for id, req := range pending {
			if float64(req.beat) <= now {
				req.beat = l.nextMuteBeat(now)
				pending[id] = req
			}
		}
		return
	}
	u.editAtBeat("Live mutes", due, func(p *groove.Project) error {
		for id, req := range pending {
			if req.beat > due {
				continue
			}
			if t := p.Track(id); t != nil {
				t.Mute = req.mute
				delete(u.jam.state.Dropped, id)
			}
			delete(pending, id)
		}
		return nil
	})
}

type effectPad struct {
	widget.Button
	ui     *UI
	key    fyne.KeyName
	effect groove.LiveEffect
}

func (p *effectPad) MouseDown(ev *desktop.MouseEvent) {
	if ev.Button == desktop.MouseButtonPrimary {
		p.ui.pressEffect(p, false)
	}
}
func (p *effectPad) MouseUp(*desktop.MouseEvent) { p.endMouse() }
func (p *effectPad) MouseOut()                   { p.Button.MouseOut(); p.endMouse() }
func (p *effectPad) endMouse() {
	if p.ui.surface.held == p && !p.ui.surface.keyboard {
		p.ui.releaseEffect()
	}
}
func (u *UI) pressEffect(p *effectPad, keyboard bool) {
	if !u.performing() || len(u.modalOrder) > 0 || u.surface.held == p {
		return
	}
	if !u.player.Playing() {
		u.status.SetText("Hold FX work on what is playing: press Space first")
		return
	}
	u.releaseEffect()
	u.surface.held, u.surface.keyboard = p, keyboard
	u.player.HoldEffect(p.effect)
	u.lightPads()
}
func (u *UI) releaseEffect() {
	if pad := u.surface.held; pad != nil {
		u.player.HoldEffect(groove.Dry)
		u.surface.held = nil
		u.lightPads()
	}
}

// effectKeyUp is the window's one key-up handler: held effects and pads.
func (u *UI) effectKeyUp(ev *fyne.KeyEvent) {
	u.samplerKeyUp(ev.Name)
	if pad := u.surface.held; pad != nil && u.surface.keyboard && ev.Name == pad.key {
		u.releaseEffect()
	}
}

func (u *UI) effectPanel() fyne.CanvasObject {
	grid := container.NewGridWithColumns(4)
	u.surface.fx = nil
	for i, name := range []string{"Stutter", "Beat repeat", "Dub echo", "Filter sweep", "Tape stop", "Low cut", "Loop roll", "Echo out"} {
		key := fyne.KeyName(string("QWETYZCV"[i]))
		pad := &effectPad{ui: u, key: key, effect: groove.LiveEffect(i + 1)}
		pad.Text = fmt.Sprintf("%s   [%s]", name, key)
		pad.ExtendBaseWidget(pad)
		grid.Add(u.withLamp(pad, &pad.Button))
		u.surface.fx = append(u.surface.fx, pad)
	}
	if c, ok := u.window.Canvas().(desktop.Canvas); ok {
		c.SetOnKeyUp(u.effectKeyUp)
	}
	help := u.helpButton("Hold a pad or its key, then release to return to the running groove. Stutter repeats a 1/32 note and Beat repeat an eighth note. Dub echo throws a dotted eighth into a stereo delay. Filter sweeps down and Tape stop slows to silence. Low cut takes the bass out until you let go. Loop roll repeats the last beat in shorter and shorter pieces. Echo out cuts the music and lets its last notes ring on. Only the last pad held is active. These master effects are heard live, in Grab and in a recorded set.\n\nAuto makes a DJ's touches by itself while Jam is on. Each ends on the downbeat of a Jam change or of Auto Conductor's Drop, so that the bass and the change arrive together. Gentle thins the bass out for 2 or 4 bars. Evolving can also take it out, ride a filter up over 8 bars or echo out the last beat. Wild adds loop rolls and a beat of silence. It is about one every 64 bars on Evolving, fewer on Gentle and more on Wild; ×2 to ×4 makes them more frequent. The same one never comes twice running, except on Gentle, which has only one. None comes just before or during a mix, and holding a pad ends one.\n\nA pad pulses for the bar before Auto uses it and is lit while it runs. Bass dips, bass kills and filter rides show on Low cut. The beat of silence has no pad.")
	u.touch.button = widget.NewButton("Auto", u.toggleAutoTouches)
	auto := container.NewHBox(u.touch.button, u.paceSelect(&u.touch.pace, func() { u.touch.next = 0 }))
	name := container.NewVBox(widget.NewLabelWithStyle("Hold FX", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), auto)
	return container.NewBorder(nil, nil, name, help, grid)
}
