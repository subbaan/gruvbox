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
	off    []string    // folders that are not used, by name
	recent []string    // lines that have been spoken
	said   []string    // the same once the one that is ready has been
	last   groove.VoxEffect
	tried  *groove.Gesture // nothing fits before its Drop
	hook   *voxHook        // a line that is being used three times, or nil
	plain  bool            // no hooks
	none   bool            // there are no files
	since  int             // other lines since the last hook
	asked  float64         // the mix, return or line that a hook was last considered for
	button *widget.Button
	hooks  *widget.Button
	drop   *widget.Button
	label  *widget.Label
}

const (
	voxMedium  = 1
	voxPrepare = 16. // bars before it is due
	voxWait    = 4 * groove.GesturePhrase
	voxFolders = "Vocal folders"
	voxLoose   = "." // stands for files that are in no folder
)

func (u *UI) voxRow() fyne.CanvasObject {
	v := &u.vox
	v.button = widget.NewButton("Auto", u.toggleAutoVocals)
	level := newSelect(groove.VoxLevelNames, nil)
	level.PlaceHolder = groove.VoxLevelNames[voxMedium]
	level.SetSelectedIndex(v.level)
	level.OnChanged = func(string) {
		v.level, v.ready = level.SelectedIndex(), nil
		u.saveJamSettings()
	}
	v.drop = widget.NewButton("Drop one", u.dropVocal)
	folders := widget.NewButton("Folders…", u.showVoxFolders)
	v.hooks = widget.NewButton("Hooks", u.toggleVoxHooks)
	help := u.helpButton("Drops a spoken line over the music now and then, with a different effect each time: a dub echo, a radio voice, slower and deeper, far away in a big room, its first sound chopped and repeated, or a swell that runs into it.\n\nA short line does not just come and go. At a change it is answered two bars later from further away, and once more, fainter still. Before a Drop it comes closer: far off, nearer, then right in front. Now and then one is said only once. A long line with pauses is said sentence by sentence, each on a downbeat.\n\nHooks: now and then, one line is used three times to tie the music together. Its first word is teased, chopped, in the old groove. The line is said across a mix, up to where the new bass lands. Its last words come back once in the new groove. Without mixes it leads up to a return of Jam's theme, or else to a phrase. At least two other lines come before the next hook.\n\nPut WAVs, up to 30 seconds, in " + tidyHome(config.VocalsDir) + ", in folders if you like. Folders… chooses which to use, and each gets an equal turn. New files join in while it plays. The start of a file's name is taken as the line, so several takes of one line can sit side by side. A line does not come back until half of the others in its folder have been heard.\n\nAuto works while Jam is on. It leaves two to four minutes between lines; ×2 to ×4 makes them more frequent. A line leads up to one of Jam's changes or begins with it. If Auto Conductor is on, it waits a while for a breakdown and speaks there.\n\nThe volume is set against the groove that is playing. Mixes do not cut a line off. Lines are heard live, in Grab and in a recorded set, but not in Keep last or an exported WAV.\n\nDrop one says a line at the next bar, with Jam off too.")
	v.label = widget.NewLabel("")
	v.label.Truncation = fyne.TextTruncateEllipsis
	u.drawVox()
	// Two rows: in one, this would be wider than the Jam panel beside it, and the
	// window could not be made as narrow as before.
	return container.NewVBox(
		container.NewBorder(nil, nil, container.NewHBox(widget.NewLabel("Vocals"), v.button, u.paceSelect(&v.pace, func() { v.next = 0 }), level), help, u.withLamp(v.drop, v.drop)),
		container.NewBorder(nil, nil, container.NewHBox(folders, v.hooks), nil, v.label))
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
	case v.hook != nil && v.hook.stage != groove.VoxTease:
		text = "“" + v.hook.line + "” returns"
		if v.hook.stage == groove.VoxBridge && v.hook.aim == hookMix {
			text += " in the mix"
		}
	case !v.on || v.next == 0:
	case v.none:
		text = "No lines yet: ? says where they go"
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
		v.sent, v.want, v.next, v.hook, v.asked = nil, false, 0, nil, 0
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
			text := fmt.Sprintf("“%s” · %s", s.Line, s.How())
			u.status.SetText("Vocal: " + text)
			u.noteSet(s.Start, "Vocal · "+text, true)
		}
		if clock >= s.Start+s.Bars || s.Start > clock+voxPrepare { // or the clock has started again
			v.sent = nil
			switch {
			case !auto || s.Start > clock+voxPrepare:
				v.next, v.hook = 0, nil
			case v.hook == nil:
				v.next = gap(math.Floor(clock))
			case s.Shape.Hook():
				u.hookHeard(s, clock)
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
	u.hookTick(clock, auto)
	if v.ready != nil && v.ready.Shape.Hook() && (v.want || v.hook == nil) {
		v.ready = nil
	}
	if v.ready != nil && math.Abs(u.tempo()-v.bpm) > .05 { // the last of a verse would be late
		v.ready = nil
	}
	if v.ready != nil && !v.want && !u.voxSuits(v.ready, clock) {
		v.ready = nil
	}
	if v.ready == nil {
		if !v.busy && (v.want || auto && v.hook == nil && v.next-clock < voxPrepare || auto && v.hook != nil && u.hookRoom(clock) > 0) {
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
	v.recent, v.last = v.said, v.sent.Effect
	if !v.sent.Shape.Hook() {
		v.since++
	}
	u.player.SetVox(v.sent)
}

// voxSpot is the bar at which the line that is ready should begin, or 0 to
// wait. It may still be some bars away.
func (u *UI) voxSpot(clock float64) float64 {
	v, a := &u.vox, &u.auto
	if v.ready.Shape.Hook() {
		return u.hookSpot(clock)
	}
	end, due := u.jam.next, v.next
	switch swap := u.mixLands(); {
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
		if u.jam.every >= jamLong {
			end = u.jamLanding(max(due, clock+v.ready.Lead+v.ready.Voice+jamLead))
		}
	}
	if end < due {
		return 0
	}
	if a.gesture != nil && !voxFits(v.ready, end-clock) { // after the Drop, then
		return 0
	}
	words := math.Ceil(v.ready.Voice*4) / 4
	start := end
	switch t, _ := u.touchUp(); {
	case t != nil && t.End == end && (t.Kind == groove.Gap || t.Kind == groove.EchoOut) && words <= .5:
		start = end - .25 // into the silence
	case a.gesture != nil && v.ready.Shape == groove.VoxVerse:
		start = end - math.Ceil(words)
	case v.ready.Shape == groove.VoxVerse: // begins with the change
	case v.pickup || a.gesture != nil:
		start = end - words
	}
	if start-v.ready.Lead < clock+jamLead/2 { // too late for this one
		return 0
	}
	return start
}

// voxSuits reports whether a line that is ready has the right shape for what is
// going on. One that comes closer is for a Drop, with room to arrive; one that
// is answered would run into it.
func (u *UI) voxSuits(ready *groove.Vox, clock float64) bool {
	if ready.Shape.Hook() {
		return u.hookSuits(clock)
	}
	g := u.auto.gesture
	if g == nil {
		return ready.Shape != groove.VoxApproach
	}
	return u.vox.tried == g || voxFits(ready, u.auto.drop-clock)
}

func voxFits(v *groove.Vox, room float64) bool {
	return v.Shape != groove.VoxRecede && v.Lead+v.Voice <= room
}

// makeVox loads a line and renders it with an effect.
func (u *UI) makeVox() {
	v := &u.vox
	v.busy = true
	room := 0.
	if u.auto.gesture != nil && !v.want {
		room = max(.01, u.auto.drop-u.player.BarClock()-.5)
	}
	gesture := u.auto.gesture
	off := slices.Clone(v.off)
	project := u.session.Project.Clone()
	project.BPM = u.tempo()
	recent, last, level, r := slices.Clone(v.recent), v.last, v.level, newRand()
	hook, asked := v.hook, v.want
	var piece voxHook
	if asked {
		hook = nil
	}
	if hook != nil {
		piece, room = *hook, u.hookRoom(u.player.BarClock())
	}
	fileWork(func() {
		var vox *groove.Vox
		var heard []string
		var err error
		if hook != nil {
			vox, piece.file, heard, err = loadHook(r, piece, off, recent, last, project, groove.VoxLevels[level], room)
		} else {
			vox, heard, err = loadVox(r, config.VocalsDir, off, recent, last, project, groove.VoxLevels[level], room)
		}
		fyne.Do(func() {
			v.busy = false
			if !asked && (hook != v.hook || hook != nil && hook.stage != piece.stage) { // things have moved on
				return
			}
			v.none = errors.Is(err, errNoLines)
			if err != nil {
				v.hook = nil
				if v.want || v.on && !v.none { // Auto starts on, files or not
					u.status.SetText("Vocals: " + err.Error())
				}
				v.want = false
				if v.next > 0 {
					v.next = math.Floor(u.player.BarClock()) + voxPrepare + 2*groove.GesturePhrase
				}
				return
			}
			if level != v.level || !slices.Equal(off, v.off) { // changed meanwhile
				return
			}
			v.ready, v.said, v.bpm, v.pickup = vox, heard, project.BPM, r.IntN(5) < 3
			if hook != nil {
				hook.file, hook.line = piece.file, vox.Line
				return
			}
			if room > 0 && !voxFits(vox, room) {
				v.tried = gesture
			}
		})
	})
}

var errNoLines = errors.New("put some spoken WAVs")

// loadVox makes one of the lines in a folder ready. It passes over a few files
// that cannot be used. If there is a Drop to come, room is the bars until then.
func loadVox(r *rand.Rand, dir string, off, recent []string, last groove.VoxEffect, p groove.Project, level, room float64) (*groove.Vox, []string, error) {
	pools, err := voxChoices(dir, off)
	if err != nil {
		return nil, nil, err
	}
	loudness := groove.GrooveLoudness(p) + level
	var fallback *groove.Vox // too long for the room there is
	var heard []string
	for range 6 {
		file, said := groove.PickVox(r, pools, recent)
		if file == "" {
			break
		}
		vox, e := readVox(r, file, last, p.BPM, loudness, room)
		if e == nil && (room == 0 || vox.Lead+vox.Voice <= room) {
			return vox, said, nil
		}
		if e == nil {
			fallback, heard = vox, said
		} else {
			err = fmt.Errorf("%s: %w", filepath.Base(file), e)
		}
		for i := range pools {
			pools[i] = slices.DeleteFunc(pools[i], func(f string) bool { return f == file })
		}
	}
	if fallback != nil {
		return fallback, heard, nil
	}
	return nil, nil, err
}

// voxChoices are the files of each folder that is ticked.
func voxChoices(dir string, off []string) (pools [][]string, err error) {
	folders, err := voxPools(dir)
	if err != nil {
		return nil, err
	}
	if len(folders) == 0 {
		_ = os.MkdirAll(dir, 0o755) // so that it can be found
		return nil, fmt.Errorf("%w in %s", errNoLines, tidyHome(dir))
	}
	for _, f := range folders {
		if !slices.Contains(off, f.name) {
			pools = append(pools, f.files)
		}
	}
	if len(pools) == 0 {
		return nil, errors.New("every folder is switched off. Tick one in Folders…")
	}
	return pools, nil
}

func readLine(file string) (*groove.Sample, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	return groove.LoadSample(filepath.Base(file), bytes.NewReader(data))
}

func readVox(r *rand.Rand, file string, last groove.VoxEffect, bpm, loudness, room float64) (*groove.Vox, error) {
	s, err := readLine(file)
	if err != nil {
		return nil, err
	}
	effect := groove.PickVoxEffect(r, last, float64(s.Frames())/float64(s.Rate()))
	shape := groove.VoxRecede
	switch {
	case room > 0:
		shape = groove.VoxApproach
	case r.IntN(4) == 0:
		shape = groove.VoxOnce
	}
	line := groove.VoxLine(file)
	vox, err := groove.NewVox(line, s, effect, shape, bpm, loudness)
	if err == nil && vox.Shape == groove.VoxApproach && vox.Lead+vox.Voice > room {
		return groove.NewVox(line, s, effect, groove.VoxOnce, bpm, loudness)
	}
	return vox, err
}

// voxPool is a folder of lines, with whatever is in the folders inside it.
type voxPool struct {
	name  string // or voxLoose
	files []string
}

// voxPools lists the WAVs in a folder, by the folders in it. Those without any
// are left out.
func voxPools(dir string) (pools []voxPool, err error) {
	var read func(dir string, depth int) (files []string)
	read = func(dir string, depth int) (files []string) {
		entries, e := os.ReadDir(dir)
		if e != nil && depth == 0 && !errors.Is(e, fs.ErrNotExist) {
			err = e
		}
		for _, entry := range entries {
			path := filepath.Join(dir, entry.Name())
			switch {
			case strings.HasPrefix(entry.Name(), "."):
			case entry.IsDir() && depth == 0:
				if inside := read(path, 1); len(inside) > 0 {
					pools = append(pools, voxPool{entry.Name(), inside})
				}
			case entry.IsDir():
				if depth < 3 {
					files = append(files, read(path, depth+1)...)
				}
			case strings.EqualFold(filepath.Ext(path), ".wav"):
				if info, e := entry.Info(); e == nil && info.Size() <= groove.MaxSampleBytes {
					files = append(files, path)
				}
			}
		}
		return files
	}
	if loose := read(dir, 0); len(loose) > 0 {
		pools = append(pools, voxPool{voxLoose, loose})
	}
	return pools, err
}

// showVoxFolders opens a panel with a tick for each folder.
func (u *UI) showVoxFolders() {
	d, fresh := u.openDrawer(voxFolders, nil)
	if fresh {
		d.SetContent(container.NewVBox(widget.NewLabel("Reading…")))
	}
	fileWork(func() {
		pools, err := voxPools(config.VocalsDir)
		if len(pools) == 0 && err == nil {
			err = os.MkdirAll(config.VocalsDir, 0o755)
		}
		fyne.Do(func() {
			if u.activeDrawer == d {
				u.fillVoxFolders(d, pools, err)
			}
		})
	})
}

func (u *UI) fillVoxFolders(d *drawer, pools []voxPool, err error) {
	v := &u.vox
	where := widget.NewLabel("Folders in " + tidyHome(config.VocalsDir) + ". Lines come from those that are ticked, and each gets an equal turn.")
	where.Wrapping = fyne.TextWrapWord
	list := container.NewVBox(where)
	if err != nil {
		where.SetText("The folder could not be read: " + err.Error())
	} else if len(pools) == 0 {
		where.SetText("Put some spoken WAVs in " + tidyHome(config.VocalsDir) + ", or in folders there, then press Look again.")
	}
	for _, p := range pools {
		lines := map[string]bool{}
		for _, f := range p.files {
			lines[groove.VoxLine(f)] = true
		}
		name := p.name
		if name == voxLoose {
			name = "In no folder"
		}
		check := newCheck(name, nil)
		check.SetChecked(!slices.Contains(v.off, p.name))
		check.OnChanged = func(on bool) {
			v.off = slices.DeleteFunc(slices.Clone(v.off), func(s string) bool { return s == p.name })
			if !on {
				v.off = append(v.off, p.name)
			}
			v.ready = nil
			u.saveJamSettings()
			u.window.Canvas().Unfocus()
		}
		count := widget.NewLabel(fmt.Sprintf("%d line%s · %d file%s", len(lines), plural(len(lines)), len(p.files), plural(len(p.files))))
		count.Importance = widget.LowImportance
		list.Add(container.NewBorder(nil, nil, check, count))
	}
	list.Add(container.NewHBox(widget.NewButton("Look again", u.showVoxFolders)))
	d.SetContent(container.NewVScroll(list))
}
