package desktop

import (
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	fynetheme "fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/theme"
)

func helpKey(name fyne.KeyName) *fyne.KeyEvent { return &fyne.KeyEvent{Name: name} }

func helpTexts(h *helpWindow) string {
	var b strings.Builder
	walkObjects(h.body, func(o fyne.CanvasObject) {
		if l, ok := o.(*widget.Label); ok {
			b.WriteString(l.Text + "\n")
		}
	})
	return b.String()
}

func TestF1OpensAndClosesHelp(t *testing.T) {
	u, _ := redesignUI(t)
	for _, c := range []struct {
		tab  int
		page string
	}{{0, "Start here"}, {1, "Piano roll"}, {2, "Song"}, {3, "Mixer"}, {4, "Perform"}, {5, "Sampler"}} {
		u.editorTabs.SelectIndex(c.tab)
		u.key(fyne.KeyF1)
		if u.help == nil || u.panels[helpTitle] == nil {
			t.Fatalf("F1 did not open the help on tab %d", c.tab)
		}
		if got := u.help.pages[u.help.shown].title; got != c.page {
			t.Errorf("tab %d opened the page %q, not %q", c.tab, got, c.page)
		}
		// From the search field, which has the keyboard in that window.
		u.help.search.TypedKey(helpKey(fyne.KeyF1))
		if u.help != nil || u.panels[helpTitle] != nil {
			t.Fatal("F1 did not close the help")
		}
	}
	u.openHelp("Song")
	u.key(fyne.KeyF1)
	if u.help != nil {
		t.Fatal("F1 in the main window did not close the help")
	}
}

func TestF1WorksOverACardAndInAField(t *testing.T) {
	u, _ := redesignUI(t)
	u.showAbout()
	u.key(fyne.KeyF1)
	if u.help == nil || u.modals[aboutTitle] == nil {
		t.Fatal("F1 over a card should open the help and leave the card")
	}
	u.key(fyne.KeyF1)
	u.modals[aboutTitle].Close()
	u.bpm.TypedKey(helpKey(fyne.KeyF1))
	if u.help == nil {
		t.Fatal("F1 in the BPM field did not open the help")
	}
}

func TestHelpSearch(t *testing.T) {
	u, _ := redesignUI(t)
	u.openHelp("Start here")
	h := u.help
	h.search.SetText("endless mix")
	if got := helpTexts(h); !strings.Contains(got, "Scroll down to the Mix row") || strings.Contains(got, "Tape stop") {
		t.Fatalf("searching for the endless mix found:\n%s", got)
	}
	h.search.SetText("CTRL+G")
	if !strings.Contains(helpTexts(h), "Grow the pattern into a whole track") {
		t.Fatal("a key was not found")
	}
	h.search.SetText("zzz")
	if !strings.Contains(helpTexts(h), "Nothing found") {
		t.Fatal("an empty result says nothing")
	}
	h.search.TypedKey(helpKey(fyne.KeyEscape))
	if u.help == nil || h.search.Text != "" || !strings.Contains(helpTexts(h), "First steps") {
		t.Fatal("Escape should first clear the search and show the page again")
	}
	h.search.SetText("mute")
	h.open("Mixer")
	if h.search.Text != "" || !strings.Contains(helpTexts(h), "Loudness") {
		t.Fatal("choosing a page should end the search")
	}
	h.search.TypedKey(helpKey(fyne.KeyEscape))
	if u.help != nil {
		t.Fatal("Escape did not close the help")
	}
}

// Every key the app listens to must be in the help. The names come from the
// source, so a new shortcut fails here until it is written down.
func TestHelpListsEveryShortcut(t *testing.T) {
	var names []string
	pages := helpPages()
	for _, topic := range pages[len(pages)-1].topics {
		for _, row := range topic.rows {
			names = append(names, row.name+" "+row.text)
		}
	}
	listed := " " + strings.Join(names, " ") + " "
	source, err := os.ReadFile("ui.go")
	if err != nil {
		t.Fatal(err)
	}
	symbols := map[string]string{"Left": "←", "Right": "→", "Up": "↑", "Down": "↓", "Return": "Enter", "Escape": "Esc", "Comma": ",", "Period": ".", "LeftBracket": "[", "RightBracket": "]"}
	name := func(key string) string {
		if s, ok := symbols[key]; ok {
			return s
		}
		return key
	}
	combined := regexp.MustCompile(`CustomShortcut\{KeyName: fyne\.Key(\w+), Modifier: ([^}]+)\}, func`)
	found := 0
	for _, m := range combined.FindAllStringSubmatch(string(source), -1) {
		if m[1] == "Name" { // Alt+1 to 8, made in a loop
			continue
		}
		keys := "Ctrl+"
		if strings.Contains(m[2], "Alt") {
			keys += "Alt+"
		}
		if strings.Contains(m[2], "Shift") {
			keys += "Shift+"
		}
		keys += name(m[1])
		if keys == "Ctrl+Shift+V" {
			keys = "Ctrl+Shift+C  V"
		}
		if found++; !strings.Contains(listed, " "+keys) {
			t.Errorf("%s is not in the help", keys)
		}
	}
	body := string(source)
	body = body[strings.Index(body, "func (u *UI) key("):]
	body = body[:strings.Index(body, "\n}\n")]
	for _, line := range regexp.MustCompile(`case (fyne\.Key.*):`).FindAllStringSubmatch(body, -1) {
		for _, m := range regexp.MustCompile(`fyne\.Key(\w+)`).FindAllStringSubmatch(line[1], -1) {
			key := name(m[1])
			if regexp.MustCompile(`^[1-8]$`).MatchString(key) {
				key = "1–8"
			}
			if found++; !strings.Contains(listed, " "+key+" ") {
				t.Errorf("%s is not in the help", key)
			}
		}
	}
	for _, item := range conductorKeys {
		if !strings.Contains(listed, " "+string(item.key)+" "+string(item.cue)+" ") {
			t.Errorf("%s (%s) is not in the help", item.key, item.cue)
		}
	}
	u, _ := redesignUI(t)
	for _, pad := range u.surface.fx {
		found++
		if !strings.Contains(listed, " Hold "+string(pad.key)+" ") {
			t.Errorf("Hold FX %s is not in the help", pad.key)
		}
	}
	if found < 50 {
		t.Fatalf("only %d keys were found in the source: has the code moved?", found)
	}
}

// helpButtons finds the ? buttons, also in what scrolls.
func helpButtons(root fyne.CanvasObject) []*widget.Button {
	var found []*widget.Button
	walkObjects(root, func(o fyne.CanvasObject) {
		switch o := o.(type) {
		case *widget.Button:
			if o.Icon != nil && o.Icon.Name() == fynetheme.QuestionIcon().Name() {
				found = append(found, o)
			}
		case *container.Scroll:
			found = append(found, helpButtons(o.Content)...)
		}
	})
	return found
}

// A help popover never outgrows the window; what does not fit scrolls.
func TestHelpPopoversFitTheWindow(t *testing.T) {
	for _, size := range []fyne.Size{{Width: 1320, Height: 780}, {Width: 1320, Height: 600}} {
		u, w := redesignUI(t)
		w.Resize(size)
		var buttons []*widget.Button
		for i := range u.editorTabs.Items {
			u.editorTabs.SelectIndex(i)
			buttons = append(buttons, helpButtons(u.editorTabs.Items[i].Content)...)
		}
		buttons = append(buttons, helpButtons(u.inspector)...)
		checked := 0
		for _, b := range buttons {
			b.OnTapped()
			pop, ok := w.Canvas().Overlays().Top().(*widget.PopUp)
			if !ok {
				t.Fatal("a ? button opened no popover")
			}
			checked++
			top := fyne.CurrentApp().Driver().AbsolutePositionForObject(pop.Content).Y
			if bottom := top + pop.Content.Size().Height; top < 0 || bottom > w.Canvas().Size().Height {
				t.Errorf("a popover runs from %.0f to %.0f in a window %.0f high", top, bottom, w.Canvas().Size().Height)
			}
			pop.Hide()
		}
		if checked < 10 {
			t.Fatalf("only %d popovers were found", checked)
		}
	}
}

// TestHelpScreenshots writes the help window to GRUVBOX_SHOTS, like
// TestScreenshots.
func TestHelpScreenshots(t *testing.T) {
	dir := os.Getenv("GRUVBOX_SHOTS")
	if dir == "" {
		t.Skip("set GRUVBOX_SHOTS to a directory to write UI screenshots")
	}
	u, w := redesignUI(t)
	u.applyScheme(theme.Bundled()["gruvbox-dark"])
	shot := func(w fyne.Window, name string) {
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, w.Canvas().Capture()); err != nil {
			t.Fatal(err)
		}
	}
	u.openHelp("Start here")
	u.help.window.Resize(fyne.NewSize(900, 680))
	shot(u.help.window, "help-start")
	u.help.open("Perform")
	shot(u.help.window, "help-perform")
	u.help.open(allShortcuts)
	shot(u.help.window, "help-keys")
	u.help.search.SetText("mix")
	shot(u.help.window, "help-search")
	u.help.window.Close()
	u.editorTabs.SelectIndex(4)
	u.showHelp(u.mix.nowButton, strings.Repeat("A long explanation that does not fit. ", 120))
	shot(w, "help-popover")
}
