package desktop

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/config"
	"github.com/subbaan/gruvbox/groove"
)

// saveLine writes a made-up line, a buzz, as a WAV.
func saveLine(t *testing.T, path string, seconds float64) {
	t.Helper()
	data := make([]int16, int(seconds*groove.SampleRate))
	for i := range data {
		data[i] = int16(12000 * math.Sin(float64(i)/12) * math.Sin(float64(i)/70))
	}
	var b bytes.Buffer
	size := uint32(len(data) * 2)
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, 36+size)
	b.WriteString("WAVEfmt ")
	_ = binary.Write(&b, binary.LittleEndian, []uint16{16, 0, 1, 1, groove.SampleRate & 0xffff, groove.SampleRate >> 16, 2 * groove.SampleRate & 0xffff, 2 * groove.SampleRate >> 16, 2, 16})
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, size)
	_ = binary.Write(&b, binary.LittleEndian, data)
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// saveVerse writes sentences of .4 s with .5 s between them.
func saveVerse(t *testing.T, path string, sentences int) {
	t.Helper()
	saveLine(t, path, .9*float64(sentences))
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const sentence, all = groove.SampleRate * 2 / 5, groove.SampleRate * 9 / 10
	for i := range (len(b) - 44) / 2 {
		if i%all > sentence {
			b[44+i*2], b[45+i*2] = 0, 0
		}
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func voxUI(t *testing.T, seed uint64, lines ...string) *UI {
	t.Helper()
	was := config.VocalsDir
	config.VocalsDir = filepath.Join(t.TempDir(), "vox")
	t.Cleanup(func() { config.VocalsDir = was })
	if len(lines) > 0 {
		if err := os.MkdirAll(filepath.Join(config.VocalsDir, "more"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for i, line := range lines {
		dir := config.VocalsDir
		if i%2 == 1 {
			dir = filepath.Join(dir, "more")
		}
		for n, take := range []string{"a", "slow"} {
			saveLine(t, filepath.Join(dir, "vox_test_"+line+"_man_"+take+"_70.wav"), .2+.1*float64(i%4+n))
		}
	}
	u := mixUI(t, seed)
	u.jam.every, u.jam.state.Amount = 8, groove.JamEvolving
	u.vox.plain = true // hooks have tests of their own
	u.editorTabs.SelectIndex(4)
	if u.vox.on { // remembered from another window of the same test
		test.Tap(u.vox.button)
	}
	return u
}

var someLines = []string{"one", "two-things", "three", "four", "five", "six"}

type spoken struct {
	vox     *groove.Vox
	end     float64 // of the change it belongs to
	gesture bool
}

// hearVocals plays on and returns the lines that were heard.
func hearVocals(t *testing.T, u *UI, bars float64, each func(*groove.Vox)) (heard []spoken) {
	t.Helper()
	now := u.vox.sent // from before, if there is one
	playBars(u, bars, func() {
		if s := u.vox.sent; s != nil && s != now {
			clock := u.player.BarClock()
			if s.Start-s.Lead < clock || s.Start-s.Lead > clock+1.1 {
				t.Fatalf("a line for bar %.2f was sent at %.2f", s.Start, clock)
			}
			end := u.jam.next
			if u.auto.gesture != nil {
				end = u.auto.drop
			} else if swap := u.mixLands(); u.mix.run != nil && clock < swap {
				end = swap
			}
			now, heard = s, append(heard, spoken{s, end, u.auto.gesture != nil})
		}
		if now != nil && u.vox.sent == now {
			if clock := u.player.BarClock(); clock > now.Start && u.vox.label.Text != "“"+now.Line+"”" {
				t.Fatalf("the row says %q", u.vox.label.Text)
			}
			if clock := u.player.BarClock(); clock > now.Start+.1 && clock < now.Start+now.Voice && u.player.Speaking() == nil {
				t.Fatalf("silent at %.2f, in the middle of a line from %.2f", clock, now.Start)
			}
			if each != nil {
				each(now)
			}
		}
	})
	return
}

func TestVocalsInAJam(t *testing.T) {
	u := voxUI(t, 3, someLines...)
	u.vox.pace = 4
	u.togglePlay()
	if u.vox.on || len(hearVocals(t, u, 40, nil)) > 0 {
		t.Fatal("should be off to begin with")
	}
	test.Tap(u.vox.button)
	if !strings.Contains(u.status.Text, "when Jam does") || len(hearVocals(t, u, 40, nil)) > 0 {
		t.Fatalf("should wait for Jam; status %q", u.status.Text)
	}
	u.setJam(true)
	playBars(u, .2, nil)
	if !strings.HasPrefix(u.vox.label.Text, "In ") {
		t.Fatalf("the row says %q", u.vox.label.Text)
	}
	heard := hearVocals(t, u, 420, nil)
	if len(heard) < 9 || len(heard) > 24 {
		t.Fatalf("%d lines in 420 bars at ×4", len(heard))
	}
	pickups := 0
	for i, h := range heard {
		if h.vox.Start != h.end { // it leads up to the change
			pickups++
			if left := h.end - h.vox.Start - h.vox.Voice; left < 0 || left > .25 {
				t.Errorf("line at %.2f, %.2f bars long, is for bar %.0f", h.vox.Start, h.vox.Voice, h.end)
			}
		}
		if i == 0 {
			continue
		}
		last := heard[i-1].vox
		if h.vox.Line == last.Line || h.vox.Effect == last.Effect {
			t.Errorf("%q, %s after %q, %s", h.vox.Line, groove.VoxEffectNames[h.vox.Effect], last.Line, groove.VoxEffectNames[last.Effect])
		}
		if gap := h.vox.Start - last.Start; gap < 14 {
			t.Errorf("only %.1f bars between lines", gap)
		}
	}
	if pickups == 0 || pickups == len(heard) {
		t.Errorf("%d of %d lead up to a change", pickups, len(heard))
	}
	// Turning it off takes back one that has not begun.
	test.Tap(u.vox.button)
	if u.vox.sent = nil; len(hearVocals(t, u, 60, nil)) > 0 {
		t.Fatal("still speaking when off")
	}
}

func TestVocalsSpeakInBreakdowns(t *testing.T) {
	u := voxUI(t, 4, someLines...)
	u.vox.pace, u.auto.cues = 4, 4
	u.auto.conduct = true
	test.Tap(u.vox.button)
	u.setJam(true)
	u.togglePlay()
	inside := 0
	heard := hearVocals(t, u, 420, nil)
	for _, h := range heard {
		if h.gesture {
			inside++
			if h.vox.Start >= h.end || h.vox.Start+h.vox.Voice > h.end {
				t.Errorf("a line from %.2f runs over the Drop at %.0f", h.vox.Start, h.end)
			}
		}
	}
	if inside < 2 || inside*2 < len(heard) {
		t.Fatalf("%d of %d lines in a breakdown", inside, len(heard))
	}
}

func TestVocalsSpeakIntoTheGap(t *testing.T) {
	u := voxUI(t, 5, "one", "two")
	u.togglePlay()
	u.vox.on = true
	u.setJam(true)
	playBars(u, 1, nil)
	u.vox.next = u.jam.next
	u.makeVox()
	for _, pickup := range []bool{true, false} {
		u.vox.pickup = pickup
		for _, kind := range []groove.TouchKind{groove.Gap, groove.EchoOut} {
			u.touch.run = groove.NewTouch(kind, 0, u.jam.next)
			u.vox.ready.Voice = .4
			if at := u.voxSpot(1); at != u.jam.next-.25 {
				t.Errorf("%s: at %.2f, not %.2f", groove.TouchNames[kind], at, u.jam.next-.25)
			}
		}
	}
	u.touch.run = nil
}

// TestVocalsLeadUpToTheBassOfAMix has a line due as each of four mixes begins.
func TestVocalsLeadUpToTheBassOfAMix(t *testing.T) {
	u := voxUI(t, 6, someLines...)
	u.mix.from = mixNew
	test.Tap(u.vox.button)
	u.setJam(true)
	u.togglePlay()
	for n := range 4 {
		u.vox.next = u.player.BarClock() + 200 // none before the mix
		test.Tap(u.mix.nowButton)
		for bars := 0; u.mix.run == nil; bars++ {
			if playBars(u, .25, nil); bars > 100 {
				t.Fatal("no mix")
			}
		}
		swap := u.mixLands()
		u.vox.next = u.player.BarClock()
		spoke := false
		heard := hearVocals(t, u, 12, func(v *groove.Vox) {
			spoke = spoke || u.mix.run != nil && u.player.BarClock() > v.Start && u.player.Speaking() == v
		})
		if len(heard) != 1 || !spoke || heard[0].end != swap {
			t.Fatalf("mix %d, bass at %.0f: %+v, spoke %v", n, swap, heard, spoke)
		}
		for u.mix.run != nil {
			playBars(u, 1, nil)
		}
	}
}

func TestDropOneVocal(t *testing.T) {
	u := voxUI(t, 7, "one", "two")
	test.Tap(u.vox.drop)
	if !strings.Contains(u.status.Text, "press Space") || u.vox.want {
		t.Fatalf("status %q", u.status.Text)
	}
	u.togglePlay()
	playBars(u, 1.3, nil)
	for range 3 {
		clock := u.player.BarClock()
		test.Tap(u.vox.drop)
		var s, heard *groove.Vox
		playBars(u, 2.8, func() {
			if u.vox.sent != nil {
				s = u.vox.sent
			}
			if now := u.player.Speaking(); now != nil {
				heard = now
			}
		})
		if s == nil || s.Start != math.Floor(s.Start) || s.Start-clock > 2.7 {
			t.Fatalf("at bar %.2f: %+v", clock, s)
		}
		if heard != s || !strings.Contains(u.status.Text, "“"+s.Line+"”") {
			t.Fatalf("not heard; status %q", u.status.Text)
		}
	}
	u.togglePlay()
	playBars(u, .5, nil)
	if u.player.Speaking() != nil || u.vox.sent != nil {
		t.Fatal("still speaking after Stop")
	}
}

func TestVocalFolder(t *testing.T) {
	u := voxUI(t, 8)
	u.togglePlay()
	test.Tap(u.vox.drop)
	if !strings.Contains(u.status.Text, "put some spoken WAVs in") || u.vox.want {
		t.Fatalf("status %q", u.status.Text)
	}
	if info, err := os.Stat(config.VocalsDir); err != nil || !info.IsDir() {
		t.Fatal("the folder was not made")
	}
	if err := os.WriteFile(filepath.Join(config.VocalsDir, "broken.wav"), []byte("no"), 0o644); err != nil {
		t.Fatal(err)
	}
	test.Tap(u.vox.drop)
	if !strings.Contains(u.status.Text, "broken.wav") {
		t.Fatalf("status %q", u.status.Text)
	}
	saveLine(t, filepath.Join(config.VocalsDir, "long story.wav"), 31)
	saveLine(t, filepath.Join(config.VocalsDir, "Hello There 2.WAV"), .3)
	for range 6 { // the others are passed over
		u.vox.ready = nil
		if u.makeVox(); u.vox.ready == nil || u.vox.ready.Line != "hello there" {
			t.Fatalf("%+v; status %q", u.vox.ready, u.status.Text)
		}
	}
	if pools, _ := voxPools(config.VocalsDir); len(pools) != 1 || len(pools[0].files) != 3 || pools[0].name != voxLoose {
		t.Fatal(pools)
	}
}

func TestVocalSettingsAreRemembered(t *testing.T) {
	u := voxUI(t, 9, "one")
	test.Tap(u.vox.button)
	paceOf(t, u, u.vox.button).SetSelectedIndex(2)
	var level *widget.Select
	for _, o := range test.LaidOutObjects(u.window.Content()) {
		if s, ok := o.(*widget.Select); ok && slices.Equal(s.Options, groove.VoxLevelNames) {
			level = s
		}
	}
	level.SetSelectedIndex(0)
	if u.vox.button.Importance != widget.HighImportance {
		t.Fatal("Auto is not lit")
	}
	u.vox = voxMode{}
	u.loadJamSettings()
	if !u.vox.on || u.vox.pace != 3 || u.vox.level != 0 {
		t.Fatalf("%+v", u.vox)
	}
	// Up to alpha.86 the same names stood for louder levels.
	if err := os.WriteFile(u.jamSettingsFile(), []byte(`{"vocals_level":"loud"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	u.vox = voxMode{}
	u.loadJamSettings()
	if u.vox.level != voxMedium {
		t.Fatalf("level %d", u.vox.level)
	}
}

// TestVocalFolders ticks folders in the panel. The user keeps short lines in one
// and long ones in another.
func TestVocalFolders(t *testing.T) {
	u := voxUI(t, 10)
	folder := func(name string, lines ...string) {
		if err := os.MkdirAll(filepath.Join(config.VocalsDir, name), 0o755); err != nil {
			t.Fatal(err)
		}
		for _, line := range lines {
			saveLine(t, filepath.Join(config.VocalsDir, name, "vox_x_"+line+"_man_a_1.wav"), .3)
		}
	}
	folder("deadpan", "red", "green", "blue")
	folder("long", "slow", "calm")
	folder("empty")
	ticks := func() (found map[string]*widget.Check) {
		found = map[string]*widget.Check{}
		for _, o := range test.LaidOutObjects(u.activeDrawer.root) {
			if c, ok := o.(*widget.Check); ok {
				found[c.Text] = c
			}
		}
		return
	}
	press := func(root fyne.CanvasObject, text string) {
		for _, o := range test.LaidOutObjects(root) {
			if b, ok := o.(*widget.Button); ok && b.Text == text {
				test.Tap(b)
				return
			}
		}
		t.Fatalf("no %q button", text)
	}
	said := func(times int) map[string]bool {
		lines := map[string]bool{}
		for range times {
			u.vox.ready = nil
			if u.makeVox(); u.vox.ready == nil {
				t.Fatalf("no line; status %q", u.status.Text)
			}
			lines[u.vox.ready.Line], u.vox.recent = true, u.vox.said
		}
		return lines
	}
	press(u.window.Content(), "Folders…")
	if u.activeDrawer == nil || u.activeDrawer.title != voxFolders {
		t.Fatal("no panel")
	}
	if c := ticks(); len(c) != 2 || !c["deadpan"].Checked || !c["long"].Checked {
		t.Fatalf("ticks %v", c)
	}
	if lines := said(24); len(lines) != 5 {
		t.Fatalf("with both: %v", lines)
	}
	test.Tap(ticks()["deadpan"])
	if u.vox.ready != nil {
		t.Fatal("still has a line from a folder that was switched off")
	}
	if lines := said(6); len(lines) != 2 || !lines["slow"] || !lines["calm"] {
		t.Fatalf("with long: %v", lines)
	}
	u.vox = voxMode{button: u.vox.button, drop: u.vox.drop, label: u.vox.label}
	u.loadJamSettings()
	if !slices.Equal(u.vox.off, []string{"deadpan"}) {
		t.Fatalf("off: %v", u.vox.off)
	}
	// A new folder joins in by itself.
	folder("whispers", "hush")
	press(u.activeDrawer.root, "Look again")
	if c := ticks(); len(c) != 3 || c["deadpan"].Checked || !c["long"].Checked || !c["whispers"].Checked {
		t.Fatalf("ticks %v", c)
	}
	test.Tap(ticks()["long"])
	test.Tap(ticks()["whispers"])
	u.togglePlay()
	test.Tap(u.vox.drop)
	if !strings.Contains(u.status.Text, "Tick one") || u.vox.want {
		t.Fatalf("status %q", u.status.Text)
	}
	test.Tap(ticks()["deadpan"])
	if lines := said(6); len(lines) != 3 || !lines["red"] {
		t.Fatalf("with deadpan: %v", lines)
	}
}

// TestVocalShapesSuitTheMoment has short lines and verses in breakdowns and out
// of them.
func TestVocalShapesSuitTheMoment(t *testing.T) {
	u := voxUI(t, 11, someLines...)
	if err := os.MkdirAll(filepath.Join(config.VocalsDir, "long"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"verse", "poem", "speech"} {
		saveVerse(t, filepath.Join(config.VocalsDir, "long", "vox_x_"+name+"_man_a_1.wav"), 3)
	}
	u.vox.pace, u.auto.cues = 4, 4
	u.auto.conduct = true
	test.Tap(u.vox.button)
	u.setJam(true)
	u.togglePlay()
	shapes := map[groove.VoxShape]int{}
	var heard []spoken
	// Until each has come, with a verse in a breakdown and one outside, which
	// is a matter of luck.
	for bars, verses := 0, map[bool]int{}; shapes[groove.VoxRecede] == 0 || shapes[groove.VoxApproach] == 0 || len(verses) < 2; bars += 40 {
		if bars > 2000 {
			t.Fatalf("not every shape in %d bars: %v, verses %v", bars, shapes, verses)
		}
		if bars == 200 { // breakdowns take most lines while they come
			u.auto.cues = 1
		}
		more := hearVocals(t, u, 40, nil)
		for _, h := range more {
			if shapes[h.vox.Shape]++; h.vox.Shape == groove.VoxVerse {
				verses[h.gesture]++
			}
		}
		heard = append(heard, more...)
	}
	for _, h := range heard {
		v := h.vox
		if h.gesture && (v.Shape == groove.VoxRecede || v.Start+v.Voice > h.end) || !h.gesture && v.Shape == groove.VoxApproach {
			t.Errorf("shape %d from %.2f to %.2f, breakdown %v until %.0f", v.Shape, v.Start, v.Start+v.Voice, h.gesture, h.end)
		}
		if v.Shape == groove.VoxVerse && v.Start != math.Trunc(v.Start) {
			t.Errorf("a verse begins at %.2f", v.Start)
		}
	}
	t.Log(shapes)
}

// TestVocalsDoNotWidenTheWindow: the two halves of Perform are equally wide, so
// a wide row here counts twice towards the least width of the window.
func TestVocalsDoNotWidenTheWindow(t *testing.T) {
	u := voxUI(t, 12)
	if row, jam := u.voxRow().MinSize().Width, u.jamPanel().MinSize().Width; row > jam {
		t.Fatalf("the vocals need %.0f, more than Jam's %.0f", row, jam)
	}
}
