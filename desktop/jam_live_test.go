package desktop

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"github.com/subbaan/gruvbox/groove"
)

func TestLiveJamManualCuesCaptureAndReset(t *testing.T) {
	u, _ := redesignUI(t)
	u.session.Project.BPM = 300
	u.player.Publish(u.session.Project)
	u.togglePlay()
	before := u.session.Project.Clone()
	u.key(fyne.KeyD)
	if !strings.Contains(u.jam.indicator.Text, "Thin out") {
		t.Fatal("missing cue indicator")
	}
	u.key(fyne.KeyD)
	if u.jam.cue != "" {
		t.Fatal("cue not cancelled")
	}
	u.key(fyne.KeyD)
	frames := groove.SampleRate * 240 / 300
	u.player.Render(make([]float32, 2*frames*9/10))
	u.jamTick()
	if u.jam.on || u.jam.cue != "" || len(u.jam.state.Dropped) != 1 {
		t.Fatal("manual move did not drop one layer")
	}
	u.player.Render(make([]float32, 2*frames))
	u.key(fyne.KeyB)
	u.jamTick()
	if !reflect.DeepEqual(before, u.session.Project) {
		t.Fatal("manual build didn't return layer")
	}
	u.player.Render(make([]float32, 2*frames))
	u.togglePlay()
	if u.jam.capture.Disabled() || u.player.JamBars() != 2 {
		t.Fatal("stopping lost completed bars")
	}
	test.Tap(u.jam.capture)
	if len(u.session.Project.Song) != 2 {
		t.Fatal("missing captured mute")
	}
	u.undo()
	if !reflect.DeepEqual(before, u.session.Project) {
		t.Fatal("capture did not undo")
	}
	u.replaceProject(groove.NewProject(), "")
	if u.player.JamBars() != 0 || !u.jam.capture.Disabled() {
		t.Fatal("new project retained capture")
	}
}

func TestFavouriteFailureLeavesListUnchanged(t *testing.T) {
	u, _ := redesignUI(t)
	path := u.favouritesPath()
	if err := os.WriteFile(path, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	u.toggleFavourite(u.history.recent[0])
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "invalid" || u.history.loaded || len(u.history.favourites) != 0 {
		t.Fatal("overwrote unreadable list")
	}
	u.history.loaded = true
	u.history.favourites = []groove.GrooveSnapshot{u.history.recent[0]}
	u.library.Dir = path + "/themes"
	u.toggleFavourite(u.history.recent[0])
	if len(u.history.favourites) != 1 || strings.Contains(u.status.Text, "Removed from favourites") {
		t.Fatal("failed save reported success")
	}
}

func TestGenerationSettingsKeepPlaying(t *testing.T) {
	u, _ := redesignUI(t)
	u.reroll = groove.RerollOptions{Style: "Dub", Bars: 2, KeepTempo: true, KeepSwing: true, KeepKey: true}
	u.togglePlay()
	u.generationSettings()
	u.modals["Generation settings"].finish(true)
	if !u.player.Playing() || u.session.Dirty() {
		t.Fatal("preferences edited the groove")
	}
	u.randomiseGroove()
	if u.session.Project.Style != "Dub" || u.session.Project.BPM != 126 || len(u.session.Project.Tracks[0].Patterns[0].Steps) != 32 {
		t.Fatal("settings not applied")
	}
}

func TestLiveMacrosRespectHoldClampAndUndo(t *testing.T) {
	u, _ := redesignUI(t)
	p := &u.session.Project
	p.Tracks[0].Parameters["cutoff"] = .9
	p.Tracks[0].Effects = []groove.Effect{groove.NewEffect(groove.Delay)}
	p.Tracks[1].Hold = true
	u.refresh()
	before := p.Clone()
	filter := u.jam.macros[0].slider
	u.editorTabs.SelectIndex(4)
	drag := func(x float32) {
		filter.Dragged(&fyne.DragEvent{PointEvent: fyne.PointEvent{Position: fyne.NewPos(filter.Size().Width*x, filter.Size().Height/2)}})
	}
	drag(1)
	if p.Tracks[0].Parameters["cutoff"] != 1 {
		t.Fatal("missing clamp")
	}
	drag(.25)
	expected := .9 + .5*filter.Value/100
	filter.DragEnd()
	if filter.Value != 0 || p.Tracks[0].Parameters["cutoff"] != expected || !reflect.DeepEqual(before.Tracks[1], p.Tracks[1]) {
		t.Fatal("sweep drifted or touched a held track")
	}
	u.undo()
	if !reflect.DeepEqual(before, *p) {
		t.Fatal("sweep didn't undo in one edit")
	}
	space := u.jam.macros[2].slider
	space.SetValue(50)

	if p.Tracks[0].Effects[0].Parameters["mix"] != .45 {
		t.Fatal("space didn't adjust delay")
	}
}
