package desktop

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/config"
	"github.com/subbaan/gruvbox/groove"
	"github.com/subbaan/gruvbox/theme"
)

// autoUI plays a quick groove with echoes and an LFO, so most faders have
// something to move.
func autoUI(t *testing.T) *UI {
	u, _ := redesignUI(t)
	p := &u.session.Project
	p.BPM = 300
	p.Tracks[0].Effects = []groove.Effect{groove.NewEffect(groove.Delay)}
	p.Tracks[0].LFOs[0].Enabled, p.Tracks[0].LFOs[0].Target = true, 1
	u.session = groove.NewSession(*p)
	u.publish(0)
	u.refresh()
	return u
}

// paceOf finds the ×1 to ×4 menu beside an Auto button.
func paceOf(t *testing.T, u *UI, button *widget.Button) *widget.Select {
	t.Helper()
	var after bool
	for _, o := range test.LaidOutObjects(u.window.Content()) {
		if o == fyne.CanvasObject(button) {
			after = true
		}
		if s, ok := o.(*widget.Select); ok && after {
			return s
		}
	}
	t.Fatal("no pace menu")
	return nil
}

func TestAutoPacesQuickenEachPart(t *testing.T) {
	u := autoUI(t)
	u.editorTabs.SelectIndex(4)
	u.jam.every = 1000
	u.auto.faders = true
	u.setJam(true)
	u.togglePlay()
	travelled := func(bars float64) (sum float64) {
		last := u.auto.values
		playBars(u, bars, func() {
			for i, v := range u.auto.values {
				sum += math.Abs(v - last[i])
			}
			last = u.auto.values
		})
		return
	}
	slow := travelled(60)
	paceOf(t, u, u.auto.macros).SetSelected("×4")
	if u.auto.pace != 4 || u.auto.cues != 1 {
		t.Fatal("the menu set the wrong Auto", u.auto.pace, u.auto.cues)
	}
	if quick := travelled(60); quick < 3*slow {
		t.Fatalf("×4 moved %.0f%% in 60 bars, ×1 %.0f%%", quick, slow)
	}
	// The Conductor's own pace.
	u.auto.faders, u.auto.conduct = false, true
	paceOf(t, u, u.auto.conductor).SetSelected("×4")
	if u.auto.pace != 4 || u.auto.cues != 4 {
		t.Fatal("the menu set the wrong Auto", u.auto.pace, u.auto.cues)
	}
	u.jam.every = 8
	moves, tries, was := 0, u.jam.tries, false
	playBars(u, 160, func() {
		if now := u.auto.gesture != nil; now != was {
			if was = now; now {
				if moves++; u.jam.tries == tries {
					t.Fatal("Jam had no turn between two moves")
				}
				tries = u.jam.tries
			}
		}
	})
	if moves < 6 {
		t.Fatalf("%d Conductor moves in 160 bars at ×4", moves)
	}
}

// playBars renders and ticks as the running app does.
func playBars(u *UI, bars float64, each func()) {
	frames := int(240 / u.session.Project.BPM * groove.SampleRate / 32)
	block := make([]float32, frames*2)
	for range int(bars * 32) {
		u.player.Render(block)
		u.autoTick()
		u.jamTick()
		if each != nil {
			each()
		}
	}
}

func TestAutoFadersMoveWithoutEditing(t *testing.T) {
	u := autoUI(t)
	u.editorTabs.SelectIndex(4)
	u.session.Project.Tracks[1].Hold = true
	before := u.session.Project.Clone()
	dirty := u.session.Dirty()
	u.jam.every = 1000 // only the faders
	test.Tap(u.auto.macros)
	u.togglePlay()
	playBars(u, 4, nil)
	if u.auto.values != (groove.MacroValues{}) {
		t.Fatal("faders moved with Jam off")
	}
	u.setJam(true)
	moved := map[int]bool{}
	playBars(u, 40, func() {
		for i, m := range u.jam.macros {
			if m.slider.Value != math.Round(u.auto.values[i]) {
				t.Fatalf("fader %d shows %v at %v", i, m.slider.Value, u.auto.values[i])
			}
			if m.slider.Value != 0 {
				moved[i] = true
				if !strings.HasPrefix(m.label.Text, "Auto ") {
					t.Fatalf("label %q", m.label.Text)
				}
			}
		}
	})
	if len(moved) < 3 {
		t.Fatal("only these faders moved", moved)
	}
	heard := u.heard()
	if reflect.DeepEqual(heard.Tracks, before.Tracks) || !reflect.DeepEqual(heard.Tracks[1], before.Tracks[1]) {
		t.Fatal("the movement is not heard, or moved a held track")
	}
	if !reflect.DeepEqual(u.session.Project, before) || u.session.Dirty() != dirty || u.session.Undo() {
		t.Fatal("the movement became an edit")
	}
	u.editorTabs.SelectIndex(0)
	playBars(u, 6, nil)
	u.editorTabs.SelectIndex(4)
	for i, m := range u.jam.macros {
		if m.slider.Value != math.Round(u.auto.values[i]) {
			t.Fatal("Perform opened with old fader positions")
		}
	}
	heard = u.heard()
	u.keepCurrentGroove()
	if kept := u.history.favourites[0]; !reflect.DeepEqual(kept.Parts[0].Parameters, heard.Tracks[0].Parameters) || !reflect.DeepEqual(kept.Parts[0].Effects, heard.Tracks[0].Effects) {
		t.Fatal("a starred groove is not what was heard")
	}
	// Jam off: back to the centre over a couple of bars, not at once.
	u.setJam(false)
	playBars(u, .5, nil)
	if u.auto.values == (groove.MacroValues{}) {
		t.Fatal("faders jumped back")
	}
	playBars(u, 3, nil)
	if u.auto.values != (groove.MacroValues{}) || !reflect.DeepEqual(u.heard(), before) {
		t.Fatal("faders did not ease back", u.auto.values)
	}
}

func TestDraggingAMovingFaderTakesItOver(t *testing.T) {
	u := autoUI(t)
	u.editorTabs.SelectIndex(4)
	u.jam.every = 1000
	u.auto.faders = true
	for i := range u.auto.still {
		u.auto.still[i] = i != groove.Brightness
	}
	u.setJam(true)
	u.togglePlay()
	playBars(u, 14, nil)
	bright := u.jam.macros[groove.Brightness]
	if math.Abs(bright.slider.Value) < 5 {
		t.Fatal("brightness has not moved", bright.slider.Value)
	}
	before := u.session.Project.Clone()
	was := u.heard().Tracks[0].Parameters["cutoff"]
	if was == before.Tracks[0].Parameters["cutoff"] {
		t.Fatal("no movement to take over")
	}
	// The first touch, one step along from where the handle stands.
	bright.slider.OnChanged(bright.slider.Value + 1)
	if now := u.heard().Tracks[0].Parameters["cutoff"]; math.Abs(now-was) > .012 {
		t.Fatalf("cutoff jumped from %.3f to %.3f", was, now)
	}
	playBars(u, 1, nil) // still held down
	bright.slider.OnChangeEnded(bright.slider.Value)
	kept := u.session.Project.Tracks[0].Parameters["cutoff"]
	if math.Abs(kept-was) > .012 || bright.slider.Value != 0 {
		t.Fatal("the drag was not kept", kept, bright.slider.Value)
	}
	playBars(u, 10, nil)
	if u.auto.values[groove.Brightness] != 0 {
		t.Fatal("the fader set off again straight away")
	}
	u.undo()
	if !reflect.DeepEqual(u.session.Project, before) {
		t.Fatal("undo did not take back the drag alone")
	}
}

func TestAutoConductorBuildsDropsAndGivesWay(t *testing.T) {
	u := autoUI(t)
	u.auto.conduct = true
	u.jam.every = 4
	u.jam.state.Amount = groove.JamWild
	u.setJam(true)
	u.togglePlay()
	// next plays on until Auto makes a move, then returns its start.
	next := func() float64 {
		t.Helper()
		for range 120 {
			playBars(u, 1, nil)
			if u.auto.gesture != nil {
				return u.auto.drop - float64(u.auto.gesture.Bars+u.auto.gesture.Hold)
			}
		}
		t.Fatal("no automatic move in 120 bars")
		return 0
	}
	start := next()
	if math.Mod(start, groove.GesturePhrase) != 0 || !u.conducting() {
		t.Fatal("the move is off the phrase", start)
	}
	playBars(u, 1, nil)
	u.syncConductor()
	if !strings.HasPrefix(u.conductor.status.Text, "Auto · ") {
		t.Fatalf("status %q", u.conductor.status.Text)
	}
	drop := u.auto.drop
	for u.auto.gesture != nil {
		playBars(u, .25, nil)
	}
	if clock := u.player.BarClock(); clock < drop-.5 || clock > drop+.5 {
		t.Fatalf("dropped at %.2f, not %.0f", clock, drop)
	}
	playBars(u, 1, nil)
	if u.conducting() {
		t.Fatal("the drop did not return the groove")
	}
	// A cue of the user's own ends Auto's move, and is not dropped for them.
	next()
	playBars(u, 1, nil)
	u.conductor.length.SetSelectedIndex(0)
	u.cueConductor(groove.Break)
	playBars(u, 24, nil)
	if active, _ := u.player.Conductor(); u.auto.gesture != nil || active.Cue != groove.Break {
		t.Fatal("Auto took over the user's own move", active.Cue)
	}
	u.cueConductor(groove.Drop)
	// Switching Auto off part-way brings the groove back.
	next()
	playBars(u, 1, nil)
	u.toggleAutoConductor()
	playBars(u, 2, nil)
	if u.conducting() || u.auto.gesture != nil {
		t.Fatal("Auto off left the Conductor running")
	}
}

func TestAutoStopsForSongsAndNewProjects(t *testing.T) {
	u := autoUI(t)
	u.edit("Song", func(p *groove.Project) error {
		p.Song = []groove.SongSection{groove.NewSongSection(0)}
		return nil
	})
	u.auto.faders, u.jam.every = true, 1000
	u.setJam(true)
	u.togglePlay()
	playBars(u, 12, nil)
	if u.auto.values == (groove.MacroValues{}) {
		t.Fatal("nothing moved")
	}
	u.setSongMode(true)
	if !reflect.DeepEqual(u.heard(), u.session.Project) {
		t.Fatal("a song would play with the faders moved")
	}
	u.setSongMode(false)
	playBars(u, 12, nil)
	u.replaceProject(groove.NewProject(), "")
	if u.auto.values != (groove.MacroValues{}) || !u.auto.faders || u.jam.on {
		t.Fatal("a new project kept the movement or lost the setting")
	}
}

func TestJamSettingsAreRemembered(t *testing.T) {
	u := autoUI(t)
	u.jam.amount.SetSelected("Wild")
	test.Tap(u.auto.macros)
	test.Tap(u.auto.conductor)
	u.editorTabs.SelectIndex(4)
	paceOf(t, u, u.auto.macros).SetSelected("×3")
	paceOf(t, u, u.auto.conductor).SetSelected("×2")
	u.mapMacro(groove.Width)
	u.auto.still[groove.Space] = true
	u.modals["Map Width"].finish(true)
	reopen := func() *UI {
		v := newUI(u.app, u.app.NewWindow("again"), theme.Library{Dir: u.library.Dir})
		v.window.SetContent(v.content())
		v.window.Resize(fyne.NewSize(1320, 780))
		return v
	}
	v := reopen()
	if v.auto.pace != 3 || v.auto.cues != 2 || !v.auto.faders || !v.auto.conduct || !v.auto.still[groove.Space] || v.auto.still[groove.Width] || v.jam.on || v.jam.amount.Selected != "Wild" {
		t.Fatal("settings were not remembered")
	}
	file := filepath.Join(u.dataRoot(), "jam.json")
	if err := os.WriteFile(file, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	v = reopen()
	v.toggleAutoMacros()
	if data, _ := os.ReadFile(file); string(data) != "not json" || v.jam.every != 8 {
		t.Fatal("wrote over a file it could not read")
	}
}

// TestWriteAutoJams plays a random groove for 160 bars with Jam and both Auto
// buttons on and the theme back every 6 changes, at each amount, with a log of
// what happened beside each WAV. GRUVBOX_JAM_PACE sets both Autos to 1–4:
// GRUVBOX_JAM_WAVS=<dir> go test ./desktop -run TestWriteAutoJams
func TestWriteAutoJams(t *testing.T) {
	dir := os.Getenv("GRUVBOX_JAM_WAVS")
	if dir == "" {
		t.Skip("set GRUVBOX_JAM_WAVS to a directory to write jams")
	}
	for i, name := range groove.JamAmounts {
		t.Run(name, func(t *testing.T) {
			u, _ := redesignUI(t)
			p, info := randomStartup()
			u.replaceProject(p, info)
			u.auto.faders, u.auto.conduct = true, true
			u.jam.state.Amount, u.jam.state.Return = groove.JamAmount(i), 6
			bars, prefix := 160, "auto-jam-"
			if os.Getenv("GRUVBOX_JAM_MIX") != "" { // three mixes, from made-up projects and new grooves
				bars, prefix = 224, "mix-jam-"
				u.mix.from = mixBoth
				config.ProjectsDir = t.TempDir()
				for n := range 4 {
					saveGroove(t, u, config.ProjectsDir, fmt.Sprintf("saved %d", n+1), math.Round(p.BPM)+float64(3*n-4), uint64(n+10*i))
				}
			}
			if pace, err := strconv.Atoi(os.Getenv("GRUVBOX_JAM_PACE")); err == nil {
				u.auto.pace, u.auto.cues, u.touch.pace = pace, pace, pace
			}
			u.touch.on = os.Getenv("GRUVBOX_JAM_TOUCHES") != ""
			var touch *groove.Touch
			u.setJam(true)
			u.togglePlay()
			log := []string{info}
			note := func(format string, args ...any) {
				log = append(log, fmt.Sprintf("bar %6.2f: ", u.player.BarClock()+1)+fmt.Sprintf(format, args...))
			}
			var pcm []byte
			block := make([]float32, groove.BlockSize*2)
			action, cue, shown := u.session.LastAction, groove.ConductorCue(""), groove.MacroValues{}
			stage, bpm := -1, u.tempo()
			for bar := 0; bar < bars; {
				u.player.Render(block)
				for _, v := range block {
					pcm = binary.LittleEndian.AppendUint16(pcm, uint16(int16(max(-1, min(1, v))*32767)))
				}
				u.autoTick()
				u.jamTick()
				if u.session.LastAction != action {
					action = u.session.LastAction
					note("%s", action)
				}
				if run := u.mix.run; run != nil && run.NextBar() != stage {
					stage = run.NextBar()
					playing := []string{}
					for _, track := range u.session.Project.Tracks {
						if !track.Mute && slices.ContainsFunc(track.Patterns[run.Slot].Steps, func(s groove.Step) bool { return s.Active }) {
							playing = append(playing, track.Name)
						}
					}
					note("mix, playing %s · %.1f BPM", strings.Join(playing, ", "), u.heard().BPM)
				}
				if run := u.touch.run; u.touch.sent && run != touch {
					touch = run
					note("%s, back at bar %.0f", run.Name(), run.End+1)
				}
				if now := u.tempo(); now != bpm {
					bpm = now
					note("tempo %.1f of %.1f BPM", bpm, u.session.Project.BPM)
				}
				if active, _ := u.player.Conductor(); active.Cue != cue {
					cue = active.Cue
					note("Conductor %s", map[bool]string{true: "Drop", false: string(cue)}[cue == ""])
				}
				if now := int(u.player.BarClock()); now > bar {
					if bar = now; bar%4 == 0 {
						line := []string{}
						for n, v := range u.auto.values {
							if math.Abs(v-shown[n]) > 1 {
								line = append(line, fmt.Sprintf("%s %+.0f%%", groove.MacroNames[n], v))
							}
						}
						shown = u.auto.values
						if len(line) > 0 {
							note("faders %s", strings.Join(line, ", "))
						}
					}
				}
			}
			var header [44]byte
			copy(header[:], "RIFF")
			binary.LittleEndian.PutUint32(header[4:], uint32(36+len(pcm)))
			copy(header[8:], "WAVEfmt ")
			binary.LittleEndian.PutUint32(header[16:], 16)
			binary.LittleEndian.PutUint16(header[20:], 1)
			binary.LittleEndian.PutUint16(header[22:], 2)
			binary.LittleEndian.PutUint32(header[24:], groove.SampleRate)
			binary.LittleEndian.PutUint32(header[28:], groove.SampleRate*4)
			binary.LittleEndian.PutUint16(header[32:], 4)
			binary.LittleEndian.PutUint16(header[34:], 16)
			copy(header[36:], "data")
			binary.LittleEndian.PutUint32(header[40:], uint32(len(pcm)))
			path := filepath.Join(dir, prefix+strings.ToLower(name))
			if err := os.WriteFile(path+".wav", append(header[:], pcm...), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path+".txt", []byte(strings.Join(log, "\n")+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// BenchmarkAutoUpdate is one step of moving faders on a ten-track groove:
// lay them over the project and prepare it for the player. It happens
// driftSteps times a bar.
func BenchmarkAutoUpdate(b *testing.B) {
	p, _ := groove.RandomGroove(rand.New(rand.NewPCG(4, 7)))
	u := &UI{session: groove.NewSession(p), player: groove.NewPlayer()}
	u.auto.values = groove.MacroValues{30, -10, 20, 15, 10, -20, 25, 15}
	b.ReportAllocs()
	for b.Loop() {
		u.auto.values[0] += .1
		u.publish(0)
	}
}
