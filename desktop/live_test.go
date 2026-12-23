package desktop

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/groove"
)

func TestPerformMuteGrid(t *testing.T) {
	u, _ := redesignUI(t)
	u.editorTabs.SelectIndex(4)
	u.session.Project.BPM = 120
	u.player.Publish(u.session.Project)
	u.togglePlay()
	l := &u.surface
	a, b := u.session.Project.Tracks[0].ID, u.session.Project.Tracks[1].ID
	test.Tap(l.pads[a])
	if l.pending[a].beat != 4 || !strings.Contains(l.pads[a].Text, "Mute") {
		t.Fatal("missing bar cue")
	}
	test.Tap(l.pads[a])
	if len(l.pending) != 0 {
		t.Fatal("repeat did not cancel")
	}
	l.timing.SetSelectedIndex(3)
	u.cueMute(a)
	if l.pending[a].beat != 16 {
		t.Fatal("wrong phrase")
	}
	l.timing.SetSelectedIndex(1)
	if len(l.pending) != 0 {
		t.Fatal("timing change kept queue")
	}
	before := u.session.Project.Clone()
	u.cueMute(a)
	u.cueMute(b)
	u.player.Render(make([]float32, groove.SampleRate*8/10))
	u.muteTick()
	if len(l.pending) != 0 || !u.session.Project.Track(a).Mute || !u.session.Project.Track(b).Mute {
		t.Fatal("group not prepared")
	}
	u.player.Render(make([]float32, groove.SampleRate/5+2))
	u.undo()
	if !reflect.DeepEqual(before, u.session.Project) {
		t.Fatal("not one undo")
	}
	u.cueMute(a)
	u.togglePlay()
	if len(l.pending) != 0 {
		t.Fatal("queue survived stop")
	}
}

func TestPerformFXAndDrop(t *testing.T) {
	u, _ := redesignUI(t)
	u.editorTabs.SelectIndex(4)
	if u.workspace.Trailing.Visible() {
		t.Fatal("inspector still visible")
	}
	u.togglePlay()
	l := &u.surface
	u.key(fyne.KeyQ)
	if l.held != l.fx[0] {
		t.Fatal("key press missed")
	}
	u.effectKeyUp(&fyne.KeyEvent{Name: fyne.KeyW})
	if l.held == nil {
		t.Fatal("wrong release")
	}
	u.effectKeyUp(&fyne.KeyEvent{Name: fyne.KeyQ})
	if l.held != nil {
		t.Fatal("effect stuck")
	}
	pad := l.fx[2]
	pad.MouseDown(&desktop.MouseEvent{Button: desktop.MouseButtonPrimary})
	if l.held != pad {
		t.Fatal("press missed")
	}
	pad.MouseOut()
	if l.held != nil {
		t.Fatal("mouse out left effect active")
	}
	u.key(fyne.KeyW)
	u.editorTabs.SelectIndex(0)
	if l.held != nil || !u.workspace.Trailing.Visible() {
		t.Fatal("leaving performance did not reset")
	}
	u.editorTabs.SelectIndex(4)
	p := &u.session.Project
	u.jam.state.Dropped = map[string]bool{}
	for i := range 4 {
		p.Tracks[i].Mute = true
		if i < 3 {
			u.jam.state.Dropped[p.Tracks[i].ID] = true
		}
	}
	p.Tracks[2].Hold = true
	u.jamMove(dropAll, 1)
	if p.Tracks[0].Mute || p.Tracks[1].Mute || !p.Tracks[2].Mute || !p.Tracks[3].Mute {
		t.Fatal("Drop failed to respect holds or manual mutes")
	}
}

func TestPerformMappingAndRelativeSweep(t *testing.T) {
	u, _ := redesignUI(t)
	u.editorTabs.SelectIndex(4)
	if len(u.jam.macros) != 8 {
		t.Fatal("wrong macro count")
	}
	u.mapMacro(0)
	card := u.modals["Map Brightness"]
	var add *widget.Button
	walkObjects(card.pop.Content, func(o fyne.CanvasObject) {
		if b, ok := o.(*widget.Button); ok && b.Text == "Add / update" {
			add = b
		}
	})
	if add == nil {
		t.Fatal("no mapping controls")
	}
	test.Tap(add)
	card.finish(true)
	p := &u.session.Project
	if len(p.Tracks[0].Routes) != 1 || len(u.jam.macros[0].targets) != 1 {
		t.Fatal("map did not replace defaults")
	}
	u.undo()
	if len(p.Tracks[0].Routes) != 0 {
		t.Fatal("mapping undo")
	}
	p.Tracks[0].Routes = []groove.MacroRoute{{Slot: 0, Target: "cutoff", Depth: -.2}, {Slot: 0, Target: "resonance", Depth: .3}}
	p.Tracks[1].Routes = []groove.MacroRoute{{Slot: 0, Target: "pan", Depth: .5}}
	u.refresh()
	before := p.Clone()
	u.jam.macros[0].slider.SetValue(50)
	if math.Abs(p.Tracks[0].Parameters["cutoff"]-before.Tracks[0].Parameters["cutoff"]+.1) > 1e-8 || p.Tracks[1].Pan != .5 || len(u.jam.macros[0].targets) != 3 {
		t.Fatal("multi-target or reverse mapping failed")
	}
}

func TestConductorControls(t *testing.T) {
	u, w := redesignUI(t)
	lineup := songButton(w.Content(), "Randomise lineup")
	if lineup == nil {
		t.Fatal("missing direct lineup button")
	}
	test.Tap(lineup)
	if !strings.HasPrefix(u.session.LastAction, "Randomise lineup") {
		t.Fatal(u.session.LastAction)
	}
	u.undo()
	u.editorTabs.SelectIndex(4)
	c := &u.conductor
	if !c.buttons[groove.Rise].Disabled() {
		t.Fatal("cue available while stopped")
	}
	u.togglePlay()
	before := u.session.Project.Clone()
	u.key(fyne.KeyO)
	if _, q := u.player.Conductor(); q.Cue != groove.Rise || q.Bars != 8 {
		t.Fatal(q)
	}
	test.Tap(c.buttons[groove.Rise])
	if u.conducting() {
		t.Fatal("could not cancel")
	}
	c.length.SetSelectedIndex(0)
	test.Tap(c.buttons[groove.Break])
	u.setJam(true)
	u.jamTick()
	if u.jam.next != 0 {
		t.Fatal("automatic jam not paused")
	}
	bar := make([]float32, 2*int(math.Ceil(groove.SampleRate*240/before.BPM))+2)
	u.player.Render(bar)
	u.syncConductor()
	if c.faders[groove.Energy].Value != 32 {
		t.Fatal("fader did not follow")
	}
	c.faders[groove.Tension].SetValue(87)
	if _, q := u.player.Conductor(); q.Cue != groove.Manual || q.Levels[groove.Tension] != 87 {
		t.Fatal(q)
	}
	u.key(fyne.KeyX)
	u.player.Render(bar)
	u.jamTick()
	if u.conducting() || u.jam.next == 0 || !reflect.DeepEqual(before, u.session.Project) {
		t.Fatal("drop failed to return to base groove")
	}
}

// A mix brings tracks and takes them away. The rows below the mute pads have
// to make room for them, and close up again.
func TestRowsFollowTheMutePads(t *testing.T) {
	u, _ := redesignUI(t)
	u.editorTabs.SelectIndex(4)
	check := func(tracks int) {
		t.Helper()
		if n := len(u.session.Project.Tracks); n != tracks {
			t.Fatalf("%d tracks", n)
		}
		rows := u.surface.rows.Objects
		for i := 1; i < len(rows); i++ {
			gap := rows[i].Position().Y - rows[i-1].Position().Y - rows[i-1].MinSize().Height
			if gap < 0 || gap > 8 {
				t.Fatalf("with %d tracks, row %d is %.0f below the one above it", tracks, i, gap)
			}
		}
	}
	check(6)
	before := u.session.Project.Clone()
	for range 7 {
		u.edit("Add", func(p *groove.Project) error {
			p.Tracks = append(p.Tracks, groove.NewTrack(groove.Kick, 0))
			return nil
		})
	}
	u.syncMutePads()
	check(13)
	u.edit("Back", func(p *groove.Project) error { *p = before; return nil })
	u.syncMutePads()
	check(6)
}

// The pads and their keys work whatever is open beside them.
func TestHoldFXWithASidePanelOpen(t *testing.T) {
	u, _ := redesignUI(t)
	u.editorTabs.SelectIndex(4)
	u.key(u.surface.fx[0].key)
	if u.surface.held != nil || !strings.Contains(u.status.Text, "press Space") {
		t.Fatalf("while stopped: held %v, %q", u.surface.held, u.status.Text)
	}
	u.togglePlay()
	block := make([]float32, groove.BlockSize*2)
	check := func(where string) {
		t.Helper()
		for _, pad := range u.surface.fx {
			for _, keyboard := range []bool{true, false} {
				if keyboard {
					u.key(pad.key)
				} else {
					pad.MouseDown(&desktop.MouseEvent{Button: desktop.MouseButtonPrimary})
				}
				u.player.Render(block)
				u.drawLiveClock()
				if u.surface.held != pad || pad.Importance != widget.HighImportance {
					t.Fatalf("%s: %s does nothing (key: %v)", where, pad.Text, keyboard)
				}
				if keyboard {
					u.effectKeyUp(&fyne.KeyEvent{Name: pad.key})
				} else {
					pad.MouseUp(nil)
				}
				if u.surface.held != nil || pad.Importance != widget.MediumImportance {
					t.Fatalf("%s: %s is stuck (key: %v)", where, pad.Text, keyboard)
				}
			}
		}
	}
	check("alone")
	var menu *widget.Select
	var fader *widget.Slider
	for _, o := range test.LaidOutObjects(u.window.Content()) {
		switch o := o.(type) {
		case *widget.Select:
			menu = o
		case *widget.Slider:
			fader = o
		}
	}
	for _, control := range []fyne.Focusable{menu, fader} { // as after a click on it
		u.window.Canvas().Focus(control)
		u.drawLiveClock()
		if u.window.Canvas().Focused() != nil {
			t.Fatalf("%T keeps the keyboard", control)
		}
	}
	u.window.Canvas().Focus(u.bpm) // but typing is left alone
	u.drawLiveClock()
	if u.window.Canvas().Focused() == nil {
		t.Fatal("the tempo box lost the keyboard")
	}
	u.window.Canvas().Unfocus()
	for name, open := range map[string]func(){"history": u.showHistory, "any other": func() { u.openDrawer("Tools", nil) }} {
		open()
		if u.activeDrawer == nil {
			t.Fatal("no panel")
		}
		check(name)
		u.activeDrawer.Close()
		check("after " + name)
	}
}
