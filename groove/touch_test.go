package groove

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

const touchBPM = 120.
const touchBar = 2 * SampleRate // frames in a bar at 120 BPM

// touchMix is ten bars of a groove, as the live bus gets it.
func touchMix(t *testing.T) []float32 {
	t.Helper()
	p, _ := RandomGroove(rand.New(rand.NewPCG(4, 2)))
	p.BPM = touchBPM
	for i := range p.Tracks { // the same in every bar
		p.Tracks[i].Mute = p.Tracks[i].Kind != Kick && !p.Tracks[i].Kind.synthPart()
	}
	player := NewPlayer()
	player.Publish(p)
	player.SetPlaying(true)
	out := make([]float32, 10*touchBar*2)
	for at := 0; at < len(out); at += BlockSize * 2 {
		player.renderMix(out[at:min(len(out), at+BlockSize*2)])
	}
	return out
}

// touched plays a mix with a touch, in blocks that fit nowhere.
func touched(mix []float32, touch *Touch, held LiveEffect) []float32 {
	b := new(liveBus)
	b.touch.Store(touch)
	b.request.Store(uint32(held))
	out := slices.Clone(mix)
	const size = 251 * 2
	for at := 0; at < len(out); at += size {
		b.process(out[at:min(len(out), at+size)], touchBPM, float64(at/2)/touchBar)
	}
	return out
}

// between is a part of a mix, in bars.
func between(mix []float32, from, to float64) []float32 {
	return mix[int(from*touchBar)*2 : int(to*touchBar)*2]
}

// loud is the level in dB, of the lows alone or of everything.
func loud(mix []float32, lows bool) float64 {
	var one, two, sum float64
	a := 1 - math.Exp(-2*math.Pi*80/SampleRate)
	for i := 0; i < len(mix); i += 2 {
		x := float64(mix[i]+mix[i+1]) / 2
		if lows {
			one += a * (x - one)
			two += a * (one - two)
			x = two
		}
		sum += x * x
	}
	return 10 * math.Log10(sum/float64(len(mix)/2)+1e-12)
}

func TestTouchesLeaveEverythingElseAlone(t *testing.T) {
	mix := touchMix(t)
	for kind := range TouchKind(len(TouchNames)) {
		touch := NewTouch(kind, 4, 8)
		out := touched(mix, touch, Dry)
		if !slices.Equal(between(out, 0, touch.Start()), between(mix, 0, touch.Start())) {
			t.Errorf("%s changes what comes before it", touch.Name())
		}
		if slices.Equal(between(out, touch.Start(), 8), between(mix, touch.Start(), 8)) {
			t.Errorf("%s does nothing", touch.Name())
		}
		if kind == EchoOut { // rings on, and is quiet by then
			if d := loud(between(out, 8, 9), false) - loud(between(mix, 8, 9), false); math.Abs(d) > 1 {
				t.Errorf("the echo changes the next bar by %.1f dB", d)
			}
		} else if !slices.Equal(between(out, 8, 10), between(mix, 8, 10)) {
			t.Errorf("%s is not over on the downbeat", touch.Name())
		}
		for beat := touch.Start(); beat < 9.9; beat += .25 {
			if d := loud(between(out, beat, beat+.25), false) - loud(between(mix, beat, beat+.25), false); d > 1 {
				t.Errorf("%s is %.1f dB louder at bar %.2f", touch.Name(), d, beat)
			}
		}
		for _, v := range out {
			if math.IsNaN(float64(v)) {
				t.Fatalf("%s is unstable", touch.Name())
			}
		}
	}
}

func TestTouchesTakeOutTheBass(t *testing.T) {
	mix := touchMix(t)
	lost := func(kind TouchKind, from, to float64) float64 {
		out := touched(mix, NewTouch(kind, 4, 8), Dry)
		return loud(between(mix, from, to), true) - loud(between(out, from, to), true)
	}
	if d := lost(BassDip, 5, 7.9); d < 4 || d > 14 {
		t.Errorf("a dip takes %.1f dB off the lows", d)
	}
	if d := lost(BassKill, 4.1, 7.9); d < 18 {
		t.Errorf("a kill takes only %.1f dB off the lows", d)
	}
	early, late := lost(FilterRide, 4, 5), lost(FilterRide, 7, 7.9)
	if early > 12 || late < 25 {
		t.Errorf("the ride takes %.1f dB off the lows, then %.1f", early, late)
	}
}

func TestTouchesOfTheLastBeats(t *testing.T) {
	mix := touchMix(t)
	gap := touched(mix, NewTouch(Gap, 0, 8), Dry)
	for _, v := range between(gap, 7.76, 7.99) {
		if v != 0 {
			t.Fatal("the gap is not silent")
		}
	}
	echo := loud(between(touched(mix, NewTouch(EchoOut, 0, 8), Dry), 7.76, 7.99), false) - loud(between(mix, 7.76, 7.99), false)
	if echo > -3 || echo < -30 {
		t.Fatalf("the echo rings at %.1f dB", echo)
	}
	// The roll repeats the first half of the bar's first beat, then quarters
	// and eighths of it. Its low cut is another matter, so leave that out.
	touch := *NewTouch(RollUp, 0, 8)
	touch.low = nil
	roll := touched(mix, &touch, Dry)
	const beat = touchBar / 4
	at := func(bar float64, frames int) []float32 { return between(roll, bar, 8)[:frames*2] }
	for _, r := range []struct {
		beat   float64
		pieces int
	}{{7.25, 2}, {7.5, 4}, {7.75, 8}} {
		size := beat / r.pieces
		first := slices.Clone(at(r.beat, size))
		again := between(roll, r.beat, 8)[size*2 : size*4]
		middle := first[fadeFrames*4 : len(first)-fadeFrames*4]
		if !slices.Equal(middle, again[fadeFrames*4:len(first)-fadeFrames*4]) || loud(middle, false) < -90 {
			t.Fatalf("no roll at bar %.2f", r.beat)
		}
		for i, v := range between(mix, 7, 8)[fadeFrames*4 : len(first)-fadeFrames*4] {
			if math.Abs(float64(v*rollGain-middle[i])) > 1e-6 {
				t.Fatalf("something else rolls at bar %.2f", r.beat)
			}
		}
	}
}

// A hand on the pads goes before a touch.
func TestHeldEffectsAndTouches(t *testing.T) {
	mix := touchMix(t)
	for _, held := range []LiveEffect{FilterSweep, LowCut, LoopRoll, EchoCut} {
		if !slices.Equal(touched(mix, NewTouch(Gap, 0, 8), held), touched(mix, nil, held)) {
			t.Errorf("a touch gets into effect %d", held)
		}
	}
	if d := loud(mix, true) - loud(touched(mix, nil, LowCut), true); d < 18 {
		t.Errorf("Low cut takes only %.1f dB off the lows", d)
	}
	b := new(liveBus)
	out := make([]float32, SampleRate*2)
	for _, fx := range []LiveEffect{LowCut, LoopRoll, EchoCut} {
		copy(out, mix)
		b.process(out, touchBPM, 0)
		b.request.Store(uint32(fx))
		copy(out, mix)
		b.process(out, touchBPM, 0)
		if slices.Equal(out, mix[:len(out)]) {
			t.Errorf("effect %d does nothing", fx)
		}
		b.request.Store(uint32(Dry))
		for range 9 { // an echo takes 16 repeats to go
			copy(out, mix)
			b.process(out, touchBPM, 0)
		}
		if !slices.Equal(out, mix[:len(out)]) {
			t.Errorf("effect %d is stuck", fx)
		}
	}
}

func TestTouchInThePlayer(t *testing.T) {
	p := NewProject()
	p.BPM = touchBPM
	for i := range p.Tracks[2].Patterns[0].Steps { // a kick that never pauses for long
		p.Tracks[2].Patterns[0].Steps[i].Active = true
	}
	player := NewPlayer()
	player.EnableLiveBus()
	player.Publish(p)
	player.SetTouch(NewTouch(Gap, 0, 2))
	block := make([]float32, BlockSize*2)
	render := func(bars float64) (out []float32) {
		for range int(bars*touchBar)/BlockSize + 1 {
			player.Render(block)
			out = append(out, block...)
		}
		return
	}
	if player.SetPlaying(true); loud(render(1.9)[touchBar*2:], false) < -60 {
		t.Fatal("no sound")
	}
	// Starting the transport ended the touch from before it.
	if player.bus.touch.Load() != nil {
		t.Fatal("a touch outlived the transport")
	}
	player.SetPlaying(false)
	render(.1)
	player.SetPlaying(true)
	render(0)
	player.SetTouch(NewTouch(Gap, 0, 2))
	out := render(3)
	first, last := -1, -1
	for i := touchBar * 2; i < len(out); i += 2 {
		if out[i] == 0 {
			if first < 0 {
				first = i / 2
			}
			last = i / 2
		} else if first >= 0 && i/2 > last+2000 {
			break
		}
	}
	// One block went by before; the limiter looks ahead by masterLatency.
	from, to := first+BlockSize-masterLatency, last+BlockSize-masterLatency
	if math.Abs(float64(from)-1.75*touchBar) > fadeFrames+8 || math.Abs(float64(to)-(2*touchBar-touchRelease)) > 8 {
		t.Fatalf("silent from bar %.4f to %.4f", float64(from)/touchBar, float64(to)/touchBar)
	}
	for kind := range TouchKind(len(TouchNames)) {
		player.SetPlaying(false)
		render(.1)
		player.SetPlaying(true)
		render(0)
		player.SetTouch(NewTouch(kind, 1, 1))
		if n := testing.AllocsPerRun(touchBar/BlockSize+100, func() { player.Render(block) }); n != 0 {
			t.Fatalf("%s allocates %v times", TouchNames[kind], n)
		}
	}
}

func TestPickTouch(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for amount := JamGentle; amount <= JamWild; amount++ {
		seen := map[TouchKind]int{}
		var last *Touch
		for range 2000 {
			next := PickTouch(r, amount, last, 64, 8, false)
			if next == nil || next.End != 64 || next.Bars > 8 {
				t.Fatalf("%+v", next)
			}
			if amount != JamGentle && last != nil && next.Kind == last.Kind {
				t.Fatalf("%s twice running", next.Name())
			}
			seen[next.Kind]++
			last = next
		}
		if want := [3]int{1, 4, 5}[amount]; len(seen) != want {
			t.Errorf("%s has %d kinds: %v", JamAmounts[amount], len(seen), seen)
		}
		if amount == JamEvolving && (seen[RollUp] > 0 || seen[Gap] > 0) {
			t.Error("Evolving is as bold as Wild")
		}
		gaps := 0.
		for range 1000 {
			gap := TouchGap(r, amount, 1)
			if math.Mod(gap, GesturePhrase) != 0 {
				t.Fatal(gap)
			}
			gaps += gap / 1000
			if quick := TouchGap(r, amount, AutoPaces); quick < GesturePhrase || quick > 24 {
				t.Fatal(quick)
			}
		}
		if want := [3]float64{96, 64, 40}[amount]; math.Abs(gaps-want) > 2 {
			t.Errorf("%s: every %.0f bars", JamAmounts[amount], gaps)
		}
	}
	for range 200 {
		if touch := PickTouch(r, JamWild, nil, 8, 1, true); touch == nil || touch.Bars > 1 {
			t.Fatalf("%+v does not fit in a bar", touch)
		}
	}
	if touch := PickTouch(r, JamGentle, nil, 8, 1, false); touch != nil {
		t.Fatalf("%+v does not fit in a bar", touch)
	}
}
