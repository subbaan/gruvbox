package desktop

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/config"
	"github.com/subbaan/gruvbox/groove"
	"github.com/subbaan/gruvbox/theme"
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
	if u.dj.button.Importance != widget.SuccessImportance || u.dj.outline.StrokeWidth != 0 || u.mix.source.SelectedIndex() != int(mixBoth) || u.auto.macros.Importance != widget.HighImportance {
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
	if u.dj.button.Importance != widget.MediumImportance || u.dj.outline.StrokeWidth == 0 || u.mix.source.SelectedIndex() != int(mixOff) || u.auto.macros.Importance == widget.HighImportance {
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
	if u.dj.on || u.mix.from != mixOff || u.auto.faders || u.dj.button.Importance != widget.MediumImportance {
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

func TestLiveMixFollowsTheTheme(t *testing.T) {
	u, _ := redesignUI(t)
	for _, name := range []string{"gruvbox-dark", "warm-dark"} {
		scheme := theme.Bundled()[name]
		u.applyScheme(scheme)
		if u.dj.outline.StrokeColor != colour(scheme.Roles().Success) {
			t.Errorf("%s: the outline has another theme's green", name)
		}
	}
}

// The row at the top holds still, and does not make the window wider.
func TestTopRowHoldsStill(t *testing.T) {
	u, w := redesignUI(t)
	if width := u.root.MinSize().Width; width > 1292 {
		t.Errorf("the window cannot be narrower than %.0f; it could be 1292", width)
	}
	at := func() (p [3]fyne.Position) {
		for i, o := range []fyne.CanvasObject{u.dj.button, u.swing, u.patternPads[0]} {
			p[i] = fyne.CurrentApp().Driver().AbsolutePositionForObject(o)
		}
		return p
	}
	was := at()
	for name, change := range map[string]func(){
		"playing":  u.togglePlay,
		"swing 9":  func() { u.edit("Swing", func(p *groove.Project) error { p.Swing = .09; return nil }) },
		"swing":    func() { u.edit("Swing", func(p *groove.Project) error { p.Swing = .5; return nil }) },
		"Live mix": u.toggleLiveMix,
	} {
		change()
		u.refresh()
		w.Resize(fyne.NewSize(1321, 780))
		w.Resize(fyne.NewSize(1320, 780))
		if now := at(); now != was {
			t.Errorf("%s: moved from %v to %v", name, was, now)
		}
	}
}

func lit(u *UI) bool { return u.mix.keep.Importance == widget.SuccessImportance }

// mixInto plays on to where a mix's new groove is what is heard.
func mixInto(u *UI) {
	test.Tap(u.mix.nowButton)
	for u.mix.run == nil {
		playBars(u, .25, nil)
	}
	for u.mixLeaving() {
		playBars(u, .5, nil)
	}
}

func TestKeepLightsForANewGroove(t *testing.T) {
	u := mixUI(t, 3)
	u.mix.from = mixNew
	u.togglePlay()
	playBars(u, 1, nil)
	if lit(u) {
		t.Fatal("lit for the first groove")
	}
	test.Tap(u.mix.nowButton)
	for u.mix.run == nil {
		playBars(u, .25, nil)
	}
	playBars(u, 2, nil)
	if lit(u) {
		t.Fatal("lit while the old groove still plays")
	}
	for u.mixLeaving() {
		playBars(u, .5, nil)
	}
	playBars(u, .5, nil)
	if !lit(u) {
		t.Fatal("not lit for the new groove, in the second half of its mix")
	}
	for u.mix.run != nil {
		playBars(u, 1, nil)
	}
	if !lit(u) {
		t.Fatal("not lit after the mix")
	}
	// On to the next: still for this one until it leaves, and Keep puts it out.
	test.Tap(u.mix.nowButton)
	for u.mix.run == nil {
		playBars(u, .25, nil)
	}
	playBars(u, 1, nil)
	if !lit(u) {
		t.Fatal("went out as the groove begins to leave")
	}
	test.Tap(u.mix.keep)
	if lit(u) || u.mix.keep.Text != "★ Kept" {
		t.Fatal("lit after Keep")
	}
	for u.mixLeaving() {
		playBars(u, .5, nil)
	}
	playBars(u, .5, nil)
	if !lit(u) {
		t.Fatal("not lit for the second new groove")
	}
	test.Tap(u.mix.keep)
	for u.mix.run != nil {
		playBars(u, 1, nil)
	}
	if lit(u) {
		t.Fatal("lit again after the mix, though it was kept during it")
	}
}

func TestKeepStaysPlainOnceKeptOrSaved(t *testing.T) {
	u := mixUI(t, 3)
	u.mix.from = mixNew
	u.togglePlay()
	mixInto(u)
	for u.mix.run != nil {
		playBars(u, 1, nil)
	}
	test.Tap(u.mix.keep)
	u.toggleMute() // it is another version now
	u.updateJam()
	if u.mix.keep.Text != "☆ Keep" || lit(u) {
		t.Fatalf("after a change to a kept groove: %q, lit %v", u.mix.keep.Text, lit(u))
	}

	v := mixUI(t, 4)
	v.mix.from = mixNew
	v.togglePlay()
	mixInto(v)
	for v.mix.run != nil {
		playBars(v, 1, nil)
	}
	if !lit(v) {
		t.Fatal("not lit")
	}
	v.writeProject(filepath.Join(config.ProjectsDir, "mine.gruvbox3"))
	if lit(v) {
		t.Fatal("lit after saving")
	}
}

func TestKeepIsPlainForASavedGroove(t *testing.T) {
	u := mixUI(t, 1)
	saveGroove(t, u, config.ProjectsDir, "mine", 268, 2)
	u.mix.from = mixSaved
	u.togglePlay()
	mixInto(u)
	for u.mix.run != nil {
		if lit(u) {
			t.Fatal("lit in the mix")
		}
		playBars(u, 1, nil)
	}
	if u.session.Mix == nil || lit(u) {
		t.Fatal("lit for a groove that is saved")
	}
}

// TestLiveMixScreenshots writes the top rows to GRUVBOX_SHOTS, like
// TestScreenshots.
func TestLiveMixScreenshots(t *testing.T) {
	dir := os.Getenv("GRUVBOX_SHOTS")
	if dir == "" {
		t.Skip("set GRUVBOX_SHOTS to a directory to write UI screenshots")
	}
	u := mixUI(t, 3)
	schemes := []string{"warm-dark", "gruvbox-dark"}
	shot := func(name string) {
		for _, s := range schemes {
			u.applyScheme(theme.Bundled()[s])
			u.updateJam()
			f, err := os.Create(filepath.Join(dir, "livemix-"+name+"-"+s+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, u.window.Canvas().Capture()); err != nil {
				t.Fatal(err)
			}
			f.Close()
		}
	}
	shot("off")
	u.toggleLiveMix()
	u.mix.from = mixNew
	playBars(u, 2, nil)
	shot("on")
	mixInto(u)
	for u.mix.run != nil {
		playBars(u, 1, nil)
	}
	shot("new")
}
