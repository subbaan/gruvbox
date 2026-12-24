package desktop

import (
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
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
	const target = 284.
	started := -1.
	playBars(u, 26, func() {
		if u.mix.run != nil && started < 0 {
			started = u.mix.start
		}
		if bpm := u.heard().BPM; u.mix.run != nil && bpm != from {
			t.Fatalf("the tempo moved to %.2f during the mix", bpm)
		}
	})
	if started < 0 || math.Mod(started, 4) != 0 {
		t.Fatalf("started at bar %.2f", started)
	}
	if u.mix.run != nil || u.heard().BPM > from+1 || u.session.Project.BPM != target {
		t.Fatalf("still mixing: %v, at %.2f BPM", u.mix.run != nil, u.heard().BPM)
	}
	if u.session.Mix == nil || u.session.Mix.Source.ID != path || !strings.HasPrefix(u.jam.indicator.Text, "mine") {
		t.Fatalf("the line above the tabs says %q", u.jam.indicator.Text)
	}
	if !u.hasTheme() || !u.regenerated || len(u.history.recent) != 2 {
		t.Fatal("no theme, no overwrite warning or no history", u.hasTheme(), u.regenerated, len(u.history.recent))
	}
	playing := u.heard().BPM
	u.undo()
	if !reflect.DeepEqual(u.session.Project, before) {
		t.Fatal("one undo did not take the mix back")
	}
	if u.session.Mix != nil || u.heard().BPM != playing {
		t.Fatalf("the mix is still marked, or the tempo jumped from %.1f to %.1f", playing, u.heard().BPM)
	}
	u.redo()
	if u.session.Mix == nil || u.session.Project.BPM != target || u.heard().BPM != playing {
		t.Fatal("redo did not bring it back")
	}
}

// After a mix the tempo creeps to the groove's own: half a BPM at a time, on
// the downbeat of every eighth bar.
func TestTempoCreepsAfterAMix(t *testing.T) {
	u := mixUI(t, 1)
	saveGroove(t, u, config.ProjectsDir, "mine", 272, 2)
	u.mix.from = mixSaved
	u.togglePlay()
	test.Tap(u.mix.nowButton)
	last, steps := 270., []float64{}
	watch := func() {
		if bpm := u.heard().BPM; bpm != last {
			steps, last = append(steps, bpm), bpm
			if bar := u.player.BarClock() + jamLead; math.Mod(bar, creepBars) > .2 {
				t.Fatalf("the tempo moved at bar %.2f", bar)
			}
			if u.bpm.Text != strconv.FormatFloat(math.RoundToEven(bpm), 'f', 0, 64) {
				t.Fatalf("playing at %.1f, but the box says %s", bpm, u.bpm.Text)
			}
		}
	}
	playBars(u, 40, watch)
	if u.session.Mix == nil || !reflect.DeepEqual(steps, []float64{270.5, 271, 271.5}) && !reflect.DeepEqual(steps, []float64{270.5, 271}) {
		t.Fatal("steps", steps)
	}
	u.togglePlay() // a stop lets it go
	if u.heard().BPM != 272 || u.bpm.Text != "272" {
		t.Fatalf("stopped at %.1f, box %s", u.heard().BPM, u.bpm.Text)
	}
}

func TestTypingATempoTakesOver(t *testing.T) {
	u := mixUI(t, 1)
	saveGroove(t, u, config.ProjectsDir, "mine", 290, 2)
	u.mix.from = mixSaved
	u.togglePlay()
	test.Tap(u.mix.nowButton)
	playBars(u, 24, nil)
	if u.mix.run != nil || u.session.Project.BPM != 290 || u.heard().BPM > 271 {
		t.Fatal("no mix to take over from", u.heard().BPM)
	}
	u.bpm.SetText("290") // the groove's own, but now
	u.bpm.OnSubmitted("")
	if u.heard().BPM != 290 {
		t.Fatalf("still at %.1f", u.heard().BPM)
	}
}

func TestMixMarksNewGroovesUntilSaved(t *testing.T) {
	u := mixUI(t, 3)
	u.mix.from = mixNew
	u.togglePlay() // Mix now works with Jam off
	test.Tap(u.mix.nowButton)
	playBars(u, 24, nil)
	if u.session.Mix == nil || !strings.HasPrefix(u.jam.indicator.Text, "NEW · "+u.session.Project.Style) {
		t.Fatalf("not marked: %q", u.jam.indicator.Text)
	}
	if u.mix.next != 0 || u.session.Theme != nil {
		t.Fatal("Mix now with Jam off started something else")
	}
	test.Tap(u.mix.keep)
	if u.mix.keep.Text != "★ Kept" || len(u.history.favourites) != 1 {
		t.Fatal("not kept")
	}
	test.Tap(u.mix.keep) // once more does no harm
	if len(u.history.favourites) != 1 || !strings.HasPrefix(u.status.Text, "Already in") {
		t.Fatalf("a second click: %d favourites, status %q", len(u.history.favourites), u.status.Text)
	}
	u.writeProject(filepath.Join(config.ProjectsDir, "found it.gruvbox3"))
	if !strings.HasPrefix(u.jam.indicator.Text, "found it") {
		t.Fatalf("still marked new after saving: %q", u.jam.indicator.Text)
	}
	u.randomiseGroove()
	if u.session.Mix != nil {
		t.Fatal("a randomised groove is still marked as the mix's")
	}
}

// TestKeepStaysPut is for a report that Keep and Save as came and went.
func TestKeepStaysPut(t *testing.T) {
	u := mixUI(t, 5)
	saveGroove(t, u, config.ProjectsDir, "one", 268, 6)
	saveGroove(t, u, config.ProjectsDir, "two", 272, 7)
	at := func(o fyne.CanvasObject) fyne.Position {
		return fyne.CurrentApp().Driver().AbsolutePositionForObject(o)
	}
	keep, live := at(u.mix.keep), at(u.dj.button)
	check := func(when string) {
		t.Helper()
		if now := at(u.mix.keep); now != keep || !u.mix.keep.Visible() || u.mix.keep.Disabled() || u.mix.keep.Size().Width < 50 {
			t.Fatalf("%s: Keep is at %v and %v wide, not at %v", when, now, u.mix.keep.Size().Width, keep)
		}
		if now := at(u.dj.button); now != live {
			t.Fatalf("%s: Live mix is at %v, not at %v", when, now, live)
		}
		if text := at(u.jam.indicator); text.X < keep.X+u.mix.keep.Size().Width {
			t.Fatalf("%s: the text starts under Keep", when)
		}
	}
	check("stopped")
	u.mix.from, u.mix.every, u.jam.every = mixBoth, 32, 4
	u.setJam(true)
	u.togglePlay()
	kinds, pages := map[bool]bool{}, map[int]bool{}
	playBars(u, 130, func() {
		check("playing")
		if m := u.session.Mix; m != nil {
			kinds[m.Source.New] = true
		}
		n := 0
		for _, b := range u.pageButtons {
			if b.Visible() {
				n++
			}
		}
		pages[n] = true
	})
	if len(kinds) != 2 || len(pages) < 2 {
		t.Fatalf("saved and new grooves: %v, numbers of step pages: %v", kinds, pages)
	}
	for _, width := range []float32{1320, 1000, 800, 640} {
		u.window.Resize(fyne.NewSize(width, 780))
		check("resized")
		u.showHistory()
		check("history open")
		u.activeDrawer.Close()
		check("history closed")
	}
}

func TestKeepIsForTheGrooveYouHear(t *testing.T) {
	u := mixUI(t, 3)
	before := u.grooveName()
	u.mix.from = mixNew
	u.togglePlay()
	test.Tap(u.mix.nowButton)
	for u.mix.run == nil {
		playBars(u, .25, nil)
	}
	run := u.mix.run
	playBars(u, 3, nil)
	if !strings.HasPrefix(u.jam.indicator.Text, before) {
		t.Fatalf("while %q plays, the line says %q", before, u.jam.indicator.Text)
	}
	test.Tap(u.mix.keep)
	if got := u.history.favourites; len(got) != 1 || got[0].ID == run.Source.ID || got[0].ID != u.history.recent[len(u.history.recent)-1].ID {
		t.Fatal("did not keep the old groove", len(got))
	}
	// Saving now must not make the new one count as saved.
	u.writeProject(filepath.Join(config.ProjectsDir, "early.gruvbox3"))
	if u.mix.keep.Text != "★ Kept" {
		t.Fatalf("says %q", u.mix.keep.Text)
	}
	playBars(u, 7, nil)
	if u.mix.run == nil || u.mix.keep.Text != "☆ Keep" || !strings.HasPrefix(u.jam.indicator.Text, "NEW") {
		t.Fatalf("after the change of bass: %q, %q", u.mix.keep.Text, u.jam.indicator.Text)
	}
	test.Tap(u.mix.keep)
	if got := u.history.favourites; len(got) != 2 || got[1].ID != run.Source.ID {
		t.Fatal("did not keep the new groove", len(got))
	}
	for u.mix.run != nil {
		playBars(u, 1, nil)
	}
	if u.mix.keep.Text != "★ Kept" {
		t.Fatalf("after the mix it says %q", u.mix.keep.Text)
	}
}

// TestKeepTakesWhatJamHasDone is the user's choice (alpha.86): the groove as it
// is heard, not as it came in.
func TestKeepTakesWhatJamHasDone(t *testing.T) {
	u := mixUI(t, 3)
	u.mix.from = mixNew
	u.togglePlay()
	test.Tap(u.mix.nowButton)
	for u.session.Mix == nil || u.mix.run != nil {
		playBars(u, 1, nil)
	}
	name := strings.TrimPrefix(u.mixName(u.session.Mix), "NEW · ")
	u.jam.every, u.jam.state.Amount = 4, groove.JamWild
	u.auto.faders = true
	u.setJam(true)
	for n := 1; n <= 2; n++ {
		for tries := u.jam.tries; u.jam.tries < tries+2; {
			playBars(u, 1, nil)
		}
		if u.mix.keep.Text != "☆ Keep" {
			t.Fatalf("changed by Jam, but it says %q", u.mix.keep.Text)
		}
		test.Tap(u.mix.keep)
		if len(u.history.favourites) != n || u.mix.keep.Text != "★ Kept" {
			t.Fatalf("%d favourites, says %q", len(u.history.favourites), u.mix.keep.Text)
		}
		kept, now := u.history.favourites[n-1], groove.CaptureGroove(u.heard(), "")
		if !reflect.DeepEqual(kept.Parts, now.Parts) || kept.BPM != u.tempo() {
			t.Fatal("not what is heard")
		}
		if reflect.DeepEqual(kept.Parts, u.session.Mix.Source.Groove.Parts) {
			t.Fatal("kept as it came in")
		}
		if kept.Label != name+" · jammed" {
			t.Fatalf("called %q", kept.Label)
		}
	}
	// None of it may be mixed into the groove it came from.
	u.mix.from, u.mix.library.ready = mixSaved, false
	u.mix.plan = nil
	u.readMixLibrary()
	u.findMix()
	if u.mix.plan != nil || len(u.mix.library.favourites) != 2 || !strings.Contains(u.status.Text, "nothing saved fits") {
		t.Fatalf("plan %+v, %d favourites, status %q", u.mix.plan, len(u.mix.library.favourites), u.status.Text)
	}
}

func TestKeepLeavesFavouritesAlone(t *testing.T) {
	u := mixUI(t, 3)
	other := u.session.Project.Clone()
	other.BPM = 268
	if err := groove.SaveFavourites(u.favouritesPath(), []groove.GrooveSnapshot{groove.CaptureGroove(other, "loved")}); err != nil {
		t.Fatal(err)
	}
	u.mix.from = mixSaved
	u.togglePlay()
	test.Tap(u.mix.nowButton)
	playBars(u, 24, nil)
	if m := u.session.Mix; m == nil || m.Source.New || u.mix.keep.Text != "★ Kept" {
		t.Fatalf("mixed to %+v, says %q", m, u.mix.keep.Text)
	}
	test.Tap(u.mix.keep)
	if list, err := groove.LoadFavourites(u.favouritesPath()); err != nil || len(list) != 1 {
		t.Fatalf("%d favourites, %v", len(list), err)
	}
}

func TestMixDoesNotPickTheGrooveJustKept(t *testing.T) {
	for seed := range uint64(4) {
		u := mixUI(t, seed+1)
		u.mix.from = mixBoth
		u.togglePlay()
		test.Tap(u.mix.keep)
		kept := u.mix.kept.ID
		test.Tap(u.mix.nowButton)
		for n := 0; n < 40 && (u.session.Mix == nil || u.mix.run != nil); n++ {
			playBars(u, 1, nil)
		}
		if m := u.session.Mix; m == nil || m.Source.ID == kept {
			t.Fatalf("mixed into itself: %+v", m)
		}
		if !slices.Contains(u.mix.recent, kept) {
			t.Fatal("may come straight back")
		}
	}
}

func TestKeepWithoutAMix(t *testing.T) {
	u := mixUI(t, 4)
	u.showHistory()
	for i := range 2 {
		if u.mix.keep.Text != "☆ Keep" {
			t.Fatalf("says %q before click %d", u.mix.keep.Text, i)
		}
		test.Tap(u.mix.keep)
		test.Tap(u.mix.keep)
		if len(u.history.favourites) != i+1 || u.mix.keep.Text != "★ Kept" {
			t.Fatalf("%d favourites, says %q", len(u.history.favourites), u.mix.keep.Text)
		}
		u.edit("Tempo", func(p *groove.Project) error { p.BPM -= 3; return nil }) // it can be kept again
	}
	if a, b := u.history.favourites[0].BPM, u.history.favourites[1].BPM; a-b != 3 {
		t.Fatal("not as it sounds now", a, b)
	}
	test.Tap(u.mix.keep)
	u.replaceProject(u.session.Project, "")
	if u.mix.keep.Text != "☆ Keep" {
		t.Fatal("another project counts as kept")
	}
}

func TestMixesComeOnTimeAndTakeTurns(t *testing.T) {
	u := mixUI(t, 5)
	saveGroove(t, u, config.ProjectsDir, "one", 250, 6)
	saveGroove(t, u, config.ProjectsDir, "two", 246, 7)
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

// mixIn makes every mix of a style.
func mixIn(t *testing.T, u *UI, style groove.MixStyle) {
	t.Helper()
	was := pickMixStyle
	pickMixStyle = func(*rand.Rand, groove.Project, groove.MixSource, []groove.MixStyle) groove.MixStyle { return style }
	t.Cleanup(func() { pickMixStyle = was })
	u.mix.vary = true
}

func TestInterruptedMixes(t *testing.T) {
	for style, name := range groove.MixStyleNames {
		t.Run(name, func(t *testing.T) { interruptMixes(t, groove.MixStyle(style)) })
	}
}

func interruptMixes(t *testing.T, style groove.MixStyle) {
	begin := func(t *testing.T) *UI {
		u := mixUI(t, 11)
		mixIn(t, u, style)
		u.mix.from = mixNew
		u.setJam(true)
		u.togglePlay()
		test.Tap(u.mix.nowButton)
		for bars := 0; u.mix.run == nil && bars < 100; bars++ {
			playBars(u, .25, nil)
		}
		if u.mix.run == nil || u.mix.run.Style != style {
			t.Fatal("no mix under way")
		}
		// Into the touch, if there is one, or else near the middle.
		at := u.mix.start + 6.5
		if u.mix.touch != nil {
			at = u.mix.touch.End - .12
		}
		for u.player.BarClock() < at {
			playBars(u, 1./32, nil)
		}
		if u.mix.run == nil || u.mix.run.Done() || (u.mix.touch != nil) != u.mix.sent {
			t.Fatal("the mix is over, or its touch was not sent")
		}
		return u
	}
	finished := func(t *testing.T, u *UI, slot int) {
		t.Helper()
		mix := u.session.Mix
		if u.mix.run != nil || mix == nil || !mix.Done() || mix.Slot != slot {
			t.Fatal("the mix was not finished")
		}
		if u.mix.touch != nil || u.mix.sent {
			t.Fatal("its touch goes on")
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
		if u.mix.run != nil || u.session.Mix != nil || u.mix.touch != nil {
			t.Fatal("undo did not stop the mix")
		}
		// No part may stay as the mix's faders left it.
		p := u.session.Project
		hat := slices.IndexFunc(p.Tracks, func(t groove.Track) bool {
			return t.Kind == groove.ClosedHat && !t.Mute && !groove.PatternEmpty(groove.Project{Tracks: []groove.Track{t}}, p.Pattern)
		})
		if hat < 0 {
			t.Fatal("no hat to listen to")
		}
		id, level := p.Tracks[hat].ID, func(u *UI) (peak float32) {
			u.edit("Solo", func(p *groove.Project) error { p.Track(p.Tracks[hat].ID).Solo = true; return nil })
			playBars(u, 2, nil)
			block := make([]float32, groove.SampleRate*2)
			u.player.Render(block)
			return slices.Max(block)
		}
		fresh := mixUI(t, 11)
		fresh.togglePlay()
		playBars(fresh, 12, nil)
		if got, want := level(u), level(fresh); got < want*.7 {
			t.Fatalf("%s came back at %.4f, not %.4f", id, got, want)
		}
		u.undo()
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

// peakOf is the loudest sample over the next bars.
func peakOf(u *UI, bars int) (peak float32) {
	block := make([]float32, 512)
	for end := u.player.BarClock() + float64(bars); u.player.BarClock() < end; {
		u.player.Render(block)
		u.autoTick()
		u.jamTick()
		peak = max(peak, slices.Max(block))
	}
	return
}

// Tracks that another pad needs stay in the project, and must be heard there.
func TestOtherPadsSoundTheSameAfterAMix(t *testing.T) {
	begin := func() *UI {
		u := mixUI(t, 11)
		p := u.session.Project.Clone()
		for i := range p.Tracks {
			p.Tracks[i].Mute = p.Tracks[i].Kind != groove.ClosedHat
			steps := p.Tracks[i].Patterns[0].Steps
			for n := range steps {
				steps[n].Active = steps[n].Active || p.Tracks[i].Kind == groove.ClosedHat
			}
			p.Tracks[i].Patterns[5] = groove.Pattern{Steps: slices.Clone(steps), Resolution: p.Tracks[i].Patterns[0].Resolution}
		}
		u.replaceProject(p, "")
		u.mix.from = mixNew
		u.togglePlay()
		return u
	}
	u, fresh := begin(), begin()
	test.Tap(u.mix.nowButton)
	playBars(u, 24, nil)
	if u.mix.run != nil || u.session.Mix == nil {
		t.Fatal("no mix, or not finished")
	}
	for _, u := range []*UI{u, fresh} {
		u.edit("Solo", func(p *groove.Project) error {
			for i := range p.Tracks {
				p.Tracks[i].Mute = p.Tracks[i].Kind != groove.ClosedHat
			}
			return nil
		})
		u.selectPattern(5)
		playBars(u, 2, nil)
	}
	if got, want := peakOf(u, 2), peakOf(fresh, 2); want == 0 || got < want*.7 {
		t.Fatalf("the other pad plays at %.4f, not %.4f", got, want)
	}
}

// A mix that cannot make its next change yet must not fade on without it.
func TestAMixWaitsWithItsFaders(t *testing.T) {
	u := mixUI(t, 11)
	only := func(p *groove.Project, kinds ...groove.Kind) {
		for i := range p.Tracks {
			p.Tracks[i].Mute = !slices.Contains(kinds, p.Tracks[i].Kind) || p.Tracks[i].Role == "second"
		}
	}
	// Until the bass changes, the old lead is all there is to hear.
	style, _ := groove.StyleNamed(u.session.Project.Style)
	next := groove.NewGrooveInStyle(style, rand.New(rand.NewPCG(4, 9)))
	next.BPM = 270
	only(&next, groove.Acid, groove.Kick)
	if err := groove.Save(filepath.Join(config.ProjectsDir, "bare.gruvbox3"), next); err != nil {
		t.Fatal(err)
	}
	u.edit("Mute", func(p *groove.Project) error { only(p, groove.Acid); return nil })
	u.mix.from = mixSaved
	u.togglePlay()
	test.Tap(u.mix.nowButton)
	playBars(u, 6, nil)
	if u.mix.run == nil {
		t.Fatal("no mix")
	}
	start := u.mix.start
	for u.player.BarClock() < start+6 {
		playBars(u, .125, nil)
	}
	before := peakOf(u, 1)
	u.liveSlider = u.swing // a drag that goes on past the change of bass
	playBars(u, 8, nil)
	if during := peakOf(u, 2); during < before*.6 {
		t.Fatalf("it faded to %.4f from %.4f while waiting", during, before)
	}
	if u.mix.run == nil || u.mix.run.NextBar() != 8 {
		t.Fatal("it did not wait")
	}
	u.liveSlider = nil
	playBars(u, 14, nil)
	if u.mix.run != nil || u.session.Mix == nil || !u.session.Mix.Done() {
		t.Fatal("it did not finish afterwards")
	}
}

func TestMixSettingsAreRemembered(t *testing.T) {
	u := mixUI(t, 13)
	if u.mix.vary {
		t.Fatal("varied mixes should be off to begin with")
	}
	u.mix.from, u.mix.every, u.mix.any = mixBoth, 128, true
	u.mix.ways.SetSelected("varied")
	u.mix.from, u.mix.every, u.mix.any = mixBoth, 128, true
	u.saveJamSettings()
	u.mix.from, u.mix.every, u.mix.any, u.mix.vary = mixOff, 64, false, false
	u.loadJamSettings()
	if u.mix.from != mixBoth || u.mix.every != 128 || !u.mix.any || !u.mix.vary {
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
