package desktop

import (
	"fmt"
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/groove"
)

// macroFader is one Perform fader. Its targets are read when the project
// changes and hold IDs, so no pointer survives a snapshot boundary.
type macroFader struct {
	slot    int
	custom  bool
	slider  *widget.Slider
	label   *widget.Label
	targets []groove.MacroTarget
}

// syncMacro reads a fader's targets again and draws it where it stands: at
// the centre, or where Auto has taken it.
func (u *UI) syncMacro(m *macroFader) {
	m.targets, m.custom = groove.MacroTargets(u.session.Project, m.slot)
	if len(m.targets) == 0 {
		m.slider.Disable()
	} else {
		m.slider.Enable()
	}
	u.drawMacro(m)
}

func (u *UI) drawMacro(m *macroFader) {
	if u.liveSlider == m.slider {
		return
	}
	n, at := len(m.targets), math.Round(u.auto.values[m.slot])
	text := fmt.Sprintf("%d target%s", n, plural(n))
	switch {
	case m.custom:
		text = fmt.Sprintf("Mapped · %d", n)
	case n == 0:
		text = "Off"
	}
	if at != 0 && n > 0 {
		text = fmt.Sprintf("Auto %+.0f%%", at)
	}
	setSlider(m.slider, at)
	setLabel(m.label, text)
}

func (u *UI) macroPanel() fyne.CanvasObject {
	u.auto.macros = widget.NewButton("Auto", u.toggleAutoMacros)
	pace := u.paceSelect(&u.auto.pace, func() { u.auto.step = -1 })
	u.auto.hint = widget.NewLabel("")
	help := u.helpButton("Auto moves two or three faders at a time while Jam is on, each over 8 to 16 bars, following Jam as it builds and releases. Your sounds stay as you set them underneath: Undo and Save ignore the movement, and Keep last records it. Drag a fader to take it over; it rests for 16 bars after that. To leave one out, click its name and clear Moves with Auto. Switching Auto off eases them back.\n\n×2, ×3 and ×4 are for a restless groove: the glides are that many times quicker, each step moves one more fader at a time, and they travel further.\n\nDrag from centre to change the sound. Release keeps the change and resets the handle. Undo reverses a drag. Hold excludes a track. Click a macro name to assign destinations.\n\nBrightness and Resonance sweep synth filters. Space adjusts active echoes and reverbs. Drive pushes the 303, Dual and kick. Movement adjusts enabled instrument LFO depths. Percussion rides drum levels around a steady kick. Width pans parts around the kick and lead. Acid moves 303 accent, sweep and envelope together.")
	panel := container.NewVBox(container.NewBorder(nil, nil, container.NewHBox(widget.NewLabelWithStyle("Live macros", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), u.auto.macros, pace), help, u.auto.hint))
	grid := container.NewGridWithColumns(4)
	u.jam.macros = nil
	for i, name := range groove.MacroNames {
		m := &macroFader{slot: i, slider: widget.NewSlider(-100, 100), label: widget.NewLabel("")}
		m.slider.Step = 1
		m.label.Alignment = fyne.TextAlignTrailing
		u.bindLiveSlider(m.slider, func(v float64) {
			setLabel(m.label, fmt.Sprintf("%+.0f%%", v))
			u.takeMacro(i)
			u.edit("Live · "+name, func(p *groove.Project) error { groove.ApplyMacro(p, m.targets, v); return nil })
		})
		ended := m.slider.OnChangeEnded
		m.slider.OnChangeEnded = func(v float64) {
			ended(v)
			if u.window.Canvas().Focused() == m.slider {
				u.window.Canvas().Unfocus()
			}
		}
		u.syncMacro(m)
		u.jam.macros = append(u.jam.macros, m)
		button := widget.NewButton(name, func() { u.mapMacro(i) })
		grid.Add(container.NewVBox(container.NewBorder(nil, nil, button, m.label), m.slider))
	}
	panel.Add(grid)
	u.drawAuto()
	return panel
}
