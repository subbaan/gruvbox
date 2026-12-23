package desktop

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/config"
	"github.com/subbaan/gruvbox/groove"
)

// setMode records what is heard to a WAV (alpha.80). groove.SetRecorder does
// the work; this has the button, and writes the track list as things happen.
type setMode struct {
	rec    *groove.SetRecorder // until its files are complete
	busy   bool                // a file is being opened or finished
	button *widget.Button

	// What the track list has last.
	name string
	slot int
	cue  groove.ConductorCue
}

const setIdle = "● Record set"

func (u *UI) setButton() *widget.Button {
	u.set.button = widget.NewButton(setIdle, u.toggleSet)
	return u.set.button
}

func (u *UI) setItem() *fyne.MenuItem {
	if u.set.rec != nil {
		return fyne.NewMenuItem("Stop recording · "+u.setClock(), u.toggleSet)
	}
	return fyne.NewMenuItem("Record set…", u.toggleSet)
}

// toggleSet asks where to record to, or ends the recording.
func (u *UI) toggleSet() {
	s := &u.set
	switch {
	case s.busy:
	case s.rec != nil:
		u.finishSet()
	case u.audioError != nil:
		u.showError(u.audioError)
	default:
		_ = os.MkdirAll(config.SetsDir, 0o755) // or the dialog starts in the folder above it
		name := time.Now().Format("set 2006-01-02 1504") + ".wav"
		u.chooseFile(fileSpec{title: "Record set", accept: "Record", mode: saveFile, kinds: []fileKind{wavFiles}, dir: config.SetsDir, name: name}, u.startSet)
	}
}

func (u *UI) startSet(path string) {
	s := &u.set
	if s.busy || s.rec != nil {
		return
	}
	s.busy = true
	fileWork(func() {
		rec, err := u.player.RecordSet(path)
		fyne.Do(func() {
			s.busy = false
			if err != nil {
				u.showError(fmt.Errorf("could not record: %w", err))
				return
			}
			s.rec, s.name, s.slot, s.cue = rec, "", -1, ""
			u.status.SetText("Recording to " + path)
			if !u.player.Playing() {
				u.status.SetText("Recording starts when you press Play")
			}
			u.drawSet()
		})
	})
}

// finishSet ends the recording, or tidies up after one that ended by itself.
func (u *UI) finishSet() {
	s := &u.set
	if s.rec == nil || s.busy {
		return
	}
	s.busy = true
	rec := s.rec
	fileWork(func() {
		status := rec.Finish()
		fyne.Do(func() {
			s.rec, s.busy = nil, false
			u.drawSet()
			u.setDone(status)
		})
	})
}

func (u *UI) setDone(status groove.SetStatus) {
	where, long := status.Files[0], groove.SetTime(float64(status.Bytes)/4/groove.SampleRate)
	if n := len(status.Files) - 1; n > 0 {
		where += fmt.Sprintf(" and %d more", n)
	}
	switch {
	case status.Err != nil:
		u.showError(fmt.Errorf("the recording ended early: %w. The first %s are in %s", status.Err, long, where))
		u.toastGeneration++ // it stays until it is closed, as nobody may be there now
	case status.Bytes == 0:
		u.status.SetText("Nothing was recorded, as nothing was played")
	case status.Lost > 0:
		u.showError(fmt.Errorf("recorded %s to %s, but the disk was too slow for %.1f seconds of it", long, where, status.Lost))
	default:
		u.status.SetText("Recorded " + long + " to " + where)
	}
}

// closeSet completes the files before the program ends.
func (u *UI) closeSet() {
	if u.set.rec != nil {
		u.set.rec.Finish()
	}
}

func (u *UI) setTick() {
	s := &u.set
	if s.rec == nil || s.busy {
		return
	}
	select {
	case <-s.rec.Ended():
		u.finishSet()
		return
	default:
	}
	if u.player.Playing() {
		u.listSet()
	}
	u.drawSet()
}

// noteSet adds a line to the track list for something at a bar of the clock.
func (u *UI) noteSet(bar float64, text string, detail bool) {
	if u.set.rec != nil && u.player.Playing() {
		u.set.rec.Note(text, (bar-u.player.BarClock())*240/u.tempo(), detail)
	}
}

// listSet notes what has changed since the last tick. Jam changes, and the
// middle of a mix, are noted where they are made.
func (u *UI) listSet() {
	s := &u.set
	bar, slot := math.Floor(u.player.BarClock()), u.player.CurrentPattern()
	if run := u.mix.run; run != nil {
		if name := u.mixName(run); name != s.name {
			s.name = name
			u.noteSet(u.mix.start, "Mix → "+name, false)
		}
		s.slot = slot
	} else if name := u.setName(); name != s.name {
		s.name, s.slot = name, slot
		u.noteSet(bar, name, false)
	} else if slot != s.slot {
		s.slot = slot
		u.noteSet(bar, "Pattern "+groove.SlotName(slot), true)
	}
	if active, _ := u.player.Conductor(); active.Cue != s.cue {
		s.cue = active.Cue
		cue := s.cue
		if cue == "" {
			cue = groove.Drop
		}
		u.noteSet(bar, "Conductor · "+string(cue), true)
	}
}

// setName names the groove that is playing, for the track list.
func (u *UI) setName() string {
	if name := u.mixedInto(); name != "" {
		return name
	}
	if u.path != "" {
		return strings.TrimSuffix(filepath.Base(u.path), filepath.Ext(u.path))
	}
	p, parts := u.session.Project, []string{}
	if p.Style != "" {
		parts = append(parts, p.Style)
	}
	if p.Key != nil {
		parts = append(parts, p.Key.Name())
	}
	return strings.Join(append(parts, fmt.Sprintf("%.0f BPM", p.BPM)), " · ")
}

// setSaved is told that the project was saved. The groove that plays has a new
// name, but is no other groove.
func (u *UI) setSaved() {
	if u.set.name != "" && u.mix.run == nil {
		u.set.name = u.setName()
	}
}

// setClock is the length recorded so far, or "" when not recording.
func (u *UI) setClock() string {
	if u.set.rec == nil {
		return ""
	}
	return groove.SetTime(u.set.rec.Status().Seconds)
}

func (u *UI) drawSet() {
	s := &u.set
	if s.button == nil {
		return
	}
	text, importance := setIdle, widget.MediumImportance
	if s.rec != nil {
		importance = widget.DangerImportance
		status := s.rec.Status()
		text = fmt.Sprintf("■ %s · %.0f MB", groove.SetTime(status.Seconds), float64(status.Bytes)/1e6)
		if status.Seconds == 0 {
			text = "■ Waits for Play"
		}
	}
	if s.button.Text != text || s.button.Importance != importance {
		s.button.Text, s.button.Importance = text, importance
		s.button.Refresh()
	}
}
