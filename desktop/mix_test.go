package desktop

import (
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"
	"github.com/subbaan/gruvbox/config"
	"github.com/subbaan/gruvbox/groove"
)

// mixUI plays a generated groove at a quick tempo, in a projects folder of
// its own.
func mixUI(t *testing.T, seed uint64) *UI {
	t.Helper()
	was := config.ProjectsDir
	config.ProjectsDir = t.TempDir()
	t.Cleanup(func() { config.ProjectsDir = was })
	u, _ := redesignUI(t)
	p, _ := groove.RandomGroove(rand.New(rand.NewPCG(seed, 5)))
	p.BPM = 270 // to render less; still within 10% of a valid tempo
	u.replaceProject(p, "")
	u.jam.every = 1000
	u.history.recent = nil
	return u
}

// saveGroove writes a made-up project in the current one's style.
func saveGroove(t *testing.T, u *UI, dir, name string, bpm float64, seed uint64) string {
	t.Helper()
	style, _ := groove.StyleNamed(u.session.Project.Style)
	q := groove.NewGrooveInStyle(style, rand.New(rand.NewPCG(seed, 9)))
	q.BPM = bpm
	path := filepath.Join(dir, name+".gruvbox3")
	if err := groove.Save(path, q); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMixNowMovesToASavedGrooveAndUndoesInOne(t *testing.T) {
	u := mixUI(t, 1)
	path := saveGroove(t, u, config.ProjectsDir, "mine", 284, 2)
	if err := os.WriteFile(filepath.Join(config.ProjectsDir, "broken.gruvbox3"), []byte("{no"), 0o644); err != nil {
		t.Fatal(err)
	}
	u.mix.from = mixSaved
	before, from := u.session.Project.Clone(), u.session.Project.BPM
	u.setJam(true)
	u.togglePlay()
	playBars(u, 1, nil)
	test.Tap(u.mix.nowButton)
	target, last := 284., from
	started := -1.
	playBars(u, 26, func() {
		if u.mix.run != nil && started < 0 {
			started = u.mix.start
		}
		bpm := u.heard().BPM
		if bpm < last-1e-9 || bpm-last > .5 {
			t.Fatalf("the tempo jumped from %.2f to %.2f", last, bpm)
		}
		last = bpm
	})
	if started < 0 || math.Mod(started, 4) != 0 {
		t.Fatalf("started at bar %.2f", started)
	}
	if u.mix.run != nil || last != target || u.session.Project.BPM != target {
		t.Fatalf("still mixing: %v, at %.2f BPM, not %.2f", u.mix.run != nil, last, target)
	}
	if u.session.Mix == nil || u.session.Mix.Source.ID != path || !strings.HasPrefix(u.jam.indicator.Text, "mine") {
		t.Fatalf("the line above the tabs says %q", u.jam.indicator.Text)
	}
	if u.mix.buttons.Visible() {
		t.Fatal("offered to keep a groove that is already saved")
	}
	if !u.hasTheme() || !u.regenerated || len(u.history.recent) != 2 {
		t.Fatal("no theme, no overwrite warning or no history", u.hasTheme(), u.regenerated, len(u.history.recent))
	}
	u.undo()
	if !reflect.DeepEqual(u.session.Project, before) {
		t.Fatal("one undo did not take the mix back")
	}
	if u.session.Mix != nil || u.heard().BPM != from {
		t.Fatal("the mix is still marked")
	}
	u.redo()
	if u.session.Mix == nil || u.session.Project.BPM != target {
		t.Fatal("redo did not bring it back")
	}
}

func TestMixMarksNewGroovesUntilSaved(t *testing.T) {
	u := mixUI(t, 3)
	u.mix.from = mixNew
	u.togglePlay() // Mix now works with Jam off
	test.Tap(u.mix.nowButton)
	playBars(u, 24, nil)
	if u.session.Mix == nil || !strings.HasPrefix(u.jam.indicator.Text, "NEW · "+u.session.Project.Style) || !u.mix.buttons.Visible() {
		t.Fatalf("not marked: %q", u.jam.indicator.Text)
	}
	if u.mix.next != 0 || u.session.Theme != nil {
		t.Fatal("Mix now with Jam off started something else")
	}
	test.Tap(u.mix.keep)
	if u.mix.keep.Text != "★ Kept" || !u.isFavourite(u.session.Mix.Source.ID) {
		t.Fatal("not kept")
	}
	test.Tap(u.mix.keep)
	if u.isFavourite(u.session.Mix.Source.ID) {
		t.Fatal("still kept")
	}
	u.writeProject(filepath.Join(config.ProjectsDir, "found it.gruvbox3"))
	if !strings.HasPrefix(u.jam.indicator.Text, "found it") || u.mix.buttons.Visible() {
		t.Fatalf("still marked new after saving: %q", u.jam.indicator.Text)
	}
	u.randomiseGroove()
	if u.session.Mix != nil {
		t.Fatal("a randomised groove is still marked as the mix's")
	}
}

func TestMixesComeOnTimeAndTakeTurns(t *testing.T) {
	u := mixUI(t, 5)
	// New grooves are slower where they can be, as styles are, so the second
	// file is near the one made after the first.
	saveGroove(t, u, config.ProjectsDir, "one", 244, 6)
	saveGroove(t, u, config.ProjectsDir, "two", 225, 7)
	u.mix.from, u.mix.every = mixBoth, 64
	u.jam.every = 4
	u.setJam(true)
	u.togglePlay()
	starts, kinds := []float64{}, []bool{}
	var run *groove.Mix
	tries := 0
	playBars(u, 64*5, func() { // fewer in the end, as the tempo falls
		if len(starts) == 4 {
			return
		}
		if u.mix.run != run {
			if run = u.mix.run; run != nil {
				starts, kinds = append(starts, u.mix.start), append(kinds, run.Source.New)
				tries = u.jam.tries
			}
		}
		if run != nil && u.jam.tries != tries {
			t.Fatal("Jam made a change of its own during a mix")
		}
	})
	if !reflect.DeepEqual(starts, []float64{64, 128, 192, 256}) || !reflect.DeepEqual(kinds, []bool{false, true, false, true}) {
		t.Fatal(starts, kinds)
	}
}

func TestMixWithNothingSavedThatFits(t *testing.T) {
	u := mixUI(t, 8)
	u.mix.from = mixSaved
	u.togglePlay()
	test.Tap(u.mix.nowButton)
	playBars(u, 8, nil)
	if u.mix.run != nil || u.mix.now || !strings.Contains(u.status.Text, "nothing saved fits") {
		t.Fatalf("%q", u.status.Text)
	}
}

func TestInterruptedMixes(t *testing.T) {
	begin := func(t *testing.T) *UI {
		u := mixUI(t, 11)
		u.mix.from = mixNew
		u.setJam(true)
		u.togglePlay()
		test.Tap(u.mix.nowButton)
		playBars(u, 12, nil)
		if u.mix.run == nil || u.mix.run.Done() {
			t.Fatal("no mix under way")
		}
		return u
	}
	finished := func(t *testing.T, u *UI, slot int) {
		t.Helper()
		mix := u.session.Mix
		if u.mix.run != nil || mix == nil || !mix.Done() || mix.Slot != slot {
			t.Fatal("the mix was not finished")
		}
		if err := u.session.Project.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("stop", func(t *testing.T) {
		u := begin(t)
		u.togglePlay()
		finished(t, u, 0)
	})
	t.Run("pad", func(t *testing.T) {
		u := begin(t)
		u.selectPattern(3)
		finished(t, u, 0)
		if u.session.Project.Pattern != 3 || !groove.PatternEmpty(u.session.Project, 3) {
			t.Fatal("the mix went to another pad")
		}
	})
	t.Run("undo", func(t *testing.T) {
		u := begin(t)
		u.undo()
		if u.mix.run != nil || u.session.Mix != nil {
			t.Fatal("undo did not stop the mix")
		}
		playBars(u, 20, nil)
		if u.session.Mix != nil {
			t.Fatal("the mix went on")
		}
	})
	t.Run("own edit", func(t *testing.T) {
		u := begin(t)
		run := u.mix.run
		u.edit("Tempo", func(p *groove.Project) error { p.BPM = 101; return nil })
		if u.heard().BPM != 101 {
			t.Fatal("the mix fought over the tempo")
		}
		u.undo()
		if u.mix.run != run {
			t.Fatal("undoing an edit of one's own stopped the mix")
		}
		playBars(u, 14, nil)
		finished(t, u, 0)
	})
	t.Run("new project", func(t *testing.T) {
		u := begin(t)
		u.replaceProject(groove.NewProject(), "")
		if u.mix.run != nil || u.session.Mix != nil || u.heard().BPM != u.session.Project.BPM {
			t.Fatal("the mix outlived its project")
		}
	})
}

func TestMixSettingsAreRemembered(t *testing.T) {
	u := mixUI(t, 13)
	u.mix.from, u.mix.every, u.mix.any = mixBoth, 128, true
	u.saveJamSettings()
	u.mix.from, u.mix.every, u.mix.any = mixOff, 64, false
	u.loadJamSettings()
	if u.mix.from != mixBoth || u.mix.every != 128 || !u.mix.any {
		t.Fatal(u.mix.from, u.mix.every, u.mix.any)
	}
}

func TestMixLibraryReadsOnlyWhatChanged(t *testing.T) {
	u := mixUI(t, 15)
	near := saveGroove(t, u, config.ProjectsDir, "near", 270, 16)
	sub := filepath.Join(config.ProjectsDir, "older")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	saveGroove(t, u, sub, "hidden", 270, 17)
	far := saveGroove(t, u, t.TempDir(), "far", 270, 18)
	u.rememberFile("projects", far)
	u.rememberFile("projects", filepath.Join(t.TempDir(), "gone.gruvbox3"))
	// Saved on an empty pattern: the first one with notes is taken.
	p := u.session.Project.Clone()
	if err := groove.SelectPattern(&p, 7); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(config.ProjectsDir, "empty.gruvbox3")
	if err := groove.Save(empty, p); err != nil {
		t.Fatal(err)
	}
	names := func() (list []string) {
		u.readMixLibrary()
		for _, s := range u.mix.library.sources() {
			if len(s.Groove.Parts) == 0 {
				t.Fatal("an empty groove")
			}
			list = append(list, s.ID)
		}
		return
	}
	got := names()
	for _, path := range []string{near, far, empty} {
		if !strings.Contains(strings.Join(got, "\n"), path) {
			t.Fatalf("%s is missing", filepath.Base(path))
		}
	}
	if len(got) != 3 {
		t.Fatalf("%d sources", len(got))
	}
	// An unchanged file keeps the groove read before: its ID is made at reading.
	id := u.mix.library.near[near].source.Groove.ID
	names()
	if u.mix.library.near[near].source.Groove.ID != id {
		t.Fatal("read an unchanged file again")
	}
	if err := os.Chtimes(near, time.Time{}, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	names()
	if u.mix.library.near[near].source.Groove.ID == id {
		t.Fatal("did not read a changed file again")
	}
}
