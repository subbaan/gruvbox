package desktop

import (
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/groove"
)

// waveEditor is the Sampler tab's large waveform. The waveform is one image,
// redrawn only when something it shows changes; the playing position is a line
// moved on top of it, so following playback costs next to nothing.
type waveEditor struct {
	widget.BaseWidget
	ui          *UI
	id          string
	sample      *groove.Sample
	start, end  int
	marks       []int // slice markers, in frames
	mode        int
	loopStart   float64
	sliced      bool
	scheme      string
	shown       sampleView
	drag        waveHandle
	hover       waveHandle
	playing     int // frame under the playhead, or -1
	raster      *canvas.Raster
	numbers     *fyne.Container
	playhead    *canvas.Line
	drawnPlayer float32
}

// waveHandle is something in the waveform that can be dragged.
type waveHandle struct {
	kind  int
	index int // of a slice marker
}

const (
	noHandle = iota
	startHandle
	endHandle
	sliceHandle
	panHandle
)

const waveInset, waveReach float32 = 8, 7

func newWaveEditor(u *UI, id string) *waveEditor {
	w := &waveEditor{ui: u, id: id, playing: -1}
	w.raster = canvas.NewRaster(w.paint)
	w.numbers = container.NewWithoutLayout()
	w.playhead = canvas.NewLine(color.Transparent)
	w.playhead.StrokeWidth = 2
	w.playhead.Hide()
	w.ExtendBaseWidget(w)
	return w
}

// sync takes the track's current state, unless a marker is being dragged.
func (w *waveEditor) sync() {
	t := w.ui.session.Project.Track(w.id)
	if t == nil || t.Sample == nil || w.drag.kind != noHandle && w.drag.kind != panHandle {
		return
	}
	if w.sample != nil && w.sample.Frames() != t.Sample.Frames() {
		delete(w.ui.sampleViews, w.id) // the audio changed length: show all of it
	}
	start, end := groove.SampleRegion(*t)
	marks, mode, loopStart := t.Sample.Slices(), int(t.Parameters["mode"]), t.Parameters["loop_start"]
	sliced := groove.Sliced(*t)
	if w.sample == t.Sample && w.start == start && w.end == end && w.mode == mode && w.loopStart == loopStart &&
		w.sliced == sliced && w.scheme == w.ui.scheme.Name && w.shown == w.view() {
		return
	}
	w.sample, w.start, w.end, w.marks, w.mode, w.loopStart, w.sliced, w.scheme = t.Sample, start, end, marks, mode, loopStart, sliced, w.ui.scheme.Name
	w.Refresh()
}

func (w *waveEditor) view() sampleView {
	v := w.ui.sampleViews[w.id]
	if v.end <= v.start {
		return sampleView{0, 1}
	}
	return v
}
func (w *waveEditor) setView(start, span float64) {
	span = max(min(1, 64/float64(w.sample.Frames())), min(1, span))
	start = max(0, min(1-span, start))
	w.ui.sampleViews[w.id] = sampleView{start, start + span}
	w.Refresh()
}

// zoom scales the view, keeping the audio under x where it is.
func (w *waveEditor) zoom(factor float64, x float32) {
	v := w.view()
	span := v.end - v.start
	at := float64((x - waveInset) / w.plotWidth())
	next := max(min(1, 64/float64(w.sample.Frames())), min(1, span*factor))
	w.setView(v.start+at*(span-next), next)
}

// show fits frames [start, end) with a little room around them.
func (w *waveEditor) show(start, end int) {
	frames := float64(w.sample.Frames())
	span := float64(end-start) / frames
	w.setView(float64(start)/frames-span*.04, span*1.08)
}
func (w *waveEditor) plotWidth() float32 { return max(1, w.Size().Width-2*waveInset) }
func (w *waveEditor) x(frame int) float32 {
	v := w.view()
	return waveInset + float32((float64(frame)/float64(w.sample.Frames())-v.start)/(v.end-v.start))*w.plotWidth()
}
func (w *waveEditor) frame(x float32) int {
	v := w.view()
	at := v.start + float64((x-waveInset)/w.plotWidth())*(v.end-v.start)
	return max(0, min(w.sample.Frames(), int(math.Round(at*float64(w.sample.Frames())))))
}

// handleAt is the marker within reach of x. The trim markers win over a
// slice in the same place.
func (w *waveEditor) handleAt(x float32) waveHandle {
	best, distance := waveHandle{}, waveReach
	try := func(frame int, h waveHandle) {
		if d := float32(math.Abs(float64(w.x(frame) - x))); d < distance {
			best, distance = h, d
		}
	}
	try(w.start, waveHandle{kind: startHandle})
	try(w.end, waveHandle{kind: endHandle})
	for i, f := range w.marks {
		try(f, waveHandle{sliceHandle, i})
	}
	return best
}
func (w *waveEditor) snapped(frame int) int {
	if w.ui.sampler.snap {
		return w.sample.NearestZero(frame)
	}
	return frame
}

func (w *waveEditor) Dragged(ev *fyne.DragEvent) {
	if w.sample == nil {
		return
	}
	if w.drag.kind == noHandle {
		w.drag = w.handleAt(ev.Position.X - ev.Dragged.DX)
		if w.drag.kind == noHandle {
			w.drag.kind = panHandle
		}
	}
	to := w.snapped(w.frame(ev.Position.X))
	switch w.drag.kind {
	case startHandle:
		w.start = max(0, min(w.end-1, to))
	case endHandle:
		w.end = max(w.start+1, min(w.sample.Frames(), to))
	case sliceHandle:
		low, high := 1, w.sample.Frames()-1
		if i := w.drag.index; i > 0 {
			low = w.marks[i-1] + 1
		}
		if i := w.drag.index; i+1 < len(w.marks) {
			high = w.marks[i+1] - 1
		}
		w.marks[w.drag.index] = max(low, min(high, to))
	case panHandle:
		v := w.view()
		span := v.end - v.start
		w.setView(v.start-float64(ev.Dragged.DX/w.plotWidth())*span, span)
		return
	}
	w.Refresh()
}
func (w *waveEditor) DragEnd() {
	drag := w.drag
	w.drag = waveHandle{}
	switch drag.kind {
	case startHandle, endHandle:
		start, end := w.start, w.end
		w.edit("Sample trim", func(t *groove.Track) error { groove.SetSampleRegion(t, start, end); return nil })
	case sliceHandle:
		w.setMarks("Move slice", w.marks)
	}
}
func (w *waveEditor) edit(label string, fn func(*groove.Track) error) {
	w.ui.edit(label, func(p *groove.Project) error {
		t := p.Track(w.id)
		if t == nil || t.Sample == nil {
			return nil
		}
		return fn(t)
	})
	w.sync()
}

// setMarks replaces every marker, inside the trimmed region and outside it.
func (w *waveEditor) setMarks(label string, marks []int) {
	marks = slices.Clone(marks)
	w.edit(label, func(t *groove.Track) error {
		t.Sample = t.Sample.WithSlices(marks)
		if len(marks) > 0 && t.Parameters["slicing"] == groove.SlicingOff {
			t.Parameters["slicing"] = groove.SlicingOn
		}
		return nil
	})
}
func (w *waveEditor) addSlice(frame int) {
	if len(w.marks) >= groove.MaxSlices-1 {
		w.ui.status.SetText("A sample can have 64 slices")
		return
	}
	w.setMarks("Add slice", append(slices.Clone(w.marks), w.snapped(frame)))
}

func (w *waveEditor) DoubleTapped(ev *fyne.PointEvent) {
	if w.sample == nil {
		return
	}
	if h := w.handleAt(ev.Position.X); h.kind == sliceHandle {
		w.setMarks("Remove slice", slices.Delete(slices.Clone(w.marks), h.index, h.index+1))
	} else if h.kind == noHandle {
		w.addSlice(w.frame(ev.Position.X))
	}
}

// sliceAt is the playable slice holding frame, or -1 outside the region.
func (w *waveEditor) sliceAt(frame int) int {
	if frame < w.start || frame >= w.end {
		return -1
	}
	index := 0
	for _, m := range w.marks {
		if m > w.start && m <= frame {
			index++
		}
	}
	return index
}

// Pressing between markers plays what is there until the button is let go.
func (w *waveEditor) MouseDown(ev *desktop.MouseEvent) {
	if ev.Button != desktop.MouseButtonPrimary || w.sample == nil || w.handleAt(ev.Position.X).kind != noHandle {
		return
	}
	frame := w.frame(ev.Position.X)
	index := w.sliceAt(frame)
	switch {
	case index < 0:
		w.ui.status.SetText("Outside the trimmed part: drag Start or End to include it")
	case w.sliced:
		w.ui.padDown(index, "")
	case w.ui.player.Playing():
		w.ui.padDown(0, "")
	default:
		w.ui.auditionFrom(w.id, float64(frame-w.start)/float64(w.end-w.start))
	}
}
func (w *waveEditor) MouseUp(*desktop.MouseEvent) { w.ui.padMouseUp() }

func (w *waveEditor) TappedSecondary(ev *fyne.PointEvent) {
	if w.sample == nil {
		return
	}
	frame, handle := w.frame(ev.Position.X), w.handleAt(ev.Position.X)
	index := w.sliceAt(frame)
	var items []*fyne.MenuItem
	if handle.kind == sliceHandle {
		items = append(items, fyne.NewMenuItem("Remove slice", func() {
			w.setMarks("Remove slice", slices.Delete(slices.Clone(w.marks), handle.index, handle.index+1))
		}))
	} else {
		items = append(items, fyne.NewMenuItem("Add slice here", func() { w.addSlice(frame) }))
	}
	trim := func(start, end int) func() {
		return func() {
			w.edit("Sample trim", func(t *groove.Track) error { groove.SetSampleRegion(t, start, end); return nil })
		}
	}
	items = append(items, fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem("Start here", trim(w.snapped(frame), max(w.end, frame+1))),
		fyne.NewMenuItem("End here", trim(min(w.start, frame-1), w.snapped(frame))))
	if starts := groove.SliceStarts(*w.ui.session.Project.Track(w.id)); index >= 0 && len(starts) > 1 && index < len(starts) {
		from, to := starts[index], w.end
		if index+1 < len(starts) {
			to = starts[index+1]
		}
		items = append(items, fyne.NewMenuItem("Trim to this slice", trim(from, to)), fyne.NewMenuItem("Zoom to this slice", func() { w.show(from, to) }))
	}
	items = append(items, fyne.NewMenuItem("Trim to the whole file", trim(0, w.sample.Frames())))
	widget.ShowPopUpMenuAtPosition(fyne.NewMenu("", items...), w.ui.window.Canvas(), ev.AbsolutePosition)
}

func (w *waveEditor) Scrolled(ev *fyne.ScrollEvent) {
	if w.sample == nil {
		return
	}
	if ev.Scrolled.DY != 0 {
		w.zoom(math.Pow(.8, float64(max(-3, min(3, ev.Scrolled.DY/10)))), ev.Position.X)
	} else if ev.Scrolled.DX != 0 {
		v := w.view()
		span := v.end - v.start
		w.setView(v.start-float64(ev.Scrolled.DX/w.plotWidth())*span, span)
	}
}
func (w *waveEditor) MouseIn(*desktop.MouseEvent) {}
func (w *waveEditor) MouseOut()                   { w.hover = waveHandle{} }
func (w *waveEditor) MouseMoved(ev *desktop.MouseEvent) {
	if w.sample != nil {
		w.hover = w.handleAt(ev.Position.X)
	}
}
func (w *waveEditor) Cursor() desktop.Cursor {
	if w.hover.kind != noHandle {
		return desktop.HResizeCursor
	}
	return desktop.DefaultCursor
}

// setPlaying moves the playhead to a frame, or hides it for -1.
func (w *waveEditor) setPlaying(frame int) {
	w.playing = frame
	if w.sample == nil {
		return
	}
	x := w.x(frame)
	if frame < 0 || x < waveInset || x > w.Size().Width-waveInset {
		if w.playhead.Visible() {
			w.playhead.Hide()
		}
		return
	}
	if w.playhead.Visible() && math.Abs(float64(x-w.drawnPlayer)) < .5 {
		return
	}
	w.drawnPlayer = x
	w.playhead.StrokeColor = colour(w.ui.scheme.Roles().Playback)
	w.playhead.Position1, w.playhead.Position2 = fyne.NewPos(x, 0), fyne.NewPos(x, w.Size().Height)
	w.playhead.Show()
	w.playhead.Refresh()
}

func (w *waveEditor) paint(width, height int) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, max(1, width), max(1, height)))
	if w.sample == nil || w.Size().Width <= 0 || width < 4 || height < 4 {
		return img
	}
	roles := w.ui.scheme.Roles()
	nrgba := func(hex string) color.NRGBA { return colour(hex).(color.NRGBA) }
	outside, plain, shaded := nrgba(roles.Background), nrgba(roles.Panel), nrgba(mixHex(roles.Panel, roles.Text, .08))
	wave, dim, zero := nrgba(roles.Waveform), nrgba(roles.Disabled), nrgba(roles.Border)
	column := func(x, from, to int, c color.NRGBA) {
		if x < 0 || x >= width {
			return
		}
		for y := max(0, from); y < min(height, to); y++ {
			copy(img.Pix[img.PixOffset(x, y):], []uint8{c.R, c.G, c.B, c.A})
		}
	}
	scale := float32(width) / w.Size().Width
	inset := int(waveInset * scale)
	plot := max(1, width-2*inset)
	view := w.view()
	frames := float64(w.sample.Frames())
	bins := make([][2]float32, plot)
	w.sample.Envelope(int(view.start*frames), int(view.end*frames), bins)
	middle := float32(height) / 2
	for px := 0; px < width; px++ {
		frame := int((view.start + float64(px-inset)/float64(plot)*(view.end-view.start)) * frames)
		index := w.sliceAt(frame)
		if px < inset || px >= inset+plot {
			index = -1
		}
		ground, ink := plain, wave
		if index < 0 {
			ground, ink = outside, dim
		} else if index%2 == 1 {
			ground = shaded
		}
		column(px, 0, height, ground)
		if px >= inset && px < inset+plot {
			column(px, int(middle), int(middle)+1, zero)
			b := bins[px-inset]
			top, bottom := middle-b[1]*middle*.92, middle-b[0]*middle*.92
			column(px, int(top), max(int(top)+1, int(bottom)), ink)
		}
	}
	line := func(frame, thick, tab int, hex string, gaps bool) {
		x := int(w.x(frame) * scale)
		if x < inset-1 || x > inset+plot+1 {
			return
		}
		c := nrgba(hex)
		for dx := 0; dx < thick; dx++ {
			for y := 0; y < height; y += 8 {
				to := y + 8
				if gaps {
					to = y + 4
				}
				column(x-thick/2+dx, y, to, c)
			}
		}
		// Tabs mark which lines can be dragged.
		for dx := -tab; dx <= tab; dx++ {
			column(x+dx, 0, tab*2, c)
			column(x+dx, height-tab*2, height, c)
		}
	}
	unit := max(1, int(scale+.5))
	for i, f := range w.marks {
		hex := roles.Slide
		if w.drag == (waveHandle{sliceHandle, i}) {
			hex = roles.Text
		}
		line(f, unit, 0, hex, false)
	}
	if w.mode >= 2 && w.loopStart > 0 {
		line(w.start+int(w.loopStart*float64(w.end-w.start)), unit, 0, roles.Success, true)
	}
	line(w.start, 2*unit, 3*unit, roles.Marker, false)
	line(w.end, 2*unit, 3*unit, roles.Marker, false)
	return img
}

// number labels each slice with the pad that plays it, where there is room.
func (w *waveEditor) number() {
	w.numbers.Objects = nil
	if w.sample == nil || w.Size().Width <= 0 {
		return
	}
	starts := []int{w.start}
	for _, m := range w.marks {
		if m > w.start && m < w.end {
			starts = append(starts, m)
		}
	}
	if len(starts) > 1 {
		ink := colour(w.ui.scheme.Roles().Text)
		for i, f := range starts {
			to := w.end
			if i+1 < len(starts) {
				to = starts[i+1]
			}
			x := w.x(f)
			text := canvas.NewText(strconv.Itoa(i+1), ink)
			text.TextSize = 10
			if size := text.MinSize(); x < waveInset-1 || w.x(to)-x < size.Width+5 || x+size.Width > w.Size().Width {
				continue
			}
			text.Move(fyne.NewPos(x+5, 2))
			text.Resize(text.MinSize())
			w.numbers.Objects = append(w.numbers.Objects, text)
		}
	}
	w.numbers.Refresh()
}

func (w *waveEditor) CreateRenderer() fyne.WidgetRenderer { return &waveEditorRenderer{w} }

type waveEditorRenderer struct{ w *waveEditor }

func (r *waveEditorRenderer) MinSize() fyne.Size { return fyne.NewSize(300, 150) }
func (r *waveEditorRenderer) Destroy()           {}
func (r *waveEditorRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.w.raster, r.w.numbers, r.w.playhead}
}
func (r *waveEditorRenderer) Layout(size fyne.Size) {
	r.w.raster.Resize(size)
	r.w.numbers.Resize(size)
	r.w.number()
}
func (r *waveEditorRenderer) Refresh() {
	r.w.shown = r.w.view()
	r.w.raster.Refresh()
	r.w.number()
	r.w.drawnPlayer = -1
	r.w.setPlaying(r.w.playing)
}
