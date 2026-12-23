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
			} else if swap := u.mix.start + groove.MixSwap; u.mix.run != nil && clock < swap {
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
		swap := u.mix.start + groove.MixSwap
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
	if !strings.Contains(u.status.Text, "put some short spoken WAVs in") || u.vox.want {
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
	saveLine(t, filepath.Join(config.VocalsDir, "long story.wav"), 13)
	saveLine(t, filepath.Join(config.VocalsDir, "Hello There 2.WAV"), .3)
	for range 6 { // the others are passed over
		u.vox.ready = nil
		if u.makeVox(); u.vox.ready == nil || u.vox.ready.Line != "hello there" {
			t.Fatalf("%+v; status %q", u.vox.ready, u.status.Text)
		}
	}
	if files, _ := voxFiles(config.VocalsDir); len(files) != 3 {
		t.Fatal(files)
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
}
