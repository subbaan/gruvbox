package groove

import (
	"math"

	"github.com/subbaan/gruvbox/dsp"
)

// Target numbers are saved in projects. Append after each voice's original
// targets. The same table drives the menus and the audio-side routing.
type trackDestination struct{ name, id string }

var trackDestinations = func() map[Kind][]trackDestination {
	targets := make(map[Kind][]trackDestination)
	for _, kind := range Kinds {
		var list []trackDestination
		for _, name := range voiceTargets(kind) {
			list = append(list, trackDestination{name, ""})
		}
		add := func(name, id string) { list = append(list, trackDestination{name, id}) }
		add("Pan", "pan")
		switch kind {
		case Acid:
			add("Decay", "decay")
			add("Drive", "drive")
		case Dual:
			add("Amp attack", "amp_attack")
			add("Amp decay", "amp_decay")
			add("Amp release", "amp_release")
			add("Filter attack", "filter_attack")
			add("Filter decay", "filter_decay")
			add("Filter release", "filter_release")
		case SH101:
			add("Attack", "attack")
			add("Decay", "decay")
			add("Release", "release")
		default:
			add("Volume", "volume")
		}
		if kind == Sampler {
			add("Filter", "filter")
			add("Pitch", "bend")
			add("Start offset", "offset")
			add("Decay", "decay")
			add("Resonance", "resonance")
		}
		if kind.synthPart() {
			add("Accent amount", "accent")
			add("Noise level", "noise")
		}
		targets[kind] = list
	}
	return targets
}()

func LFOTargets(kind Kind) []string {
	targets := trackDestinations[kind]
	names := make([]string, len(targets))
	for i, target := range targets {
		names[i] = target.name
	}
	return names
}

type trackRoute struct {
	lfo         *dsp.LFO
	id          string
	base, depth float64
}

// A shared route borrows the voice LFO and disables its native destination,
// so it advances once per sample and still gets step and note triggers.
func (v *voice) routeLFOs(t Track) [2]LFO {
	native := t.LFOs
	targets := trackDestinations[t.Kind]
	lfos := v.lfos()
	v.routed = false
	v.controlFrame = 0
	bent := v.bend != 0
	for i, c := range native {
		old := v.routes[i]
		v.routes[i] = trackRoute{}
		if c.Target < 0 || c.Target >= len(targets) || targets[c.Target].id == "" {
			continue
		}
		native[i].Target, native[i].Enabled = 0, false
		if !c.Enabled {
			continue
		}
		id := targets[c.Target].id
		v.routes[i] = trackRoute{lfos[i], id, t.Parameters[id], c.Depth}
		v.routed = true
		bent = bent && id != "bend"
		if old.lfo == nil {
			lfos[i].SetPhaseReset(float32(c.Phase))
			lfos[i].Reset()
		}
	}
	if bent {
		v.setParameter("bend", 0) // the LFO that was bending it has gone
	}
	return native
}

// Remember the current knob or step lock separately from the modulated value.
func (v *voice) parameter(id string, value float64) {
	if v.routed {
		for i := range v.routes {
			if v.routes[i].id == id {
				v.routes[i].base = value
				v.controlFrame = 0
			}
		}
	}
	v.setParameter(id, value)
}

func (v *voice) trackModulation() (pan, volume float64) {
	var values [2]float64
	for i, r := range v.routes {
		if r.lfo != nil {
			values[i] = float64(r.lfo.Process()) * r.depth
		}
	}
	if v.routes[0].id == v.routes[1].id {
		values[0] += values[1]
		values[1] = 0
	}
	for i, r := range v.routes {
		if r.lfo == nil || i == 1 && r.id == v.routes[0].id {
			continue
		}
		switch r.id {
		case "pan":
			pan = values[i]
		case "volume":
			volume = values[i]
		default:
			// Recompute envelope coefficients at control rate. Time controls
			// scale by ratio, just like the logarithmic sound panel sliders.
			if v.controlFrame == 0 && (r.depth > 0 || v.routes[1].id == r.id && v.routes[1].depth > 0) {
				value := max(0, min(1, r.base+values[i]*.5))
				switch r.id {
				case "filter":
					value = max(-1, min(1, r.base+values[i]))
				case "bend": // an octave each way at full depth
					value = values[i] * 12
				}
				if TimeParameter(v.kind, r.id) {
					value = r.base * math.Exp2(3*values[i])
				}
				if v.acid != nil && r.id == "decay" {
					v.acid.SetModulatedDecay(float32(value))
				} else {
					v.setParameter(r.id, value)
				}
			}
		}
	}
	v.controlFrame = (v.controlFrame + 1) % 8
	return
}
