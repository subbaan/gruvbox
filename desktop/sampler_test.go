package desktop

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/config"
	"github.com/subbaan/gruvbox/groove"
)

// hitsPCM is a one-bar loop at 120 BPM with a hit on every eighth.
func hitsPCM() []byte {
	var pcm bytes.Buffer
	const spacing = groove.SampleRate / 4
	for i := range groove.SampleRate * 2 {
		level := .8
		if i/spacing%2 == 1 {
			level = .4
		}
		v := level * math.Exp(-float64(i%spacing)/1500) * math.Sin(float64(i%spacing)*(.08+.02*float64(i/spacing%4)))
		binary.Write(&pcm, binary.LittleEndian, int16(v*32000))
	}
	return pcm.Bytes()
}

// samplerUI opens the Sampler tab on a track holding a drum loop, with the
// rest of the groove silent.
func samplerUI(t *testing.T) (*UI, fyne.Window, string) {
	t.Helper()
	u, w := redesignUI(t)
	sample, err := groove.SampleFromPCM("loop.wav", hitsPCM(), groove.SampleRate, 1)
	if err != nil {
		t.Fatal(err)
	}
	track := groove.NewTrack(groove.Sampler, 6)
	u.edit("Add sampler", func(p *groove.Project) error {
		p.BPM = 120
		p.Tracks = append(p.Tracks, track)
		u.selected = track.ID
		return nil
	})
	u.setSample(track.ID, sample)
	u.openSampler()
	if !u.sampling() || u.sampler.wave == nil || len(u.sampler.pads) != 16 {
		t.Fatal("the Sampler tab did not open on the track")
	}
	return u, w, track.ID
}

func button(t *testing.T, root fyne.CanvasObject, text string) *widget.Button {
	t.Helper()
	var found *widget.Button
	walkObjects(root, func(o fyne.CanvasObject) {
		if b, ok := o.(*widget.Button); ok && b.Text == text && found == nil {
			found = b
		}
	})
	if found == nil {
		t.Fatalf("no %q button", text)
	}
	return found
}

func renderFrames(u *UI, frames int) {
	block := make([]float32, 256*2)
	for ; frames > 0; frames -= 256 {
		u.player.Render(block)
	}
}

func TestSamplerTabSlicesToPadsAndPattern(t *testing.T) {
	u, _, id := samplerUI(t)
	track := func() *groove.Track { return u.session.Project.Track(id) }
	if track().Parameters["beats"] != 4 {
		t.Fatalf("a one-bar loop was taken for %v beats", track().Parameters["beats"])
	}
	if u.sampler.pads[0].face.title != "C2" || padCount(track()) < 16 {
		t.Fatal("an unsliced sample should play as notes")
	}
	test.Tap(button(t, u.sampler.root, "Slice at hits"))
	if got := len(groove.SliceStarts(*track())); got != 8 {
		t.Fatalf("found %d slices in a loop of 8 hits", got)
	}
	u.drawPads()
	if u.sampler.pads[0].face.title != "1" || u.sampler.pads[7].face.ink == u.scheme.Roles().Disabled || u.sampler.pads[8].face.ink != u.scheme.Roles().Disabled {
		t.Fatal("pads do not match the slices")
	}
	test.Tap(button(t, u.sampler.root, "To pattern"))
	steps := track().Patterns[0].Steps
	for i, s := range steps {
		if s.Active != (i%2 == 0) || s.Active && s.Note != groove.SliceRoot+i/2 {
			t.Fatalf("step %d: %+v", i, s)
		}
	}
	test.Tap(button(t, u.sampler.root, "Chop"))
	if u.session.LastAction != "Chop" || !track().Patterns[0].Steps[0].Active {
		t.Fatal("chop")
	}
	for range 3 {
		u.undo()
	}
	if len(groove.SliceStarts(*track())) != 1 || track().Patterns[0].Steps[0].Active {
		t.Fatal("slicing did not undo")
	}
	test.Tap(button(t, u.sampler.root, "64"))
	if got := len(groove.SliceStarts(*track())); got != 64 {
		t.Fatalf("%d equal slices", got)
	}
	forward := button(t, u.sampler.root, "›")
	for range 3 {
		test.Tap(forward)
	}
	if u.sampler.bank != 3 || !forward.Disabled() || u.sampler.pads[15].face.title != "64" {
		t.Fatalf("pad banks: %d, last pad %q", u.sampler.bank, u.sampler.pads[15].face.title)
	}
	test.Tap(button(t, u.sampler.root, "8"))
	if u.sampler.bank != 0 {
		t.Fatal("an empty bank stayed open")
	}
}

func TestSamplerWaveformEditing(t *testing.T) {
	u, _, id := samplerUI(t)
	w := u.sampler.wave
	track := func() *groove.Track { return u.session.Project.Track(id) }
	frames := track().Sample.Frames()
	if w.Size().Width < 400 || w.Size().Height < 140 {
		t.Fatalf("waveform is only %v", w.Size())
	}
	u.sampler.snap = false
	at := func(f float64) float32 { return w.x(int(f * float64(frames))) }
	drag := func(from, to float64) {
		a, b := at(from), at(to)
		w.Dragged(&fyne.DragEvent{PointEvent: fyne.PointEvent{Position: fyne.NewPos(b, 50)}, Dragged: fyne.NewDelta(b-a, 0)})
		w.DragEnd()
	}
	near := func(got int, want float64) bool { return math.Abs(float64(got)/float64(frames)-want) < .004 }
	drag(0, .25)
	drag(1, .75)
	if a, b := groove.SampleRegion(*track()); !near(a, .25) || !near(b, .75) {
		t.Fatalf("trimmed to %d–%d", a, b)
	}
	w.DoubleTapped(&fyne.PointEvent{Position: fyne.NewPos(at(.5), 40)})
	if m := track().Sample.Slices(); len(m) != 1 || !near(m[0], .5) || track().Parameters["slicing"] != 1 {
		t.Fatalf("double-click made %v", m)
	}
	drag(.5, .6)
	if m := track().Sample.Slices(); len(m) != 1 || !near(m[0], .6) {
		t.Fatalf("marker dragged to %v", m)
	}
	if w.sliceAt(int(.3*float64(frames))) != 0 || w.sliceAt(int(.7*float64(frames))) != 1 || w.sliceAt(10) != -1 {
		t.Fatal("wrong slice under the pointer")
	}
	// Edits keep markers on their audio, and the view follows a new length.
	w.zoom(.5, 200)
	if v := w.view(); v.end-v.start > .51 {
		t.Fatal("zoom")
	}
	test.Tap(button(t, u.sampler.root, "Crop"))
	if n := track().Sample.Frames(); math.Abs(float64(n)/float64(frames)-.5) > .01 {
		t.Fatalf("cropped %d to %d", frames, n)
	}
	if v := w.view(); v != (sampleView{0, 1}) || w.sample != track().Sample {
		t.Fatal("the waveform still shows the old sample")
	}
	if m := track().Sample.Slices(); len(m) != 1 || math.Abs(float64(m[0])/float64(track().Sample.Frames())-.7) > .01 {
		t.Fatalf("crop left the marker at %v", m)
	}
	u.undo()
	if track().Sample.Frames() != frames || w.sample != track().Sample {
		t.Fatal("crop did not undo")
	}
	w.DoubleTapped(&fyne.PointEvent{Position: fyne.NewPos(w.x(track().Sample.Slices()[0]), 40)})
	if len(track().Sample.Slices()) != 0 {
		t.Fatal("double-click did not remove the marker")
	}
	// Dragging the background of a zoomed view moves along it.
	w.setView(.4, .2)
	drag(.5, .45)
	if v := w.view(); math.Abs(v.start-.45) > .01 {
		t.Fatalf("panned to %v", v)
	}
	before := *track()
	if a, b := groove.SampleRegion(before); !near(a, .25) || !near(b, .75) {
		t.Fatal("panning moved a marker")
	}
	img := w.paint(800, 200)
	if img.Bounds().Dx() != 800 {
		t.Fatal("waveform image size")
	}
	if u.player.Playing() {
		t.Fatal("editing started playback")
	}
}

func TestSamplerPadsPlayRecordAndRelease(t *testing.T) {
	u, w, id := samplerUI(t)
	track := func() *groove.Track { return u.session.Project.Track(id) }
	test.Tap(button(t, u.sampler.root, "8"))
	s := &u.sampler
	s.grid = 0
	u.togglePlay()
	renderFrames(u, 22050) // a quarter of the bar: step 4
	u.key(fyne.KeyE)
	if s.down == nil || s.down.pad != 2 || s.pads[2].face.fill != u.scheme.Roles().Accent {
		t.Fatal("E did not press pad 3")
	}
	renderFrames(u, 1000)
	u.samplerTick()
	if got := w.Canvas(); got == nil || s.wave.sliceAt(s.wave.playing) != 2 {
		t.Fatalf("the playhead is at frame %d, not in slice 3", s.wave.playing)
	}
	u.key(fyne.KeyE) // the keyboard repeating
	u.effectKeyUp(&fyne.KeyEvent{Name: fyne.KeyR})
	if s.down == nil {
		t.Fatal("another key let the pad go")
	}
	u.effectKeyUp(&fyne.KeyEvent{Name: fyne.KeyE})
	if s.down != nil || track().Patterns[0].Steps[4].Active {
		t.Fatal("pad stuck, or recorded without Rec")
	}

	// A take: one hit, then a held roll. It undoes as one.
	depth := u.session.Project.Clone()
	u.key(fyne.KeyL)
	u.effectKeyUp(&fyne.KeyEvent{Name: fyne.KeyL})
	if !s.record {
		t.Fatal("L did not start recording")
	}
	renderFrames(u, 11025+22050-1000) // step 10
	s.pads[5].MouseDown(&desktop.MouseEvent{Button: desktop.MouseButtonPrimary})
	renderFrames(u, 5513)
	s.pads[5].MouseUp(nil)
	s.roll = slices.Index(rollNames, "1/32")
	u.key(fyne.KeyQ)
	renderFrames(u, 5513*2)
	u.effectKeyUp(&fyne.KeyEvent{Name: fyne.KeyQ})
	steps := track().Patterns[0].Steps
	if !steps[10].Active || steps[10].Note != groove.SliceRoot+5 || steps[10].Locks != nil {
		t.Fatalf("hit recorded as %+v", steps[10])
	}
	for _, i := range []int{11, 12} {
		if !steps[i].Active || steps[i].Note != groove.SliceRoot || steps[i].Locks["repeats"] != 2 {
			t.Fatalf("roll recorded as %+v", steps[i])
		}
	}
	u.undo()
	if got := u.session.Project.Track(id).Patterns[0]; !slices.EqualFunc(got.Steps, depth.Track(id).Patterns[0].Steps, func(a, b groove.Step) bool { return a.Active == b.Active && a.Note == b.Note }) {
		t.Fatal("a take needs more than one undo")
	}

	// Gestures, and letting go when the tab, the window or the keyboard goes.
	u.key(fyne.KeyX)
	if s.hold != groove.HoldHalf {
		t.Fatal("X did not hold half speed")
	}
	u.effectKeyUp(&fyne.KeyEvent{Name: fyne.KeyX})
	if s.hold != groove.HoldNothing {
		t.Fatal("half speed stuck")
	}
	hold := func() { u.key(fyne.KeyA); u.key(fyne.KeyZ) }
	released := func(why string) {
		t.Helper()
		if s.down != nil || s.hold != groove.HoldNothing || len(s.keys) != 0 {
			t.Fatalf("%s left a pad held", why)
		}
	}
	track().Parameters["slicing"] = 0
	hold()
	if s.down == nil || s.down.pad != 8 || s.hold != groove.HoldReverse {
		t.Fatal("pad and gesture together")
	}
	w.Canvas().Focus(u.bpm)
	u.samplerTick()
	released("focusing a field")
	w.Canvas().Unfocus()
	hold()
	u.editorTabs.SelectIndex(0)
	released("leaving the tab")
	if u.samplerKey(fyne.KeyQ) {
		t.Fatal("pad keys work outside the tab")
	}
	u.openSampler()
	hold()
	u.togglePlay()
	released("stopping")
	u.key(fyne.KeySpace)
	if !u.player.Playing() {
		t.Fatal("Space no longer plays")
	}
	u.togglePlay()
}

func TestWriteHitsAndRolls(t *testing.T) {
	for _, c := range []struct {
		roll, held int
		active     []int
		repeats    float64
		length     int
	}{
		{0, 3, []int{14}, 0, 3},
		{16, 3, []int{14, 15, 0}, 0, 1},
		{32, 2, []int{14, 15}, 2, 1},
		{8, 4, []int{14, 0}, 0, 2},
		{24, 2, []int{14}, 3, 2},
		{12, 4, []int{14}, 3, 4},
		{4, 1, []int{14}, 0, 4},
	} {
		track := groove.NewTrack(groove.Sampler, 0)
		writeHit(&track, 0, 14, c.held, 40, c.roll, false)
		var active []int
		for i := range 16 {
			if s := track.Patterns[0].Steps[(14+i)%16]; s.Active {
				active = append(active, (14+i)%16)
				if s.Note != 40 || s.Locks["repeats"] != c.repeats || s.Length != c.length {
					t.Fatalf("%+v: %+v", c, s)
				}
			}
		}
		if !slices.Equal(active, c.active) {
			t.Fatalf("%+v wrote steps %v", c, active)
		}
	}
	track := groove.NewTrack(groove.Sampler, 0)
	writeHit(&track, 0, 0, 1, 36, 0, true)
	if track.Patterns[0].Steps[0].Locks["reverse"] != 1 {
		t.Fatal("a reversed hit was recorded forwards")
	}
}

func TestGrabResampleAndDrop(t *testing.T) {
	u, _ := redesignUI(t)
	u.openSampler()
	if u.samplerTrack() != nil {
		t.Skip("the starting groove has a sampler")
	}
	button(t, u.sampler.root, "Add a sampler") // the empty tab says what to do
	tracks := len(u.session.Project.Tracks)
	u.grab(1)
	if u.sampler.grabbing != 0 {
		t.Fatal("grabbed while stopped")
	}
	u.togglePlay()
	renderFrames(u, int(240/u.session.Project.BPM*groove.SampleRate*1.2))
	u.grab(4) // more than there is: takes the one whole bar
	renderFrames(u, 256)
	u.samplerTick()
	if len(u.session.Project.Tracks) != tracks+1 {
		t.Fatalf("grab made no track: %s", u.status.Text)
	}
	loop := u.selectedTrack()
	if loop.Kind != groove.Sampler || loop.Name != "Grab 1" || !groove.Sliced(*loop) || loop.Parameters["beats"] != 4 || loop.Mute || u.sampler.wave == nil {
		t.Fatalf("grabbed track %+v", loop.Parameters)
	}
	for _, s := range loop.Patterns[u.session.Project.Pattern].Steps {
		if s.Active {
			t.Fatal("a grab should wait for the pads, not double the groove")
		}
	}
	u.togglePlay()
	u.undo()
	if len(u.session.Project.Tracks) != tracks {
		t.Fatal("grab did not undo")
	}

	source := u.session.Project.Tracks[0]
	u.resample(source.ID)
	waitFor(t, "resample", func() bool { return !u.sampler.resampling })
	loop = u.selectedTrack()
	if loop.Name != source.Name+" loop" || !loop.Patterns[u.session.Project.Pattern].Steps[0].Active || !u.session.Project.Track(source.ID).Mute {
		t.Fatalf("resampled to %q; original muted: %t", loop.Name, u.session.Project.Track(source.ID).Mute)
	}
	u.undo()
	if u.session.Project.Track(source.ID).Mute != source.Mute {
		t.Fatal("undo left the original muted")
	}

	path := filepath.Join(t.TempDir(), "My break.wav")
	sample, err := groove.SampleFromPCM("x", hitsPCM(), groove.SampleRate, 1)
	if err == nil {
		err = groove.SaveSampleWAV(path, sample)
	}
	if err != nil {
		t.Fatal(err)
	}
	u.dropped(fyne.Position{}, []fyne.URI{storage.NewFileURI("/tmp/notes.txt")})
	if !strings.Contains(u.status.Text, "WAV") {
		t.Fatal("a dropped text file was not explained")
	}
	u.dropped(fyne.Position{}, []fyne.URI{storage.NewFileURI(path)})
	waitFor(t, "drop", func() bool { return len(u.session.Project.Tracks) == tracks+1 })
	if dropped := u.selectedTrack(); dropped.Name != "My break" || dropped.Sample == nil {
		t.Fatalf("dropped onto %q", dropped.Name)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	// A second file goes into the sampler that is selected.
	second := filepath.Join(t.TempDir(), "Shorter.wav")
	if sample, err = groove.SampleFromPCM("y", hitsPCM()[:44100], groove.SampleRate, 1); err == nil {
		err = groove.SaveSampleWAV(second, sample)
	}
	if err != nil {
		t.Fatal(err)
	}
	u.dropped(fyne.Position{}, []fyne.URI{storage.NewFileURI(second)})
	waitFor(t, "second drop", func() bool { return u.selectedTrack().Sample.Name() == "Shorter.wav" })
	if len(u.session.Project.Tracks) != tracks+1 {
		t.Fatal("the second drop made another track")
	}
}

func TestSamplerInspectorControlsAndMacros(t *testing.T) {
	u, _, id := samplerUI(t)
	track := func() *groove.Track { return u.session.Project.Track(id) }
	var labels []string
	walkObjects(u.inspectorTabs.Items[0].Content, func(o fyne.CanvasObject) {
		if n, ok := o.(*paramName); ok {
			labels = append(labels, n.Text)
		}
	})
	for _, p := range groove.Parameters(groove.Sampler) {
		name := p.Name
		switch p.ID {
		case "start", "end", "normalize", "vocal": // tick boxes, or shown with the waveform
			continue
		case "reverse":
			name = "Direction"
		}
		if !slices.Contains(labels, name) {
			t.Errorf("no control for %s", p.Name)
		}
	}
	if !groove.MacroAssignable(groove.Sampler, "filter") || groove.MacroAssignable(groove.Kick, "filter") || groove.MacroAssignable(groove.Sampler, "cutoff") || !groove.MacroAssignable(groove.Acid, "cutoff") {
		t.Fatal("macro targets")
	}
	p := u.session.Project.Clone()
	p.Track(id).Routes = []groove.MacroRoute{{Slot: 0, Target: "filter", Depth: .5}}
	targets, custom := groove.MacroTargets(p, 0)
	if len(targets) != 1 || !custom {
		t.Fatal("filter not mapped")
	}
	for v, want := range map[float64]float64{-100: -1, 50: .5, 0: 0} {
		if groove.ApplyMacro(&p, targets, v); p.Track(id).Parameters["filter"] != want {
			t.Fatalf("macro at %v set the filter to %v", v, p.Track(id).Parameters["filter"])
		}
	}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	// Lock mode writes the new controls for one step.
	u.setLockMode(true)
	u.setLock(id, "repeats", 4)
	if track().Patterns[0].Steps[u.selectedStep].Locks["repeats"] != 4 || track().Parameters["repeats"] != 1 {
		t.Fatal("step lock")
	}
}

func TestSamplerTabFitsTheWindow(t *testing.T) {
	u, _, _ := samplerUI(t)
	scroll := u.editorTabs.Selected().Content.(*container.Scroll)
	if need := scroll.Content.MinSize(); need.Width > scroll.Size().Width || need.Height > scroll.Size().Height {
		t.Errorf("the tab needs %v but has %v at the default window size", need, scroll.Size())
	}
}

func TestSaveWAVWritesTheTrimmedPart(t *testing.T) {
	u, _, id := samplerUI(t)
	track := func() *groove.Track { return u.session.Project.Track(id) }
	u.editSampler("Trim", func(track *groove.Track) error {
		groove.SetSampleRegion(track, 11025, 33075)
		track.Parameters["fade_out"] = 100
		return nil
	})
	before := track().Sample
	if err := os.Remove(config.TrimmedDir); err != nil { // as on a first run; empty and temporary
		t.Fatal(err)
	}
	test.Tap(button(t, u.sampler.root, "Save WAV…"))
	d := openDialog(t, u, "Save sample WAV")
	if d.b.dir != config.TrimmedDir || d.name.Text != "loop-trim.wav" {
		t.Fatalf("starts in %s with %q", d.b.dir, d.name.Text)
	}
	path := filepath.Join(t.TempDir(), "hit.wav")
	typeName(d, path)
	waitFor(t, "the save", func() bool { return strings.Contains(u.status.Text, path) })
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	saved, err := groove.LoadSample("hit.wav", f)
	if err != nil || saved.Frames() != 22050 {
		t.Fatalf("saved %v frames, %v", saved.Frames(), err)
	}
	if track().Sample != before {
		t.Fatal("saving changed the track's sample")
	}
	if list := loadRecent(u.recentFilesFile(), "samples"); len(list) == 0 || list[0].Path != path {
		t.Fatalf("Load does not list the new file: %v", list)
	}
	// Next time it opens there and suggests a name that is free.
	if err := groove.SaveSampleWAV(filepath.Join(filepath.Dir(path), "loop-trim.wav"), before); err != nil {
		t.Fatal(err)
	}
	u.saveSample(id)
	if d = openDialog(t, u, "Save sample WAV"); d.name.Text != "loop-trim-2.wav" {
		t.Fatalf("suggests %q", d.name.Text)
	}
}
