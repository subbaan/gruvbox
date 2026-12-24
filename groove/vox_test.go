package groove

import (
	"bytes"
	"encoding/binary"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// madeUpLine is a buzz with syllables, as a WAV of 16 bits at 44.1 kHz.
func madeUpLine(t testing.TB, seconds, before float64) *Sample {
	t.Helper()
	n, quiet := int(seconds*SampleRate), int(before*SampleRate)
	data := make([]int16, n+2*quiet)
	for i := range n {
		at := float64(i) / SampleRate
		x := 0.
		for h := 1.; h < 20; h++ {
			x += math.Sin(2*math.Pi*130*h*at) / h
		}
		data[quiet+i] = int16(9000 * x * math.Sqrt(math.Abs(math.Cos(math.Pi*at*4))))
	}
	var b bytes.Buffer
	size := uint32(len(data) * 2)
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, 36+size)
	b.WriteString("WAVEfmt ")
	_ = binary.Write(&b, binary.LittleEndian, struct {
		Size             uint32
		Format, Channels uint16
		Rate, Bytes      uint32
		Align, Bits      uint16
	}{16, 1, 1, SampleRate, SampleRate * 2, 2, 16})
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, size)
	_ = binary.Write(&b, binary.LittleEndian, data)
	s, err := LoadSample("vox_test.wav", &b)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestVoxEffects(t *testing.T) {
	const bpm, loudness = 125., -17.
	s := madeUpLine(t, 1.2, .3)
	for e := range VoxEffect(len(VoxEffectNames)) {
		v, err := NewVox("a line", s, e, VoxOnce, bpm, loudness)
		if err != nil {
			t.Fatal(VoxEffectNames[e], err)
		}
		if got := loudestMoment(v.audio); got > loudness+.1 || got < loudness-3 {
			t.Errorf("%s: %.1f LUFS", VoxEffectNames[e], got)
		}
		words := v.Voice * 240 / bpm
		if want := map[bool]float64{true: 1.25, false: 1}[e == VoxDeep] * 1.2; math.Abs(words-want) > .08 {
			t.Errorf("%s: the words take %.2f s", VoxEffectNames[e], words)
		}
		biggest, last := float32(0), v.audio[len(v.audio)-2]
		for i, x := range v.audio {
			if x != x || x > .9001 || x < -.9001 {
				t.Fatalf("%s: %v at %d", VoxEffectNames[e], x, i)
			}
			if i > 1 {
				biggest = max(biggest, x-v.audio[i-2], v.audio[i-2]-x)
			}
		}
		if first := v.audio[0]; first > .01 || first < -.01 || last > .01 || last < -.01 {
			t.Errorf("%s: begins at %v, ends at %v", VoxEffectNames[e], first, last)
		}
		// The first word is where it is said to be: there is far more after it.
		if v.Lead != map[bool]float64{true: .25, false: .5}[e == VoxChop] {
			t.Errorf("%s: lead %v", VoxEffectNames[e], v.Lead)
		}
		t.Logf("%-9s lead %.2f, words %.2f, rings out after %.2f bars, largest step %.2f", VoxEffectNames[e], v.Lead, v.Voice, v.Bars, biggest)
	}
	for _, bad := range []*Sample{nil, madeUpLine(t, 31, 0), madeUpLine(t, 0, .5)} {
		if _, err := NewVox("", bad, VoxDub, VoxOnce, bpm, loudness); err == nil {
			t.Error("should be refused")
		}
	}
}

func TestVoxLandsOnItsBar(t *testing.T) {
	v, err := NewVox("a line", madeUpLine(t, .8, .1), VoxChop, VoxOnce, 125, -17)
	if err != nil {
		t.Fatal(err)
	}
	render := func(vox *Vox, frames, blocks int) []float32 {
		p := NewPlayer()
		p.SetVox(vox)
		out := make([]float32, frames*2*blocks)
		for b := range blocks {
			p.renderVox(out[b*frames*2:(b+1)*frames*2], 125, float64(b*frames)*125/(240*SampleRate), true)
		}
		return out
	}
	for _, frames := range []int{128, 441, 1000} {
		out := render(v.At(1), frames, 4*SampleRate/frames)
		perBar := 240. * SampleRate / 125
		first := slices.IndexFunc(out, func(x float32) bool { return x != 0 }) / 2
		want := int(perBar) - v.lead + slices.IndexFunc(v.audio, func(x float32) bool { return x != 0 })/2
		if first < want-1 || first > want+1 {
			t.Errorf("blocks of %d: starts at %d, not %d", frames, first, want)
		}
		from := (int(perBar) - v.lead) * 2
		for i := range min(len(v.audio), len(out)-from) {
			if out[from+i] != v.audio[i] {
				t.Fatalf("blocks of %d: differs at %d", frames, i)
			}
		}
	}
}

func TestVoxLetsGo(t *testing.T) {
	v, err := NewVox("a line", madeUpLine(t, 1, 0), VoxClose, VoxOnce, 125, -17)
	if err != nil {
		t.Fatal(err)
	}
	project := NewProject()
	project.BPM = 125
	p := NewPlayer()
	p.Publish(project)
	p.SetPlaying(true)
	block := make([]float32, 512)
	run := func(blocks int) {
		for range blocks {
			p.Render(block)
		}
	}
	run(1)
	p.SetVox(v.At(.6))
	if run(1); p.Speaking() != nil {
		t.Fatal("too soon")
	}
	if run(60); p.Speaking() == nil || p.Speaking().Line != "a line" {
		t.Fatal("silent")
	}
	p.SetPlaying(false)
	if run(20); p.Speaking() != nil || p.vox.now.vox != nil {
		t.Fatal("still speaking after Stop")
	}
	p.SetVox(v.At(.6))
	p.SetPlaying(true)
	if run(60); p.Speaking() != nil {
		t.Fatal("a line from before Play was heard after it")
	}
	soon := v.At(p.bar() + v.Lead + .1)
	p.SetVox(soon)
	run(1) // Render has it, but it has not begun
	if p.voxNext != soon {
		t.Fatal("not waiting")
	}
	p.SetVox(nil)
	if run(60); p.Speaking() != nil {
		t.Fatal("cancelled, but it spoke")
	}
	p.SetVox(v.At(math.Floor(p.bar()) + 1))
	run(400)
	next := v.At(math.Floor(p.bar()) + 1)
	p.SetVox(next)
	if run(400); p.vox.last.vox != nil {
		t.Fatal("the line before it was not let go")
	}
	p.SetVox(v.At(p.bar() + v.Lead + .01))
	if n := testing.AllocsPerRun(300, func() { p.Render(block) }); n != 0 {
		t.Fatalf("%v allocations", n)
	}
}

func TestVoxLines(t *testing.T) {
	for file, want := range map[string]string{
		"vox_film_none-of-us-are-awake_cold-woman_slow_7132.wav": "none of us are awake",
		"/x/vox_word_again_machine_a_7000.wav":                   "again",
		"None of us 2.wav":                                       "none of us",
		"hello_there_take3.wav":                                  "hello there",
		"a.wav":                                                  "a",
		"12.wav":                                                 "12",
	} {
		if got := VoxLine(file); got != want {
			t.Errorf("%s: %q", file, got)
		}
	}
	files := []string{}
	for _, line := range []string{"one", "two", "three", "four", "five", "six", "seven", "eight"} {
		for _, take := range []string{"a_1", "b_2", "slow_3"} {
			files = append(files, "vox_test_"+line+"_man_"+take+".wav")
		}
	}
	r := rand.New(rand.NewPCG(1, 2))
	var recent, said []string
	for range 400 {
		var file string
		file, recent = PickVox(r, [][]string{files}, recent)
		line := VoxLine(file)
		if slices.Contains(said[max(0, len(said)-4):], line) {
			t.Fatalf("%q again after %q", line, said[max(0, len(said)-4):])
		}
		said = append(said, line)
	}
	// A folder with few lines gets as many turns as one with many, and what is
	// said from one does not make the other forget.
	few := []string{"vox_x_red_man_a_1.wav", "vox_x_green_man_a_1.wav", "vox_x_blue_man_a_1.wav", "vox_x_grey_man_a_1.wav"}
	turns, last := 0, map[bool][]string{}
	for range 1000 {
		var file string
		file, recent = PickVox(r, [][]string{files, few}, recent)
		line, small := VoxLine(file), slices.Contains(few, file)
		if small {
			turns++
		}
		n := map[bool]int{true: 2, false: 4}[small]
		if said := last[small]; slices.Contains(said[max(0, len(said)-n):], line) {
			t.Fatalf("%q again after %q", line, said[max(0, len(said)-n):])
		}
		last[small] = append(last[small], line)
	}
	if turns < 430 || turns > 570 {
		t.Fatalf("the small folder had %d turns of 1000", turns)
	}
	if len(recent) > voxRemember+1 {
		t.Fatalf("remembers %d", len(recent))
	}
	if file, _ := PickVox(r, [][]string{nil, files[:1]}, []string{"one"}); file != files[0] {
		t.Fatal("a single line should play")
	}
	if file, _ := PickVox(r, nil, recent); file != "" {
		t.Fatal(file)
	}
	was, seen := VoxClose, map[VoxEffect]bool{}
	for range 300 {
		e := PickVoxEffect(r, was, 1)
		if e == was {
			t.Fatal("the same effect twice running")
		}
		was, seen[e] = e, true
	}
	if len(seen) != len(VoxEffectNames) {
		t.Fatalf("only %d effects", len(seen))
	}
}

// TestVoxOnRealLines measures the lines in a folder with every effect:
// GRUVBOX_VOX=<dir> go test ./groove -run TestVoxOnRealLines -v
func TestVoxOnRealLines(t *testing.T) {
	dir := os.Getenv("GRUVBOX_VOX")
	if dir == "" {
		t.Skip("set GRUVBOX_VOX to a folder of WAVs")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.wav"))
	inside, _ := filepath.Glob(filepath.Join(dir, "*", "*.wav"))
	files = append(files, inside...)
	if len(files) == 0 {
		t.Fatal("no WAVs")
	}
	type result struct{ short, ring, words float64 }
	results, lines := make([][]result, len(files)), map[string]bool{}
	for _, f := range files {
		lines[VoxLine(f)] = true
	}
	alongside(len(files), func(i int) {
		data, err := os.ReadFile(files[i])
		if err != nil {
			t.Error(err)
			return
		}
		s, err := LoadSample(filepath.Base(files[i]), bytes.NewReader(data))
		if err != nil {
			t.Error(files[i], err)
			return
		}
		for e := range VoxEffect(len(VoxEffectNames)) {
			v, err := NewVox(VoxLine(files[i]), s, e, VoxOnce, 128, -24)
			if err != nil {
				t.Error(files[i], VoxEffectNames[e], err)
				return
			}
			results[i] = append(results[i], result{-24 - loudestMoment(v.audio), v.Bars - v.Voice, v.Voice})
		}
	})
	t.Logf("%d files, %d lines", len(files), len(lines))
	for e, name := range VoxEffectNames {
		var short, ring, words []float64
		for _, r := range results {
			if len(r) > e {
				short, ring, words = append(short, r[e].short), append(ring, r[e].ring), append(words, r[e].words)
			}
		}
		slices.Sort(short)
		slices.Sort(ring)
		slices.Sort(words)
		m := len(short) / 2
		t.Logf("%-9s short of the level by %.1f dB at most (median %.1f) · words %.2f–%.2f bars · rings %.2f–%.2f (median %.2f)", name, short[len(short)-1], short[m], words[0], words[len(words)-1], ring[0], ring[len(ring)-1], ring[m])
	}
	r := rand.New(rand.NewPCG(7, 7))
	loud := []float64{}
	for range 12 {
		p, _ := RandomGroove(r)
		loud = append(loud, math.Round(10*grooveLoudness(p))/10)
	}
	t.Log("grooves, LUFS:", loud)
}

// loudAt is the level in dB of a line from one bar to another, counted from its
// first word.
func loudAt(v *Vox, bpm, from, to float64) float64 {
	frame := func(bar float64) int { return max(0, min(len(v.audio)/2, v.lead+int(bar*240*SampleRate/bpm))) }
	return 20 * math.Log10(voxLoud(v.audio[frame(from)*2:frame(to)*2])+1e-9)
}

func TestVoxShapes(t *testing.T) {
	const bpm = 125.
	for seconds, away := range map[float64]float64{.5: 2, 1.5: 2, 3.6: 4} {
		s := madeUpLine(t, seconds, 0)
		words := seconds * bpm / 240
		once, _ := NewVox("", s, VoxRadio, VoxOnce, bpm, -20)
		recede, _ := NewVox("", s, VoxRadio, VoxRecede, bpm, -20)
		approach, _ := NewVox("", s, VoxRadio, VoxApproach, bpm, -20)
		if once == nil || recede == nil || approach == nil {
			t.Fatal("no vocal")
		}
		if once.Lead != .5 || recede.Lead != .5 || approach.Lead != 2*away+.5 {
			t.Errorf("%.1f s: leads %.2f, %.2f, %.2f", seconds, once.Lead, recede.Lead, approach.Lead)
		}
		for name, v := range map[string]*Vox{"once": once, "recede": recede, "approach": approach} {
			if math.Abs(v.Voice-words) > .02 {
				t.Errorf("%.1f s, %s: the words take %.2f bars, not %.2f", seconds, name, v.Voice, words)
			}
			// Something can be heard coming, and it is not cut off.
			before, main := loudAt(v, bpm, -.12, -.02), loudAt(v, bpm, 0, words)
			after, late := loudAt(v, bpm, words+.05, words+.3), loudAt(v, bpm, v.Bars-.02, v.Bars)
			if before < main-34 || before > main-3 || after < main-34 || late > main-30 {
				t.Errorf("%.1f s, %s: %.0f dB, then %.0f before it, %.0f after and %.0f at the end", seconds, name, main, before, after, late)
			}
		}
		main := loudAt(recede, bpm, 0, words)
		first, second := loudAt(recede, bpm, away, away+words)-main, loudAt(recede, bpm, 2*away, 2*away+words)-main
		if first > -1.5 || first < -9 || second > first-2 || second < -16 {
			t.Errorf("%.1f s: answers at %.1f and %.1f dB", seconds, first, second)
		}
		main = loudAt(approach, bpm, 0, words)
		first, second = loudAt(approach, bpm, -2*away, -2*away+words)-main, loudAt(approach, bpm, -away, -away+words)-main
		if second > -1.5 || second < -9 || first > second-2 || first < -16 {
			t.Errorf("%.1f s: comes closer at %.1f and %.1f dB", seconds, first, second)
		}
	}
}

func TestVoxVerse(t *testing.T) {
	const bpm = 125.
	sentence := madeUpLine(t, 1.1, .4) // with .8 s between them
	line := *sentence
	line.data = slices.Concat(sentence.data, sentence.data, sentence.data)
	for shape := range VoxShape(4) {
		v, err := NewVox("", &line, VoxClose, shape, bpm, -20)
		if err != nil || v.Shape != VoxVerse {
			t.Fatal(v, err)
		}
		if words := 2 + 1.1*bpm/240; math.Abs(v.Voice-words) > .02 {
			t.Errorf("the verse takes %.2f bars, not %.2f", v.Voice, words)
		}
		for _, bar := range []float64{0, 1, 2} {
			if rise := loudAt(v, bpm, bar, bar+.1) - loudAt(v, bpm, bar-.1, bar-.01); rise < 6 {
				t.Errorf("nothing begins at bar %.0f: %.1f dB", bar, rise)
			}
		}
	}
	// One short pause is no new sentence.
	if n := len(voxSentences(voxVoice(madeUpLine(t, 2, .1), 1))); n != 1 {
		t.Fatalf("%d sentences in one", n)
	}
}

func TestVoxHooks(t *testing.T) {
	const bpm = 125.
	short, long := madeUpLine(t, .5, .4), madeUpLine(t, 1.8, .4)
	verse := *short
	verse.data = slices.Concat(short.data, long.data, short.data)
	for name, line := range map[string]*Sample{"a word": short, "a line": long, "a verse": &verse} {
		words := 1.8 * bpm / 240
		if line == short {
			words = .5 * bpm / 240
		}
		made := map[VoxShape]*Vox{}
		for _, shape := range []VoxShape{VoxTease, VoxBridge, VoxArrive, VoxCallback} {
			v, err := NewVox("", line, VoxDub, shape, bpm, -20)
			if err != nil || v.Shape != shape || !shape.Hook() {
				t.Fatal(name, shape, v, err)
			}
			made[shape] = v
			main, late := loudAt(v, bpm, 0, min(v.Voice, .2)), loudAt(v, bpm, v.Bars-.02, v.Bars)
			if late > main-30 {
				t.Errorf("%s, %s: cut off at %.0f dB, after %.0f", name, v.How(), late, main)
			}
		}
		// Of a verse, only the sentence with the best length is used.
		for _, shape := range []VoxShape{VoxBridge, VoxArrive} {
			if v := made[shape]; math.Abs(v.Voice-words) > .03 {
				t.Errorf("%s: %.2f bars of words, not %.2f", name, v.Voice, words)
			}
		}
		bridge := made[VoxBridge]
		far := loudAt(bridge, bpm, -2, -2+words) - loudAt(bridge, bpm, 0, words)
		if bridge.Lead != 2.5 || far > -2 || far < -11 {
			t.Errorf("%s: %.2f bars ahead at %.1f dB", name, bridge.Lead, far)
		}
		if made[VoxTease].Lead != 0 || made[VoxArrive].Lead != .5 || made[VoxCallback].Voice > words+.03 {
			t.Errorf("%s: tease %+v, arrive %.2f, callback %.2f", name, made[VoxTease].Lead, made[VoxArrive].Lead, made[VoxCallback].Voice)
		}
		tease := made[VoxTease]
		first, third := loudAt(tease, bpm, 0, .1), loudAt(tease, bpm, .75, .85)
		if third > first-1 || third < first-16 {
			t.Errorf("%s: teased at %.1f and then %.1f dB", name, first, third)
		}
	}
	if VoxVerse.Hook() || VoxOnce.Hook() {
		t.Error("ordinary shapes are no hooks")
	}
}
