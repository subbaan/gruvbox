package groove

import (
	"maps"
	"math"
	"slices"
)

// The eight Perform faders (live macros). Each moves several controls at
// once, relative to where they are: the automatic targets below, or the
// tracks' own routes (MacroRoute).

const MacroCount = 8

const (
	Brightness = iota
	ResonanceMacro
	Space
	DriveMacro
	Movement
	Percussion
	Width
	AcidMacro
)

var MacroNames = [MacroCount]string{"Brightness", "Resonance", "Space", "Drive", "Movement", "Percussion", "Width", "Acid"}
var macroControls = [MacroCount]string{"cutoff", "resonance", "space", "drive", "movement", "level", "pan", "accent"}
var macroDepth = [MacroCount]float64{.5, .35, .4, .45, .4, .35, .35, .5}

// MacroTarget is one control a fader moves: where it starts and how far a
// full travel takes it. It names its track and effect by ID, so it holds no
// pointer into a project.
type MacroTarget struct {
	Track, effect, ID         string
	value, span, lower, upper float64
	lfo                       int
}

// MacroAssignable reports whether a fader can be mapped to a control. Only
// continuous, normalised ones can.
func MacroAssignable(kind Kind, id string) bool {
	switch id {
	case "cutoff", "resonance":
		if kind.synthPart() {
			return true
		}
	case "drive":
		return kind == Acid || kind == Dual || kind == Kick
	case "accent", "env", "sweep":
		return kind == Acid
	}
	return kind == Sampler && slices.Contains(samplerMacros, id)
}

// samplerMacros are the sampler's continuous controls.
var samplerMacros = []string{"filter", "resonance", "offset", "scramble", "decay"}

func macroTarget(targets []MacroTarget, t Track, id string, depth float64) []MacroTarget {
	target := MacroTarget{Track: t.ID, ID: id, span: depth, upper: 1}
	switch id {
	case "level":
		target.value = t.Level
	case "pan":
		target.value = t.Pan
		target.lower = -1
		target.span *= 2
	case "space":
		if t.EffectsBypassed {
			return targets
		}
		for _, e := range t.Effects {
			if e.Enabled && (e.Kind == Delay || e.Kind == TapeEcho || e.Kind == Reverb) {
				target.effect, target.value = e.ID, e.Parameters["mix"]
				targets = append(targets, target)
			}
		}
		return targets
	case "movement":
		for i, l := range t.LFOs {
			if l.Enabled && l.Target != 0 {
				target.lfo, target.value = i, l.Depth
				targets = append(targets, target)
			}
		}
		return targets
	default:
		v, ok := t.Parameters[id]
		if !ok || !MacroAssignable(t.Kind, id) {
			return targets
		}
		target.value = v
		if id == "filter" { // the sampler's runs both ways from the middle
			target.lower = -1
			target.span *= 2
		}
	}
	return append(targets, target)
}

// MacroTargets lists what a fader moves in p, and whether that is a mapping
// the user made. Held tracks are left out. Any mapping replaces the automatic
// targets, even if every track it names is held.
func MacroTargets(p Project, slot int) (targets []MacroTarget, custom bool) {
	for _, t := range p.Tracks {
		for _, route := range t.Routes {
			if route.Slot == slot {
				custom = true
				if !t.Hold {
					targets = macroTarget(targets, t, route.Target, route.Depth)
				}
			}
		}
	}
	if custom {
		return targets, true
	}
	side := 1.
	for _, t := range p.Tracks {
		if t.Hold {
			continue
		}
		id, depth := macroControls[slot], macroDepth[slot]
		switch id {
		case "level": // keep the kick and lead steady
			if t.Kind.synthPart() || t.Kind == Kick || t.Kind == Sampler {
				continue
			}
		case "pan":
			if t.Kind == Kick || t.Role == "bass" || t.Role == "lead" {
				continue
			}
			if t.Pan != 0 {
				depth = math.Copysign(min(math.Abs(t.Pan)/2, .35), t.Pan)
			} else {
				depth *= side
				side = -side
			}
		case "accent":
			targets = macroTarget(targets, t, "sweep", .35)
			targets = macroTarget(targets, t, "env", .3)
		}
		targets = macroTarget(targets, t, id, depth)
	}
	return targets, false
}

// ApplyMacro moves targets by percent of a fader's travel, -100 to 100.
func ApplyMacro(p *Project, targets []MacroTarget, percent float64) {
	for _, a := range targets {
		t := p.Track(a.Track)
		if t == nil || t.Hold {
			continue
		}
		val := max(a.lower, min(a.upper, a.value+a.span*percent/100))
		switch a.ID {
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
			t.Parameters[a.ID] = val
		}
	}
}

// MacroValues are fader positions in percent, 0 at the centre.
type MacroValues [MacroCount]float64

// Over returns p as it sounds with the faders at these values. p is not
// changed; the copy shares its patterns. Unlike a drag, faders that move by
// themselves keep controls inside the ranges Jam keeps, and never raise a level.
func (values MacroValues) Over(p Project) Project {
	if values == (MacroValues{}) {
		return p
	}
	p = p.cloneControls()
	for slot, percent := range values {
		if percent == 0 {
			continue
		}
		targets, _ := MacroTargets(p, slot)
		for i := range targets {
			targets[i].keepMusical(&p)
		}
		ApplyMacro(&p, targets, percent)
	}
	return p
}

// keepMusical narrows a target's range. A control the user set outside the
// range stays reachable: it is only kept from going further out.
func (a *MacroTarget) keepMusical(p *Project) {
	limits, ok := jamRanges[a.ID]
	switch a.ID {
	case "level":
		limits, ok = span{0, a.value}, true
	case "movement":
		limits, ok = span{0, .8}, true
	case "pan":
		limits, ok = span{-.8, .8}, true
	case "space":
		if e := p.Track(a.Track).Effect(a.effect); e != nil {
			limits, ok = jamMixes[e.Kind]
		}
	}
	if ok {
		a.lower, a.upper = max(a.lower, min(a.value, limits[0])), min(a.upper, max(a.value, limits[1]))
	}
}

// cloneControls copies what a fader can change and shares the rest.
func (p Project) cloneControls() Project {
	p.Tracks = slices.Clone(p.Tracks)
	for i := range p.Tracks {
		t := &p.Tracks[i]
		t.Parameters, t.Effects = maps.Clone(t.Parameters), cloneEffects(t.Effects)
	}
	return p
}
