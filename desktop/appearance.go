package desktop

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/theme"
)

const (
	appearanceTitle = "Conf / Appearance"
	defaultTheme    = "warm-dark"
)

func (u *UI) applyScheme(scheme theme.Scheme) {
	u.scheme = scheme
	u.app.Settings().SetTheme(paletteTheme{scheme})
	u.refresh()
}

// themeFiles is the type filter for colour themes (Base16 / Tinted YAML,
// or Gruvbox's own JSON).
var themeFiles = fileKind{Name: "Colour themes", Exts: []string{".yaml", ".yml", ".json"}}

// appearance is the theme window: a gallery of cards drawn in their own
// colours, dark and light themes apart. Choosing a card previews the theme on
// the whole application; only Apply keeps it.
type appearance struct {
	u            *UI
	window       fyne.Window
	original     theme.Scheme
	chosen       string // theme ID
	applied      bool
	closed       bool
	all, shown   []theme.Entry
	light        bool // which half the gallery shows
	halves       [2]*widget.Button
	search       *themeSearch
	grid         *themeGrid
	empty        *widget.Label
	name, detail *widget.Label
	palette      [16]*canvas.Rectangle
}

func (u *UI) settings() {
	if w := u.panels[appearanceTitle]; w != nil {
		u.showPanel(w)
		return
	}
	a := &appearance{u: u, original: u.scheme, chosen: defaultTheme}
	if selected, err := u.library.Selected(); err == nil {
		a.chosen = selected.ID
	}
	a.window, _ = u.panel(appearanceTitle, fyne.NewSize(904, 680), func() {
		a.closed = true
		if !a.applied && u.scheme != a.original {
			u.applyScheme(a.original)
		}
	})
	a.window.SetContent(container.NewPadded(a.content()))
	a.window.Canvas().SetOnTypedKey(func(e *fyne.KeyEvent) { a.key(e.Name) })
	a.load()
	if entry, ok := a.entry(a.chosen); ok {
		a.light = entry.Scheme.Light()
	}
	a.filter()
	a.describe()
	u.showPanel(a.window)
	a.window.Canvas().Focus(a.grid)
}

func (a *appearance) content() fyne.CanvasObject {
	halves := container.NewGridWithColumns(2)
	for i := range a.halves {
		a.halves[i] = widget.NewButton("", func() { a.showHalf(i == 1) })
		halves.Add(a.halves[i])
	}
	a.search = &themeSearch{a: a}
	a.search.ExtendBaseWidget(a.search)
	a.search.SetPlaceHolder("Search by name or author")
	a.search.OnChanged = func(string) { a.filter() }
	a.search.OnSubmitted = func(string) { a.toGrid() }
	a.grid = newThemeGrid(a)
	a.empty = widget.NewLabelWithStyle("", fyne.TextAlignCenter, fyne.TextStyle{})
	a.name = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	a.detail = widget.NewLabel("")
	a.detail.Truncation = fyne.TextTruncateEllipsis
	swatches := container.NewGridWithColumns(len(a.palette))
	for i := range a.palette {
		a.palette[i] = canvas.NewRectangle(nil)
		a.palette[i].SetMinSize(fyne.NewSize(14, 14))
		swatches.Add(a.palette[i])
	}
	apply := widget.NewButton("Apply", a.apply)
	apply.Importance = widget.HighImportance
	buttons := container.NewHBox(
		widget.NewButton("Import theme…", a.importTheme),
		widget.NewButton("Reset to default", func() { a.reveal(defaultTheme) }),
		layout.NewSpacer(), widget.NewButton("Cancel", a.window.Close), apply)
	// A set width: the counts change, the buttons must not.
	top := container.NewBorder(nil, nil, container.New(&fixedWidth{260}, halves), nil, a.search)
	foot := container.NewVBox(
		container.NewBorder(nil, nil, a.name, container.NewCenter(swatches), a.detail),
		widget.NewSeparator(), buttons)
	return container.NewBorder(top, foot, nil, nil, container.NewStack(a.grid, container.NewCenter(a.empty)))
}

// load reads the themes, sorted by name. A broken file is reported, and the
// others are still there to choose from.
func (a *appearance) load() {
	entries, err := a.u.library.List()
	if err != nil {
		a.u.showError(err)
	}
	slices.SortStableFunc(entries, func(x, y theme.Entry) int {
		return strings.Compare(strings.ToLower(x.Scheme.Name), strings.ToLower(y.Scheme.Name))
	})
	a.all = entries
}

func (a *appearance) entry(id string) (theme.Entry, bool) {
	i := slices.IndexFunc(a.all, func(e theme.Entry) bool { return e.ID == id })
	if i < 0 {
		return theme.Entry{}, false
	}
	return a.all[i], true
}

// at is the chosen theme's place in the gallery, or -1.
func (a *appearance) at() int {
	return slices.IndexFunc(a.shown, func(e theme.Entry) bool { return e.ID == a.chosen })
}

// filter fills the gallery with the themes of the half on show that match the
// search. The other half only shows up as a number on its button.
func (a *appearance) filter() {
	a.grid.ScrollToOffset(0) // while the old length still holds
	words := strings.Fields(strings.ToLower(a.search.Text))
	counts := [2]int{}
	a.shown = nil
	for _, e := range a.all {
		text := strings.ToLower(e.Scheme.Name + " " + e.Scheme.Author + " " + e.ID)
		if slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(text, word) }) {
			continue
		}
		light := e.Scheme.Light()
		if light {
			counts[1]++
		} else {
			counts[0]++
		}
		if light == a.light {
			a.shown = append(a.shown, e)
		}
	}
	for i, name := range []string{"Dark", "Light"} {
		b := a.halves[i]
		b.Importance = widget.MediumImportance
		if a.light == (i == 1) {
			b.Importance = widget.HighImportance
		}
		b.SetText(fmt.Sprintf("%s · %d", name, counts[i]))
	}
	a.empty.SetText("")
	if len(a.shown) == 0 {
		a.empty.SetText(map[bool]string{false: "No dark theme matches.", true: "No light theme matches."}[a.light])
	}
	a.grid.Refresh()
	a.grid.follow()
}

func (a *appearance) showHalf(light bool) {
	a.light = light
	a.filter()
	a.window.Canvas().Focus(a.grid)
}

// choose previews a theme on the whole application.
func (a *appearance) choose(entry theme.Entry) {
	if a.closed {
		return
	}
	a.chosen = entry.ID
	if a.u.scheme != entry.Scheme {
		a.u.applyScheme(entry.Scheme)
	}
	a.describe()
	a.grid.Refresh()
}

// reveal chooses a theme by ID and makes sure its card is on show.
func (a *appearance) reveal(id string) {
	entry, ok := a.entry(id)
	if !ok {
		return
	}
	a.light = entry.Scheme.Light()
	a.search.Text = ""
	a.search.Refresh()
	a.choose(entry)
	a.filter()
}

func (a *appearance) describe() {
	entry, ok := a.entry(a.chosen)
	if !ok {
		return
	}
	a.name.SetText(entry.Scheme.Name)
	a.detail.SetText(entry.Scheme.Author)
	for i, c := range entry.Scheme.Palette {
		a.palette[i].FillColor = colour(c)
		a.palette[i].Refresh()
	}
}

// step moves the choice through the gallery.
func (a *appearance) step(by int) {
	if len(a.shown) == 0 {
		return
	}
	to := 0
	if at := a.at(); at >= 0 {
		to = at + by
		if cols := a.grid.ColumnCount(); by == cols && to >= len(a.shown) && at/cols < (len(a.shown)-1)/cols {
			to = len(a.shown) - 1 // the last row is short
		}
		if to < 0 || to >= len(a.shown) {
			return
		}
	}
	a.choose(a.shown[to])
	a.grid.follow()
}

// toGrid leaves the search for its results.
func (a *appearance) toGrid() {
	if len(a.shown) == 0 {
		return
	}
	a.window.Canvas().Focus(a.grid)
	if a.at() < 0 {
		a.step(0)
	}
}

func (a *appearance) key(name fyne.KeyName) {
	switch name {
	case fyne.KeyEscape:
		a.window.Close()
	case fyne.KeyReturn, fyne.KeyEnter:
		a.apply()
	case fyne.KeyLeft:
		a.step(-1)
	case fyne.KeyRight:
		a.step(1)
	case fyne.KeyUp:
		a.step(-a.grid.ColumnCount())
	case fyne.KeyDown:
		a.step(a.grid.ColumnCount())
	}
}

func (a *appearance) apply() {
	if err := a.u.library.Select(a.chosen); err != nil {
		a.u.showError(err)
		return
	}
	a.applied = true
	a.window.Close()
}

func (a *appearance) importTheme() {
	u, win := a.u, a.window
	// The dialog needs more room than a shrunken window has.
	if size := win.Canvas().Size(); size.Width < 900 || size.Height < 600 {
		win.Resize(fyne.NewSize(max(900, size.Width), max(600, size.Height)))
	}
	u.chooseFile(fileSpec{title: "Import theme", accept: "Import", mode: openFile, kinds: []fileKind{themeFiles}, dir: u.library.Dir, canvas: win.Canvas()}, func(path string) {
		go func() {
			name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
			name = regexp.MustCompile(`[^a-z0-9_-]+`).ReplaceAllString(strings.ToLower(name), "-")
			entry, err := u.library.Import(strings.Trim(name, "-_"), path)
			fyne.Do(func() {
				if a.closed {
					return
				}
				if err != nil {
					u.showError(err)
					return
				}
				a.load()
				a.reveal(entry.ID)
			})
		}()
	})
}

// themeSearch is the search field. Down and Enter go on to the results;
// Escape clears it, then closes the window.
type themeSearch struct {
	widget.Entry
	a *appearance
}

func (s *themeSearch) TypedKey(e *fyne.KeyEvent) {
	switch e.Name {
	case fyne.KeyEscape:
		if s.Text != "" {
			s.SetText("")
			return
		}
		s.a.window.Close()
	case fyne.KeyDown:
		s.a.toGrid()
	default:
		s.Entry.TypedKey(e)
	}
}

// themeGrid is the gallery. The chosen card is marked by theme ID, not by
// GridWrap's own selection, which goes by position and would point at another
// theme after a search.
type themeGrid struct {
	widget.GridWrap
	a *appearance
}

func newThemeGrid(a *appearance) *themeGrid {
	g := &themeGrid{a: a}
	g.Length = func() int { return len(a.shown) }
	g.CreateItem = func() fyne.CanvasObject { return newThemeCard() }
	g.UpdateItem = func(i widget.GridWrapItemID, o fyne.CanvasObject) {
		if i < len(a.shown) {
			o.(*themeCard).show(a.shown[i], a.shown[i].ID == a.chosen, a.u.scheme.Roles().Focus)
		}
	}
	g.OnSelected = func(i widget.GridWrapItemID) {
		g.UnselectAll()
		if i < len(a.shown) {
			a.choose(a.shown[i])
		}
	}
	g.ExtendBaseWidget(g)
	return g
}

// follow scrolls the chosen card into view, if the gallery has it.
func (g *themeGrid) follow() {
	if at := g.a.at(); at >= 0 && g.Size().Height > 0 {
		g.ScrollTo(at)
	}
}

func (g *themeGrid) Resize(size fyne.Size) {
	changed := size != g.Size()
	g.GridWrap.Resize(size)
	if changed {
		g.follow()
	}
}

// The mark on the chosen card shows where the arrow keys are; GridWrap's own
// focus highlight has a position of its own.
func (g *themeGrid) FocusGained() {}
func (g *themeGrid) FocusLost()   {}

func (g *themeGrid) TypedKey(e *fyne.KeyEvent) { g.a.key(e.Name) }

// TypedRune starts a search.
func (g *themeGrid) TypedRune(r rune) {
	if r == ' ' {
		return
	}
	g.a.window.Canvas().Focus(g.a.search)
	g.a.search.TypedRune(r)
}

// A card is a tiny groovebox: the theme's name, a lit button and four tracks
// of steps, in the colours the application would use.
const (
	cardWidth, cardHeight = 212, 110
	cardEdge, cardInset   = 4, 14
	cardStep, cardRow     = 11.5, 10
)

var cardSteps = [4][]int{{0, 4, 8, 12, 15}, {2, 6, 10, 14}, {0, 3, 6, 7, 11}, {1, 5, 9, 13}}

type themeCard struct {
	widget.BaseWidget
	ring, back, button *canvas.Rectangle
	name, author, play *canvas.Text
	beats              []*canvas.Rectangle // empty steps
	steps              [4][]*canvas.Rectangle
	objects            []fyne.CanvasObject
}

func newThemeCard() *themeCard {
	c := &themeCard{}
	box := func(x, y, w, h, radius float32) *canvas.Rectangle {
		r := canvas.NewRectangle(nil)
		r.CornerRadius = radius
		r.Move(fyne.NewPos(x, y))
		r.Resize(fyne.NewSize(w, h))
		c.objects = append(c.objects, r)
		return r
	}
	text := func(value string, x, y, size float32, bold bool) *canvas.Text {
		t := canvas.NewText(value, nil)
		t.TextSize, t.TextStyle.Bold = size, bold
		t.Move(fyne.NewPos(x, y))
		c.objects = append(c.objects, t)
		return t
	}
	c.ring = box(0, 0, cardWidth, cardHeight, 7)
	c.back = box(cardEdge, cardEdge, cardWidth-2*cardEdge, cardHeight-2*cardEdge, 4)
	c.back.StrokeWidth = 1
	c.name = text("", cardInset, 10, 13, true)
	c.author = text("", cardInset, 31, 10, false)
	c.button = box(cardWidth-cardInset-34, 30, 34, 16, 3)
	c.play = text("Play", cardWidth-cardInset-34, 31, 10, false)
	c.play.Alignment = fyne.TextAlignCenter
	c.play.Resize(fyne.NewSize(34, 14))
	at := func(row, step int) *canvas.Rectangle {
		return box(cardInset+float32(step)*cardStep, 56+float32(row)*cardRow, cardStep-2, cardRow-3, 1)
	}
	for row, on := range cardSteps {
		for step := range 16 {
			if slices.Contains(on, step) {
				c.steps[row] = append(c.steps[row], at(row, step))
			} else {
				c.beats = append(c.beats, at(row, step))
			}
		}
	}
	c.ExtendBaseWidget(c)
	return c
}

func (c *themeCard) MinSize() fyne.Size { return fyne.NewSize(cardWidth, cardHeight) }

func (c *themeCard) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.NewWithoutLayout(c.objects...))
}

// show draws entry on the card; mark is the colour of the ring round the
// chosen one.
func (c *themeCard) show(entry theme.Entry, chosen bool, mark string) {
	r := entry.Scheme.Roles()
	c.ring.FillColor = translucent(mark, 0)
	if chosen {
		c.ring.FillColor = colour(mark)
	}
	c.back.FillColor, c.back.StrokeColor = colour(r.Background), colour(r.Panel)
	c.name.Color, c.author.Color = colour(r.Text), colour(r.Secondary)
	c.button.FillColor, c.play.Color = colour(r.Focus), colour(r.SelectedText)
	for _, beat := range c.beats {
		beat.FillColor = colour(r.Panel)
	}
	for row, steps := range c.steps {
		for _, step := range steps {
			step.FillColor = colour(r.Tracks[row])
		}
	}
	author := entry.Scheme.Author
	if i := strings.IndexAny(author, "(<"); i > 0 { // without the address
		author = author[:i]
	}
	c.name.Text = fitText(entry.Scheme.Name, c.name, cardWidth-2*cardInset)
	c.author.Text = fitText(strings.TrimSpace(author), c.author, cardWidth-2*cardInset-40)
	for _, o := range c.objects {
		o.Refresh()
	}
}

// fitText shortens value with an ellipsis to fit the width in t's font.
func fitText(value string, t *canvas.Text, width float32) string {
	fits := func(s string) bool { return fyne.MeasureText(s, t.TextSize, t.TextStyle).Width <= width }
	if fits(value) {
		return value
	}
	letters := []rune(value)
	for len(letters) > 0 && !fits(string(letters)+"…") {
		letters = letters[:len(letters)-1]
	}
	return strings.TrimSpace(string(letters)) + "…"
}
