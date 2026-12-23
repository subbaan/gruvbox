package desktop

import (
	"reflect"
	"strings"
	"testing"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/groove"
	"github.com/subbaan/gruvbox/theme"
)

// notesOf lists what each track plays in the selected pattern.
func notesOf(p groove.Project, synths bool) map[string][]groove.Step {
	notes := map[string][]groove.Step{}
	for _, t := range p.Tracks {
		if synth := t.Kind == groove.Acid || t.Kind == groove.Dual || t.Kind == groove.SH101; synth == synths {
			notes[t.ID] = t.Patterns[p.Pattern].Steps
		}
	}
	return notes
}

func TestJamReturnsToItsTheme(t *testing.T) {
	u := autoUI(t)
	start := u.session.Project.Clone()
	u.jam.every, u.jam.state.Amount, u.jam.state.Return = 4, groove.JamWild, 6
	u.setJam(true)
	u.togglePlay()
	actions, announced := []string{}, map[string]bool{}
	last := ""
	for len(actions) < 8 {
		playBars(u, 1, func() {
			if strings.Contains(u.jam.label.Text, " returns") {
				announced["melody"] = true
			} else if strings.Contains(u.jam.label.Text, " return") {
				announced["drums"] = true
			}
		})
		if a := u.session.LastAction; a != last {
			last = a
			actions = append(actions, a)
			switch len(actions) {
			case 7:
				if !strings.HasPrefix(a, "Jam · theme returns") || !reflect.DeepEqual(notesOf(u.session.Project, true), notesOf(start, true)) {
					t.Fatal("the melody did not return", actions)
				}
			case 8:
				if !strings.HasPrefix(a, "Jam · theme drums return") || !reflect.DeepEqual(notesOf(u.session.Project, false), notesOf(start, false)) {
					t.Fatal("the drums did not return", actions)
				}
			}
		}
	}
	if !announced["melody"] || !announced["drums"] {
		t.Fatal("the label did not say what comes next", announced)
	}
	if reflect.DeepEqual(u.session.Project, start) {
		t.Fatal("the sounds went back too")
	}
	// One undo takes back the drums only.
	u.undo()
	if reflect.DeepEqual(notesOf(u.session.Project, false), notesOf(start, false)) || !reflect.DeepEqual(notesOf(u.session.Project, true), notesOf(start, true)) {
		t.Fatal("undo took back more or less than the drums")
	}
}

func TestThemeFollowsYourEditsAndChoices(t *testing.T) {
	u := autoUI(t)
	u.jam.every, u.jam.state.Amount = 1000, groove.JamWild
	u.setJam(true)
	u.togglePlay()
	playBars(u, .5, nil)
	jam := func(n int) {
		for range n {
			u.jamMove(oneMove, 0)
		}
	}
	back := func() {
		u.queueJam(returnNow)
		playBars(u, 1, nil)
		u.queueJam(returnNow) // the drums without waiting
		playBars(u, 1, nil)
	}
	id := u.session.Project.Tracks[0].ID
	start := u.session.Project.Clone()
	jam(8)
	u.edit("Toggle step", func(p *groove.Project) error {
		s := &p.Track(id).Patterns[0].Steps[1]
		s.Active, s.Note, s.Velocity = true, 60, .9
		return nil
	})
	edited := u.session.Project.Track(id).Patterns[0].Steps[1]
	jam(2)
	back()
	want := notesOf(start, true)
	want[id] = append([]groove.Step(nil), want[id]...)
	want[id][1] = edited
	if !reflect.DeepEqual(notesOf(u.session.Project, true), want) || !reflect.DeepEqual(notesOf(u.session.Project, false), notesOf(start, false)) {
		t.Fatal("not the theme with the edited note")
	}
	u.editorTabs.SelectIndex(4)
	test.Tap(u.jam.themeNow)
	u.drawLamps()
	if u.jam.label.Text != "Queued · Return now · next bar" || lampOf(t, u, u.jam.themeNow) != lampCued {
		t.Fatal("Return now does not show that it is queued: ", u.jam.label.Text)
	}
	playBars(u, 1, nil)
	if u.status.Text != "Jam · already on its theme" {
		t.Fatal(u.status.Text)
	}
	// Randomised drums join the theme and its melody stays.
	jam(6)
	u.randomiseParts(groove.DrumParts)
	drums := notesOf(u.session.Project.Clone(), false)
	jam(6)
	back()
	if !reflect.DeepEqual(notesOf(u.session.Project, true), want) || !reflect.DeepEqual(notesOf(u.session.Project, false), drums) {
		t.Fatal("randomised drums did not join the theme")
	}
	// The groove as it is now, on request.
	jam(6)
	u.editorTabs.SelectIndex(4)
	for _, o := range test.LaidOutObjects(u.window.Content()) {
		if b, ok := o.(*widget.Button); ok && b.Text == "Set theme" {
			test.Tap(b)
		}
	}
	chosen := u.session.Project.Clone()
	jam(6)
	back()
	if !reflect.DeepEqual(notesOf(u.session.Project, true), notesOf(chosen, true)) || !reflect.DeepEqual(notesOf(u.session.Project, false), notesOf(chosen, false)) {
		t.Fatal("Set theme was not used")
	}
	// Another pad is another theme.
	u.selectPattern(1)
	playBars(u, 2, nil)
	if u.session.Theme.Slot != 1 {
		t.Fatal("still on the old pad's theme")
	}
	// With Jam off everything returns in one go, and a new project forgets it.
	u.selectPattern(0)
	playBars(u, 2, nil)
	start = u.session.Project.Clone()
	jam(6)
	u.setJam(false)
	u.queueJam(returnNow)
	playBars(u, 1, nil)
	if !strings.HasPrefix(u.session.LastAction, "Jam · whole theme returns") || !reflect.DeepEqual(notesOf(u.session.Project, true), notesOf(start, true)) || !reflect.DeepEqual(notesOf(u.session.Project, false), notesOf(start, false)) {
		t.Fatal("not all back: ", u.session.LastAction)
	}
	u.jam.state.Return = 12
	u.replaceProject(groove.NewProject(), "")
	if u.hasTheme() || u.jam.state.Return != 12 {
		t.Fatal("a new project kept the theme or lost the setting")
	}
	u.togglePlay()
	u.updateJam()
	if !u.jam.themeNow.Disabled() {
		t.Fatal("Return now has nothing to return to")
	}
}

func TestThemeSettingIsRemembered(t *testing.T) {
	u := autoUI(t)
	for _, every := range []int{12, 0} {
		u.jam.state.Return = every
		u.saveJamSettings()
		v := newUI(u.app, u.app.NewWindow("again"), theme.Library{Dir: u.library.Dir})
		v.window.SetContent(v.content())
		if v.jam.state.Return != every {
			t.Fatal(every, v.jam.state.Return)
		}
	}
}
