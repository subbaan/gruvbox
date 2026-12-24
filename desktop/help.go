package desktop

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

const (
	helpTitle             = "Help"
	helpNameWidth float32 = 190
	helpTextWidth float32 = 430
)

// helpWindow is the F1 help: pages on the left, the chosen one on the right,
// and a search over all of them. It can stay open beside the app.
type helpWindow struct {
	window fyne.Window
	pages  []helpSection // helpSections and allShortcuts
	shown  int
	list   []*widget.Button
	search *helpSearch
	body   *fyne.Container
	scroll *container.Scroll
}

// toggleHelp is F1: it opens the help at the page for the tab on show, and
// closes it if it is open.
func (u *UI) toggleHelp() {
	if w := u.panels[helpTitle]; w != nil {
		w.Close()
		return
	}
	u.openHelp(u.helpPage())
}

// helpPage is the title of the page for the editor tab on show. The first
// tab, where the app opens, leads to the beginning.
func (u *UI) helpPage() string {
	if u.editorTabs != nil && u.editorTabs.Selected() != nil {
		for _, s := range helpSections {
			if s.tab != "" && s.tab == u.editorTabs.Selected().Text {
				return s.title
			}
		}
	}
	return helpSections[0].title
}

// openHelp shows the help window at a page.
func (u *UI) openHelp(page string) {
	// The key that holds a pad may be let go in the other window.
	u.releaseEffect()
	u.releaseSampler()
	if u.help != nil {
		u.help.open(page)
		u.showPanel(u.help.window)
		return
	}
	h := &helpWindow{pages: helpPages()}
	h.window, _ = u.panel(helpTitle, fyne.NewSize(900, 680), func() { u.help = nil })
	u.help = h
	h.window.SetContent(container.NewPadded(h.content()))
	h.window.Canvas().SetOnTypedKey(func(e *fyne.KeyEvent) { h.key(e.Name) })
	h.open(page)
	u.showPanel(h.window)
	h.window.Canvas().Focus(h.search)
}

// helpPages adds the page that gathers every key.
func helpPages() []helpSection {
	keys := helpSection{title: allShortcuts}
	for _, s := range helpSections {
		for _, t := range s.topics {
			if t.keys {
				keys.topics = append(keys.topics, t)
			}
		}
	}
	return append(append([]helpSection(nil), helpSections...), keys)
}

func (h *helpWindow) content() fyne.CanvasObject {
	pages := container.NewVBox()
	for i, s := range h.pages {
		button := widget.NewButton(s.title, func() { h.open(s.title) })
		button.Alignment = widget.ButtonAlignLeading
		button.Importance = widget.LowImportance
		if h.pages[i].title == allShortcuts {
			pages.Add(widget.NewSeparator())
		}
		h.list = append(h.list, button)
		pages.Add(button)
	}
	h.search = &helpSearch{h: h}
	h.search.ExtendBaseWidget(h.search)
	h.search.SetPlaceHolder("Search the help")
	h.search.OnChanged = func(string) { h.draw() }
	h.body = container.NewVBox()
	h.scroll = container.NewVScroll(container.NewPadded(h.body))
	hint := widget.NewLabel("Esc or F1 closes this window")
	hint.Importance = widget.LowImportance
	left := container.New(&fixedWidth{width: 200}, container.NewVScroll(pages))
	return container.NewBorder(container.NewVBox(h.search, widget.NewSeparator()), hint,
		container.NewHBox(left, widget.NewSeparator()), nil, h.scroll)
}

// open shows a page and ends a search.
func (h *helpWindow) open(title string) {
	for i, s := range h.pages {
		if s.title == title {
			h.shown = i
		}
	}
	if h.search.Text != "" {
		h.search.SetText("") // draws
		return
	}
	h.draw()
}

// draw fills the right side with the chosen page, or with what a search finds.
func (h *helpWindow) draw() {
	query := strings.Fields(strings.ToLower(h.search.Text))
	for i, button := range h.list {
		importance := widget.LowImportance
		if len(query) == 0 && i == h.shown {
			importance = widget.HighImportance
		}
		if button.Importance != importance {
			button.Importance = importance
			button.Refresh()
		}
	}
	h.body.Objects = nil
	if len(query) == 0 {
		for _, t := range h.pages[h.shown].topics {
			h.addTopic(t.title, t.intro, t.rows)
		}
	} else {
		for _, s := range helpSections {
			for _, t := range s.topics {
				if rows := findHelp(s, t, query); len(rows) > 0 {
					h.addTopic(s.title+" · "+t.title, "", rows)
				}
			}
		}
		if len(h.body.Objects) == 0 {
			h.body.Add(widget.NewLabel("Nothing found. Try a shorter word, or a key such as Ctrl+G."))
		}
	}
	h.body.Refresh()
	h.scroll.ScrollToTop()
	h.scroll.Refresh()
}

// findHelp returns the rows of a topic that hold every word. Words in the
// topic's own title count for all of its rows.
func findHelp(s helpSection, t helpTopic, words []string) []helpRow {
	var found []helpRow
	for _, row := range t.rows {
		text := strings.ToLower(s.title + " " + t.title + " " + row.name + " " + row.text)
		all := true
		for _, word := range words {
			all = all && strings.Contains(text, word)
		}
		if all {
			found = append(found, row)
		}
	}
	return found
}

func (h *helpWindow) addTopic(title, intro string, rows []helpRow) {
	if len(h.body.Objects) > 0 {
		h.body.Add(widget.NewSeparator())
	}
	heading := widget.NewLabelWithStyle(title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	heading.SizeName = "subHeadingText"
	h.body.Add(heading)
	if intro != "" {
		h.body.Add(helpLabel(intro, helpNameWidth+helpTextWidth))
	}
	for _, row := range rows {
		name := helpLabel(row.name, helpNameWidth)
		name.TextStyle = fyne.TextStyle{Bold: true}
		name.Importance = widget.HighImportance
		h.body.Add(container.NewBorder(nil, nil, container.New(&fixedWidth{width: helpNameWidth}, name), nil, helpLabel(row.text, helpTextWidth)))
	}
}

// helpLabel is a wrapping label. It reports its height for the width it was
// last laid out at, so it is given one to begin with.
func helpLabel(text string, width float32) *widget.Label {
	label := widget.NewLabel(text)
	label.Wrapping = fyne.TextWrapWord
	label.Resize(fyne.NewSize(width, label.MinSize().Height))
	return label
}

// key handles the window's keys and reports whether it did.
func (h *helpWindow) key(name fyne.KeyName) bool {
	page := h.scroll.Size().Height * .9
	switch name {
	case fyne.KeyF1:
		h.window.Close()
	case fyne.KeyEscape:
		if h.search.Text != "" {
			h.search.SetText("")
			return true
		}
		h.window.Close()
	case fyne.KeyDown:
		h.scrollBy(40)
	case fyne.KeyUp:
		h.scrollBy(-40)
	case fyne.KeyPageDown:
		h.scrollBy(page)
	case fyne.KeyPageUp:
		h.scrollBy(-page)
	default:
		return false
	}
	return true
}

func (h *helpWindow) scrollBy(by float32) {
	last := max(0, h.scroll.Content.MinSize().Height-h.scroll.Size().Height)
	h.scroll.ScrollToOffset(fyne.NewPos(0, max(0, min(last, h.scroll.Offset.Y+by))))
}

// helpSearch keeps the keyboard, so that typing searches at any time, and
// passes the window's own keys on.
type helpSearch struct {
	widget.Entry
	h *helpWindow
}

func (s *helpSearch) TypedKey(e *fyne.KeyEvent) {
	if !s.h.key(e.Name) {
		s.Entry.TypedKey(e)
	}
}
