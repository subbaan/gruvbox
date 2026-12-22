package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/groove"
)

func vocalBoxes(root fyne.CanvasObject) (found []*widget.Check) {
	walkObjects(root, func(o fyne.CanvasObject) {
		if c, ok := o.(*widget.Check); ok && c.Text == "Vocal" {
			found = append(found, c)
		}
	})
	return found
}

func tick(box *widget.Check) {
	box.Tapped(&fyne.PointEvent{Position: fyne.NewPos(10, box.Size().Height/2)})
}

func TestVocalsAreTaggedByNameAndRemembered(t *testing.T) {
	u, _, id := samplerUI(t)
	track := func() *groove.Track { return u.session.Project.Track(id) }
	dir := t.TempDir()
	write := func(name string, start int) string {
		path := filepath.Join(dir, name)
		take := *track()
		take.Parameters = map[string]float64{"start": float64(start) / 100, "end": 1}
		clip, _, err := groove.SampleClip(take, name)
		if err == nil {
			err = groove.SaveSampleWAV(path, clip)
		}
		if err != nil {
			t.Fatal(err)
		}
		return path
	}
	vox, loop, plain := write("vox_somename.wav", 0), write("hook.wav", 10), write("break.wav", 20)
	load := func(path string) bool {
		t.Helper()
		before := track().Sample
		u.readSample(id, path)
		waitFor(t, "the sample", func() bool { return track().Sample != before })
		return groove.IsVocal(*track())
	}
	remembered := func(n int) {
		t.Helper()
		waitFor(t, "the tag to be saved", func() bool { return len(u.vocalTags()) == n })
	}
	if !load(vox) || !strings.Contains(u.status.Text, "tagged as a vocal from its name") {
		t.Fatalf("vox_somename.wav was not tagged: %q", u.status.Text)
	}
	if load(plain) || strings.Contains(u.status.Text, "vocal") {
		t.Fatalf("break.wav was tagged, or kept the last sample's tag: %q", u.status.Text)
	}
	// Ticked by hand, and remembered under another name.
	load(loop)
	boxes := vocalBoxes(u.sampler.root)
	if len(boxes) != 1 || boxes[0].Checked {
		t.Fatalf("boxes %v", boxes)
	}
	tick(boxes[0])
	remembered(1)
	if !groove.IsVocal(*track()) || !vocalBoxes(u.inspectorTabs.Items[0].Content)[0].Checked {
		t.Fatal("the tick did not tag the track")
	}
	data, err := os.ReadFile(loop)
	if err != nil {
		t.Fatal(err)
	}
	renamed := filepath.Join(dir, "renamed.wav")
	if err := os.WriteFile(renamed, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if !load(renamed) || !strings.Contains(u.status.Text, "as before") {
		t.Fatalf("the tag was forgotten: %q", u.status.Text)
	}
	// Unticked by hand: the name does not overrule that next time, even in
	// another session.
	load(vox)
	tick(vocalBoxes(u.sampler.root)[0])
	remembered(2)
	load(plain)
	u.vocals = vocalMemory{}
	if load(vox) {
		t.Fatal("the file's name overruled the user")
	}
	// A new track gets the tag too, and resampling keeps it.
	count := len(u.session.Project.Tracks)
	u.readSample("", renamed)
	waitFor(t, "a new track", func() bool { return len(u.session.Project.Tracks) == count+1 })
	added := u.session.Project.Tracks[count]
	if !groove.IsVocal(added) {
		t.Fatal("a new track lost the tag")
	}
	u.addLoop("loop", 0, groove.Grab{Sample: added.Sample, Beats: 4, Level: .5}, "loop", added.ID)
	if !groove.IsVocal(*u.selectedTrack()) {
		t.Fatal("a resampled vocal lost the tag")
	}
	// A damaged file is reported and left alone.
	if err := os.WriteFile(u.vocalTagsFile(), []byte("broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	u.vocals = vocalMemory{}
	u.rememberVocal("x", true)
	if data, _ := os.ReadFile(u.vocalTagsFile()); string(data) != "broken" {
		t.Fatal("wrote over a file it could not read")
	}
}

func TestASavedVocalStaysAVocal(t *testing.T) {
	u, _, id := samplerUI(t)
	u.setVocal(id, true)
	waitFor(t, "the tag to be saved", func() bool { return len(u.vocalTags()) == 1 })
	u.editSampler("Trim", func(track *groove.Track) error { groove.SetSampleRegion(track, 11025, 33075); return nil })
	path := filepath.Join(t.TempDir(), "hook.wav")
	u.saveSample(id)
	typeName(openDialog(t, u, "Save sample WAV"), path)
	waitFor(t, "the save", func() bool { return strings.Contains(u.status.Text, path) && len(u.vocalTags()) == 2 })
	before := u.session.Project.Track(id).Sample
	u.readSample(id, path)
	waitFor(t, "the sample", func() bool { return u.session.Project.Track(id).Sample != before })
	if !groove.IsVocal(*u.session.Project.Track(id)) {
		t.Fatal("the trimmed copy is not a vocal")
	}
}

func TestVocalButtonGridAndPads(t *testing.T) {
	u, _, id := samplerUI(t)
	bar := 2 * groove.SampleRate
	u.edit("Play it", func(p *groove.Project) error {
		p.Track(id).Patterns[p.Pattern].Steps[0].Active = true
		return nil
	})
	draw := func() { u.samplerTick(); u.vocalTick() }
	says := func(want string, enabled bool) {
		t.Helper()
		draw()
		if b := u.sampler.turn; b.Text != want || b.Disabled() == enabled {
			t.Errorf("the button says %q (disabled %v), want %q", b.Text, b.Disabled(), want)
		}
	}
	detail := func() string {
		for _, d := range u.grid.renderer.details {
			if d.trackID == id {
				return d.text.Text
			}
		}
		return "?"
	}
	says("Plays every time", false)
	u.setVocal(id, true)
	says("Takes rests", false)
	u.togglePlay()
	renderFrames(u, bar/2)
	says("Sings 4 more bars", false)
	plain := detail()
	renderFrames(u, 5*bar)
	says("Rests 11 bars · Bring in", true)
	if detail() != "Vocal rests 11 bars" || !strings.Contains(u.surface.pads[id].Text, "Rests 11 · ") {
		t.Errorf("the grid says %q and the pad %q", detail(), u.surface.pads[id].Text)
	}
	test.Tap(u.sampler.turn)
	renderFrames(u, bar)
	says("Sings 4 more bars", false)
	if detail() != plain || strings.Contains(u.surface.pads[id].Text, "Rests") {
		t.Errorf("after: the grid says %q and the pad %q", detail(), u.surface.pads[id].Text)
	}
	u.togglePlay()
	says("Takes rests", false)
	if !u.session.Undo() {
		t.Fatal("tagging cannot be undone")
	}
}
