package desktop

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"github.com/subbaan/gruvbox/theme"
)

// openAppearance opens the theme window and finds its gallery.
func openAppearance(t *testing.T, u *UI) *appearance {
	t.Helper()
	u.settings()
	w := u.panels[appearanceTitle]
	if w == nil {
		t.Fatal("the theme window did not open")
	}
	// Not test.LaidOutObjects: it makes a new renderer for each widget, and the
	// gallery would go on scrolling one that is not on show.
	var a *appearance
	walkObjects(w.Content(), func(o fyne.CanvasObject) {
		if g, ok := o.(*themeGrid); ok {
			a = g.a
		}
	})
	if a == nil {
		t.Fatal("the theme window has no gallery")
	}
	return a
}

func onlyHalf(t *testing.T, a *appearance, light bool) {
	t.Helper()
	if len(a.shown) == 0 {
		t.Fatal("the gallery is empty")
	}
	for _, e := range a.shown {
		if e.Scheme.Light() != light {
			t.Fatalf("%s is on the wrong side", e.Scheme.Name)
		}
	}
}

func TestDarkAndLightThemesStayApart(t *testing.T) {
	u, _ := redesignUI(t)
	a := openAppearance(t, u)
	onlyHalf(t, a, false)
	dark := len(a.shown)
	// The arrow keys stop at the last dark theme, short of the light ones.
	a.choose(a.shown[dark-3])
	for range 5 {
		a.grid.TypedKey(&fyne.KeyEvent{Name: fyne.KeyRight})
		if u.scheme.Light() {
			t.Fatalf("the arrow keys previewed %s", u.scheme.Name)
		}
	}
	if a.at() != dark-1 {
		t.Fatalf("the arrow keys stopped at %d of %d", a.at(), dark)
	}
	// Down reaches a last row that has no card straight below.
	a.search.SetText("gruvbox")
	cols := a.grid.ColumnCount()
	if len(a.shown)%cols == 0 || len(a.shown) < cols {
		t.Fatalf("%d results in %d columns do not test a short last row", len(a.shown), cols)
	}
	a.choose(a.shown[len(a.shown)/cols*cols-1])
	a.grid.TypedKey(&fyne.KeyEvent{Name: fyne.KeyDown})
	if a.at() != len(a.shown)-1 {
		t.Fatal("Down did not reach the short last row")
	}
	a.search.SetText("")
	// Looking at the light half changes nothing until one is chosen.
	was := u.scheme
	place, size := a.halves[1].Position(), a.halves[1].Size()
	test.Tap(a.halves[1])
	onlyHalf(t, a, true)
	if u.scheme != was {
		t.Fatal("opening the light half changed the theme")
	}
	if len(a.shown)+dark != len(a.all) {
		t.Fatal("some themes are in neither half")
	}
	a.search.SetText("no such theme")
	if len(a.shown) != 0 || a.empty.Text == "" {
		t.Fatal("an empty search result says nothing")
	}
	if a.halves[1].Position() != place || a.halves[1].Size() != size {
		t.Fatal("searching moved the Light button")
	}
}

func TestThemeSearchAndApply(t *testing.T) {
	u, _ := redesignUI(t)
	a := openAppearance(t, u)
	a.window.Resize(fyne.NewSize(904, 680))
	a.grid.ScrollToOffset(2000)
	was := u.scheme
	a.grid.TypedRune('g') // typing in the gallery starts a search
	a.search.SetText("github-GRUVBOX hard")
	onlyHalf(t, a, false)
	for _, e := range a.shown {
		if !strings.Contains(e.ID, "gruvbox") {
			t.Fatalf("the search found %s", e.ID)
		}
	}
	if a.grid.GetScrollOffset() != 0 {
		t.Fatal("the results are scrolled out of sight")
	}
	if !strings.HasPrefix(a.halves[1].Text, "Light · ") || a.halves[1].Text == "Light · 0" {
		t.Fatalf("the light half does not count its matches: %q", a.halves[1].Text)
	}
	if u.scheme != was {
		t.Fatal("searching changed the theme")
	}
	a.search.TypedKey(&fyne.KeyEvent{Name: fyne.KeyDown})
	if a.window.Canvas().Focused() != fyne.Focusable(a.grid) || u.scheme != a.shown[0].Scheme {
		t.Fatal("Down did not go on to the first result")
	}
	id := a.chosen
	a.grid.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
	if u.panels[appearanceTitle] != nil {
		t.Fatal("Enter did not close the window")
	}
	if saved, err := u.library.Selected(); err != nil || saved.ID != id || u.scheme != saved.Scheme {
		t.Fatalf("Enter did not keep the theme: %v", err)
	}
	// Next time the window opens on it, scrolled into view.
	a = openAppearance(t, u)
	if a.chosen != id || a.at() < 0 {
		t.Fatal("the window does not open on the theme in use")
	}
}

func TestClickingACardPreviewsIt(t *testing.T) {
	u, _ := redesignUI(t)
	a := openAppearance(t, u)
	a.window.Resize(fyne.NewSize(904, 680))
	a.search.SetText("gruvbox")
	want := a.shown[1]
	pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(a.grid)
	test.TapCanvas(a.window.Canvas(), pos.Add(fyne.NewPos(cardWidth*1.5, cardHeight/2)))
	if a.chosen != want.ID || u.scheme != want.Scheme {
		t.Fatalf("clicking the second card chose %s, not %s", a.chosen, want.ID)
	}
	// The same card position after another search is another theme.
	a.search.SetText("tokyo")
	test.TapCanvas(a.window.Canvas(), pos.Add(fyne.NewPos(cardWidth*1.5, cardHeight/2)))
	if a.chosen != a.shown[1].ID {
		t.Fatal("the same place could not be clicked again after a search")
	}
}

func TestLightThemeInUseOpensTheLightHalf(t *testing.T) {
	u, _ := redesignUI(t)
	data, err := os.ReadFile("../theme/testdata/light.yaml")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "mine.yaml")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	entry, err := u.library.Import("mine", path)
	if err != nil {
		t.Fatal(err)
	}
	if err := u.library.Select(entry.ID); err != nil {
		t.Fatal(err)
	}
	a := openAppearance(t, u)
	onlyHalf(t, a, true)
	if a.at() < 0 {
		t.Fatal("an imported theme is not in the gallery")
	}
	test.Tap(button(t, a.window.Content(), "Reset to default"))
	onlyHalf(t, a, false)
	if u.scheme != theme.Bundled()[defaultTheme] || a.at() < 0 {
		t.Fatal("Reset to default did not go back to the default theme")
	}
}

func TestLongThemeNamesAreShortened(t *testing.T) {
	test.NewTempApp(t)
	c := newThemeCard()
	scheme := theme.Bundled()[defaultTheme]
	scheme.Name = strings.Repeat("Very long name ", 5)
	c.show(theme.Entry{Scheme: scheme}, false, "#ffffff")
	if !strings.HasSuffix(c.name.Text, "…") || c.name.MinSize().Width > cardWidth-2*cardInset {
		t.Fatalf("%q does not fit the card", c.name.Text)
	}
}

// TestAppearanceScreenshots writes the theme window to GRUVBOX_SHOTS, like
// TestScreenshots.
func TestAppearanceScreenshots(t *testing.T) {
	dir := os.Getenv("GRUVBOX_SHOTS")
	if dir == "" {
		t.Skip("set GRUVBOX_SHOTS to a directory to write UI screenshots")
	}
	u, _ := redesignUI(t)
	a := openAppearance(t, u)
	a.window.Resize(fyne.NewSize(904, 680))
	shot := func(name string) {
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, a.window.Canvas().Capture()); err != nil {
			t.Fatal(err)
		}
	}
	a.reveal("github-dracula")
	shot("themes-dark")
	a.search.SetText("gruvbox")
	shot("themes-search")
	a.search.SetText("")
	a.showHalf(true)
	shot("themes-light")
	a.search.SetText("no such theme")
	shot("themes-none")
}
