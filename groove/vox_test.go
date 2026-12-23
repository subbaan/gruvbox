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
		v, err := NewVox("a line", s, e, bpm, loudness)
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
		if v.lead > 0 && (v.Lead <= 0 || v.Lead > .5) || v.lead == 0 && v.Lead != 0 {
			t.Errorf("%s: lead %v", VoxEffectNames[e], v.Lead)
		}
		t.Logf("%-9s lead %.2f, words %.2f, rings out after %.2f bars, largest step %.2f", VoxEffectNames[e], v.Lead, v.Voice, v.Bars, biggest)
	}
	for _, bad := range []*Sample{nil, madeUpLine(t, 13, 0), madeUpLine(t, 0, .5)} {
		if _, err := NewVox("", bad, VoxDub, bpm, loudness); err == nil {
			t.Error("should be refused")
		}
	}
}

func TestVoxLandsOnItsBar(t *testing.T) {
	v, err := NewVox("a line", madeUpLine(t, .8, .1), VoxChop, 125, -17)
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
	v, err := NewVox("a line", madeUpLine(t, 1, 0), VoxClose, 125, -17)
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
	p.SetVox(v.At(.1))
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
	p.SetVox(v.At(.1))
	p.SetPlaying(true)
	if run(60); p.Speaking() != nil {
		t.Fatal("a line from before Play was heard after it")
	}
	soon := v.At(p.bar() + .1)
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
	p.SetVox(v.At(p.bar() + .01))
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
		file, recent = PickVox(r, files, recent)
		line := VoxLine(file)
		if slices.Contains(said[max(0, len(said)-4):], line) {
			t.Fatalf("%q again after %q", line, said[max(0, len(said)-4):])
		}
		said = append(said, line)
	}
	if len(recent) > 5 {
		t.Fatalf("remembers %d", len(recent))
	}
	if file, _ := PickVox(r, files[:1], []string{"one"}); file != files[0] {
		t.Fatal("a single line should play")
	}
	if file, _ := PickVox(r, nil, recent); file != "" {
		t.Fatal(file)
	}
	last, seen := VoxClose, map[VoxEffect]bool{}
	for range 300 {
		e := PickVoxEffect(r, last, 1)
		if e == last {
			t.Fatal("the same effect twice running")
		}
		last, seen[e] = e, true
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
			v, err := NewVox(VoxLine(files[i]), s, e, 128, -15)
			if err != nil {
				t.Error(files[i], VoxEffectNames[e], err)
				return
			}
			results[i] = append(results[i], result{-15 - loudestMoment(v.audio), v.Bars - v.Voice, v.Voice})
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
