package desktop

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/groove"
)

// Edit an isolated list so cancel and reset cannot alter the live session.
func (u *UI) mapMacro(slot int) {
	u.finishLiveSlider()
	p := u.session.Project
	if len(p.Tracks) == 0 {
		u.status.SetText("Add a track to map first")
		return
	}
	type route struct {
		track  int
		target string
		depth  float64
	}
	var routes []route
	var names []string
	selected := 0
	for i, t := range p.Tracks {
		names = append(names, fmt.Sprintf("%02d  %s", i+1, t.Name))
		if t.ID == u.selected {
			selected = i
		}
		for _, r := range t.Routes {
			if r.Slot == slot {
				routes = append(routes, route{i, r.Target, r.Depth})
			}
		}
	}
	track := widget.NewSelect(names, nil)
	target := widget.NewSelect(nil, nil)
	track.OnChanged = func(string) {
		t := p.Tracks[track.SelectedIndex()]
		options := []string{"level", "pan", "space"}
		options = append(options, "movement")
		for _, id := range []string{"cutoff", "resonance", "drive", "accent", "env", "sweep", "filter", "offset", "scramble", "decay"} {
			if groove.MacroAssignable(t.Kind, id) {
				options = append(options, id)
			}
		}
		target.SetOptions(options)
		target.SetSelectedIndex(0)
	}
	track.SetSelectedIndex(selected)
	depth := widget.NewSlider(-100, 100)
	depth.Step = 1
	amount := widget.NewLabel("")
	depth.OnChanged = func(v float64) { amount.SetText(fmt.Sprintf("%+.0f%%", v)) }
	depth.SetValue(50)
	rows := container.NewVBox()
	var refresh func()
	refresh = func() {
		rows.RemoveAll()
		if len(routes) == 0 {
			rows.Add(widget.NewLabel("Using automatic targets"))
		}
		for i, r := range routes {
			label := widget.NewLabel(fmt.Sprintf("%s · %s · %+.0f%%", names[r.track], r.target, r.depth*100))
			label.Truncation = fyne.TextTruncateEllipsis
			remove := widget.NewButton("Remove", func() { routes = append(routes[:i], routes[i+1:]...); refresh() })
			rows.Add(container.NewBorder(nil, nil, nil, remove, label))
		}
	}
	refresh()
	add := widget.NewButton("Add / update", func() {
		r := route{track.SelectedIndex(), target.Selected, depth.Value / 100}
		for i, old := range routes {
			if old.track == r.track && old.target == r.target {
				routes[i] = r
				refresh()
				return
			}
		}
		routes = append(routes, r)
		refresh()
	})
	reset := widget.NewButton("Automatic", func() { routes = nil; refresh() })
	help := widget.NewLabel("Mappings replace automatic targets. Negative depth reverses a destination. Space and movement need active effects or LFOs.")
	help.Wrapping = fyne.TextWrapWord
	list := container.NewVScroll(rows)
	list.SetMinSize(fyne.NewSize(0, 128))
	auto := widget.NewCheck("Moves with Auto", nil)
	auto.SetChecked(!u.auto.still[slot])
	content := container.NewVBox(help, container.NewGridWithColumns(2, track, target), container.NewBorder(nil, nil, widget.NewLabel("Depth"), amount, depth), container.NewHBox(add, reset, auto), list)
	u.confirm("Map "+groove.MacroNames[slot], "Apply", "Cancel", content, func(ok bool) {
		if !ok {
			return
		}
		u.auto.still[slot] = !auto.Checked
		u.saveJamSettings()
		u.edit("Map "+groove.MacroNames[slot], func(q *groove.Project) error {
			for i := range q.Tracks {
				t := &q.Tracks[i]
				var keep []groove.MacroRoute
				for _, r := range t.Routes {
					if r.Slot != slot {
						keep = append(keep, r)
					}
				}
				t.Routes = keep
			}
			for _, r := range routes {
				t := q.Track(p.Tracks[r.track].ID)
				if t == nil {
					return fmt.Errorf("track changed while mapping")
				}
				t.Routes = append(t.Routes, groove.MacroRoute{Slot: slot, Target: r.target, Depth: r.depth})
			}
			return nil
		})
	})
}
