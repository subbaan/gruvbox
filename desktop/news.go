package desktop

import (
	"fmt"
	"math"
	"strings"

	"github.com/subbaan/gruvbox/groove"
)

// The line beside Pace says in plain words what is happening (alpha.101), so
// that people learn what each part of Perform does by hearing it work. Each
// sentence names the part it is about, by the name that is on the screen.

const (
	newsMix  = 8.  // bars before a mix from which it is announced
	newsJam  = 2.  // the same for one of Jam's changes
	newsPace = 3.  // bars that a choice of pace does
	newsStay = 4.  // bars that a change of Jam's stays news
	newsKeep = 16. // and that a new groove does, once its mix is over
)

// news is what matters most right now. It only reads, and is called often.
func (u *UI) news() string {
	clock := u.player.BarClock()
	invite := fmt.Sprintf("Press Live mix for a change every %d bars and a new groove about every %s", u.jam.every, u.minutes(u.mix.every))
	switch pad := u.surface.held; {
	case !u.player.Playing() && u.dj.on:
		return "Paused. Space goes on with the mix"
	case !u.player.Playing():
		return invite
	case pad != nil:
		name, _, _ := strings.Cut(pad.Text, "  ")
		return "Hold FX: " + name + ", until you let go"
	case u.player.SongMode():
		return "The song plays as you arranged it. Choose Pattern for Jam and mixes"
	}
	for _, say := range []func(float64) string{u.paceNews, u.touchNews, u.mixNews, u.conductorNews, u.voxNews, u.jamNews, u.soonNews, u.keepNews, u.macroNews} {
		if text := say(clock); text != "" {
			return text
		}
	}
	if !u.jam.on {
		return invite
	}
	return u.paceText()
}

// paceNews answers a choice of pace at once.
func (u *UI) paceNews(clock float64) string {
	if at := u.pace.chosen; at == 0 || clock < at || clock >= at+newsPace || !u.jam.on {
		return ""
	}
	return u.paceText()
}

func inBeats(from, to float64) string {
	n := max(1, int(math.Ceil((to-from)*4)))
	return fmt.Sprintf("in %d beat%s", n, plural(n))
}

func inBars(from, to float64) string {
	if to-from <= 2 {
		return inBeats(from, to)
	}
	return fmt.Sprintf("in %d bars", int(math.Ceil(to-from-jamLead)))
}

var touchWords = map[groove.TouchKind]string{
	groove.BassDip:    "is thinning out the bass",
	groove.BassKill:   "has taken the bass out",
	groove.FilterRide: "is filtering out the lows, bit by bit",
	groove.EchoOut:    "lets the last beat echo away",
	groove.RollUp:     "repeats the last bar, faster and faster",
	groove.Gap:        "leaves a beat of silence",
}

// touchComing announces the short ones, or nobody could read about them in
// time. The others may yet make way for the Conductor.
var touchComing = map[groove.TouchKind]string{
	groove.EchoOut: "is about to let the last beat echo away",
	groove.RollUp:  "is about to repeat the last bar",
	groove.Gap:     "is about to leave a beat of silence",
}

func (u *UI) touchNews(clock float64) string {
	t, sent := u.touchUp()
	if t == nil || clock < t.Start()-lampAhead || clock >= t.End {
		return ""
	}
	if clock < t.Start() || !sent {
		if words := touchComing[t.Kind]; words != "" {
			return "Hold FX " + words
		}
		return ""
	}
	back := "It all comes back "
	if u.mix.touch != nil {
		back = "The new groove lands "
	}
	return "Hold FX " + touchWords[t.Kind] + ". " + back + inBars(clock, t.End)
}

func (u *UI) mixNews(clock float64) string {
	run := u.mix.run
	if run == nil {
		return ""
	}
	groovy := "a new groove"
	if !run.Source.New {
		groovy = "“" + run.Source.Name + "”"
	}
	lands := u.mixLands()
	switch {
	case clock >= lands:
		if u.keepWanted() {
			return "Mix: this is the new groove. If you like it, press ☆ Keep above"
		}
		return "Mix: the old groove has gone, and the last parts of the new one come in"
	case run.Style == groove.MixCut:
		return "Mix: this groove is about to be cut. " + capital(groovy) + " lands " + inBars(clock, lands)
	case run.Style == groove.MixBreakdown && !u.mixLeaving():
		return "Mix: the new melody plays alone. Its kick and bass land " + inBars(clock, lands)
	case run.Style == groove.MixBreakdown:
		return "Mix: the drums fall away to make room for " + groovy
	}
	return "Mix: blending into " + groovy + ". Its bass takes over " + inBars(clock, lands)
}

func capital(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

var conductorWords = map[groove.ConductorCue]string{
	groove.Strip:  "is thinning the groove out",
	groove.Build:  "is building up the groove",
	groove.Rise:   "is raising the tension with a drum roll",
	groove.Break:  "is breaking the groove down",
	groove.Manual: "keeps to where you put its faders",
}

func (u *UI) conductorNews(clock float64) string {
	active, queued := u.player.Conductor()
	words := conductorWords[active.Cue]
	if queued.Cue == groove.Drop && words != "" {
		return "Conductor: the groove drops back " + inBeats(clock, math.Floor(clock)+1)
	}
	if words == "" {
		return ""
	}
	if active.Waiting {
		words = "has taken the kick out"
	}
	if u.auto.gesture == nil {
		return "Conductor " + words + ". Press Drop to bring it all back"
	}
	return "Conductor " + words + ". The groove drops back " + inBars(clock, u.auto.drop)
}

func (u *UI) voxNews(float64) string {
	s := u.vox.sent
	if s == nil || !u.vox.noted {
		return ""
	}
	return fmt.Sprintf("Vocals: “%s” · %s", s.Line, s.How())
}

func (u *UI) jamNews(clock float64) string {
	switch at := u.jam.landedAt; {
	case clock < at || clock >= at+newsStay:
		return ""
	case u.jam.landed == dropAll:
		return "The groove is back in full"
	case u.jam.did == "":
		return ""
	}
	return "Jam has made a change: " + u.jam.did
}

func (u *UI) soonNews(clock float64) string {
	if next := u.mix.next; next > clock && next-clock <= newsMix && u.mix.plan != nil {
		return "Mix: the next groove starts " + inBars(clock, next)
	}
	if next := u.jam.next; next > clock && next-clock <= newsJam {
		return "Jam changes something " + inBeats(clock, next)
	}
	return ""
}

func (u *UI) keepNews(clock float64) string {
	if m := u.session.Mix; m == nil || clock < u.mix.start || clock >= u.mix.start+float64(m.Bars())+newsKeep || !u.keepWanted() {
		return ""
	}
	return "This new groove is saved nowhere yet. If you like it, press ☆ Keep above"
}

// macroNews does not name the faders: at ×3, others set off several times a bar.
func (u *UI) macroNews(float64) string {
	if !u.jam.on || !u.auto.faders {
		return ""
	}
	return "Live macros are moving the faders by themselves. Drag one to take it over"
}
