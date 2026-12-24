package desktop

import (
	"fmt"
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

// A pace sets how much happens in one choice (alpha.100): how often Jam changes
// something and how often a mix comes. The menus further down still set them one
// by one, and then the pace is "custom".
type pace struct {
	name     string
	jam, mix int // bars, from jamChoices and mixChoices
}

// Lively is for new users, who should hear soon what Live mix does; Background
// is what the user of alpha.98 had arrived at.
var paces = []pace{{"Lively", 16, 64}, {"Relaxed", 32, 128}, {"Background", 64, 128}}

// earlyMix is when the first mix of a Live mix comes, in bars, for someone who
// has not set up Mix.
const earlyMix = 32

type paceRow struct {
	pace, jam, mix *keySelect // the last two are in the Jam panel
	label          *widget.Label
	chosen         float64 // the bar clock at the last choice of a pace
}

func (u *UI) paceControls() fyne.CanvasObject {
	names := []string{}
	for _, p := range paces {
		names = append(names, p.name)
	}
	r := &u.pace
	r.pace = newSelect(names, nil)
	r.pace.PlaceHolder = "custom"
	r.pace.OnChanged = func(string) {
		if i := r.pace.SelectedIndex(); i >= 0 {
			u.setPace(paces[i])
		}
	}
	r.label = widget.NewLabel("")
	r.label.Truncation = fyne.TextTruncateEllipsis
	help := u.helpButton("How much happens in a Live mix, or in Jam.\n\nLively: Jam changes something every 16 bars and a new groove comes every 64, about two minutes.\n\nRelaxed: every 32 and every 128 bars, about four minutes.\n\nBackground: every 64 and every 128 bars. Each groove has time to breathe, for music while you do something else.\n\nThe pace sets the bars beside Jam and Mix further down. If you change those yourself, it says custom.\n\nNew grooves come in a Live mix, or in a Jam with Mix set to anything but off.\n\nThe line beside it says what is happening as you hear it, and which part of Perform is doing it.")
	u.drawPace()
	width := newSelect(names, nil) // as wide as its longest name
	width.PlaceHolder = "Background"
	return container.NewBorder(nil, nil, container.NewHBox(widget.NewLabelWithStyle("Pace", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), container.New(&fixedWidth{width.MinSize().Width}, r.pace)), help, r.label)
}

func (u *UI) setPace(p pace) {
	u.jam.every, u.jam.next, u.jam.owed = p.jam, 0, 0
	u.pace.chosen = u.player.BarClock()
	if u.mix.every = p.mix; u.mix.run == nil {
		u.dropMix()
	}
	u.saveJamSettings()
	u.drawPace()
	u.updateJam()
}

// drawPace makes the three menus agree with the settings.
func (u *UI) drawPace() {
	r := &u.pace
	if r.pace == nil {
		return
	}
	chosen := -1
	for i, p := range paces {
		if p.jam == u.jam.every && p.mix == u.mix.every {
			chosen = i
		}
	}
	setSelectIndex(r.pace, chosen)
	for i, bars := range jamChoices {
		if bars == u.jam.every && r.jam != nil {
			setSelectIndex(r.jam, i)
		}
	}
	for i, bars := range mixChoices {
		if bars == u.mix.every && r.mix != nil {
			setSelectIndex(r.mix, i)
		}
	}
	setLabel(r.label, u.news())
}

// paceText is what the line beside Pace says when nothing else is going on.
func (u *UI) paceText() string {
	text := fmt.Sprintf("A change every %d bars", u.jam.every)
	if u.mix.from != mixOff {
		text += fmt.Sprintf(" · a new groove about every %s", u.minutes(u.mix.every))
	}
	return text
}

// minutes is how long so many bars last, in words.
func (u *UI) minutes(bars int) string {
	if n := max(1, int(math.Round(float64(bars)*4/u.tempo()))); n > 1 {
		return fmt.Sprintf("%d minutes", n)
	}
	return "minute"
}

// mixWait is how many bars to wait for the next mix.
func (u *UI) mixWait() float64 {
	if u.dj.early {
		return float64(min(earlyMix, u.mix.every))
	}
	return float64(u.mix.every)
}
