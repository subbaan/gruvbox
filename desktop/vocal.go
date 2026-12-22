package desktop

import (
	"fmt"
	"os"
	"path/filepath"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/groove"
)

const vocalHelp = "Tick Vocal for a sample with words, or any loop that gets tiresome. In Pattern mode it then plays for about 4 bars and rests for 4 to 12, and comes back a little different: sometimes only the first half, sometimes with its last beat chopped or its last words echoing. Your steps are not changed.\n\nThe button shows how long it goes on. Press it during a rest to bring the vocal in when its loop next starts. Unmuting starts a fresh phrase too, and Solo turns rests off.\n\nIn Song mode the sections decide, so nothing rests there.\n\nA file with vox, vocal, voice or acapella in its name is ticked for you. Your own choice is remembered for that audio, even if you rename the file."

// vocalMemory is what the user said about samples before: vocal or not, by
// the audio's fingerprint. It is a file next to the presets.
type vocalMemory struct {
	tags     map[string]bool
	readOnly bool // the file could not be read, so do not write over it
}

func (u *UI) vocalTagsFile() string { return filepath.Join(u.dataRoot(), "vocal-samples.json") }

func (u *UI) vocalTags() map[string]bool {
	if u.vocals.tags == nil {
		tags, err := groove.LoadVocalTags(u.vocalTagsFile())
		if err != nil {
			u.vocals.readOnly, tags = true, map[string]bool{}
			u.showError(fmt.Errorf("vocal tags will not be remembered: %w", err))
		}
		u.vocals.tags = tags
	}
	return u.vocals.tags
}

// vocalFor decides whether a sample being loaded is a vocal: as the user last
// said for this audio, or else by its name. why is empty if it is not.
func (u *UI) vocalFor(name, fingerprint string) (vocal bool, why string) {
	if vocal, known := u.vocalTags()[fingerprint]; known {
		if vocal {
			why = "as before"
		}
		return vocal, why
	}
	if groove.VocalByName(name) {
		return true, "from its name"
	}
	return false, ""
}

func (u *UI) rememberVocal(fingerprint string, vocal bool) {
	tags := u.vocalTags()
	if known, ok := tags[fingerprint]; ok && known == vocal || u.vocals.readOnly {
		return
	}
	tags[fingerprint] = vocal
	if err := groove.SaveVocalTags(u.vocalTagsFile(), tags); err != nil {
		u.status.SetText("The Vocal tag could not be remembered: " + err.Error())
	}
}

// setVocal is the Vocal tick box: an undoable edit, remembered for next time.
func (u *UI) setVocal(id string, on bool) {
	label := "Vocal: takes rests"
	if !on {
		label = "Not a vocal: plays every time"
	}
	u.edit(label, func(p *groove.Project) error { groove.SetVocal(p.Track(id), on); return nil })
	sample := u.session.Project.Track(id).Sample
	if sample == nil {
		return
	}
	fileWork(func() {
		fingerprint := sample.Fingerprint()
		fyne.Do(func() {
			// Two quick clicks may finish in either order: go by the box.
			if t := u.session.Project.Track(id); t != nil && t.Sample == sample {
				on = groove.IsVocal(*t)
			}
			u.rememberVocal(fingerprint, on)
		})
	})
}

// rememberSavedVocal carries a track's tag over to a WAV saved from it, whose
// audio is not quite the same. Call it off the UI thread.
func (u *UI) rememberSavedVocal(path string, vocal bool) {
	if !vocal && !groove.VocalByName(filepath.Base(path)) {
		return // it would not be tagged anyway
	}
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	if saved, err := groove.LoadSample(filepath.Base(path), f); err == nil {
		fingerprint := saved.Fingerprint()
		fyne.Do(func() { u.rememberVocal(fingerprint, vocal) })
	}
}

func (u *UI) vocalCheck(id string) *widget.Check {
	return u.boundCheck("Vocal", func() bool {
		t := u.session.Project.Track(id)
		return t != nil && groove.IsVocal(*t)
	}, func(on bool) { u.unfocus(); u.setVocal(id, on) })
}

// vocalTools is the Sampler tab's tick box and the button beside it, which
// tells what the vocal is doing and brings it in.
func (u *UI) vocalTools(id string) fyne.CanvasObject {
	s := &u.sampler
	s.turn = widget.NewButton("", func() {
		u.unfocus()
		u.player.BringInVocal(id)
		u.status.SetText("The vocal comes in when its loop next starts")
	})
	u.live(func() { u.drawVocal(id) })
	return container.NewHBox(u.vocalCheck(id), container.NewGridWrap(fyne.NewSize(186, s.turn.MinSize().Height), s.turn), u.helpButton(vocalHelp))
}

func (u *UI) drawVocal(id string) {
	b, t := u.sampler.turn, u.session.Project.Track(id)
	if b == nil || t == nil {
		return
	}
	text, resting := "Plays every time", false
	if groove.IsVocal(*t) {
		bars, ok := 0, false
		switch resting, bars, ok = u.player.VocalStatus(id); {
		case !ok && u.player.SongMode():
			text = "No rests in a Song"
		case !ok:
			text = "Takes rests"
		case resting:
			text = fmt.Sprintf("Rests %d bar%s · Bring in", bars, plural(bars))
		default:
			text = fmt.Sprintf("Sings %d more bar%s", bars, plural(bars))
		}
	}
	if b.Text != text {
		b.SetText(text)
	}
	setButtonEnabled(b, resting)
}

// vocalRest is how many bars a vocal goes on resting, or 0 if it is not. The
// grid and the Perform pads say so, or a silent track would look broken.
func (u *UI) vocalRest(id string) int {
	if resting, bars, ok := u.player.VocalStatus(id); ok && resting {
		return bars
	}
	return 0
}

// vocalTick follows vocals coming and going, outside the Sampler tab.
func (u *UI) vocalTick() {
	rests := ""
	for _, t := range u.session.Project.Tracks {
		if n := u.vocalRest(t.ID); n > 0 {
			rests += fmt.Sprintf("%s %d ", t.ID, n)
		}
	}
	if rests != u.vocalRests {
		u.vocalRests = rests
		u.syncMutePads()
		u.grid.drawRests()
	}
}
