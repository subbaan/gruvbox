package desktop

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	fynetheme "fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/groove"
)

// historySize is how many recent grooves are kept in this run.
const historySize = 20

const historyTitle = "Groove history"

// grooveHistory holds recent randomise results (this run only) and the
// favourites file, read the first time it is needed and written only when a
// favourite is added or removed.
type grooveHistory struct {
	recent     []groove.GrooveSnapshot // oldest first, Saved being when it was heard
	favourites []groove.GrooveSnapshot // in the order they were added
	loaded     bool
}

func (u *UI) favouritesPath() string {
	return filepath.Join(filepath.Dir(u.library.Dir), "favourite-grooves.json")
}

// recordGroove adds the selected pattern's groove to the recent list.
func (u *UI) recordGroove(label string) {
	if label == "" {
		label = u.plainGrooveLabel()
	}
	u.addRecent(groove.CaptureGroove(u.session.Project, label))
}

// addRecent adds a groove as heard now. One that a mix brings in may have been
// made long before, and its own date would be out of order here.
func (u *UI) addRecent(s groove.GrooveSnapshot) {
	s.Saved = time.Now()
	u.history.recent = append(u.history.recent, s)
	if len(u.history.recent) > historySize {
		u.history.recent = u.history.recent[len(u.history.recent)-historySize:]
	}
	if d := u.drawerTitled(historyTitle); d != nil {
		u.fillHistory(d)
	}
}

func (u *UI) loadFavourites() bool {
	if u.history.loaded {
		return true
	}
	list, err := groove.LoadFavourites(u.favouritesPath())
	if err != nil {
		u.showError(err)
		return false
	}
	u.history.favourites, u.history.loaded = list, true
	return true
}

func (u *UI) isFavourite(id string) bool {
	for _, s := range u.history.favourites {
		if s.ID == id {
			return true
		}
	}
	return false
}

func (u *UI) toggleFavourite(s groove.GrooveSnapshot) {
	if !u.loadFavourites() {
		return
	}
	next := append([]groove.GrooveSnapshot(nil), u.history.favourites...)
	msg := "Kept in favourites: " + shortGrooveLabel(s.Label)
	if u.isFavourite(s.ID) {
		for i, f := range next {
			if f.ID == s.ID {
				next = append(next[:i], next[i+1:]...)
				break
			}
		}
		msg = "Removed from favourites"
	} else {
		next = append(next, s)
	}
	if err := groove.SaveFavourites(u.favouritesPath(), next); err != nil {
		u.showError(err)
		return
	}
	u.history.favourites = next
	u.status.SetText(msg)
}

func (u *UI) openGroove(s groove.GrooveSnapshot) {
	p, err := groove.NewFromGroove(s)
	if err != nil {
		u.showError(err)
		return
	}
	u.finishLiveSlider()
	u.discardConfirm(func() {
		label := "Opened lineup · " + shortGrooveLabel(s.Label)
		for _, t := range p.Tracks {
			if t.Kind == groove.Sampler {
				label = "Reload sampler WAVs · " + label
				break
			}
		}
		u.replaceProject(p, label)
	})
}

// keepCurrentGroove stars the selected pattern as it is now.
func (u *UI) keepCurrentGroove() { u.toggleFavourite(u.captureGroove()) }

// captureGroove takes the selected pattern as it sounds now.
func (u *UI) captureGroove() groove.GrooveSnapshot {
	const jammed = " · jammed"
	label := u.session.LastAction
	if name := u.mixedInto(); name != "" {
		label = strings.TrimPrefix(strings.TrimPrefix(name, "NEW · "), "★ ")
		if u.session.Edits != u.mix.mixedAt && !strings.HasSuffix(label, jammed) {
			label += jammed
		}
	} else if !strings.Contains(label, " groove · ") {
		label = u.plainGrooveLabel()
	}
	return groove.CaptureGroove(u.heard(), label)
}

// plainGrooveLabel names the selected pattern by number, tempo and key.
func (u *UI) plainGrooveLabel() string {
	p := u.session.Project
	label := fmt.Sprintf("Pattern %s · %.0f BPM", groove.SlotName(p.Pattern), p.BPM)
	if p.Key != nil {
		label += " · " + p.Key.Name()
	}
	return label
}

func (u *UI) restoreGroove(s groove.GrooveSnapshot) {
	u.finishLiveSlider()
	preview := u.session.Project.Clone()
	matched, err := groove.RestoreGroove(&preview, s)
	if err != nil {
		u.showError(err)
		return
	}
	label := "Restore groove · " + shortGrooveLabel(s.Label)
	if matched < len(s.Parts) {
		label += fmt.Sprintf(" (%d of %d parts matched)", matched, len(s.Parts))
	}
	u.edit(label, func(p *groove.Project) error {
		_, err := groove.RestoreGroove(p, s)
		return err
	})
	if u.session.LastAction == label {
		u.renewTheme(groove.AllParts)
	}
	u.regenerated = true
}

// shortGrooveLabel drops "Randomise all · " and shortens the part rerolls
// to "Drums: " and "Synths: ", which matter when telling entries apart.
func shortGrooveLabel(label string) string {
	label = strings.TrimPrefix(label, "Randomise all · ")
	label = strings.Replace(label, "Randomise drums · ", "Drums: ", 1)
	label = strings.Replace(label, "Randomise 303s · ", "Synths: ", 1)
	return strings.Replace(label, "Randomise synths · ", "Synths: ", 1)
}

func (u *UI) showHistory() {
	u.loadFavourites()
	d, fresh := u.openDrawer(historyTitle, nil)
	if fresh {
		u.fillHistory(d)
	}
}

// newestFirst is a copy of a list in date order, the latest at the top.
func newestFirst(list []groove.GrooveSnapshot) []groove.GrooveSnapshot {
	list = slices.Clone(list)
	slices.Reverse(list) // of two with the same time, the one added last
	slices.SortStableFunc(list, func(a, b groove.GrooveSnapshot) int { return b.Saved.Compare(a.Saved) })
	return list
}

// grooveTime is a time today, and otherwise has the date with it.
func grooveTime(t, now time.Time) string {
	t, now = t.Local(), now.Local()
	switch {
	case t.Year() != now.Year():
		return t.Format("2 Jan 2006")
	case t.YearDay() != now.YearDay():
		return t.Format("2 Jan 15:04")
	}
	return t.Format("15:04")
}

func (u *UI) fillHistory(d *drawer) {
	row := func(s groove.GrooveSnapshot, action fyne.CanvasObject) fyne.CanvasObject {
		label := widget.NewLabel(shortGrooveLabel(s.Label))
		label.Truncation = fyne.TextTruncateEllipsis
		when := widget.NewLabel(grooveTime(s.Saved, time.Now()))
		when.Importance = widget.LowImportance
		restore := widget.NewButton("Restore", func() { u.restoreGroove(s) })
		return container.NewBorder(nil, nil, when, container.NewHBox(restore, widget.NewButton("Open new", func() { u.openGroove(s) }), action), label)
	}
	list := container.NewVBox()
	keep := widget.NewButtonWithIcon("Keep this pattern's groove", fynetheme.ContentAddIcon(), func() { u.keepCurrentGroove(); u.fillHistory(d) })
	help := u.helpButton("Recent lists the last 20 grooves, the latest you heard at the top. Restore copies matching parts into the selected pattern, keeping held tracks. Open new recreates the entire lineup in a fresh project. Reload sampler WAVs separately.\n\nStar a groove (☆) to keep it in Favourites, which are saved, newest first, and available in any project: parts go to tracks of the same kind, in order.")
	list.Add(container.NewBorder(nil, nil, nil, help, container.NewHBox(keep)))
	list.Add(widget.NewLabelWithStyle("Recent", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}))
	if len(u.history.recent) == 0 {
		list.Add(widget.NewLabel("Nothing yet: Randomise all (Ctrl+R) adds each groove here."))
	}
	for _, s := range newestFirst(u.history.recent) {
		star := widget.NewButton("☆", nil)
		if u.isFavourite(s.ID) {
			star.SetText("★")
			star.Importance = widget.HighImportance
		}
		star.OnTapped = func() { u.toggleFavourite(s); u.fillHistory(d) }
		list.Add(row(s, star))
	}
	list.Add(widget.NewSeparator())
	list.Add(widget.NewLabelWithStyle("Favourites", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}))
	if len(u.history.favourites) == 0 {
		list.Add(widget.NewLabel("Star a recent groove, or keep this pattern's, to save it here."))
	}
	for _, s := range newestFirst(u.history.favourites) {
		remove := widget.NewButtonWithIcon("", fynetheme.DeleteIcon(), func() { u.toggleFavourite(s); u.fillHistory(d) })
		remove.Importance = widget.LowImportance
		list.Add(row(s, remove))
	}
	d.SetContent(container.NewVScroll(list))
}
