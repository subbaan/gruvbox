package desktop

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
)

// press sends a key to what has the keyboard, as the desktop driver does.
func press(w fyne.Window, name fyne.KeyName) {
	e := &fyne.KeyEvent{Name: name}
	focused := w.Canvas().Focused()
	if focused == nil {
		w.Canvas().OnTypedKey()(e)
		return
	}
	focused.TypedKey(e)
	if name == fyne.KeySpace {
		focused.TypedRune(' ')
	}
}

// Key releases, which the test driver lacks, are checked by sampler-smoke.sh.
func TestSpacePlaysAfterAnyControl(t *testing.T) {
	u, w := redesignUI(t)
	slider := u.swing
	menu := newSelect([]string{"one", "two", "three"}, nil)
	check := newCheck("Tick", nil)
	u.window.SetContent(container.NewVBox(w.Content(), menu, check))
	for _, control := range []fyne.Focusable{slider, menu, check} {
		w.Canvas().Focus(control)
		for _, want := range []bool{true, false} {
			press(w, fyne.KeySpace)
			if u.player.Playing() != want {
				t.Fatalf("%T: after Space, playing is %v", control, !want)
			}
		}
		if check.Checked || w.Canvas().Overlays().Top() != nil {
			t.Fatalf("%T: Space also worked the control", control)
		}
		muted := u.selectedTrack().Mute
		press(w, fyne.KeyM)
		if u.selectedTrack().Mute == muted {
			t.Fatalf("%T swallowed M", control)
		}
		press(w, fyne.KeyF1)
		if u.help == nil {
			t.Fatalf("%T swallowed F1", control)
		}
		u.help.window.Close()
	}
}

func TestControlsKeepTheirArrowKeys(t *testing.T) {
	u, w := redesignUI(t)
	menu := newSelect([]string{"one", "two", "three"}, nil)
	menu.SetSelectedIndex(0)
	u.window.SetContent(container.NewVBox(w.Content(), menu))
	step := u.selectedStep
	w.Canvas().Focus(u.swing)
	before := u.swing.Value
	press(w, fyne.KeyRight)
	if u.swing.Value != before+1 {
		t.Fatalf("→ moved the slider from %v to %v", before, u.swing.Value)
	}
	w.Canvas().Focus(menu)
	press(w, fyne.KeyRight)
	if menu.SelectedIndex() != 1 {
		t.Fatal("→ did not step through the menu")
	}
	if u.selectedStep != step {
		t.Fatal("the arrow keys also moved the selected step")
	}
}

func TestSpaceWorksControlsOnACard(t *testing.T) {
	u, w := redesignUI(t)
	check := newCheck("Tick", nil)
	u.confirm("A card", "OK", "Cancel", check, func(bool) {})
	w.Canvas().Focus(check)
	press(w, fyne.KeySpace)
	if !check.Checked || u.player.Playing() {
		t.Fatalf("on a card, Space should tick the box (%v) and not play (%v)", check.Checked, u.player.Playing())
	}
	press(w, fyne.KeyEscape)
	if u.modals["A card"] != nil {
		t.Fatal("Escape did not close the card")
	}
}

func TestEnterGivesTheKeyboardBack(t *testing.T) {
	u, w := redesignUI(t)
	w.Canvas().Focus(u.bpm)
	u.bpm.SetText("")
	test.Type(u.bpm, "131")
	press(w, fyne.KeyReturn)
	if u.session.Project.BPM != 131 || w.Canvas().Focused() != nil {
		t.Fatalf("after Enter: %v BPM, keyboard with %T", u.session.Project.BPM, w.Canvas().Focused())
	}
	press(w, fyne.KeySpace)
	if !u.player.Playing() {
		t.Fatal("Space did not play")
	}
}

// Fyne's own controls swallow Space, so none may be used directly.
func TestControlsPassKeysOn(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) < 40 {
		t.Fatal(len(files), err)
	}
	own := regexp.MustCompile(`widget\.New(Slider|Select|Check)(WithData)?\(`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		source, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if found := own.FindString(string(source)); found != "" {
			t.Errorf("%s uses %s…): use the ones in keycontrols.go", f, found)
		}
	}
}

func TestPadsHoldWhileAControlHasTheKeyboard(t *testing.T) {
	u, w := redesignUI(t)
	for _, control := range []fyne.Focusable{newSlider(0, 1), newSelect(nil, nil), newCheck("", nil)} {
		w.SetContent(container.NewVBox(control.(fyne.CanvasObject)))
		w.Canvas().Focus(control)
		if !keysReach(w.Canvas()) {
			t.Errorf("a pad would be let go while %T has the keyboard", control)
		}
	}
	w.SetContent(container.NewVBox(u.bpm))
	w.Canvas().Focus(u.bpm)
	if keysReach(w.Canvas()) {
		t.Error("a field swallows the release, so a pad must be let go")
	}
}
