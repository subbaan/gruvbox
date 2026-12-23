package desktop

import (
	"math/rand/v2"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/groove"
)

// startupProject makes the groove shown at launch and by New groove
// (Ctrl+N), with a line for the status bar. Tests replace it (see TestMain) with
// the fixed classic layout so they do not depend on random sounds or FX.
var startupProject = func() (groove.Project, string) {
	p, info := groove.RandomGroove(rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())))
	groove.Balance(&p, func(groove.Track) bool { return true })
	return p, info
}

// newGrooveItem is the ≡ menu's "start again" entry: a fresh random groove,
// as at launch.
func (u *UI) newGrooveItem() *fyne.MenuItem {
	item := fyne.NewMenuItem("New groove", u.startRandomGroove)
	item.Shortcut = &desktop.CustomShortcut{KeyName: fyne.KeyN, Modifier: fyne.KeyModifierControl}
	return item
}

// templateItems lists the New from template submenu.
func (u *UI) templateItems() []*fyne.MenuItem {
	var items []*fyne.MenuItem
	for _, template := range groove.Templates {
		template := template
		items = append(items, fyne.NewMenuItem(string(template), func() { u.startTemplate(template) }))
	}
	return items
}
func (u *UI) startTemplate(template groove.Template) {
	u.finishLiveSlider()
	u.discardConfirm(func() {
		p, err := groove.NewFromTemplate(template)
		if err != nil {
			u.showError(err)
			return
		}
		u.replaceProject(p, "")
	})
}

// startRandomGroove replaces the project with a new groove in a random style,
// as if the app had just started (New groove, Ctrl+N). Ignored while a card
// is open, so the shortcut cannot stack a second confirmation.
func (u *UI) startRandomGroove() {
	if len(u.modalOrder) > 0 {
		return
	}
	u.finishLiveSlider()
	u.discardConfirm(func() {
		p, info := startupProject()
		u.replaceProject(p, info)
		u.recordGroove(info)
	})
}

// replaceProject swaps in a new project with the editor and playback reset
// as at launch: stopped, pattern mode, Jam off, first track selected.
func (u *UI) replaceProject(p groove.Project, info string) {
	u.releaseEffect()
	clear(u.surface.pending)
	u.player.SetPlaying(false)
	u.player.SetSongMode(false)
	u.player.StopAudition()
	u.player.ClearPerformanceTake()
	u.session = groove.NewSession(p)
	u.session.LastAction = info
	u.path, u.regenerated = "", false
	u.selected = ""
	if len(p.Tracks) > 0 {
		u.selected = p.Tracks[0].ID
	}
	u.selectedStep, u.page = 0, 0
	u.sampleViews = map[string]sampleView{}
	u.grid.drag, u.roll.drag = nil, nil
	u.player.ResetJamCapture()
	u.jam.on, u.jam.next, u.jam.cue = false, 0, ""
	u.jam.state = groove.JamState{Amount: u.jam.state.Amount, Return: u.jam.state.Return}
	u.resetAuto()
	u.dropMix()
	u.mix.bpm, u.mix.kept, u.mix.own = 0, nil, nil
	u.updateJam()
	u.player.Publish(p)
	u.refresh()
}

// randomiseGroove turns the selected pattern into a fresh groove, as if the
// app had just started, keeping the project's tracks, other patterns, mixer
// and song. It is one undoable edit; a preview names it first.
func (u *UI) randomiseGroove() { u.randomiseParts(groove.AllParts) }

var partLabels = map[groove.GroovePart]string{groove.AllParts: "Randomise all", groove.DrumParts: "Randomise drums", groove.SynthParts: "Randomise synths"}

// randomiseParts rerolls the tracks part selects, leaving held tracks (and,
// for drums or synths only, the other group) as they are.
func (u *UI) randomiseParts(part groove.GroovePart) {
	u.finishLiveSlider()
	if groove.RerolledTracks(u.session.Project, part) == 0 {
		msg := "Every track is held: press H on a track to release it"
		if part != groove.AllParts {
			msg = "No unheld tracks of that kind to randomise"
		}
		u.status.SetText(msg)
		return
	}
	preview := u.session.Project.Clone()
	info := u.reroll.Parts(&preview, rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())), part)
	groove.Balance(&preview, part.Rerolled)
	u.edit(partLabels[part]+" · "+info, func(p *groove.Project) error {
		*p = preview
		return nil
	})
	u.regenerated = true
	if strings.HasPrefix(u.session.LastAction, partLabels[part]+" · ") {
		u.renewTheme(part)
		u.recordGroove(u.session.LastAction)
	}
}

// randomiseLineup applies the generated track list as one undoable edit.
func (u *UI) randomiseLineup() {
	u.finishLiveSlider()
	preview := u.session.Project.Clone()
	info := u.reroll.Lineup(&preview, rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())))
	groove.Balance(&preview, func(t groove.Track) bool { return u.session.Project.Track(t.ID) == nil })
	label := "Randomise lineup · " + info
	u.edit(label, func(p *groove.Project) error {
		*p = preview
		return nil
	})
	if u.session.LastAction == label {
		u.regenerated = true
		u.renewTheme(groove.AllParts)
		u.recordGroove(label)
	}
}

// randomiseItems lists the randomise actions for the ▾ and ≡ menus.
func (u *UI) randomiseItems() []*fyne.MenuItem {
	all := fyne.NewMenuItem("Randomise all", u.randomiseGroove)
	all.Shortcut = &desktop.CustomShortcut{KeyName: fyne.KeyR, Modifier: fyne.KeyModifierControl}
	drums := fyne.NewMenuItem("Drums only", func() { u.randomiseParts(groove.DrumParts) })
	drums.Shortcut = &desktop.CustomShortcut{KeyName: fyne.KeyR, Modifier: fyne.KeyModifierControl | fyne.KeyModifierShift}
	synths := fyne.NewMenuItem("Synths only", func() { u.randomiseParts(groove.SynthParts) })
	synths.Shortcut = &desktop.CustomShortcut{KeyName: fyne.KeyR, Modifier: fyne.KeyModifierControl | fyne.KeyModifierAlt}
	history := fyne.NewMenuItem("Groove history…", u.showHistory)
	history.Shortcut = &desktop.CustomShortcut{KeyName: fyne.KeyH, Modifier: fyne.KeyModifierControl}
	lineup := fyne.NewMenuItem("Randomise lineup", u.randomiseLineup)
	options := fyne.NewMenuItem("Generation settings…", u.generationSettings)
	return []*fyne.MenuItem{all, lineup, drums, synths, options, fyne.NewMenuItemSeparator(), history}
}

func (u *UI) showRandomiseMenu(button fyne.CanvasObject) {
	pop := widget.NewPopUpMenu(fyne.NewMenu("Randomise", u.randomiseItems()...), u.window.Canvas())
	pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(button).Add(fyne.NewPos(button.Size().Width-pop.MinSize().Width, button.Size().Height))
	pop.ShowAtPosition(fyne.NewPos(max(0, pos.X), pos.Y))
}

// fitPart rewrites the selected track's pattern as a part that suits the
// groove (G, or the Fit groove button). A seeded preview names it first, as
// for randomise, so the status line says what was written.
func (u *UI) fitPart() {
	id := u.selected
	if u.selectedTrack() == nil {
		return
	}
	u.finishLiveSlider()
	seed1, seed2 := rand.Uint64(), rand.Uint64()
	preview := u.session.Project.Clone()
	info := groove.FitPart(&preview, preview.Track(id), preview.Pattern, rand.New(rand.NewPCG(seed1, seed2)))
	u.edit(info, func(p *groove.Project) error {
		groove.FitPart(p, p.Track(id), p.Pattern, rand.New(rand.NewPCG(seed1, seed2)))
		return nil
	})
}

// addTrackOf adds a track set up to join the groove: its length, and in a
// styled groove the style's sound for the part.
func (u *UI) addTrackOf(kind groove.Kind) {
	u.finishLiveSlider()
	preview := u.session.Project.Clone()
	i, info := groove.AddTrack(&preview, kind, rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())))
	id := preview.Tracks[i].ID
	groove.Balance(&preview, func(t groove.Track) bool { return t.ID == id })
	u.edit(info, func(p *groove.Project) error {
		*p, u.selected = preview, id
		return nil
	})
}

// Generation settings last for this run. Applying preferences never
// rerolls by itself, so the performer decides when a groove changes.
func (u *UI) generationSettings() {
	o := u.reroll
	names := []string{"Random style"}
	for _, style := range groove.GrooveStyles {
		names = append(names, style.Name)
	}
	style := widget.NewSelect(names, nil)
	style.SetSelectedIndex(0)
	if o.Style != "" {
		style.SetSelected(o.Style)
	}
	lengths := []int{0, 1, 2, 4}
	length := widget.NewSelect([]string{"Style length", "1 bar", "2 bars", "4 bars"}, nil)
	for i, n := range lengths {
		if n == o.Bars {
			length.SetSelectedIndex(i)
		}
	}
	check := func(label string, on bool) *widget.Check {
		c := widget.NewCheck(label, nil)
		c.SetChecked(on)
		return c
	}
	tempo, swing, key := check("Keep tempo", o.KeepTempo), check("Keep swing", o.KeepSwing), check("Keep key and scale", o.KeepKey)
	help := widget.NewLabel("Applies to Randomise and lineup changes for this run. Held parts stay protected. Apply keeps the current groove playing.")
	help.Wrapping = fyne.TextWrapWord
	u.confirm("Generation settings", "Apply", "Cancel", container.NewVBox(help, container.NewGridWithColumns(2, style, length), tempo, swing, key), func(ok bool) {
		if !ok {
			return
		}
		u.reroll = groove.RerollOptions{Bars: lengths[length.SelectedIndex()], KeepTempo: tempo.Checked, KeepSwing: swing.Checked, KeepKey: key.Checked}
		if style.SelectedIndex() > 0 {
			u.reroll.Style = style.Selected
		}
		u.status.SetText("Generation settings · " + style.Selected + " · " + length.Selected)
	})
}
