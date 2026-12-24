package desktop

import (
	"fmt"
	"math"
	"math/rand/v2"
	"path/filepath"
	"slices"

	"github.com/subbaan/gruvbox/config"
	"github.com/subbaan/gruvbox/groove"
)

// voxHook is a line that is used three times (alpha.91): teased, said and
// called back. It ties together what is on both sides of a mix, or of a return
// to Jam's theme. With neither of those near, it goes by phrases.
type voxHook struct {
	file, line string
	stage      groove.VoxShape // of its next piece: VoxTease, VoxBridge or VoxCallback
	aim        hookAim         // what it is said at
}

type hookAim int

const (
	hookPhrase hookAim = iota
	hookMix
	hookTheme
)

const (
	hookRest   = 2   // other lines, at least, from one hook to the next
	hookAhead  = 36. // bars before a mix or a return at which one may begin
	hookLate   = 10. // and at which it is too late for that
	hookTease  = 24. // bars from the tease to the mix, or a little less
	hookNear   = 128 // a mix or a return within this is worth waiting for
	hookSpaces = 16. // bars from one piece to the next, at least
)

// hookOccasion is the bar at which the next mix begins or the theme returns, if
// one is to come, or 0.
func (u *UI) hookOccasion() (float64, hookAim) {
	state := u.jam.state
	switch {
	case u.mix.from != mixOff:
		return u.mix.next, hookMix
	case state.Return > 0 && u.hasTheme() && u.jam.next > 0:
		return u.jam.next + float64(max(0, state.Return-state.Since)*u.jam.every), hookTheme
	}
	return 0, hookPhrase
}

// hookTick decides whether to begin a hook, and gives one up that has missed its
// moment.
func (u *UI) hookTick(clock float64, auto bool) {
	v := &u.vox
	h := v.hook
	if !auto || v.plain {
		if h != nil {
			u.endHook(math.Floor(clock) + groove.VoxGap(u.jam.rand, v.pace))
		}
		return
	}
	at, aim := u.hookOccasion()
	if h != nil {
		mixing := u.mix.run != nil
		switch {
		case v.sent != nil:
		case mixing && h.stage == groove.VoxTease: // straight to the line
			h.stage, h.aim, v.ready = groove.VoxBridge, hookMix, nil
		case mixing && h.stage == groove.VoxBridge && h.aim == hookMix && clock >= u.mixLands():
			u.endHook(math.Floor(clock) + groove.VoxGap(u.jam.rand, v.pace))
		case mixing || u.conducting():
		case h.stage == groove.VoxBridge && h.aim != hookPhrase && (aim != h.aim || at == 0 || at > clock+2*hookAhead): // it is not to be
			h.aim, v.next = hookPhrase, math.Floor(clock)
		}
		return
	}
	if v.since < hookRest || v.sent != nil || v.want || u.mix.run != nil || u.conducting() || aim == hookMix && at == 0 {
		return
	}
	if at > 0 && at < clock+hookNear {
		if at > clock+hookAhead || at < clock+hookLate || math.Abs(at-v.asked) < hookAhead {
			return
		}
		if v.asked = at; u.jam.rand.IntN(3) > 0 {
			v.hook, v.ready = &voxHook{stage: groove.VoxTease, aim: aim}, nil
			v.next = max(math.Floor(clock), at-hookTease)
		}
		return
	}
	if v.next > 0 && v.next < clock+voxPrepare && v.asked != v.next {
		if v.asked = v.next; u.jam.rand.IntN(2) == 0 {
			v.hook, v.ready = &voxHook{stage: groove.VoxTease}, nil
		}
	}
}

// endHook goes back to other lines, with the next at a bar.
func (u *UI) endHook(next float64) {
	v := &u.vox
	v.hook, v.since, v.next = nil, 0, next
	if v.ready != nil && v.ready.Shape.Hook() {
		v.ready = nil
	}
}

// hookHeard moves on when a piece has rung out.
func (u *UI) hookHeard(s *groove.Vox, clock float64) {
	v := &u.vox
	v.next = math.Ceil(s.Start+s.Voice) + hookSpaces - 1
	switch v.hook.stage {
	case groove.VoxTease:
		v.hook.stage = groove.VoxBridge
	case groove.VoxBridge:
		v.hook.stage = groove.VoxCallback
		if u.mix.run != nil { // in the new groove, once that is all there
			v.next = u.mix.start + float64(u.mix.run.Bars()) + groove.GesturePhrase
		}
	default:
		u.endHook(math.Floor(clock) + groove.VoxGap(u.jam.rand, v.pace))
	}
}

// hookRoom is how many bars there are for the next piece, or 0 if it is too
// early to make it.
func (u *UI) hookRoom(clock float64) float64 {
	h, by := u.vox.hook, u.vox.next
	switch {
	case u.mix.run != nil:
		if h.stage != groove.VoxBridge {
			return 0
		}
		return max(0, u.mixLands()-clock-.5)
	case h.stage == groove.VoxBridge && h.aim == hookMix:
		return 0
	case h.stage == groove.VoxBridge && h.aim == hookTheme:
		if by, _ = u.hookOccasion(); by == 0 {
			return 0
		}
		if by < clock+voxPrepare {
			return max(0, by-clock-.5)
		}
	}
	if by > clock+voxPrepare {
		return 0
	}
	return voxPrepare
}

// hookSpot is the bar at which the piece that is ready should begin, or 0 to
// wait. The line ends as something else begins; the other pieces begin with it.
func (u *UI) hookSpot(clock float64) float64 {
	v := &u.vox
	h, piece := v.hook, v.ready
	line := h.stage == groove.VoxBridge
	words := 0.
	if line {
		words = math.Ceil(piece.Voice*4) / 4
	}
	end := 0.
	switch {
	case u.mix.run != nil:
		if line {
			end = u.mixLands()
		}
	case line && h.aim == hookMix:
	case line && u.auto.gesture != nil:
		end = u.auto.drop
	case u.jam.next == 0 || u.conducting():
	case line && h.aim == hookTheme:
		end, _ = u.hookOccasion()
	default:
		end = u.jamLanding(max(v.next, clock+piece.Lead+words+jamLead))
	}
	if end == 0 || end-words-piece.Lead < clock+jamLead/2 {
		return 0
	}
	return end - words
}

// hookSuits reports whether the piece that is ready is still the one to play. A
// line that comes from afar may no longer have the room.
func (u *UI) hookSuits(clock float64) bool {
	v := &u.vox
	if v.ready.Shape != groove.VoxBridge || v.hook.stage != groove.VoxBridge || u.mix.run == nil {
		return true
	}
	return u.hookSpot(clock) > 0
}

// loadHook makes a piece of a hook ready. The first one chooses the file.
func loadHook(r *rand.Rand, h voxHook, off, recent []string, last groove.VoxEffect, p groove.Project, level, room float64) (*groove.Vox, string, []string, error) {
	pools := [][]string{{h.file}}
	var err error
	if h.file == "" {
		if pools, err = voxChoices(config.VocalsDir, off); err != nil {
			return nil, "", nil, err
		}
	}
	loudness := groove.GrooveLoudness(p) + level
	for range 6 {
		file, said := h.file, recent
		if file == "" {
			if file, said = groove.PickVox(r, pools, recent); file == "" {
				break
			}
		}
		s, e := readLine(file)
		var vox *groove.Vox
		if e == nil {
			line, effect := groove.VoxLine(file), groove.PickHookEffect(r, h.stage, last)
			vox, e = groove.NewVox(line, s, effect, h.stage, p.BPM, loudness)
			if e == nil && vox.Shape == groove.VoxBridge && vox.Lead+vox.Voice > room {
				vox, e = groove.NewVox(line, s, effect, groove.VoxArrive, p.BPM, loudness)
			}
		}
		if e == nil {
			return vox, file, said, nil
		}
		if err = fmt.Errorf("%s: %w", filepath.Base(file), e); h.file != "" {
			break
		}
		for i := range pools {
			pools[i] = slices.DeleteFunc(pools[i], func(f string) bool { return f == file })
		}
	}
	return nil, "", nil, err
}

func (u *UI) toggleVoxHooks() {
	v := &u.vox
	v.plain = !v.plain
	if v.plain && v.hook != nil {
		u.endHook(math.Floor(u.player.BarClock()) + groove.VoxGap(newRand(), v.pace))
	}
	u.autoChanged("Vocal hooks", !v.plain)
	if !v.plain {
		text := "Vocal hooks on"
		if !v.on {
			text += ": they come with Auto vocals"
		}
		u.status.SetText(text)
	}
}
