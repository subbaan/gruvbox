package groove

import (
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"sync"
	"testing"
)

func allFaders(on bool) (ready [MacroCount]bool) {
	for i := range ready {
		ready[i] = on
	}
	return
}

func TestDriftGlidesAFewFadersSmoothly(t *testing.T) {
	for _, amount := range []JamAmount{JamGentle, JamEvolving, JamWild} {
		for pace := 1; pace <= AutoPaces; pace++ {
			d := Drift{Rand: rand.New(rand.NewPCG(uint64(amount), 9))}
			travel, name := autoTravel(amount, pace), fmt.Sprintf("%s ×%d", JamAmounts[amount], pace)
			var furthest [MacroCount]float64
			last, still, turns := d.Values(), 0, 0
			for i := 0; i < 8*pace*600; i++ {
				d.Advance(1./float64(8*pace), amount, pace, i/(384*pace)%2 == 0, allFaders(true))
				values := d.Values()
				moving := 0
				for n, v := range values {
					step := math.Abs(v - last[n])
					if step > 0 {
						moving++
					}
					// A glide has at least 64 steps, however far or quick.
					if step > 2*travel*1.5/64+1e-9 {
						t.Fatalf("%s: %s jumped by %.1f", name, MacroNames[n], step)
					}
					if math.Abs(v) > travel*driftFaders[n].reach+1e-9 || driftFaders[n].dips && v > 0 {
						t.Fatalf("%s: %s went to %.1f", name, MacroNames[n], v)
					}
					furthest[n] = max(furthest[n], math.Abs(v))
				}
				turns += moving
				if moving > autoMoving(amount, pace) {
					t.Fatalf("%s: %d faders moving at once", name, moving)
				}
				if moving == 0 {
					still++
				}
				last = values
			}
			for n, v := range furthest {
				if v < travel*driftFaders[n].reach*.5 {
					t.Errorf("%s: %s only reached %.1f in 600 bars", name, MacroNames[n], v)
				}
			}
			if still > 8*pace*60 {
				t.Errorf("%s: nothing moved for %d of 600 bars", name, still/8/pace)
			}
			t.Logf("%s: travel %.0f%%, %.1f faders moving on average", name, travel, float64(turns)/float64(8*pace*600))
		}
	}
}

func TestDriftEasesHomeAndGivesWay(t *testing.T) {
	d := Drift{Rand: rand.New(rand.NewPCG(3, 4))}
	for range 8 * 40 {
		d.Advance(1./8, JamWild, 1, true, allFaders(true))
	}
	values := d.Values()
	slot := slices.IndexFunc(values[:], func(v float64) bool { return v != 0 })
	if slot < 0 {
		t.Fatal("nothing drifted")
	}
	d.Take(slot)
	if d.Values()[slot] != 0 {
		t.Fatal("a taken fader kept its offset")
	}
	for range int(8 * driftRest) {
		if d.Values()[slot] != 0 {
			t.Fatal("a taken fader moved before its rest was over")
		}
		d.Advance(1./8, JamWild, 1, true, allFaders(true))
	}
	for range int(8 * (driftHome + 1)) {
		d.Advance(1./8, JamWild, 1, true, allFaders(false))
	}
	if d.Values() != (MacroValues{}) {
		t.Fatal("faders did not ease back", d.Values())
	}
}

func TestMacroOverlayLeavesTheProjectAndHeldTracksAlone(t *testing.T) {
	p, _ := RandomGroove(rand.New(rand.NewPCG(8, 2)))
	p.Tracks[0].Hold = true
	p.Tracks[0].Parameters["cutoff"] = .97
	before := p.Clone()
	values := MacroValues{70, -70, 70, 70, 70, -70, 70, 70}
	heard := values.Over(p)
	if !reflect.DeepEqual(p, before) {
		t.Fatal("the overlay edited the project")
	}
	if reflect.DeepEqual(heard, before) {
		t.Fatal("the overlay did nothing")
	}
	if !reflect.DeepEqual(heard.Tracks[0], before.Tracks[0]) {
		t.Fatal("a held track moved")
	}
	if err := heard.Validate(); err != nil {
		t.Fatal(err)
	}
	// A control set further out than Jam would go is not pulled back.
	p.Tracks[0].Hold = false
	if heard = (MacroValues{Brightness: 40}).Over(p); heard.Tracks[0].Parameters["cutoff"] != .97 {
		t.Fatal("cutoff", heard.Tracks[0].Parameters["cutoff"])
	}
	for i, track := range (MacroValues{Percussion: 60}).Over(p).Tracks {
		if track.Level > p.Tracks[i].Level {
			t.Fatal("a fader raised a level by itself")
		}
	}
}

// mixLoudness is the loudest moment of the whole groove, before the master.
func mixLoudness(p Project) float64 {
	player := newOfflinePlayer()
	player.Publish(p)
	player.SetPlaying(true)
	audio := make([]float32, int(2*240/p.BPM*SampleRate)*2)
	for done := 0; done < len(audio); done += BlockSize * 2 {
		player.renderTracks(audio[done:min(len(audio), done+BlockSize*2)], nil)
	}
	return loudestMoment(audio)
}

// TestAutoFadersKeepTheMixSteady puts every fader as far as Auto ever takes
// it, in its loud direction, all at once. With -v it also measures how much
// single parts come up, which takes much longer.
func TestAutoFadersKeepTheMixSteady(t *testing.T) {
	const grooves = 40
	type lift struct{ mix, part float64 }
	names, travels := append(slices.Clone(JamAmounts), "Furthest"), append(slices.Clone(driftTravel[:]), autoTravel(JamWild, AutoPaces))
	lifts := make([][grooves]lift, len(travels))
	var wait sync.WaitGroup
	slots := make(chan struct{}, 4)
	for n := range grooves {
		wait.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wait.Done() }()
			p, _ := RandomGroove(rand.New(rand.NewPCG(uint64(n), 75)))
			Balance(&p, func(Track) bool { return true })
			was := mixLoudness(p)
			for amount, travel := range travels {
				var values MacroValues
				for i, f := range driftFaders {
					if !f.dips {
						values[i] = travel * f.reach
					}
				}
				heard := values.Over(p)
				l := lift{mix: mixLoudness(heard) - was}
				for i := range p.Tracks {
					if testing.Verbose() && hasNotes(p.Tracks[i].Patterns[0]) {
						l.part = max(l.part, partLoudness(&heard, &heard.Tracks[i], 0, 0)-partLoudness(&p, &p.Tracks[i], 0, 0))
					}
				}
				lifts[amount][n] = l
			}
		}()
	}
	wait.Wait()
	for amount := range lifts {
		mix, part := []float64{}, []float64{}
		for _, l := range lifts[amount] {
			mix, part = append(mix, l.mix), append(part, l.part)
		}
		slices.Sort(mix)
		slices.Sort(part)
		t.Logf("%s: mix lift median %.1f, 90%% %.1f, most %.1f dB; one part median %.1f, 90%% %.1f, most %.1f dB", names[amount],
			mix[grooves/2], mix[grooves*9/10], mix[grooves-1], part[grooves/2], part[grooves*9/10], part[grooves-1])
		if mix[grooves-1] > 3 {
			t.Errorf("%s: faders lifted a groove by %.1f dB", names[amount], mix[grooves-1])
		}
	}
}

func TestAutoGesturesSuitTheAmount(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	for range 200 {
		for _, rising := range []bool{true, false} {
			if g := PickGesture(r, JamGentle, 1+r.IntN(4), rising); g.Cue == Rise || g.Cue == Break {
				t.Fatal("a gentle move took the kick out")
			}
			for _, amount := range []JamAmount{JamEvolving, JamWild} {
				g := PickGesture(r, amount, 1+r.IntN(4), rising)
				if g.Bars < 1 || g.Bars > 16 || g.Hold < 1 || g.Hold > 4 || g.Cue == Drop {
					t.Fatal(g)
				}
			}
		}
		if GestureGap(r, JamWild, 1)%GesturePhrase != 0 {
			t.Fatal("gap is off the phrase")
		}
	}
	mean := func(amount JamAmount) (sum int) {
		for range 300 {
			sum += GestureGap(r, amount, 1)
		}
		return
	}
	for pace := 1; pace < AutoPaces; pace++ {
		slow, quick := 0, 0
		for range 300 {
			a, b := GestureGap(r, JamEvolving, pace), GestureGap(r, JamEvolving, pace+1)
			slow, quick = slow+a, quick+b
			if b < GesturePhrase || pace+1 < AutoPaces && b < 2*GesturePhrase {
				t.Fatal("no room left for Jam's own changes", b)
			}
		}
		if quick >= slow {
			t.Fatalf("×%d is no quicker than ×%d", pace+1, pace)
		}
	}
	if a, b, c := mean(JamGentle), mean(JamEvolving), mean(JamWild); a <= b || b <= c {
		t.Fatal("gaps", a, b, c)
	}
}
