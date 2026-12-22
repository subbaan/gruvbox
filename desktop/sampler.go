package desktop

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	fynetheme "fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/config"
	"github.com/subbaan/gruvbox/groove"
)

// samplerSurface is the Sampler tab: a sample editor above playable pads. Its
// settings are how the tab behaves, not part of the project.
type samplerSurface struct {
	root   *fyne.Container
	binder binder
	key    string // what the tab was last built for
	track  string // the sampler last shown, for when another track is selected
	wave   *waveEditor
	pads   []*pressPad
	holds  []*pressPad
	turn   *widget.Button // what a vocal is doing; see vocal.go
	bank   int

	snap        bool
	sensitivity float64
	grid, roll  int
	latency     groove.Latency

	down      *heldPad
	hold      groove.SampleHold
	holdKey   fyne.KeyName
	holdTrack string
	keys      map[fyne.KeyName]bool // pad keys now down
	record    bool
	take      int

	grabBars, grabbing int // the length offered; the length being fetched
	resampling         bool
}

const samplerTab = "Sampler"

func (u *UI) sampling() bool {
	return u.editorTabs != nil && u.editorTabs.Selected() != nil && u.editorTabs.Selected().Text == samplerTab
}

// samplerTrack is the track the tab works on: the selected one if it is a
// sampler, otherwise the one shown last, otherwise the first there is.
func (u *UI) samplerTrack() *groove.Track {
	s := &u.sampler
	if t := u.selectedTrack(); t != nil && t.Kind == groove.Sampler {
		s.track = t.ID
		return t
	}
	if t := u.session.Project.Track(s.track); t != nil && t.Kind == groove.Sampler {
		return t
	}
	for i := range u.session.Project.Tracks {
		if t := &u.session.Project.Tracks[i]; t.Kind == groove.Sampler {
			s.track = t.ID
			return t
		}
	}
	return nil
}

func (u *UI) samplerPanel() fyne.CanvasObject {
	u.sampler = samplerSurface{root: container.NewStack(), snap: true, sensitivity: 50, grid: 2, grabBars: 2, latency: u.sampler.latency}
	return container.NewScroll(container.NewPadded(u.sampler.root))
}

// syncSampler updates the tab while it is open. It is rebuilt only when it
// would hold different widgets.
func (u *UI) syncSampler() {
	s := &u.sampler
	if s.root == nil || !u.sampling() {
		return
	}
	t := u.samplerTrack()
	var key strings.Builder
	key.WriteString(u.scheme.Name)
	for _, track := range u.session.Project.Tracks {
		if track.Kind == groove.Sampler {
			key.WriteString("|" + track.ID + track.Name)
		}
	}
	if t != nil {
		fmt.Fprintf(&key, "|%s %t", t.ID, t.Sample != nil)
	}
	if key.String() == s.key {
		s.binder.sync()
		u.drawPads()
		return
	}
	u.releaseSampler()
	s.key = key.String()
	s.wave, s.pads, s.holds, s.turn = nil, nil, nil, nil
	u.building(&s.binder, func() {
		s.root.Objects = []fyne.CanvasObject{u.samplerContent(t)}
	})
	s.root.Refresh()
	u.drawPads()
}

// samplerTick follows playback; it runs with the other live displays.
func (u *UI) samplerTick() {
	u.pollGrab()
	s := &u.sampler
	if !u.sampling() {
		return
	}
	if s.down != nil || s.hold != groove.HoldNothing || len(s.keys) > 0 {
		// Something else took the keyboard, so no key-up will come.
		stolen := u.window.Canvas().Focused() != nil && (len(s.keys) > 0 || s.holdKey != "" && s.hold != groove.HoldNothing)
		if stolen || len(u.modalOrder) > 0 {
			u.releaseSampler()
		}
	}
	if s.hold != groove.HoldNothing && !u.player.Playing() {
		u.holdUp()
	}
	if t := u.samplerTrack(); t != nil && s.wave != nil {
		u.drawVocal(t.ID)
		if at := u.player.SamplePosition(t.ID); at != s.wave.playing {
			s.wave.setPlaying(at)
			u.drawPads()
		}
	}
}

// unfocus gives the keyboard back to the pads after a control was used.
func (u *UI) unfocus() {
	if u.sampling() {
		u.window.Canvas().Unfocus()
	}
}

// editSampler changes the tab's track as one undoable edit.
func (u *UI) editSampler(label string, fn func(*groove.Track) error) {
	t := u.samplerTrack()
	if t == nil {
		return
	}
	id := t.ID
	u.edit(label, func(p *groove.Project) error { return fn(p.Track(id)) })
}

func menuBelow(u *UI, anchor fyne.CanvasObject, items []*fyne.MenuItem) {
	at := fyne.CurrentApp().Driver().AbsolutePositionForObject(anchor).Add(fyne.NewPos(0, anchor.Size().Height))
	widget.ShowPopUpMenuAtPosition(fyne.NewMenu("", items...), u.window.Canvas(), at)
}

func (u *UI) samplerContent(t *groove.Track) fyne.CanvasObject {
	s := &u.sampler
	grab := widget.NewButtonWithIcon("Grab", fynetheme.MenuDropDownIcon(), nil)
	grab.IconPlacement = widget.ButtonIconTrailingText
	grab.OnTapped = func() {
		var items []*fyne.MenuItem
		for _, bars := range groove.GrabBars {
			items = append(items, fyne.NewMenuItem(fmt.Sprintf("Last %d bar%s", bars, plural(bars)), func() { u.grab(bars) }))
		}
		menuBelow(u, grab, items)
	}
	resample := widget.NewButtonWithIcon("Resample", fynetheme.MenuDropDownIcon(), nil)
	resample.IconPlacement = widget.ButtonIconTrailingText
	resample.OnTapped = func() {
		items := []*fyne.MenuItem{fyne.NewMenuItem("Whole pattern", func() { u.resample("") }), fyne.NewMenuItemSeparator()}
		for _, track := range u.session.Project.Tracks {
			items = append(items, fyne.NewMenuItem(track.Name, func() { u.resample(track.ID) }))
		}
		menuBelow(u, resample, items)
	}
	help := u.helpButton("Load, record or drop a WAV here, then trim it, cut it into slices and play them on the pads.\n\nGrab turns the last bars you heard into a new sampler track, sliced and ready to play, while the music carries on. Resample renders the whole pattern or one track, effects included, to a loop. A resampled track is muted and its loop plays instead.\n\nSave WAV writes the part between Start and End to a new file, with its direction, gain and fades. Resample the track first to include pitch, slices, filter and effects.\n\nWaveform: drag Start, End or a slice marker. Double-click adds or removes a slice. Click to hear that part. Scroll to zoom, drag to move along, right-click for more.")
	if t == nil {
		add := widget.NewButton("Add a sampler", func() { u.addTrackOf(groove.Sampler) })
		add.Importance = widget.HighImportance
		text := widget.NewLabelWithStyle("No sampler track yet. Add one, drop a WAV on the window, or make a loop from what is playing.", fyne.TextAlignCenter, fyne.TextStyle{})
		return container.NewCenter(container.NewVBox(text, container.NewCenter(container.NewHBox(add, widget.NewButton("Load WAV…", func() { u.loadSample("") }), grab, resample, help))))
	}
	id := t.ID
	track := func() *groove.Track { return u.session.Project.Track(id) }

	var ids, names []string
	for _, other := range u.session.Project.Tracks {
		if other.Kind == groove.Sampler {
			ids, names = append(ids, other.ID), append(names, other.Name)
		}
	}
	choose := widget.NewSelect(names, nil)
	for i := range ids {
		if ids[i] == id {
			choose.SetSelectedIndex(i)
		}
	}
	choose.OnChanged = func(string) { u.unfocus(); u.selectTrack(ids[choose.SelectedIndex()]) }
	info := u.boundLabel(func() string { return sampleInfo(track()) })
	info.Truncation = fyne.TextTruncateEllipsis
	header := container.NewBorder(nil, nil, container.NewHBox(choose, widget.NewButton("Load…", func() { u.loadSample(id) }), widget.NewButton("Record…", func() { u.recordSample(id) }), grab, resample, widget.NewButton("Save WAV…", func() { u.saveSample(id) })), help, info)
	if t.Sample == nil {
		text := widget.NewLabelWithStyle("This sampler is empty. Load or record a WAV, or drop one on the window.", fyne.TextAlignCenter, fyne.TextStyle{})
		return container.NewBorder(header, nil, nil, nil, container.NewCenter(text))
	}

	s.wave = newWaveEditor(u, id)
	u.live(s.wave.sync)
	return container.NewBorder(header, container.NewVBox(u.regionTools(), u.sliceTools(id), u.tempoTools(id), u.vocalTools(id), widget.NewSeparator(), u.padPanel()), nil, nil, s.wave)
}

func sampleInfo(t *groove.Track) string {
	if t == nil || t.Sample == nil {
		return ""
	}
	start, end := groove.SampleRegion(*t)
	rate := float64(t.Sample.Rate())
	channels := "mono"
	if t.Sample.Channels() == 2 {
		channels = "stereo"
	}
	n := len(groove.SliceStarts(*t))
	cut := ""
	if n > 1 {
		cut = fmt.Sprintf(" · %d slices", n)
	}
	return fmt.Sprintf("%.2f of %.2f s · %.1f kHz %s%s · %s", float64(end-start)/rate, float64(t.Sample.Frames())/rate, rate/1000, channels, cut, t.Sample.Name())
}

func rowTitle(text string) fyne.CanvasObject {
	label := widget.NewLabelWithStyle(text, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	return container.NewGridWrap(fyne.NewSize(66, label.MinSize().Height), label)
}

// regionTools move the trimmed region and change the audio in it.
func (u *UI) regionTools() fyne.CanvasObject {
	s := &u.sampler
	tool := func(text, label string, fn func(*groove.Track) error) *widget.Button {
		return widget.NewButton(text, func() { u.editSampler(label, fn) })
	}
	snap := widget.NewCheck("Snap", func(on bool) { s.snap = on; u.unfocus() })
	snap.Checked = s.snap
	middle := func() float32 { return s.wave.Size().Width / 2 }
	region := container.NewHBox(rowTitle("Region"),
		tool("Halve", "Halve region", func(t *groove.Track) error { return groove.ScaleSampleRegion(t, false) }),
		tool("Double", "Double region", func(t *groove.Track) error { return groove.ScaleSampleRegion(t, true) }),
		tool("‹ Move", "Move region", func(t *groove.Track) error { return groove.ShiftSampleRegion(t, -1) }),
		tool("Move ›", "Move region", func(t *groove.Track) error { return groove.ShiftSampleRegion(t, 1) }),
		snap,
		widget.NewSeparator(),
		widget.NewButton("Zoom −", func() { s.wave.zoom(2, middle()) }),
		widget.NewButton("Zoom +", func() { s.wave.zoom(.5, middle()) }),
		widget.NewButton("Fit region", func() { s.wave.show(s.wave.start, s.wave.end) }),
		widget.NewButton("Show all", func() { s.wave.setView(0, 1) }),
		widget.NewSeparator(),
		widget.NewButton("Audition", func() { u.auditionFrom(u.samplerTrack().ID, 0) }),
		widget.NewButton("Stop", u.player.StopAudition),
		u.helpButton("Region is the part between Start and End: what the sampler plays, and what the Edit row changes. Halve and Double change its length from Start, with its length in beats. Move steps to the next part of a longer recording. Snap moves markers to the nearest zero crossing (a moment of silence in the wave), so cuts do not click."))
	edit := container.NewHBox(rowTitle("Edit"))
	for _, op := range groove.SampleEdits {
		edit.Add(tool(string(op), string(op)+" sample", func(t *groove.Track) error { return groove.EditSample(t, op) }))
	}
	edit.Add(u.helpButton("These change the audio between Start and End. Crop keeps only that part and Cut removes it. Double repeats it straight after itself. Your WAV file on disk is never touched, and Ctrl+Z undoes every edit."))
	return container.NewVBox(region, edit)
}

func (u *UI) sliceTools(id string) fyne.CanvasObject {
	s := &u.sampler
	find := func(t *groove.Track) error {
		start, end := groove.SampleRegion(*t)
		return groove.SetSlices(t, t.Sample.Transients(start, end, s.sensitivity/100))
	}
	sensitivity := widget.NewSlider(0, 100)
	sensitivity.Step = 1
	sensitivity.SetValue(s.sensitivity)
	u.bindLiveSlider(sensitivity, func(v float64) { s.sensitivity = v; u.editSampler("Slice at hits", find); s.wave.sync() })
	ended := sensitivity.OnChangeEnded
	sensitivity.OnChangeEnded = func(v float64) { ended(v); u.unfocus() }
	row := container.NewHBox(rowTitle("Slices"),
		widget.NewButton("Slice at hits", func() {
			u.editSampler("Slice at hits", find)
			if t := u.session.Project.Track(id); len(groove.SliceStarts(*t)) == 1 {
				u.status.SetText("No separate hits found: raise the sensitivity or slice into equal parts")
			}
		}),
		container.NewGridWrap(fyne.NewSize(110, sensitivity.MinSize().Height), sensitivity))
	for _, n := range []int{4, 8, 16, 32, 64} {
		row.Add(widget.NewButton(strconv.Itoa(n), func() {
			u.editSampler(fmt.Sprintf("%d equal slices", n), func(t *groove.Track) error {
				start, end := groove.SampleRegion(*t)
				return groove.SetSlices(t, groove.EqualSlices(start, end, n))
			})
		}))
	}
	row.Add(widget.NewButton("Clear", func() {
		u.editSampler("Clear slices", func(t *groove.Track) error { return groove.SetSlices(t, nil) })
	}))
	row.Add(u.samplerChoice(id, "slicing"))
	row.Add(widget.NewSeparator())
	row.Add(widget.NewButton("To pattern", func() {
		slot := u.session.Project.Pattern
		u.editSampler("Slices to pattern", func(t *groove.Track) error { return groove.SliceSteps(t, slot) })
	}))
	row.Add(widget.NewButton("Chop", func() {
		slot := u.session.Project.Pattern
		u.editSampler("Chop", func(t *groove.Track) error { groove.Generate(t, slot, "Chop"); return nil })
	}))
	row.Add(u.helpButton("Slice at hits cuts where sounds begin; the slider sets how soft a hit still counts. The numbers cut into equal parts. Slices start at pad 1, note C2, and go up one note each. Slices, play on lets a slice run past the next marker.\n\nTo pattern writes the slices back where they came from, so the loop plays as steps you can move, mute and lock. Chop rearranges them; press it again for another."))
	return row
}

// samplerChoice is a menu for one of the sampler's stepped controls.
func (u *UI) samplerChoice(id, param string) fyne.CanvasObject {
	return u.boundSelect(groove.ParameterChoices(groove.Sampler, param), func() int { return int(u.session.Project.Track(id).Parameters[param]) }, func(i int) {
		u.unfocus()
		u.edit("Set "+param, func(p *groove.Project) error { p.Track(id).Parameters[param] = float64(i); return nil })
	})
}

func (u *UI) tempoTools(id string) fyne.CanvasObject {
	track := func() *groove.Track { return u.session.Project.Track(id) }
	setBeats := func(beats float64) {
		u.edit("Loop length", func(p *groove.Project) error { p.Track(id).Parameters["beats"] = beats; return nil })
	}
	var beats *commitEntry
	beats = u.boundEntry(func() string { return fmt.Sprintf("%.0f", track().Parameters["beats"]) }, func(text string) {
		n, err := strconv.Atoi(strings.TrimSpace(text))
		if err != nil || n < 1 || n > 64 {
			beats.SetValue(fmt.Sprintf("%.0f", track().Parameters["beats"]))
			return
		}
		setBeats(float64(n))
	})
	tempo := u.boundLabel(func() string { return fmt.Sprintf("beats at %.1f BPM", groove.LoopBPM(*track())) })
	guess := widget.NewButton("Guess", func() {
		t := track()
		start, end := groove.SampleRegion(*t)
		setBeats(float64(groove.GuessBeats(end-start, t.Sample.Rate(), u.session.Project.BPM)))
	})
	use := widget.NewButton("Set project tempo", func() {
		bpm := math.Round(groove.LoopBPM(*track())*100) / 100
		if bpm < 40 || bpm > 300 {
			u.status.SetText("That would be outside 40–300 BPM: check the loop's length in beats")
			return
		}
		u.edit("Tempo from loop", func(p *groove.Project) error { p.BPM = bpm; return nil })
	})
	return container.NewHBox(rowTitle("Tempo"), widget.NewLabel("Sync"), u.samplerChoice(id, "sync"),
		container.NewGridWrap(fyne.NewSize(44, beats.MinSize().Height), beats), tempo, guess, use,
		widget.NewSeparator(), widget.NewLabel("Playback"), u.samplerChoice(id, "mode"),
		u.helpButton("Sync keeps a loop in time with the groove. Repitch speeds it up like a record, so its pitch moves too. Stretch keeps the pitch. Both need the region's length in beats: Guess picks the one nearest the project tempo.\n\nPlayback: One-shot plays to the end, Gate stops with the note, Loop repeats until the next note and Gated loop repeats while the note is held. Loop start, crossfade, decay, filter and the other sound controls are in the inspector's Sound tab."))
}

func (u *UI) padPanel() fyne.CanvasObject {
	s := &u.sampler
	grid := container.NewGridWithColumns(8)
	for i := range padsPerBank {
		pad := newPressPad(func() { u.padDown(s.bank*padsPerBank+i, "") }, u.padMouseUp)
		s.pads = append(s.pads, pad)
		grid.Add(pad)
	}
	bank := widget.NewLabelWithStyle("", fyne.TextAlignCenter, fyne.TextStyle{Monospace: true})
	turn := func(by int) *widget.Button {
		return widget.NewButton(map[int]string{-1: "‹", 1: "›"}[by], func() { u.padUp(); s.bank += by; u.syncSampler() })
	}
	back, forward := turn(-1), turn(1)
	u.live(func() {
		banks := max(1, (padCount(u.samplerTrack())+padsPerBank-1)/padsPerBank)
		s.bank = max(0, min(banks-1, s.bank))
		setLabel(bank, fmt.Sprintf("Pads %d–%d", s.bank*padsPerBank+1, (s.bank+1)*padsPerBank))
		setButtonEnabled(back, s.bank > 0)
		setButtonEnabled(forward, s.bank < banks-1)
	})
	option := func(names []string, value *int) *widget.Select {
		choice := widget.NewSelect(names, nil)
		choice.SetSelectedIndex(*value)
		choice.OnChanged = func(string) { *value = choice.SelectedIndex(); u.unfocus() }
		return choice
	}
	latency := widget.NewSelect(groove.LatencyNames, nil)
	latency.SetSelectedIndex(int(s.latency))
	latency.OnChanged = func(string) {
		s.latency = groove.Latency(latency.SelectedIndex())
		u.player.SetLatency(s.latency)
		u.unfocus()
	}
	var record *widget.Button
	record = widget.NewButtonWithIcon("Rec  [L]", fynetheme.MediaRecordIcon(), func() { u.setPadRecord(!s.record) })
	u.live(func() {
		importance := widget.MediumImportance
		if s.record {
			importance = widget.DangerImportance
		}
		if record.Importance != importance {
			record.Importance = importance
			record.Refresh()
		}
	})
	help := u.helpButton("Hold a pad with the mouse, or Q to I for the top row and A to K for the bottom. A held pad takes over from the pattern, which returns when you let go.\n\nQuantise starts pads on the beat grid. Roll repeats a held pad. Rec (L) writes what you play into the pattern on the nearest step; one take is one undo.\n\nHold Z, X, C or V to run the track backwards, play it at half speed, freeze its last sixteenth, or scramble which slice each step plays.\n\nLatency is the delay before you hear a pad. Lower it if playing feels late; go back to Safe if the sound breaks up. If the keys stop answering, click a pad.")
	holds := container.NewGridWithColumns(len(holdNames))
	for i := range holdNames {
		pad := newPressPad(func() { u.holdDown(groove.SampleHold(i+1), "") }, func() {
			if s.holdKey == "" {
				u.holdUp()
			}
		})
		s.holds = append(s.holds, pad)
		holds.Add(pad)
	}
	controls := container.NewHBox(back, bank, forward, widget.NewSeparator(), widget.NewLabel("Quantise"), option(quantiseNames, &s.grid), widget.NewLabel("Roll"), option(rollNames, &s.roll), record, widget.NewLabel("Latency"), latency, help)
	return container.NewVBox(controls, grid, container.NewBorder(nil, nil, rowTitle("Hold"), nil, holds))
}

// auditionFrom previews the trimmed region from a point along it.
func (u *UI) auditionFrom(id string, offset float64) {
	t := u.session.Project.Track(id)
	if t == nil {
		return
	}
	if u.audioError != nil {
		u.showError(u.audioError)
		return
	}
	preview := *t
	preview.Parameters = map[string]float64{}
	for param, v := range t.Parameters {
		preview.Parameters[param] = v
	}
	preview.Parameters["slicing"], preview.Parameters["repeats"], preview.Parameters["offset"] = groove.SlicingOff, 1, max(0, min(1, offset))
	if err := u.player.AuditionPad(preview, groove.SliceRoot); err != nil {
		u.showError(err)
	}
}

// grab asks for the last bars played. They arrive a moment later, through
// pollGrab, as a sliced track for the pads.
func (u *UI) grab(bars int) {
	s := &u.sampler
	if !u.player.Playing() {
		u.status.SetText("Start playback first: Grab takes the bars you have just heard")
		return
	}
	if s.grabbing > 0 {
		return
	}
	s.grabBars, s.grabbing = bars, bars
	u.player.RequestGrab()
}
func (u *UI) pollGrab() {
	s := &u.sampler
	if s.grabbing == 0 {
		return
	}
	loop, ready, err := u.player.TakeGrab(s.grabbing)
	if !ready {
		return
	}
	s.grabbing = 0
	if err != nil {
		u.status.SetText("Grab: " + err.Error())
		return
	}
	bars := int(loop.Beats / 4)
	name := numberedName(u.session.Project, "Grab")
	if u.addLoop(fmt.Sprintf("Grab %d bar%s", bars, plural(bars)), u.session.Project.Pattern, loop, name, "") {
		u.status.SetText(fmt.Sprintf("Grabbed the last %d bar%s to %s: play its slices on the Sampler tab", bars, plural(bars), name))
	}
}

// addLoop adds a loop track and selects it. With replaces set, that track is
// muted and the loop plays in its place.
func (u *UI) addLoop(label string, slot int, loop groove.Grab, name, replaces string) bool {
	return u.editAtBeat(label, 0, func(p *groove.Project) error {
		vocal := false
		if t := p.Track(replaces); t != nil {
			t.Mute, vocal = true, groove.IsVocal(*t)
		}
		u.selected = groove.AddLoopTrack(p, slot, loop, name, replaces != "")
		groove.SetVocal(p.Track(u.selected), vocal)
		return nil
	})
}
func numberedName(p groove.Project, stem string) string {
	for n := 1; ; n++ {
		name, taken := fmt.Sprintf("%s %d", stem, n), false
		for _, t := range p.Tracks {
			taken = taken || t.Name == name
		}
		if !taken {
			return name
		}
	}
}

// resample renders the pattern, or one track of it, to a loop on a new
// sampler track. Playback and editing carry on meanwhile.
func (u *UI) resample(trackID string) {
	s := &u.sampler
	if s.resampling {
		u.status.SetText("Still resampling…")
		return
	}
	u.finishLiveSlider()
	session, snapshot := u.session, u.session.Project.Clone()
	name := numberedName(snapshot, "Resample")
	if t := snapshot.Track(trackID); t != nil {
		name = t.Name + " loop"
	}
	s.resampling = true
	u.status.SetText("Resampling…")
	fileWork(func() {
		loop, err := groove.Resample(context.Background(), snapshot, trackID)
		fyne.Do(func() {
			s.resampling = false
			if u.session != session {
				return
			}
			if err != nil {
				u.showError(err)
				return
			}
			if !u.addLoop("Resample", snapshot.Pattern, loop, name, trackID) {
				return
			}
			if trackID != "" {
				u.status.SetText(name + " now plays instead of the muted original")
			} else {
				u.status.SetText(name + " is ready: play its slices on the Sampler tab")
			}
		})
	})
}

// readSample loads a WAV off the UI thread. An empty id puts it on a new
// sampler track.
func (u *UI) readSample(id, path string) {
	session := u.session
	u.status.SetText("Loading WAV…")
	fileWork(func() {
		f, err := os.Open(path)
		var sample *groove.Sample
		fingerprint := ""
		if err == nil {
			sample, err = groove.LoadSample(filepath.Base(path), f)
			f.Close()
		}
		if err == nil {
			fingerprint = sample.Fingerprint()
		}
		fyne.Do(func() {
			if session != u.session || id != "" && session.Project.Track(id) == nil {
				return
			}
			if err != nil {
				u.status.SetText("Sample load failed")
				u.showError(err)
				return
			}
			vocal, why := u.vocalFor(filepath.Base(path), fingerprint)
			if id != "" {
				u.loadInto(id, sample, vocal)
			} else {
				u.edit("Load sample", func(p *groove.Project) error {
					t := groove.NewTrack(groove.Sampler, len(p.Tracks))
					t.Name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
					t.Sample = sample
					freshSample(&t, p.BPM)
					groove.SetVocal(&t, vocal)
					p.Tracks = append(p.Tracks, t)
					u.selected = t.ID
					return nil
				})
			}
			u.rememberFile("samples", path)
			if vocal {
				u.status.SetText(fmt.Sprintf("Loaded %s, tagged as a vocal %s: it takes rests. Untick Vocal to play it every time", filepath.Base(path), why))
			}
		})
	})
}

// freshSample resets what belonged to the sample a track held before.
func freshSample(t *groove.Track, bpm float64) {
	p := t.Parameters
	p["start"], p["end"], p["loop_start"] = 0, 1, 0
	p["gain_db"], p["normalize"], p["fade_in"], p["fade_out"], p["vocal"] = 0, 0, 0, 0, 0
	if t.Sample != nil {
		p["beats"] = float64(groove.GuessBeats(t.Sample.Frames(), t.Sample.Rate(), bpm))
	}
}

// dropped loads a WAV dragged onto the window: into the selected sampler, or
// onto a new one.
func (u *UI) dropped(_ fyne.Position, files []fyne.URI) {
	if len(u.modalOrder) > 0 {
		return
	}
	for _, file := range files {
		if ext := strings.ToLower(filepath.Ext(file.Path())); file.Scheme() != "file" || ext != ".wav" && ext != ".wave" {
			continue
		}
		id := ""
		if t := u.selectedTrack(); t != nil && t.Kind == groove.Sampler {
			id = t.ID
		} else if u.sampling() {
			if t := u.samplerTrack(); t != nil {
				id = t.ID
			}
		}
		u.readSample(id, file.Path())
		return
	}
	u.status.SetText("Drop a WAV file to load it into a sampler")
}

// loadSample asks for a WAV for a sampler track, or for a new one if id is
// empty.
func (u *UI) loadSample(id string) {
	session := u.session
	u.chooseFile(fileSpec{title: "Load sample", accept: "Load", mode: openFile, kinds: []fileKind{wavFiles}, dir: config.SamplesDir, recent: "samples"}, func(path string) {
		if session == u.session {
			u.readSample(id, path)
		}
	})
}

// saveSample writes the part of a sampler track between Start and End to a
// WAV file. The track keeps its own sample.
func (u *UI) saveSample(id string) {
	u.finishLiveSlider()
	snapshot := u.session.Project.Clone()
	t := snapshot.Track(id)
	if t == nil || t.Sample == nil {
		return
	}
	const title = "Save sample WAV"
	stem := filepath.Base(t.Sample.Name())
	if ext := strings.ToLower(filepath.Ext(stem)); ext == ".wav" || ext == ".wave" {
		stem = stem[:len(stem)-len(ext)]
	}
	if start, end := groove.SampleRegion(*t); end-start < t.Sample.Frames() {
		stem += "-trim"
	}
	dir := config.TrimmedDir
	if u.filePrefs != nil && u.filePrefs.dirs[title] != "" {
		dir = u.filePrefs.dirs[title] // where the dialog will open
	} else {
		_ = os.MkdirAll(dir, 0o755) // without it the dialog opens in the nearest folder there is
	}
	u.chooseFile(fileSpec{title: title, accept: "Save", mode: saveFile, kinds: []fileKind{wavFiles}, dir: dir, name: suggestedName(dir, stem, ".wav")}, func(destination string) {
		fileWork(func() {
			clip, lowered, err := groove.SampleClip(*t, filepath.Base(destination))
			if err == nil {
				err = groove.SaveSampleWAV(destination, clip)
			}
			if err == nil {
				u.rememberSavedVocal(destination, groove.IsVocal(*t))
			}
			fyne.Do(func() {
				if err != nil {
					u.showError(fmt.Errorf("could not save %s: %w", filepath.Base(destination), err))
					return
				}
				u.rememberFile("samples", destination)
				message := "Saved sample: " + destination
				if lowered >= .05 {
					message = fmt.Sprintf("Saved %.1f dB quieter so it does not clip: %s", lowered, destination)
				}
				u.status.SetText(message)
			})
		})
	})
}
