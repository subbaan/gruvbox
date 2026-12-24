package desktop

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	fynetheme "fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/groove"
)

// mixFrom is where Jam finds grooves to mix into.
type mixFrom int

const (
	mixOff mixFrom = iota
	mixSaved
	mixNew
	mixBoth
)

var mixFroms = []string{"off", "saved", "new", "both"}

// mixChoices are the bars from the start of one mix to the next.
var mixChoices = []int{64, 128, 256}

const (
	mixPrepare = 16 // bars before a mix that its groove is chosen and prepared
	creepBars  = 8  // how often the tempo moves after a mix, on a downbeat
	creepStep  = .5 // BPM it moves by, which nobody notices
	mixAction  = "Mix · "
)

var pickMixStyle = groove.PickMixStyle // tests choose

// mixMode is the UI side of the auto-mix (alpha.78): groove.Mix makes the
// changes; this finds the next groove in the background and says when.
type mixMode struct {
	from  mixFrom
	every int  // bars
	any   bool // any style
	vary  bool // mix in different ways, not only blends

	next    float64     // bar clock the next one starts at; 0 = not scheduled
	now     bool        // the user asked for it
	plan    *groove.Mix // prepared for then
	finding bool
	turn    int // counts plans given up, so that late results are ignored
	library mixLibrary
	fresh   bool              // the last mix was into a new groove
	recent  []string          // IDs of the latest sources, newest last
	bad     map[string]bool   // sources that could not be prepared
	saved   map[string]string // files that new grooves were saved as, by snapshot ID

	run    *groove.Mix       // under way
	ride   *groove.Ride      // and how its faders move
	start  float64           // bar clock of its first bar
	filled int               // how many of its drum fills have been queued
	touch  *groove.Touch     // that goes with it, or nil
	sent   bool              // the player has the touch
	styles []groove.MixStyle // of the mixes so far, latest last
	count  int               // tells the undo steps of two mixes apart

	// A mix keeps the tempo it began at, as a DJ matches the next record to the
	// one playing. After it, the tempo creeps towards the new groove's own.
	bpm    float64 // the tempo playing; 0 = the project's
	toward float64 // the project's tempo, unless someone has changed it since
	creep  float64 // bar clock of the next step; 0 = not scheduled

	leaving     *groove.GrooveSnapshot // the groove it takes over from
	leavingName string
	leavingNew  bool                   // and Keep was lit for it
	kept        *groove.GrooveSnapshot // the last that Keep took of the pattern itself
	keptAt      int                    // and the Session.Edits it had then
	mixedAt     int                    // the Session.Edits after the last mix
	own         []string               // IDs of the groove that is playing, as it came in and as kept

	source, ways    *keySelect
	nowButton, keep *widget.Button
}

func (u *UI) mixRow() fyne.CanvasObject {
	m := &u.mix
	from := newSelect(mixFroms, nil)
	from.PlaceHolder = mixFroms[mixSaved] // sets the width
	from.SetSelectedIndex(int(m.from))
	bars := []string{}
	for _, n := range mixChoices {
		bars = append(bars, fmt.Sprintf("%d bars", n))
	}
	every := newSelect(bars, nil)
	every.PlaceHolder = bars[len(bars)-1]
	every.SetSelectedIndex(slices.Index(mixChoices, m.every))
	style := newSelect([]string{"similar", "any style"}, nil)
	style.PlaceHolder = "any style"
	style.SetSelectedIndex(map[bool]int{true: 1}[m.any])
	ways := newSelect([]string{"blends only", "varied"}, nil)
	ways.PlaceHolder = "blends only"
	ways.SetSelectedIndex(map[bool]int{true: 1}[m.vary])
	changed := func(string) {
		m.from, m.every, m.any = mixFrom(from.SelectedIndex()), mixChoices[every.SelectedIndex()], style.SelectedIndex() == 1
		m.vary = ways.SelectedIndex() == 1
		if m.run == nil {
			u.dropMix()
		}
		u.saveJamSettings()
		u.drawPace()
		u.updateJam()
	}
	from.OnChanged, every.OnChanged, style.OnChanged, ways.OnChanged = changed, changed, changed, changed
	m.source, m.ways, u.pace.mix = from, ways, every
	m.nowButton = widget.NewButton("Mix now", u.mixNow)
	help := u.helpButton("While Jam is on, moves on to another groove every so many bars, as a DJ would. A blend takes 16 bars: the new hats come first, then the snare or clap, then the kick, bass and key together after a drum fill, and the other synths last. Each part fades in or out, and if the keys go together a new melody comes in under the old one. Then Jam carries on from the new groove.\n\nMix style, varied: picks one of four ways each time, never the same twice running. Besides the blend, there is one with the bass out for the two bars before the change, a cut (the old groove plays four more bars, its last beat echoes away and the new one lands whole) and a breakdown (the drums fall away, the new melody comes in alone, then its kick and bass land). A cut is at most one mix in four, and more likely if the keys do not go together.\n\nThe tempo does not change during a mix. Afterwards it creeps to the new groove's own, by half a BPM every 8 bars. Type a tempo to set it at once.\n\nSaved: your projects (those in the projects folder and those you used lately, with the pattern that was selected when you saved them) and your ★ favourite grooves. New: grooves made on the spot. Both takes turns, and makes a new one when nothing saved fits.\n\nSimilar: only grooves in the same style. Any style: whatever the style. Either way the tempo is within 10%, and related keys are preferred.\n\nThe line above the tabs marks a new groove NEW, and Keep is green until you keep or save it. ☆ Keep adds the groove to your favourites as you hear it at that moment, with what Jam has done to it, and Save as saves the project as it is now. During a mix, Keep is for the old groove until that stops and for the new one after that.\n\nHeld tracks (H) play on: a held synth keeps the key, and any held track keeps the tempo and swing. Samplers are muted when the old groove stops, and samples in saved projects are not brought in. Other pattern pads stay as they are.\n\nMix now starts at the next group of 4 bars, with Jam off too. Press it again to cancel. One undo takes back a whole mix.")
	// Two rows, or the window could not be made as narrow as before.
	return container.NewVBox(
		container.NewBorder(nil, nil, container.NewHBox(widget.NewLabel("Mix"), from, every, style, u.withLamp(m.nowButton, m.nowButton)), help),
		container.NewHBox(widget.NewLabel("Mix style"), ways))
}

// keepButtons sit in the line above the tabs. They are always there, and
// nothing to their left changes its width, so they stay where they are.
func (u *UI) keepButtons() fyne.CanvasObject {
	m := &u.mix
	m.keep = widget.NewButton("☆ Keep", u.keepPlaying)
	return container.NewHBox(widget.NewButtonWithIcon("Save as…", fynetheme.DocumentSaveIcon(), u.saveAs), m.keep)
}

// keepPlaying adds the groove that is playing to the favourites. It never
// takes one out, so a second click does no harm.
func (u *UI) keepPlaying() {
	if u.isKept() {
		u.status.SetText("Already in your favourites. ≡ → Groove history takes it out")
		return
	}
	s := u.toKeep()
	if s == nil {
		captured := u.captureGroove()
		s, u.mix.kept, u.mix.keptAt = &captured, &captured, u.session.Edits
		u.mix.own = append(u.mix.own, captured.ID)
	}
	u.toggleFavourite(*s)
	if d := u.drawerTitled(historyTitle); d != nil {
		u.fillHistory(d)
	}
	u.updateJam()
}

// toKeep is the groove that Keep is for, or nil to take the pattern as it
// sounds. In the first half of a mix it is the old groove, as it was when the
// mix began. In the second it is the new one, whole: some of its parts have yet
// to come in, and Jam has not changed it.
func (u *UI) toKeep() *groove.GrooveSnapshot {
	m := &u.mix
	switch {
	case u.mixLeaving():
		return m.leaving
	case m.run != nil:
		return &m.run.Source.Groove
	case m.keptAt == u.session.Edits:
		return m.kept
	}
	return nil
}

// keepWanted reports whether the groove that plays is a new one from a mix that
// has been neither kept nor saved. Once some version of it has been kept, Keep
// stays plain, whatever Jam does to it.
func (u *UI) keepWanted() bool {
	m := &u.mix
	if u.mixLeaving() {
		return m.leavingNew && !u.inFavourites(m.leaving.ID)
	}
	kept := m.own
	mix := m.run
	if mix != nil {
		kept = nil // of the old groove
	} else if u.mixedInto() != "" {
		mix = u.session.Mix
	}
	return mix != nil && mix.Source.New && m.saved[mix.Source.ID] == "" &&
		!u.inFavourites(mix.Source.Groove.ID) && !slices.ContainsFunc(kept, u.inFavourites)
}

func (u *UI) isKept() bool {
	s := u.toKeep()
	return s != nil && u.inFavourites(s.ID)
}

// inFavourites also works before Groove history has read them.
func (u *UI) inFavourites(id string) bool {
	if u.history.loaded {
		return u.isFavourite(id)
	}
	return slices.ContainsFunc(u.mix.library.favourites, func(f groove.GrooveSnapshot) bool { return f.ID == id })
}

// mixLeaving reports whether a mix is under way and the old groove still plays:
// until the bass changes, or in a breakdown until the new melody comes in.
func (u *UI) mixLeaving() bool {
	return u.mix.run != nil && u.player.BarClock() < u.mix.start+float64(u.mix.run.Leaves())
}

// mixLands is the bar clock at which the new kick and bass come in, while a mix
// is under way.
func (u *UI) mixLands() float64 {
	if u.mix.run == nil {
		return 0
	}
	return u.mix.start + float64(u.mix.run.Lands())
}

// mixNow asks for a mix at the next group of four bars, or cancels it.
func (u *UI) mixNow() {
	m := &u.mix
	switch {
	case m.run != nil:
		u.status.SetText("Already mixing: undo takes a mix back")
		return
	case m.now:
		m.now, m.next = false, 0
		u.status.SetText("Mix cancelled")
	case !u.player.Playing() || u.player.SongMode():
		u.status.SetText("Play a pattern to mix into another groove")
	default:
		m.now, m.next = true, nextGroup(u.player.BarClock(), 4)
	}
	u.updateJam()
}

// nextGroup is the next multiple of n bars that an edit can still reach.
func nextGroup(clock, n float64) float64 { return (math.Floor((clock+jamLead)/n) + 1) * n }

// mixTick runs before Jam's own tick, as a mix takes precedence.
func (u *UI) mixTick() {
	m := &u.mix
	u.creepTick()
	u.mixTouch()
	if m.run != nil {
		u.mixAlong()
		return
	}
	if !u.player.Playing() || u.player.SongMode() {
		m.now, m.next = false, 0
		return
	}
	if !m.now && (!u.jam.on || m.from == mixOff) {
		m.next = 0
		return
	}
	clock := u.player.BarClock()
	if m.next == 0 {
		m.next = nextGroup(clock, 8) - 8 + u.mixWait()
	}
	p := u.session.Project
	p.BPM = u.tempo()
	ready := m.plan != nil && m.plan.Slot == p.Pattern && groove.MixFits(p, m.plan.Source.Groove, true)
	if !ready && clock >= m.next-mixPrepare {
		m.plan = nil
		u.findMix()
	}
	if m.next == 0 || clock < m.next-jamLead {
		return
	}
	busy := u.liveSlider != nil || len(u.modals) > 0 || u.player.QueuedPattern() >= 0 || u.jam.cue != "" || u.conducting() || u.touchingAt(m.next)
	if !ready || busy {
		m.next = nextGroup(clock, map[bool]float64{true: 4, false: 8}[m.now])
		return
	}
	if why := m.plan.Blocked(p); why != "" {
		u.status.SetText("Mix · " + why)
		u.skipMix()
		return
	}
	u.beginMix(math.Floor(clock) + 1)
}

// skipMix gives this one up and waits for the next.
func (u *UI) skipMix() {
	m := &u.mix
	m.next = nextGroup(u.player.BarClock(), 8) - 8 + u.mixWait()
	m.now = false
}

// findMix chooses the next groove and prepares it, in the background.
func (u *UI) findMix() {
	m := &u.mix
	if m.finding {
		return
	}
	from := m.from
	if from == mixOff { // Mix now
		from = mixBoth
	}
	if from != mixNew && !m.library.ready {
		u.readMixLibrary()
		return
	}
	m.finding = true
	playing := u.path
	if u.session.Mix != nil {
		playing = u.session.Mix.Source.ID
	}
	own := slices.Clone(m.own) // never into itself
	sources := slices.DeleteFunc(m.library.sources(), func(s groove.MixSource) bool {
		return s.ID == playing || slices.Contains(own, s.ID) || m.bad[s.ID]
	})
	project, state, recent := u.session.Project.Clone(), u.jam.state.Clone(), slices.Clone(m.recent)
	project.BPM = u.tempo()
	turn, any, fresh, vary, styles := m.turn, m.any, m.fresh, m.vary, slices.Clone(m.styles)
	fileWork(func() {
		r := newRand()
		var source groove.MixSource
		found := false
		if from == mixSaved || from == mixBoth && fresh {
			source, found = groove.PickMix(r, project, sources, recent, any)
		}
		if !found && from != mixSaved {
			source, found = groove.NewMixGroove(r, project, any), true
		}
		var plan *groove.Mix
		var err error
		if found {
			way := groove.MixBlend
			if vary {
				way = pickMixStyle(r, project, source, styles)
			}
			plan, err = groove.PlanMix(project, source, state, way)
		}
		fyne.Do(func() {
			if turn != m.turn {
				return
			}
			m.finding = false
			switch {
			case !found:
				u.status.SetText("Mix · nothing saved fits this style and tempo")
				u.skipMix()
			case err != nil: // another is chosen at the next tick
				if m.bad == nil {
					m.bad = map[string]bool{}
				}
				m.bad[source.ID] = true
			default:
				m.plan = plan
			}
		})
	})
}

func (u *UI) beginMix(bar float64) {
	m := &u.mix
	old := u.captureGroove()
	u.addRecent(old)
	if m.leaving, m.leavingName = u.toKeep(), u.grooveName(); m.leaving == nil {
		m.leaving = &old
	}
	m.leavingNew, u.dj.early = u.keepWanted(), false
	m.run, m.plan, m.now = m.plan, nil, false
	m.start, m.next, m.filled = bar, 0, 0
	m.touch, m.sent = m.run.Touch(bar), false
	m.styles = append(m.styles[max(0, len(m.styles)-8):], m.run.Style)
	m.count++
	if u.stepMix(uint64(bar), false) {
		u.status.SetText("Mixing to " + u.mixName(m.run) + " · " + strings.ToLower(m.run.Style.Name()))
	}
}

// mixTouch hands the player a mix's touch when its time comes.
func (u *UI) mixTouch() {
	m := &u.mix
	if m.touch == nil {
		return
	}
	switch clock := u.player.BarClock(); {
	case !u.player.Playing() || clock >= m.touch.End || m.touch.Start() > clock+groove.TouchLongest*4: // or the clock has started again
		m.touch, m.sent = nil, false
	case !m.sent && clock >= m.touch.Start()-jamLead:
		m.sent = true
		u.player.SetTouch(m.touch)
	}
}

// dropMixTouch lets everything back in at once.
func (u *UI) dropMixTouch() {
	if u.mix.sent {
		u.player.SetTouch(nil)
	}
	u.mix.touch, u.mix.sent = nil, false
}

// touchUp is the touch that is chosen or playing, a mix's or one of Auto's, and
// whether the player has it.
func (u *UI) touchUp() (t *groove.Touch, sent bool) {
	if u.mix.touch != nil {
		return u.mix.touch, u.mix.sent
	}
	return u.touch.run, u.touch.sent
}

// stepMix makes the next changes, at the start of a bar, or all that are left
// at once. They share one undo step.
func (u *UI) stepMix(bar uint64, all bool) bool {
	m := &u.mix
	run := m.run
	first, playing := run.NextBar() == 0, u.tempo()
	selected := groove.Track{}
	if t := u.selectedTrack(); t != nil {
		selected = *t
	}
	ok := u.commitEdit(bar*4, func() error {
		err := u.session.DoJam(mixAction+u.mixName(run), fmt.Sprint("mix ", m.count), func(p *groove.Project) error {
			run.Step(p, u.jam.state.Dropped)
			if first {
				m.bpm, m.toward, m.creep = playing, p.BPM, 0
				m.ride = run.Ride(bar)
				u.player.SetRide(m.ride)
			}
			for all && !run.Done() {
				run.Step(p, u.jam.state.Dropped)
			}
			return nil
		})
		if err == nil {
			u.session.Mix = run
		}
		return err
	})
	if !ok {
		u.dropMix()
		return false
	}
	u.regenerated = true
	if u.session.Project.Track(selected.ID) == nil { // follow the part being edited
		if t := run.Replaces(u.session.Project, selected); t != nil {
			u.selected = t.ID
			u.refresh()
		}
	}
	return true
}

// mixAlong moves the tempo and makes each change on its bar.
func (u *UI) mixAlong() {
	m := &u.mix
	if !u.player.Playing() || u.player.SongMode() || u.session.Project.Pattern != m.run.Slot {
		u.endMix()
		return
	}
	clock := u.player.BarClock()
	due := m.start + float64(m.run.NextBar())
	if clock >= due-jamLead && (u.liveSlider != nil || len(u.modals) > 0) {
		// The faders wait too, or the old bass would go before the new one comes.
		m.start++
		m.ride = m.ride.Later(1)
		u.player.SetRide(m.ride)
		if m.touch != nil { // a bass kill just goes on; an echo comes again
			m.touch, m.sent = m.run.Touch(m.start), false
		}
		u.publish(0)
		return
	}
	if clock >= due-jamLead {
		bar := math.Floor(clock) + 1
		if !u.stepMix(uint64(bar), false) {
			return
		}
		switch at := int(due - m.start); {
		case at == m.run.Lands() && at == m.run.Leaves():
			u.noteSet(bar, "The bass, kick and key change", true)
		case at == m.run.Lands():
			u.noteSet(bar, "The bass and kick land", true)
		case at == m.run.Leaves():
			u.noteSet(bar, "The new melody comes in alone", true)
		}
		if m.run.Done() {
			u.mixDone()
			return
		}
	}
	fills := m.run.Fills()
	if m.filled >= len(fills) {
		return
	}
	if fill := m.start + float64(fills[m.filled]); clock >= fill-jamLead {
		m.filled++
		if clock < fill && u.player.QueuedPerformance() == 0 {
			u.player.QueueMixFill(u.heard())
		}
	}
}

// tempo is the tempo that is playing: the project's, or what a mix has kept.
// Setting one by hand takes over.
func (u *UI) tempo() float64 {
	if m := &u.mix; m.bpm != 0 && m.toward == u.session.Project.BPM {
		return m.bpm
	}
	return u.session.Project.BPM
}

// creepTick moves the tempo a step nearer the project's now and then. While a
// mix is under way it stands still. A few larger steps are better than many
// small ones: a grab only reaches back to the last.
func (u *UI) creepTick() {
	m := &u.mix
	if m.bpm == 0 {
		return
	}
	if m.toward != u.session.Project.BPM || !u.player.Playing() || u.player.SongMode() {
		u.settleTempo()
		return
	}
	clock := u.player.BarClock()
	if m.run != nil {
		m.creep = 0
		return
	}
	if m.creep == 0 {
		m.creep = nextGroup(clock, creepBars)
	}
	if clock < m.creep-jamLead || u.vox.sent != nil { // a line keeps the tempo it was made for
		return
	}
	m.creep = nextGroup(clock, creepBars)
	m.bpm += max(-creepStep, min(creepStep, m.toward-m.bpm))
	if m.bpm == m.toward {
		m.bpm = 0
	}
	u.publish(uint64(math.Floor(clock)+1) * 4)
	u.drawTempo()
}

// keepTempo is for undo and redo: taking a mix back, or making it again, must
// not make the tempo jump either.
func (u *UI) keepTempo(mix *groove.Mix, tempo float64) {
	if m := &u.mix; u.session.Mix != mix && u.player.Playing() && !u.player.SongMode() {
		m.bpm, m.toward, m.creep = tempo, u.session.Project.BPM, 0
	}
}

// settleTempo goes to the project's own tempo at once.
func (u *UI) settleTempo() {
	was := u.tempo()
	u.mix.bpm, u.mix.creep = 0, 0
	if u.tempo() != was {
		u.publish(0)
		u.drawTempo()
	}
}

func (u *UI) drawTempo() { setEntry(u.bpm, fmt.Sprintf("%.0f", u.tempo())) }

// endMix makes the rest of a mix's changes at once, before the pattern or the
// transport moves on.
func (u *UI) endMix() {
	m := &u.mix
	if m.run == nil {
		m.next, m.now = 0, false
		return
	}
	if u.session.Project.Pattern != m.run.Slot {
		u.dropMix()
		return
	}
	u.dropMixTouch()
	if u.stepMix(0, true) {
		u.mixDone()
		m.next = 0
	}
}

// mixDone hands the new groove to Jam, as its theme.
func (u *UI) mixDone() {
	m := &u.mix
	run := m.run
	next := math.Floor(m.start/8)*8 + float64(m.every)
	for id := range u.jam.state.Dropped {
		if t := u.session.Project.Track(id); t != nil && t.Kind == groove.Sampler {
			delete(u.jam.state.Dropped, id) // Drop must not bring it back
		}
	}
	played := append(slices.Clone(m.own), m.leaving.ID, run.Source.ID)
	u.renewTheme(groove.AllParts)
	u.session.Mix = run
	m.own, m.mixedAt = []string{run.Source.ID, run.Source.Groove.ID}, u.session.Edits
	if u.inFavourites(run.Source.Groove.ID) { // until something changes it
		m.kept, m.keptAt = &run.Source.Groove, m.mixedAt
	}
	for _, id := range played {
		m.recent = append(slices.DeleteFunc(m.recent, func(s string) bool { return s == id }), id)
	}
	m.recent = m.recent[max(0, len(m.recent)-64):]
	m.fresh, m.library.ready = run.Source.New, false
	m.next = next
	u.jam.next = 0
	u.addRecent(run.Source.Groove)
	u.status.SetText("Mixed to " + u.mixName(run))
}

// dropMix forgets a mix, prepared or under way, and leaves the project as it
// is.
func (u *UI) dropMix() {
	m := &u.mix
	if m.run != nil { // no part may stay faded out, as another pad may need it
		u.player.SetRide(m.ride.Release())
		u.publish(0)
		u.dropMixTouch()
	}
	m.run, m.plan, m.next, m.now, m.finding = nil, nil, 0, false, false
	m.turn++
}

// mixName names a mix's groove, marking one that is saved nowhere.
func (u *UI) mixName(m *groove.Mix) string {
	if !m.Source.New {
		return m.Source.Name
	}
	if name := u.mix.saved[m.Source.ID]; name != "" {
		return name
	}
	parts := []string{"NEW"}
	if style := m.Source.Groove.Style; style != "" {
		parts = append(parts, style)
	}
	if m.Key != nil {
		parts = append(parts, m.Key.Name())
	}
	return strings.Join(append(parts, fmt.Sprintf("%.0f BPM", m.BPM)), " · ")
}

// mixedInto names the groove the last mix brought in, while it plays, or "".
func (u *UI) mixedInto() string {
	m, p := u.session.Mix, u.session.Project
	if m == nil || m.Slot != p.Pattern || !m.In(p) {
		return ""
	}
	return u.mixName(m)
}

// grooveName is that, or else the style and key.
func (u *UI) grooveName() string {
	if name := u.mixedInto(); name != "" {
		return name
	}
	parts := []string{}
	if style := u.session.Project.Style; style != "" {
		parts = append(parts, style)
	}
	if key := u.session.Project.Key; key != nil {
		parts = append(parts, key.Name())
	}
	return strings.Join(parts, " · ")
}

// mixSaved is told that the project was saved, and with it a new groove. Early
// in a mix, most of the new one is not in it yet.
func (u *UI) mixSaved(path string) {
	if u.mixLeaving() || u.mixedInto() == "" || !u.session.Mix.Source.New {
		return
	}
	if u.mix.saved == nil {
		u.mix.saved = map[string]string{}
	}
	u.mix.saved[u.session.Mix.Source.ID] = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	u.updateJam()
}

func (u *UI) mixProgress() string {
	bars := u.mix.run.Bars()
	bar := int(max(0, min(float64(bars)-1, math.Floor(u.player.BarClock()-u.mix.start)))) + 1
	return fmt.Sprintf("mixing · bar %d of %d", bar, bars)
}

// mixAhead says when the next mix starts, or "".
func (u *UI) mixAhead() string {
	if u.mix.next == 0 {
		return ""
	}
	bars := max(1, int(math.Ceil(u.mix.next-u.player.BarClock())))
	return fmt.Sprintf(" · mix in %d bar%s", bars, plural(bars))
}

// drawMix shows the state of Mix now and Keep.
func (u *UI) drawMix() {
	m := &u.mix
	if m.nowButton != nil {
		setButtonEnabled(m.nowButton, u.player.Playing() && !u.player.SongMode())
	}
	if m.keep == nil {
		return
	}
	text := "☆ Keep"
	if u.isKept() {
		text = "★ Kept"
	}
	if m.keep.Text != text {
		m.keep.SetText(text)
	}
	importance := widget.MediumImportance
	if u.keepWanted() {
		importance = widget.SuccessImportance
	}
	if m.keep.Importance != importance {
		m.keep.Importance = importance
		m.keep.Refresh()
	}
}
