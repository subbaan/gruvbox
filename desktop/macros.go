package desktop

import (
	"fmt"
	"math"
	"slices"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/groove"
)

var macroNames = []string{"Brightness", "Resonance", "Space", "Drive", "Movement", "Percussion", "Width", "Acid"}
var macroTargets = []string{"cutoff", "resonance", "space", "drive", "movement", "level", "pan", "accent"}
var macroDepth = []float64{.5, .35, .4, .45, .4, .35, .35, .5}

// Read starting values once per drag. Resolve IDs against the editable
// project on every change so no pointer survives a snapshot boundary.
type macroTarget struct {
	track, effect, id         string
	value, span, lower, upper float64
	lfo                       int
}
type macroFader struct {
	slot    int
	slider  *widget.Slider
	label   *widget.Label
	targets []macroTarget
}

func (m *macroFader) add(t groove.Track, id string, depth float64) {
	target := macroTarget{track: t.ID, id: id, span: depth, upper: 1}
	switch id {
	case "level":
		target.value = t.Level
	case "pan":
		target.value = t.Pan
		target.lower = -1
		target.span *= 2
	case "space":
		if t.EffectsBypassed {
			return
		}
		for _, e := range t.Effects {
			if e.Enabled && (e.Kind == groove.Delay || e.Kind == groove.TapeEcho || e.Kind == groove.Reverb) {
				target.effect, target.value = e.ID, e.Parameters["mix"]
				m.targets = append(m.targets, target)
			}
		}
		return
	case "movement":
		for i, l := range t.LFOs {
			if l.Enabled && l.Target != 0 {
				target.lfo, target.value = i, l.Depth
				m.targets = append(m.targets, target)
			}
		}
		return
	default:
		// The assignment list offers only continuous, normalised controls.
		v, ok := t.Parameters[id]
		if !ok || !assignable(t.Kind, id) {
			return
		}
		target.value = v
		if id == "filter" { // the sampler's runs both ways from the middle
			target.lower = -1
			target.span *= 2
		}
	}
	m.targets = append(m.targets, target)
}

func assignable(kind groove.Kind, id string) bool {
	switch id {
	case "cutoff", "resonance":
		if kind == groove.Acid || kind == groove.Dual || kind == groove.SH101 {
			return true
		}
	case "drive":
		return kind == groove.Acid || kind == groove.Dual || kind == groove.Kick
	case "accent", "env", "sweep":
		return kind == groove.Acid
	}
	return kind == groove.Sampler && slices.Contains(samplerMacros, id)
}

// samplerMacros are the sampler's continuous controls.
var samplerMacros = []string{"filter", "resonance", "offset", "scramble", "decay"}

func (m *macroFader) sync(p groove.Project) {
	m.targets = m.targets[:0]
	custom := false
	for _, t := range p.Tracks {
		for _, route := range t.Routes {
			if route.Slot == m.slot {
				custom = true
				if !t.Hold {
					m.add(t, route.Target, route.Depth)
				}
			}
		}
	}
	if !custom {
		side := 1.
		for _, t := range p.Tracks {
			if t.Hold {
				continue
			}
			id, depth := macroTargets[m.slot], macroDepth[m.slot]
			switch id {
			case "level": // keep the kick and lead steady
				switch t.Kind {
				case groove.Acid, groove.Dual, groove.SH101, groove.Kick, groove.Sampler:
					continue
				}
			case "pan":
				if t.Kind == groove.Kick || t.Role == "bass" || t.Role == "lead" {
					continue
				}
				if t.Pan != 0 {
					depth = math.Copysign(min(math.Abs(t.Pan)/2, .35), t.Pan)
				} else {
					depth *= side
					side = -side
				}
			case "accent":
				m.add(t, "sweep", .35)
				m.add(t, "env", .3)
			}
			m.add(t, id, depth)
		}
	}
	setSlider(m.slider, 0)
	text := "Off"
	if n := len(m.targets); n == 0 {
		m.slider.Disable()
	} else {
		m.slider.Enable()
		text = fmt.Sprintf("%d target%s", n, plural(n))
	}
	if custom {
		text = fmt.Sprintf("Mapped · %d", len(m.targets))
	}
	setLabel(m.label, text)
}

func (m *macroFader) apply(p *groove.Project, v float64) error {
	for _, a := range m.targets {
		t := p.Track(a.track)
		if t == nil || t.Hold {
			continue
		}
		val := max(a.lower, min(a.upper, a.value+a.span*v/100))
		switch a.id {
		case "level":
			t.Level = val
		case "pan":
			t.Pan = val
		case "movement":
			t.LFOs[a.lfo].Depth = val
		case "space":
			if e := t.Effect(a.effect); e != nil && e.Enabled && !t.EffectsBypassed {
				e.Parameters["mix"] = val
			}
		default:
			t.Parameters[a.id] = val
		}
	}
	return nil
}

func (u *UI) macroPanel() fyne.CanvasObject {
	help := u.helpButton("Drag from centre to change the sound. Release keeps the change and resets the handle. Undo reverses a drag. Hold excludes a track. Click a macro name to assign destinations.\n\nBrightness and Resonance sweep synth filters. Space adjusts active echoes and reverbs. Drive pushes the 303, Dual and kick. Movement adjusts enabled instrument LFO depths. Percussion rides drum levels around a steady kick. Width pans parts around the kick and lead. Acid moves 303 accent, sweep and envelope together.")
	panel := container.NewVBox(container.NewBorder(nil, nil, widget.NewLabelWithStyle("Live macros", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), help, widget.NewLabel("Click a name to map · H protects a track")))
	grid := container.NewGridWithColumns(4)
	u.jam.macros = nil
	for i, name := range macroNames {
		m := &macroFader{slot: i, slider: widget.NewSlider(-100, 100), label: widget.NewLabel("")}
		m.slider.Step = 1
		m.label.Alignment = fyne.TextAlignTrailing
		u.bindLiveSlider(m.slider, func(v float64) {
			setLabel(m.label, fmt.Sprintf("%+.0f%%", v))
			u.edit("Live · "+name, func(p *groove.Project) error { return m.apply(p, v) })
		})
		ended := m.slider.OnChangeEnded
		m.slider.OnChangeEnded = func(v float64) {
			ended(v)
			if u.window.Canvas().Focused() == m.slider {
				u.window.Canvas().Unfocus()
			}
		}
		m.sync(u.session.Project)
		u.jam.macros = append(u.jam.macros, m)
		button := widget.NewButton(name, func() { u.mapMacro(i) })
		grid.Add(container.NewVBox(container.NewBorder(nil, nil, button, m.label), m.slider))
	}
	panel.Add(grid)
	return panel
}
