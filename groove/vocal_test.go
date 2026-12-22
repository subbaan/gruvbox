package groove

import (
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// singer is a project whose only track is a tagged vocal: a steady tone, one
// loop long, played by the first step.
func singer(t *testing.T, steps, resolution int) Project {
	t.Helper()
	bars := float64(steps) / float64(resolution)
	data := make([]float32, int(bars*SampleRate*2)) // 120 BPM: two seconds a bar
	for i := range data {
		data[i] = float32(.5 * math.Sin(float64(i)*.06))
	}
	s, err := newSample("vox.wav", data, SampleRate, 1, 3, 32)
	if err != nil {
		t.Fatal(err)
	}
	track := samplerTrack(s)
	track.Patterns[0].Steps, track.Patterns[0].Resolution = make([]Step, steps), resolution
	for i := range track.Patterns[0].Steps {
		track.Patterns[0].Steps[i] = DefaultStep()
	}
	track.Patterns[0].Steps[0].Active = true
	SetVocal(&track, true)
	p := Project{FormatVersion: FormatVersion, BPM: 120, Tracks: []Track{track}}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	return p
}

func playing(p Project) *Player {
	player := NewPlayer()
	player.Publish(p)
	player.SetPlaying(true)
	return player
}

// beats renders whole beats at 120 BPM and returns each one's level.
func beats(player *Player, n int) []float64 {
	levels := make([]float64, n)
	block := make([]float32, SampleRate)
	for i := range levels {
		player.Render(block)
		for _, v := range block {
			levels[i] += float64(v) * float64(v)
		}
		levels[i] = math.Sqrt(levels[i] / float64(len(block)))
	}
	return levels
}

// sungBars says which bars had the vocal in their first and last beats: "x"
// both, "/" the first only, "." neither. Echoes count as silence.
func sungBars(levels []float64) string {
	const loud = .14 // the tone plays at .18; its echo starts at .1
	out := ""
	for bar := 0; bar+4 <= len(levels); bar += 4 {
		first, last := levels[bar] > loud, levels[bar+3] > loud
		switch {
		case first && last:
			out += "x"
		case first:
			out += "/"
		default:
			out += "."
		}
	}
	return out
}

func TestVocalTakesRests(t *testing.T) {
	t.Parallel()
	rest := func(n int) string { return "............................................"[:n] }
	for _, c := range []struct {
		name       string
		steps, res int
		bars       int
		want       string
	}{
		{"one bar", 16, 16, 68, "xxxx" + rest(12) + "////" + rest(4) + "xxxx" + rest(12) + "xxxx" + rest(4) + "////" + rest(12) + "xxxx"},
		{"two bars", 32, 16, 28, "xxxx" + rest(12) + "x.x." + rest(4) + "xxxx"},
		{"four bars", 64, 16, 28, "xxxx" + rest(12) + "xx.." + rest(4) + "xxxx"},
		{"eight bars", 64, 8, 44, "xxxxxxxx" + rest(24) + "xxxx...." + rest(4)},
		{"three bars", 48, 16, 30, "xxxxxx" + rest(18) + "x/.x/."},
	} {
		player := playing(singer(t, c.steps, c.res))
		if got := sungBars(beats(player, c.bars*4)); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
	// Without the tag nothing changes, ever.
	p := singer(t, 16, 16)
	SetVocal(&p.Tracks[0], false)
	if got := sungBars(beats(playing(p), 80)); got != "xxxxxxxxxxxxxxxxxxxx" {
		t.Errorf("untagged: %s", got)
	}
}

func TestVocalEndsInAnEchoOrAChop(t *testing.T) {
	t.Parallel()
	p := singer(t, 16, 16)
	player := playing(p)
	levels := beats(player, 28*4)
	loud := levels[0]
	// The echo carries on into the rest, falling, then stops completely.
	if l := levels[16:]; l[0] < loud*.05 || l[0] < l[1] || l[1] < l[2] || l[2] == 0 {
		t.Errorf("no echo after the first phrase: %v", l[:6])
	}
	if levels[32] != 0 || levels[60] != 0 {
		t.Errorf("the rest is not silent: %v %v", levels[32], levels[60])
	}
	// The chop repeats a sixteenth through the last beat of bar 28, and stops
	// with the phrase.
	rising := make([]float32, 2*SampleRate) // so no two sixteenths are alike
	for i := range rising {
		x := float64(i)
		rising[i] = float32(.5 * math.Sin(x*.02+x*x*3e-7))
	}
	rise, err := newSample("rise.wav", rising, SampleRate, 1, 3, 32)
	if err != nil {
		t.Fatal(err)
	}
	p.Tracks[0].Sample = rise
	player = playing(p)
	beats(player, 27*4+3)
	block := make([]float32, SampleRate)
	player.Render(block)
	sixteenth := SampleRate / 8 * 2
	var same, size float64
	for i := 1000; i < sixteenth-1000; i++ {
		same += math.Abs(float64(block[i+sixteenth] - block[i+2*sixteenth]))
		size += math.Abs(float64(block[i+sixteenth]))
	}
	if size == 0 || same > size*.1 {
		t.Errorf("the last beat does not repeat: differs by %.2f of %.2f", same, size)
	}
	if after := beats(player, 2); after[1] != 0 {
		t.Errorf("the chop carries on into the rest: %v", after)
	}
}

func TestVocalComesInWhenAsked(t *testing.T) {
	t.Parallel()
	p := singer(t, 16, 16)
	id := p.Tracks[0].ID
	player := playing(p)
	beats(player, 1)
	if resting, bars, ok := player.VocalStatus(id); resting || bars != 4 || !ok {
		t.Fatalf("at the start: %v %v %v", resting, bars, ok)
	}
	beats(player, 6*4)
	if resting, bars, ok := player.VocalStatus(id); !resting || bars != 10 || !ok {
		t.Fatalf("in bar 7: %v %v %v", resting, bars, ok)
	}
	// Asked for: it sings from its next loop.
	player.BringInVocal(id)
	beats(player, 3) // to the end of the bar
	if got := sungBars(beats(player, 6*4)); got != "xxxx.." {
		t.Errorf("asked for in a rest: %s", got)
	}
	// Muted and brought back: a whole phrase, whatever it was doing.
	set := func(change func(*Track)) { change(&p.Tracks[0]); player.Publish(p) }
	set(func(t *Track) { t.Mute = true })
	if beats(player, 5*4)[19] != 0 {
		t.Error("a muted vocal can be heard")
	}
	if _, _, ok := player.VocalStatus(id); ok {
		t.Error("a muted vocal says it takes rests")
	}
	set(func(t *Track) { t.Mute = false })
	if got := sungBars(beats(player, 6*4)); got != "xxxx.." {
		t.Errorf("brought back: %s", got)
	}
	// Soloed, it never rests.
	set(func(t *Track) { t.Solo = true })
	if got := sungBars(beats(player, 12*4)); got != "xxxxxxxxxxxx" {
		t.Errorf("soloed: %s", got)
	}
	set(func(t *Track) { t.Solo = false })
	beats(player, 6*4)
	// Edits do not start it again, and untagging brings the plain loop back.
	set(func(t *Track) { t.Pan = .2 })
	if got := sungBars(beats(player, 4*4)); got != "...." {
		t.Errorf("an edit woke it: %s", got)
	}
	set(func(t *Track) { SetVocal(t, false) })
	if got := sungBars(beats(player, 8*4)); got != "xxxxxxxx" {
		t.Errorf("untagged while resting: %s", got)
	}
	player.SetPlaying(false)
	beats(player, 1)
	set(func(t *Track) { SetVocal(t, true) })
	if _, _, ok := player.VocalStatus(id); ok {
		t.Error("stopped, but says it takes rests")
	}
}

func TestStoppingClearsTheEcho(t *testing.T) {
	player := playing(singer(t, 16, 16))
	first := beats(player, 17)
	player.SetPlaying(false)
	beats(player, 1)
	player.SetPlaying(true)
	if again := beats(player, 17); !reflect.DeepEqual(first, again) {
		t.Errorf("the second start differs:\n%v\n%v", first, again)
	}
}

func TestPadsPlayDuringARest(t *testing.T) {
	player := playing(singer(t, 16, 16))
	id := player.prepared.project.Tracks[0].ID
	beats(player, 6*4)
	player.PadDown(id, SliceRoot, 1, 0, 0)
	if beats(player, 1)[0] < .01 {
		t.Error("a pad is silent while the vocal rests")
	}
	player.PadUp(id)
	if beats(player, 2)[1] < .01 { // a one-shot, so it plays to its end
		t.Error("the rest cut a pad short")
	}
}

func TestVocalsPlayPlainlyInSongsAndExports(t *testing.T) {
	t.Parallel()
	p := singer(t, 16, 16)
	p.Song = []SongSection{NewSongSection(0)}
	p.Song[0].Repeats = 10
	player := NewPlayer()
	player.Publish(p)
	player.SetSongMode(true)
	player.SetPlaying(true)
	if got := sungBars(beats(player, 40)); got != "xxxxxxxxxx" {
		t.Errorf("song: %s", got)
	}
	p.Song = nil
	plain := p.Clone()
	SetVocal(&plain.Tracks[0], false)
	a, err := Resample(t.Context(), p, "")
	if err != nil {
		t.Fatal(err)
	}
	b, err := Resample(t.Context(), plain, "")
	if err != nil || !reflect.DeepEqual(a.Sample.data, b.Sample.data) {
		t.Errorf("resampling a tagged vocal is not the plain loop (%v)", err)
	}
}

func TestJamCaptureKeepsRests(t *testing.T) {
	t.Parallel()
	p := singer(t, 32, 16)
	id := p.Tracks[0].ID
	kick := NewTrack(Kick, 1)
	kick.Patterns[0].Steps[0].Active = true
	p.Tracks = append(p.Tracks, kick)
	player := NewPlayer()
	player.ResetJamCapture()
	player.Publish(p)
	player.SetPlaying(true)
	beats(player, 20*4+1)
	if _, err := player.AppendJam(&p, 16); err != nil {
		t.Fatal(err)
	}
	got := ""
	for _, s := range p.Song {
		for range s.Repeats {
			if s.Mutes[id] {
				got += "."
			} else {
				got += "x"
			}
		}
	}
	// Bars 5 to 20: a rest of twelve, then the first bar of each two.
	if got != "............x.x." {
		t.Errorf("captured %s", got)
	}
}

func TestVocalNeverAllocates(t *testing.T) {
	p := singer(t, 16, 64) // quarter-bar loops, so every turn comes round
	p.BPM = 300
	player := playing(p)
	player.ResetJamCapture()
	id := p.Tracks[0].ID
	var block [BlockSize * 2]float32
	turns := map[int]bool{}
	if n := testing.AllocsPerRun(12000, func() {
		player.Render(block[:])
		player.VocalStatus(id)
	}); n != 0 {
		t.Fatalf("a vocal allocated %v per block", n)
	}
	for range 12000 {
		player.Render(block[:])
		turns[player.vocals[id].turn] = true
		for _, v := range block {
			if v != v || v > 1 || v < -1 {
				t.Fatalf("output %v", v)
			}
		}
	}
	if len(turns) != len(vocalTurns) {
		t.Fatalf("only %d turns played", len(turns))
	}
}

func TestVocalTagFollowsTheSample(t *testing.T) {
	track := samplerTrack(rampSample(t, 4000))
	other := samplerTrack(rampSample(t, 5000))
	track.Patterns[1].State = CaptureTrackState(track)
	track.Patterns[2].State = CaptureTrackState(other)
	track.Patterns[3].State = CaptureTrackState(samplerTrack(rampSample(t, 4000))) // as after loading a project
	SetVocal(&track, true)
	for slot, want := range map[int]float64{1: 1, 2: 0, 3: 1} {
		if got := track.Patterns[slot].State.Parameters["vocal"]; got != want {
			t.Errorf("slot %d: %v", slot, got)
		}
	}
	p := Project{FormatVersion: FormatVersion, BPM: 120, Tracks: []Track{track}}
	path := filepath.Join(t.TempDir(), "p.gruvbox")
	if err := Save(path, p); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	loaded, err := Decode(f)
	if err != nil || !IsVocal(loaded.Tracks[0]) {
		t.Fatalf("the tag was not saved: %v", err)
	}
	fresh := samplerTrack(nil)
	if err := ApplySound(&fresh, CaptureSound(track, "Vox"), true); err != nil || !IsVocal(fresh) {
		t.Fatalf("a sound preset lost the tag: %v", err)
	}
	kick := NewTrack(Kick, 0)
	if SetVocal(&kick, true); IsVocal(kick) {
		t.Error("tagged a kick")
	}
	if v, ok := NewTrack(Sampler, 0).Parameters["vocal"]; !ok || v != 0 {
		t.Error("the tag is not off by default")
	}
}

func TestVocalByName(t *testing.T) {
	for _, name := range []string{"vox_somename.wav", "VOX.wav", "somename-vox.wav", "vox1.wav", "120bpm_Vocals_Am.wav", "LeadVox.wav", "Lead Vocal 3.wav", "acapella.wav", "A Cappella hook.wav", "female voice.wav", "MainVocalChop.wav"} {
		if !VocalByName(name) {
			t.Errorf("%q should be a vocal", name)
		}
	}
	for _, name := range []string{"voxel.wav", "vocoder pad.wav", "chapel.wav", "invoice.wav", "voicemail.wav", "capella star.wav", "loop.wav", "", "équinoxe.wav", "Kick 01.wav"} {
		if VocalByName(name) {
			t.Errorf("%q should not be a vocal", name)
		}
	}
}

func TestFingerprintsAndTags(t *testing.T) {
	a, b := rampSample(t, 9000), rampSample(t, 9000)
	b.name = "renamed.wav"
	if a.Fingerprint() != b.WithSlices([]int{100}).Fingerprint() {
		t.Error("the same audio has two fingerprints")
	}
	if a.Fingerprint() == rampSample(t, 9001).Fingerprint() {
		t.Error("different audio has the same fingerprint")
	}
	path := filepath.Join(t.TempDir(), "new", "tags.json")
	tags, err := LoadVocalTags(path)
	if err != nil || len(tags) != 0 {
		t.Fatalf("no file: %v %v", tags, err)
	}
	tags["a"], tags["b"] = true, false
	if err := SaveVocalTags(path, tags); err != nil {
		t.Fatal(err)
	}
	if again, err := LoadVocalTags(path); err != nil || !reflect.DeepEqual(again, tags) {
		t.Fatalf("read back %v, %v", again, err)
	}
	if err := os.WriteFile(path, []byte("broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadVocalTags(path); err == nil {
		t.Error("a broken file passed as no tags")
	}
}

func TestGrowSparesVocals(t *testing.T) {
	for _, full := range []bool{false, true} {
		p := NewGrooveInStyle(GrooveStyles[0], rand.New(rand.NewPCG(4, 4)))
		vocal := singer(t, 32, 16).Tracks[0]
		vocal.Patterns[p.Pattern] = vocal.Patterns[0]
		p.Tracks = append(p.Tracks, vocal)
		plain := p.Clone()
		SetVocal(plain.Track(vocal.ID), false)
		for _, q := range []*Project{&p, &plain} {
			if _, err := GrowTrack(q, rand.New(rand.NewPCG(1, 2)), full); err != nil {
				t.Fatal(err)
			}
			if err := q.Validate(); err != nil {
				t.Fatal(err)
			}
		}
		if len(plain.Song) != 14 {
			t.Errorf("an untagged sampler changed the arrangement: %d sections", len(plain.Song))
		}
		sung, bars, ids := map[string]int{}, 0, map[string]bool{}
		for _, s := range p.Song {
			bars += s.Repeats
			ids[s.ID] = true
			if !s.Mutes[vocal.ID] && hasNotes(p.Track(vocal.ID).Patterns[s.Pattern]) {
				sung[s.Name] += s.Repeats
			}
		}
		want := 8
		if full {
			want = 16
		}
		if !reflect.DeepEqual(sung, map[string]int{"Drop": want, "Drop 2": want}) {
			t.Errorf("full %v: sung %v", full, sung)
		}
		if bars != GrowBars(p, full) || len(ids) != len(p.Song) {
			t.Errorf("full %v: %d bars, %d sections with %d IDs", full, bars, len(p.Song), len(ids))
		}
	}
}

// The control thread tags, edits and asks while the audio thread plays; the
// race detector does the checking.
func TestVocalControlsWhilePlaying(t *testing.T) {
	p := singer(t, 16, 64)
	p.BPM = 300
	id := p.Tracks[0].ID
	player := playing(p)
	player.ResetJamCapture()
	done := make(chan struct{})
	go func() {
		defer close(done)
		var block [BlockSize * 2]float32
		for range 1500 {
			player.Render(block[:])
		}
	}()
	for i := 0; ; i++ {
		select {
		case <-done:
			return
		default:
		}
		SetVocal(&p.Tracks[0], i%7 != 0)
		p.Tracks[0].Mute = i%5 == 0
		player.Publish(p)
		player.BringInVocal(id)
		player.VocalStatus(id)
	}
}
