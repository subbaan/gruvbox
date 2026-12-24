package desktop

import (
	"encoding/json"
	"image/png"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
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

// newUserUI is what someone who has never run Gruvbox gets.
func newUserUI(t *testing.T) *UI {
	t.Helper()
	was := firstJam
	firstJam = newUserJam
	t.Cleanup(func() { firstJam = was })
	u, _ := redesignUI(t)
	return u
}

func TestFirstRun(t *testing.T) {
	u := newUserUI(t)
	if u.jam.on || u.mix.from != mixOff {
		t.Fatal("a new user's groove would be replaced")
	}
	check := func(when string) {
		t.Helper()
		if u.jam.every != 16 || u.jam.state.Amount != groove.JamEvolving || u.jam.state.Return != 24 || u.mix.every != 64 || u.pace.pace.Selected != "Lively" || !u.mix.vary || u.mix.any ||
			!u.auto.faders || u.auto.pace != 3 || !u.auto.conduct || u.auto.cues != 4 || !u.touch.on || u.touch.pace != 4 ||
			!u.vox.on || u.vox.pace != 4 || groove.VoxLevelNames[u.vox.level] != "loud" || u.vox.plain {
			t.Fatalf("%s: jam %+v, auto %+v, touch %+v, mix every %d, varied %v, vocals %+v", when, u.jam.state, u.auto, u.touch, u.mix.every, u.mix.vary, u.vox)
		}
	}
	check("at first")
	if u.mix.ways.Selected != "varied" || u.auto.macros.Importance != widget.HighImportance || u.vox.button.Importance != widget.HighImportance {
		t.Fatal("Perform does not show it")
	}
	u.saveJamSettings()
	u.loadJamSettings()
	check("saved and loaded")
	// Someone who has a file keeps what it says, and what it leaves out.
	if err := os.WriteFile(u.jamSettingsFile(), []byte(`{"every_bars":16,"amount":"Wild"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	u.loadJamSettings()
	if u.jam.every != 16 || u.jam.state.Amount != groove.JamWild || u.mix.vary || u.mix.every != 64 || u.auto.faders || u.auto.conduct || u.touch.on || u.vox.on || u.vox.level != voxMedium {
		t.Fatal("an existing file was changed")
	}
}

func TestPace(t *testing.T) {
	u := newUserUI(t)
	r := &u.pace
	r.pace.SetSelected("Background")
	if u.jam.every != 64 || u.mix.every != 128 || r.jam.Selected != "every 64 bars" || r.mix.Selected != "128 bars" {
		t.Fatalf("Jam every %d (%s), mix every %d (%s)", u.jam.every, r.jam.Selected, u.mix.every, r.mix.Selected)
	}
	if s := savedJam(t, u); s.Every != 64 || s.MixEvery != 128 || s.MixFrom != "" {
		t.Fatalf("saved %+v", s)
	}
	if !strings.Contains(r.label.Text, "every 64 bars and a new groove about every 4 minutes") {
		t.Fatalf("the line says %q", r.label.Text)
	}
	r.jam.SetSelected("every 8 bars")
	if r.pace.Selected != "" || u.jam.every != 8 || u.mix.every != 128 {
		t.Fatalf("not custom: %q, %d, %d", r.pace.Selected, u.jam.every, u.mix.every)
	}
	r.jam.SetSelected("every 32 bars")
	if r.pace.Selected != "Relaxed" {
		t.Fatalf("says %q", r.pace.Selected)
	}
	r.mix.SetSelected("64 bars")
	if r.pace.Selected != "" {
		t.Fatalf("says %q", r.pace.Selected)
	}
	u.editorTabs.SelectIndex(4)
	u.toggleLiveMix()
	playBars(u, 1, nil)
	r.pace.SetSelected("Lively")
	playBars(u, .5, u.drawLiveClock)
	if r.label.Text != "A change every 16 bars · a new groove about every 2 minutes" {
		t.Fatalf("after a choice while it plays: %q", r.label.Text)
	}
}

// firstMixes plays a Live mix up to its first two mixes and returns their bars.
func firstMixes(t *testing.T, u *UI) (at [2]float64) {
	t.Helper()
	u.toggleLiveMix()
	u.mix.from = mixNew
	for i := range at {
		for u.mix.run == nil {
			if u.player.BarClock() > 300 {
				t.Fatal("no mix")
			}
			playBars(u, .5, nil)
		}
		at[i] = u.mix.start
		for u.mix.run != nil {
			playBars(u, 1, nil)
		}
	}
	return at
}

// Someone new hears the first mix after about a minute. A Conductor move can
// hold it up a little.
func TestFirstMixComesEarly(t *testing.T) {
	u := mixUI(t, 3)
	u.jam.every, u.mix.every, u.mix.from = 16, 64, mixOff
	if at := firstMixes(t, u); at[0] < 30 || at[0] > 34 || at[1]-at[0] < 62 || at[1]-at[0] > 66 {
		t.Fatalf("mixes at %v", at)
	}
	if u.dj.early {
		t.Fatal("still waits for the first")
	}
}

func TestYourOwnMixIsNotEarly(t *testing.T) {
	u := mixUI(t, 3)
	u.jam.every, u.mix.every, u.mix.from = 16, 64, mixNew
	if at := firstMixes(t, u); at[0] < 62 {
		t.Fatalf("mixes at %v", at)
	}
}

// Auto Vocals starts on, before there are any files, and must not nag.
func TestVocalsWithoutFilesAreQuiet(t *testing.T) {
	u := voxUI(t, 8)
	u.vox.on, u.vox.pace = true, 4
	u.setJam(true)
	u.togglePlay()
	playBars(u, 80, func() {
		if strings.Contains(u.status.Text, "Vocals") {
			t.Fatalf("status %q", u.status.Text)
		}
	})
	if !strings.HasPrefix(u.vox.label.Text, "No lines yet") {
		t.Fatalf("the row says %q", u.vox.label.Text)
	}
	saveLine(t, filepath.Join(config.VocalsDir, "hello.wav"), .3)
	heard := false
	playBars(u, 100, func() { heard = heard || u.vox.sent != nil })
	if !heard {
		t.Fatal("a file that was added later is not used")
	}
}

func TestLiveMixLeadsToPerform(t *testing.T) {
	u, _ := redesignUI(t)
	icons := func(bars float64) (green, plain int) {
		playBars(u, bars, func() {
			u.drawPerformTab()
			if u.dj.tab.Icon == tabIconGreen {
				green++
			} else {
				plain++
			}
		})
		return green, plain
	}
	u.togglePlay()
	if green, _ := icons(2); green > 0 {
		t.Fatal("green without Live mix")
	}
	u.togglePlay()
	u.toggleLiveMix()
	if green, plain := icons(2); green == 0 || plain == 0 {
		t.Fatalf("does not pulse: %d green, %d plain", green, plain)
	}
	u.editorTabs.SelectIndex(4)
	if !u.performing() || !savedJam(t, u).PerformSeen {
		t.Fatal("it is not remembered that Perform was opened")
	}
	u.editorTabs.SelectIndex(0)
	if _, plain := icons(2); plain > 0 {
		t.Fatal("still pulses")
	}
	u.toggleLiveMix()
	if u.dj.tab.Icon != tabIcon {
		t.Fatal("still green")
	}
	u.dj.seen = false
	u.loadJamSettings()
	if !u.dj.seen {
		t.Fatal("pulses again next time")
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

	// Perform in a Live mix, as a new user would see it.
	u = newUserUI(t)
	p, _ := groove.RandomGroove(rand.New(rand.NewPCG(7, 5)))
	u.replaceProject(p, "")
	u.window.Resize(fyne.NewSize(1320, 960))
	u.toggleLiveMix()
	u.mix.from = mixNew
	u.editorTabs.SelectIndex(4)
	mixInto(u)
	for u.mix.run != nil {
		playBars(u, 1, nil)
	}
	playBars(u, 20, nil)
	schemes = schemes[1:]
	u.drawLiveClock()
	u.layoutPerformance()
	shot("perform")
}
