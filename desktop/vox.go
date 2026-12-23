package desktop

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/config"
	"github.com/subbaan/gruvbox/groove"
)

// voxMode drops spoken lines into a Jam (alpha.84). A line is loaded and
// rendered with its effect on a goroutine some bars before it is due. Where it
// goes is settled a bar ahead, when Jam's next change, Auto Conductor's Drop
// and any touch are known.
type voxMode struct {
	on     bool
	pace   int // 1 to groove.AutoPaces
	level  int // in groove.VoxLevels
	next   float64
	want   bool // the user asked for one
	busy   bool // one is being made
	pickup bool // the next is to end on the downbeat, not begin on it
	ready  *groove.Vox
	bpm    float64     // that it was made for
	sent   *groove.Vox // the player has it
	noted  bool        // it has been heard to begin
	recent []string    // lines
	last   groove.VoxEffect
	button *widget.Button
	drop   *widget.Button
	label  *widget.Label
}

const (
	voxMedium  = 1
	voxPrepare = 16. // bars before it is due
	voxWait    = 4 * groove.GesturePhrase
)

func (u *UI) voxRow() fyne.CanvasObject {
	v := &u.vox
	v.button = widget.NewButton("Auto", u.toggleAutoVocals)
	level := widget.NewSelect(groove.VoxLevelNames, nil)
	level.PlaceHolder = groove.VoxLevelNames[voxMedium]
	level.SetSelectedIndex(v.level)
	level.OnChanged = func(string) {
		v.level, v.ready = level.SelectedIndex(), nil
		u.saveJamSettings()
	}
	v.drop = widget.NewButton("Drop one", u.dropVocal)
	help := u.helpButton("Drops a spoken line over the music now and then, with a different effect each time: a dub echo, a radio voice, slower and deeper, far away in a big room, its first sound chopped and repeated, or a swell that runs into it.\n\nPut short WAVs, up to 12 seconds, in " + tidyHome(config.VocalsDir) + " or a folder inside it. New ones join in while it plays. The start of a file's name is taken as the line, so several takes of one line can sit side by side. A line does not come back until half of the others have been heard.\n\nAuto works while Jam is on. It leaves two to four minutes between lines; ×2 to ×4 makes them more frequent. A line leads up to one of Jam's changes or begins with it. If Auto Conductor is on, it waits a while for a breakdown and speaks there, or just before the Drop.\n\nThe volume is set against the groove that is playing. Mixes do not cut a line off. Lines are heard live, in Grab and in a recorded set, but not in Keep last or an exported WAV.\n\nDrop one says a line at the next bar, with Jam off too.")
	v.label = widget.NewLabel("")
	v.label.Truncation = fyne.TextTruncateEllipsis
	u.drawVox()
	return container.NewBorder(nil, nil, container.NewHBox(widget.NewLabel("Vocals"), v.button, u.paceSelect(&v.pace, func() { v.next = 0 }), level, v.drop), help, v.label)
}

// drawVox says what is being spoken, or when the next line may come.
func (u *UI) drawVox() {
	v := &u.vox
	if v.label == nil {
		return
	}
	text, clock := "", u.player.BarClock()
	switch bars := int(math.Ceil(v.next - clock)); {
	case !u.player.Playing():
	case v.sent != nil && v.noted:
		text = "“" + v.sent.Line + "”"
	case v.sent != nil || v.want:
		text = "Next bar"
	case !v.on || v.next == 0:
	case bars > 0:
		text = fmt.Sprintf("In %d bar%s or more", bars, plural(bars))
	default:
		text = "Waits for its moment"
	}
	setLabel(v.label, text)
}

// tidyHome shortens the home folder to ~.
func tidyHome(path string) string {
	home, _ := os.UserHomeDir()
	return tilde(path, home)
}

func (u *UI) toggleAutoVocals() {
	v := &u.vox
	v.on, v.next = !v.on, 0
	if !v.on && v.sent != nil && !v.noted {
		u.player.SetVox(nil)
		v.sent = nil
	}
	u.autoChanged("Vocals", v.on)
}

func (u *UI) dropVocal() {
	u.window.Canvas().Unfocus()
	if !u.player.Playing() {
		u.status.SetText("Vocals speak over what is playing: press Space first")
		return
	}
	u.vox.want = true
	u.voxTick()
}

func (u *UI) voxTick() {
	defer u.drawVox()
	v := &u.vox
	clock := u.player.BarClock()
	if !u.player.Playing() {
		v.sent, v.want, v.next = nil, false, 0
		return
	}
	auto := v.on && u.jam.on && !u.player.SongMode()
	gap := func(from float64) float64 { return from + groove.VoxGap(u.jam.rand, v.pace) }
	if u.jam.rand == nil {
		u.jam.rand = newRand()
	}
	if s := v.sent; s != nil {
		if !v.noted && clock >= s.Start-s.Lead {
			v.noted = true
			text := fmt.Sprintf("“%s” · %s", s.Line, groove.VoxEffectNames[s.Effect])
			u.status.SetText("Vocal: " + text)
			u.noteSet(s.Start, "Vocal · "+text, true)
		}
		if clock >= s.Start+s.Bars || s.Start > clock+voxPrepare { // or the clock has started again
			v.sent, v.next = nil, 0
			if auto {
				v.next = gap(math.Floor(clock))
			}
		}
		if !v.want {
			return
		}
	}
	switch {
	case !auto:
		v.next = 0
	case v.next == 0 || v.next > clock+400: // the first comes sooner
		v.next = math.Floor(clock) + math.Ceil((gap(0)/2)/groove.GesturePhrase)*groove.GesturePhrase
	}
	if v.ready != nil && math.Abs(u.tempo()-v.bpm) > .5 {
		v.ready = nil
	}
	if v.ready == nil {
		if !v.busy && (v.want || auto && v.next-clock < voxPrepare) {
			u.makeVox()
		}
		if v.ready == nil {
			return
		}
	}
	start := 0.
	if v.want {
		start = math.Ceil(clock + v.ready.Lead + jamLead)
	} else if auto {
		start = u.voxSpot(clock)
	}
	if start == 0 || start-v.ready.Lead > clock+1 {
		return
	}
	v.sent, v.ready, v.want, v.noted = v.ready.At(start), nil, false, false
	u.player.SetVox(v.sent)
}

// voxSpot is the bar at which the line that is ready should begin, or 0 to
// wait. It may still be some bars away.
func (u *UI) voxSpot(clock float64) float64 {
	v, a := &u.vox, &u.auto
	end, due := u.jam.next, v.next
	switch swap := u.mix.start + groove.MixSwap; {
	case a.gesture != nil:
		end = a.drop
		due -= 2 * groove.GesturePhrase // better early than just after it
	case u.mix.run != nil && clock < swap: // Jam makes no changes of its own now
		end = swap
	default:
		if u.jam.next == 0 || u.conducting() {
			return 0
		}
		if a.conduct && a.next > 0 && a.next-v.next < voxWait { // a breakdown is coming
			return 0
		}
	}
	if end < due {
		return 0
	}
	words := math.Ceil(v.ready.Voice*4) / 4
	start := end
	switch t := u.touch.run; {
	case t != nil && t.End == end && (t.Kind == groove.Gap || t.Kind == groove.EchoOut) && words <= .5:
		start = end - .25 // into the silence
	case v.pickup:
		start = end - words
	case a.gesture != nil:
		start = end - max(2, math.Ceil(words))
	}
	if start-v.ready.Lead < clock+jamLead/2 { // too late for this one
		return 0
	}
	return start
}

// makeVox loads a line and renders it with an effect.
func (u *UI) makeVox() {
	v := &u.vox
	v.busy = true
	project := u.session.Project.Clone()
	project.BPM = u.tempo()
	recent, last, level, r := slices.Clone(v.recent), v.last, v.level, newRand()
	fileWork(func() {
		vox, heard, err := loadVox(r, config.VocalsDir, recent, last, project, groove.VoxLevels[level])
		fyne.Do(func() {
			v.busy = false
			if err != nil {
				if v.want || v.on {
					u.status.SetText("Vocals: " + err.Error())
				}
				v.want = false
				if v.next > 0 {
					v.next = math.Floor(u.player.BarClock()) + voxPrepare + 2*groove.GesturePhrase
				}
				return
			}
			v.recent, v.last = heard, vox.Effect
			if level != v.level { // it was changed meanwhile
				return
			}
			v.ready, v.bpm, v.pickup = vox, project.BPM, r.IntN(5) < 3
		})
	})
}

// loadVox makes one of the lines in a folder ready. It passes over a few files
// that cannot be used.
func loadVox(r *rand.Rand, dir string, recent []string, last groove.VoxEffect, p groove.Project, level float64) (*groove.Vox, []string, error) {
	files, err := voxFiles(dir)
	if err != nil {
		return nil, nil, err
	}
	if len(files) == 0 {
		_ = os.MkdirAll(dir, 0o755) // so that it can be found
		return nil, nil, fmt.Errorf("put some short spoken WAVs in %s", tidyHome(dir))
	}
	loudness := groove.GrooveLoudness(p) + level
	for range 5 {
		var file string
		file, recent = groove.PickVox(r, files, recent)
		var vox *groove.Vox
		if vox, err = readVox(r, file, last, p.BPM, loudness); err == nil {
			return vox, recent, nil
		}
		err = fmt.Errorf("%s: %w", filepath.Base(file), err)
		if files = slices.DeleteFunc(files, func(f string) bool { return f == file }); len(files) == 0 {
			break
		}
	}
	return nil, nil, err
}

func readVox(r *rand.Rand, file string, last groove.VoxEffect, bpm, loudness float64) (*groove.Vox, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	s, err := groove.LoadSample(filepath.Base(file), bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	effect := groove.PickVoxEffect(r, last, float64(s.Frames())/float64(s.Rate()))
	return groove.NewVox(groove.VoxLine(file), s, effect, bpm, loudness)
}

// voxFiles lists the WAVs in a folder and in the folders inside it.
func voxFiles(dir string) (files []string, err error) {
	var read func(dir string, inside bool) error
	read = func(dir string, inside bool) error {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, e := range entries {
			path := filepath.Join(dir, e.Name())
			switch {
			case strings.HasPrefix(e.Name(), "."):
			case e.IsDir():
				if !inside {
					_ = read(path, true) // one that cannot be read is passed over
				}
			case strings.EqualFold(filepath.Ext(path), ".wav"):
				if info, err := e.Info(); err == nil && info.Size() <= groove.MaxSampleBytes {
					files = append(files, path)
				}
			}
		}
		return nil
	}
	if err := read(dir, false); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return files, nil
}
