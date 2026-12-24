package desktop

import (
	"encoding/json"
	"os"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func savedJam(t *testing.T, u *UI) (s jamSettings) {
	t.Helper()
	data, err := os.ReadFile(u.jamSettingsFile())
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestLiveMixSetsEverythingOffAndPutsItBack(t *testing.T) {
	u, _ := redesignUI(t)
	before := u.mixSetup()
	test.Tap(u.dj.button)
	if !u.player.Playing() || !u.jam.on || u.mixSetup() != (mixSetup{mixBoth, true, true, true, true}) {
		t.Fatalf("playing %v, Jam %v, %+v", u.player.Playing(), u.jam.on, u.mixSetup())
	}
	if u.dj.button.Importance != widget.HighImportance || u.mix.source.SelectedIndex() != int(mixBoth) || u.auto.macros.Importance != widget.HighImportance {
		t.Fatal("the buttons do not show it")
	}
	if u.vox.on {
		t.Fatal("vocals need files of the user's own, so they are left alone")
	}
	u.togglePlay() // a pause
	u.togglePlay()
	if !u.dj.on || !u.jam.on || !u.player.Playing() {
		t.Fatal("a pause ended it")
	}
	test.Tap(u.dj.button)
	if u.player.Playing() || u.jam.on || u.dj.on || u.mixSetup() != before {
		t.Fatalf("after a second press: playing %v, Jam %v, %+v", u.player.Playing(), u.jam.on, u.mixSetup())
	}
	if u.dj.button.Importance == widget.HighImportance || u.mix.source.SelectedIndex() != int(mixOff) || u.auto.macros.Importance == widget.HighImportance {
		t.Fatal("the buttons still show it")
	}
}

func TestLiveMixIsNotSavedAsYourSetup(t *testing.T) {
	u, _ := redesignUI(t)
	u.toggleLiveMix()
	u.jam.every = 32
	u.saveJamSettings()
	if s := savedJam(t, u); s.Every != 32 || s.MixFrom != "" || s.MixVaried || s.AutoMacros || s.AutoConductor || s.AutoTouches {
		t.Fatalf("saved what was only lent: %+v", s)
	}
	// What the user changes meanwhile is theirs, and stays.
	u.toggleAutoMacros()
	u.mix.source.SetSelectedIndex(int(mixNew))
	if s := savedJam(t, u); s.MixFrom != "new" || s.AutoMacros || s.MixVaried || s.AutoTouches {
		t.Fatalf("saved %+v", s)
	}
	u.toggleLiveMix()
	if u.mixSetup() != (mixSetup{from: mixNew}) {
		t.Fatalf("left behind %+v", u.mixSetup())
	}
}

func TestLiveMixKeepsToASetupOfYourOwn(t *testing.T) {
	u, _ := redesignUI(t)
	u.mix.source.SetSelectedIndex(int(mixSaved))
	u.toggleAutoConductor()
	own := u.mixSetup()
	u.toggleLiveMix()
	if u.mixSetup() != own || !u.jam.on || !u.player.Playing() {
		t.Fatalf("%+v instead of %+v", u.mixSetup(), own)
	}
	u.toggleLiveMix()
	if u.mixSetup() != own {
		t.Fatalf("%+v afterwards instead of %+v", u.mixSetup(), own)
	}
}

func TestLiveMixEndsWithJamAndWithTheProject(t *testing.T) {
	u, w := redesignUI(t)
	shortcut(t, w, &desktop.CustomShortcut{KeyName: fyne.KeyJ, Modifier: fyne.KeyModifierControl})
	if !u.dj.on {
		t.Fatal("Ctrl+J did not start it")
	}
	u.key(fyne.KeyJ)
	if u.dj.on || u.jam.on || u.mix.from != mixOff || !u.player.Playing() {
		t.Fatal("J should end the mix and leave the groove playing")
	}
	u.toggleLiveMix()
	u.replaceProject(u.session.Project.Clone(), "")
	if u.dj.on || u.mix.from != mixOff || u.auto.faders || u.dj.button.Importance == widget.HighImportance {
		t.Fatal("a new project should end it")
	}
}

func TestLiveMixMixes(t *testing.T) {
	u := mixUI(t, 3)
	u.jam.every = 8
	keep, at := fyne.CurrentApp().Driver().AbsolutePositionForObject(u.mix.keep), fyne.CurrentApp().Driver().AbsolutePositionForObject(u.dj.button)
	u.toggleLiveMix()
	mixed := false
	playBars(u, 90, func() { mixed = mixed || u.mix.run != nil })
	if !mixed {
		t.Fatal("no mix in 90 bars")
	}
	if d := fyne.CurrentApp().Driver(); d.AbsolutePositionForObject(u.mix.keep) != keep || d.AbsolutePositionForObject(u.dj.button) != at {
		t.Fatal("the buttons moved")
	}
}

func TestLiveMixNeedsSound(t *testing.T) {
	u, _ := redesignUI(t)
	u.audioError = os.ErrNotExist
	u.toggleLiveMix()
	if u.dj.on || u.jam.on || u.mix.from != mixOff {
		t.Fatal("it started without sound")
	}
}
