package desktop

import (
	"math"
	"math/rand/v2"
	"testing"

	"fyne.io/fyne/v2/test"
	"github.com/subbaan/gruvbox/groove"
)

// hookUI has vocals that are ready for a hook.
func hookUI(t *testing.T, seed uint64) *UI {
	t.Helper()
	u := voxUI(t, seed, someLines...)
	u.vox.plain, u.vox.on, u.vox.pace = false, true, groove.AutoPaces
	u.setJam(true)
	u.togglePlay()
	playBars(u, 1, nil)
	return u
}

// hearHook plays on until a hook has been called back, and returns its pieces.
func hearHook(t *testing.T, u *UI, bars int, each func()) (pieces []*groove.Vox) {
	t.Helper()
	var last *groove.Vox
	for range bars {
		playBars(u, 1, func() {
			if s := u.vox.sent; s != nil && s != last {
				if last = s; s.Shape.Hook() {
					pieces = append(pieces, s)
				} else if u.vox.hook != nil {
					t.Fatalf("%q in the middle of a hook", s.Line)
				}
			}
			if each != nil {
				each()
			}
		})
		if n := len(pieces); n > 0 && pieces[n-1].Shape == groove.VoxCallback && u.vox.hook == nil {
			return
		}
	}
	t.Fatalf("no whole hook in %d bars: %d pieces, %+v", bars, len(pieces), u.vox.hook)
	return
}

func sameLine(t *testing.T, pieces []*groove.Vox) {
	t.Helper()
	for i, p := range pieces {
		if p.Line != pieces[0].Line {
			t.Errorf("%q and %q in one hook", pieces[0].Line, p.Line)
		}
		if i > 0 && p.Effect == pieces[i-1].Effect {
			t.Errorf("%s twice running", groove.VoxEffectNames[p.Effect])
		}
	}
}

// TestHooksTieAMixTogether tries every style of mix, which land at different
// times.
func TestHooksTieAMixTogether(t *testing.T) {
	was := pickMixStyle
	t.Cleanup(func() { pickMixStyle = was })
	style := groove.MixBlend
	pickMixStyle = func(*rand.Rand, groove.Project, groove.MixSource, []groove.MixStyle) groove.MixStyle { return style }
	u := hookUI(t, 21)
	u.mix.from, u.mix.every, u.mix.vary = mixNew, 64, true
	for n := range len(groove.MixStyleNames) {
		style = groove.MixStyle(n)
		u.mix.plan, u.vox.since, u.vox.asked = nil, hookRest, 0
		starts, lands, clear := 0., 0., 0.
		for tries := 0; u.vox.hook == nil; tries++ { // two in three mixes have one
			if playBars(u, 1, nil); tries > 600 {
				t.Fatal("no hook")
			}
			u.vox.since = hookRest
		}
		u.mix.plan = nil
		pieces := hearHook(t, u, 120, func() {
			if u.mix.run != nil && starts == 0 {
				starts, lands = u.mix.start, u.mixLands()
				clear = starts + float64(u.mix.run.Bars())
				if u.mix.run.Style != style {
					t.Logf("a %s and not a %s, which it cannot be", u.mix.run.Style.Name(), style.Name())
				}
			}
		})
		if len(pieces) != 3 {
			t.Fatalf("%s: %d pieces", style.Name(), len(pieces))
		}
		sameLine(t, pieces)
		tease, line, back := pieces[0], pieces[1], pieces[2]
		if tease.Start < starts-32 || tease.Start+tease.Voice > starts || math.Mod(tease.Start, 8) != 0 {
			t.Errorf("%s: teased at %.2f, for a mix at %.0f", style.Name(), tease.Start, starts)
		}
		if left := lands - line.Start - line.Voice; left < 0 || left > .25 {
			t.Errorf("%s: the line ends %.2f bars before the bass lands", style.Name(), left)
		}
		if back.Start < clear || back.Start > clear+24 || math.Mod(back.Start, 8) != 0 {
			t.Errorf("%s: called back at %.2f, after a mix until %.0f", style.Name(), back.Start, clear)
		}
	}
}

func TestHooksWithoutAMix(t *testing.T) {
	u := hookUI(t, 22)
	u.vox.since, u.vox.hook, u.vox.ready = hookRest, &voxHook{stage: groove.VoxTease}, nil
	u.vox.next = 8
	pieces := hearHook(t, u, 90, nil)
	if len(pieces) != 3 {
		t.Fatal(len(pieces), "pieces")
	}
	sameLine(t, pieces)
	for i := range 2 {
		if gap := pieces[i+1].Start - pieces[i].Start; gap < 12 || gap > 33 {
			t.Errorf("%.1f bars between pieces", gap)
		}
	}
	if u.vox.since != 0 {
		t.Fatal("the next hook does not wait")
	}
	// A line of the user's own does not disturb one.
	u.vox.hook, u.vox.next = &voxHook{stage: groove.VoxTease}, math.Floor(u.player.BarClock())+8
	for u.vox.hook.stage == groove.VoxTease {
		playBars(u, 1, nil)
	}
	line := u.vox.hook.line
	test.Tap(u.vox.drop)
	playBars(u, 1.5, nil)
	if s := u.vox.sent; s == nil || s.Shape.Hook() || u.vox.hook == nil {
		t.Fatalf("Drop one gave %+v", s)
	}
	// Hooks off: the rest of it does not come.
	test.Tap(u.vox.hooks)
	playBars(u, .5, nil)
	if u.vox.hook != nil || !u.vox.plain {
		t.Fatal("still a hook", line)
	}
	u.vox.plain = false
	u.loadJamSettings()
	if !u.vox.plain {
		t.Fatal("the button was not remembered")
	}
}

func TestHooksLeadUpToTheTheme(t *testing.T) {
	u := hookUI(t, 23)
	u.jam.state.Return, u.jam.state.Amount = 6, groove.JamWild
	due := 0.
	for tries := 0; u.vox.hook == nil; tries++ {
		if playBars(u, 1, nil); tries > 600 {
			t.Fatal("no hook")
		}
		u.vox.since = hookRest
	}
	if u.vox.hook.aim != hookTheme {
		t.Fatal("aimed at", u.vox.hook.aim)
	}
	pieces := hearHook(t, u, 120, func() {
		if at, aim := u.hookOccasion(); aim == hookTheme && u.vox.sent != nil && u.vox.sent.Shape == groove.VoxBridge && due == 0 {
			due = at
		}
	})
	sameLine(t, pieces)
	if len(pieces) != 3 || due == 0 || due-pieces[1].Start-pieces[1].Voice > .25 || due < pieces[1].Start {
		t.Fatalf("%d pieces, the line at %.2f for a return at %.0f", len(pieces), pieces[1].Start, due)
	}
}

// TestHooksAreATreat counts them over a long jam with everything on.
func TestHooksAreATreat(t *testing.T) {
	u := hookUI(t, 24)
	u.auto.conduct, u.auto.cues, u.touch.on, u.touch.pace = true, 2, true, 2
	u.mix.from, u.mix.every = mixNew, 64
	var last *groove.Vox
	lines, pieces, hooks := 0, 0, 0
	playBars(u, 520, func() {
		if s := u.vox.sent; s != nil && s != last {
			last = s
			switch {
			case !s.Shape.Hook():
				lines++
			case s.Shape == groove.VoxBridge || s.Shape == groove.VoxArrive:
				hooks++
				pieces++
			default:
				pieces++
			}
		}
	})
	t.Logf("%d hooks, %d pieces, %d other lines", hooks, pieces, lines)
	if hooks < 1 || lines < 2*(hooks-1) || lines < 6 || pieces > 3*hooks+2 {
		t.Fatal("too many or too few")
	}
}
