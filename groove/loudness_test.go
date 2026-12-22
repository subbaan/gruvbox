package groove

import (
	"bytes"
	"encoding/json"
	"math"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
)

// The standard's own check: a full-scale 997 Hz sine in one channel reads
// -3.01 LUFS.
func TestLoudnessMeterMatchesTheStandard(t *testing.T) {
	audio := make([]float32, SampleRate*2)
	for i := 0; i < len(audio); i += 2 {
		audio[i] = float32(math.Sin(2 * math.Pi * 997 * float64(i/2) / SampleRate))
	}
	if got := loudestMoment(audio); math.Abs(got+3.01) > .02 {
		t.Fatalf("one channel reads %.2f LUFS", got)
	}
	for i := 0; i < len(audio); i += 2 {
		audio[i+1] = audio[i]
	}
	if got := loudestMoment(audio); math.Abs(got) > .02 {
		t.Fatalf("both channels read %.2f LUFS", got)
	}
	if got := loudestMoment(make([]float32, 1000)); got != silentLoudness {
		t.Fatalf("silence reads %v", got)
	}
}

func TestJamSoundSwapsKeepTheirPlaceInTheMix(t *testing.T) {
	t.Parallel()
	for _, kind := range []Kind{Kick, Snare, ClosedHat, OpenHat, Clap, Rimshot, Tom, Crash} {
		raw := 0. // the biggest jump there would have been
		for n := 0; n < 24; n++ {
			r := rand.New(rand.NewPCG(uint64(n), 3))
			track := NewTrack(kind, 0)
			bank := FactorySounds(kind)
			ApplySound(&track, bank[r.IntN(len(bank))], true)
			track.Level = .5
			DrumPattern(track.Patterns[0].Steps, kind, DrumFamilies(kind)[0], r)
			p := Project{FormatVersion: FormatVersion, BPM: 125, Tracks: []Track{track}}
			state := &JamState{Amount: JamAmount(1 + n%2), touched: map[string]bool{}}
			before := p.Clone()
			info := jamSwapSound(&p, r, state)
			now, was := &p.Tracks[0], &before.Tracks[0]
			if !strings.Contains(info, "sound → ") || reflect.DeepEqual(now.Parameters, was.Parameters) {
				t.Fatalf("%s: no swap: %q", kind.Name(), info)
			}
			if jump := hitLoudness(&p, now, 0) - hitLoudness(&before, was, 0); math.Abs(jump) > .2 {
				t.Errorf("%s: %s is %+.1f dB", kind.Name(), info, jump)
			}
			raw = max(raw, math.Abs(now.Trim))
			if now.Level != was.Level {
				t.Fatalf("%s moved the fader", info)
			}
			if kind == Tom && (now.Parameters["pitch"] != was.Parameters["pitch"] || now.Parameters["tune"] != was.Parameters["tune"]) {
				t.Fatalf("%s left its register: %v → %v Hz", info, was.Parameters["pitch"], now.Parameters["pitch"])
			}
			if state.Amount == JamEvolving && !reflect.DeepEqual(now.Effects, was.Effects) {
				t.Fatalf("%s changed the effects while Evolving", info)
			}
		}
		if raw < .5 {
			t.Errorf("%s: the swaps never needed matching, so this checks nothing", kind.Name())
		}
	}
}

func TestJamNeverMakesAPartJumpOut(t *testing.T) {
	t.Parallel()
	for seed := uint64(1); seed <= 4; seed++ {
		r := rand.New(rand.NewPCG(seed, 5))
		p, _ := RandomGroove(r)
		state := &JamState{Amount: JamAmount(1 + seed%2)}
		for n := 0; n < 20; n++ {
			before := p.Clone()
			info := Jam(&p, r, state)
			kick := trackOf(before, Kick)
			for i := range p.Tracks {
				now, was := &p.Tracks[i], &before.Tracks[i]
				if now.Mute || was.Mute || reflect.DeepEqual(*now, *was) {
					continue
				}
				loud := partLoudness(&p, now, p.Pattern, 0)
				if !hasNotes(was.Patterns[p.Pattern]) {
					if limit := hitLoudness(&before, kick, p.Pattern) - jamSeatDB; !kick.Mute && loud > limit+1 {
						t.Errorf("%s: came in %.1f dB over its place", info, loud-limit)
					}
					continue
				}
				// Judged on another bar or measure than the move was, so allow
				// a little more than jamSteadyDB.
				if jump := loud - partLoudness(&before, was, p.Pattern, 0); jump > jamSteadyDB+1.5 {
					t.Errorf("%s: %s jumped %.1f dB", info, now.Name, jump)
				}
			}
		}
	}
}

func TestRandomiseSoundInMixKeepsLoudness(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewPCG(6, 6))
	for n := 0; n < 6; n++ {
		p, _ := RandomGroove(r)
		for i := range p.Tracks {
			track := &p.Tracks[i]
			was, level := soundLoudness(&p, track, p.Pattern), track.Level
			RandomiseSoundInMix(&p, track.ID, r)
			now := soundLoudness(&p, track, p.Pattern)
			if math.Abs(now-was) > .3 && math.Abs(track.Trim) < maxTrim {
				t.Errorf("%s went from %.1f to %.1f LUFS", track.Name, was, now)
			}
			if track.Level != level {
				t.Fatal("moved the fader")
			}
		}
		if err := p.Validate(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTrimIsKeptWithTheSound(t *testing.T) {
	p, _ := RandomGroove(rand.New(rand.NewPCG(9, 9)))
	kick := trackOf(p, Kick)
	plain := hitLoudness(&p, kick, 0)
	var file bytes.Buffer
	if err := json.NewEncoder(&file).Encode(p); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(file.String(), "trim_db") {
		t.Fatal("an unmatched project mentions the trim")
	}
	kick.Trim = -6
	if got := hitLoudness(&p, kick, 0) - plain; math.Abs(got+6) > .01 {
		t.Fatalf("a -6 dB trim changes the level by %.2f dB", got)
	}
	file.Reset()
	if err := json.NewEncoder(&file).Encode(p); err != nil {
		t.Fatal(err)
	}
	loaded, err := Decode(&file)
	if err != nil || trackOf(loaded, Kick).Trim != -6 {
		t.Fatalf("not saved: %v", err)
	}
	state := CaptureTrackState(*kick)
	bare := *kick
	bare.Trim = 0
	if sameLiveControls(bare, *kick) || withTrackState(bare, state).Trim != -6 {
		t.Fatal("not stored with a pattern's sound")
	}
	restored, err := NewFromGroove(CaptureGroove(p, ""))
	if err != nil || trackOf(restored, Kick).Trim != -6 {
		t.Fatalf("not kept in groove history: %v", err)
	}
	ApplySound(kick, FactorySounds(Kick)[0], true)
	if kick.Trim != 0 {
		t.Fatal("a preset kept the old sound's trim")
	}
	kick.Trim = maxTrim + 1
	if p.Validate() == nil {
		t.Fatal("accepted an impossible trim")
	}
}

func TestBalancePutsNewPartsInTheirPlace(t *testing.T) {
	t.Parallel()
	all := func(Track) bool { return true }
	trimmed, parts := 0, 0
	for seed := uint64(0); seed < 24; seed++ {
		p := NewGrooveInStyle(GrooveStyles[int(seed)%len(GrooveStyles)], rand.New(rand.NewPCG(seed, 21)))
		before := p.Clone()
		Balance(&p, all)
		if err := p.Validate(); err != nil {
			t.Fatal(err)
		}
		for i := range p.Tracks {
			track := &p.Tracks[i]
			if !hasNotes(track.Patterns[p.Pattern]) {
				continue
			}
			parts++
			if track.Trim != 0 {
				trimmed++
			}
			place, room := mixPlaces[track.Kind], mixRoomDB
			if track.Kind.synthPart() {
				place = rolePlaces[track.Role]
			}
			if track.Kind == Kick {
				room = kickRoomDB
			}
			if place == 0 {
				t.Fatalf("%s (%q) has no place in the mix", track.Name, track.Role)
			}
			if track.Kind == Clap {
				room += 1.4 // the only backbeat gets a higher fader on purpose
			}
			loud := partLoudness(&p, track, p.Pattern, 0)
			if loud > place+room+.2 || loud < place-room-.2 && track.Trim < maxLiftDB-.1 {
				t.Errorf("seed %d: %s %q sits at %.1f LUFS, its place is %.1f", seed, track.Name, track.Role, loud, place)
			}
			// Only the trim changes.
			track.Trim = 0
			if !reflect.DeepEqual(*track, before.Tracks[i]) {
				t.Fatalf("balancing changed more than %s's trim", track.Name)
			}
		}
	}
	if trimmed == 0 || trimmed == parts {
		t.Fatalf("%d of %d parts trimmed: some should be, but not all", trimmed, parts)
	}
}

func TestBalanceRespectsFadersAndChoice(t *testing.T) {
	p := NewGrooveInStyle(GrooveStyles[0], rand.New(rand.NewPCG(3, 21)))
	Balance(&p, func(Track) bool { return true })
	quiet := p.Clone()
	for i := range quiet.Tracks {
		quiet.Tracks[i].Level *= .5
	}
	Balance(&quiet, func(Track) bool { return true })
	for i := range p.Tracks {
		if quiet.Tracks[i].Trim != p.Tracks[i].Trim {
			t.Fatalf("balancing undid a lowered fader on %s", p.Tracks[i].Name)
		}
	}
	kept := p.Clone()
	for i := range kept.Tracks {
		kept.Tracks[i].Trim = 5
	}
	Balance(&kept, func(t Track) bool { return t.Kind == Kick })
	for _, track := range kept.Tracks {
		if (track.Trim == 5) == (track.Kind == Kick) {
			t.Fatalf("balanced the wrong tracks: %s has %.1f dB", track.Name, track.Trim)
		}
	}
}
