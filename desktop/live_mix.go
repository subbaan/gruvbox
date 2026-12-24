package desktop

import (
	"fmt"
	"image/color"
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	fynetheme "fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// liveMix is the one button for an endless mix. It plays, with Jam on and
// mixing into other grooves. For someone who has not set up Mix it lends a
// setup that suits, which is never saved and goes back when it ends.
type liveMix struct {
	on      bool
	lent    mixSetup // what Live mix chose
	own     mixSetup // what was there before
	button  *widget.Button
	outline *canvas.Rectangle // over the button, while it is off
}

// mixSetup is what Live mix may lend.
type mixSetup struct {
	from                             mixFrom
	varied, faders, conduct, touches bool
}

func (u *UI) mixSetup() mixSetup {
	return mixSetup{u.mix.from, u.mix.vary, u.auto.faders, u.auto.conduct, u.touch.on}
}

// ownMixSetup is the setup without what Live mix has lent. A setting that was
// changed meanwhile is the user's.
func (u *UI) ownMixSetup() mixSetup {
	now := u.mixSetup()
	if !u.dj.on {
		return now
	}
	lent, own := u.dj.lent, u.dj.own
	if now.from == lent.from {
		now.from = own.from
	}
	for _, b := range []struct {
		now       *bool
		lent, own bool
	}{{&now.varied, lent.varied, own.varied}, {&now.faders, lent.faders, own.faders}, {&now.conduct, lent.conduct, own.conduct}, {&now.touches, lent.touches, own.touches}} {
		if *b.now == b.lent {
			*b.now = b.own
		}
	}
	return now
}

func (u *UI) useMixSetup(s mixSetup) {
	u.mix.from, u.mix.vary, u.auto.faders, u.auto.conduct, u.touch.on = s.from, s.varied, s.faders, s.conduct, s.touches
	if u.mix.source != nil {
		setSelectIndex(u.mix.source, int(s.from))
		setSelectIndex(u.mix.ways, map[bool]int{true: 1}[s.varied])
	}
	u.drawAuto()
	u.syncConductor()
}

func (u *UI) toggleLiveMix() {
	if u.dj.on {
		u.setJam(false) // ends it
		if u.player.Playing() {
			u.togglePlay()
		}
		u.status.SetText("Live mix off. Press Play to go on with this groove")
		return
	}
	if u.audioError != nil {
		u.showError(u.audioError)
		return
	}
	u.dj.own = u.mixSetup()
	u.dj.lent = u.dj.own
	if u.mix.from == mixOff {
		u.dj.lent = mixSetup{mixBoth, true, true, true, true}
	}
	u.dj.on = true
	u.useMixSetup(u.dj.lent)
	if u.player.SongMode() {
		u.setSongMode(false)
	}
	if !u.jam.on {
		u.setJam(true)
	}
	if !u.player.Playing() {
		u.togglePlay()
	}
	minutes := max(1, int(math.Round(float64(u.mix.every)*4/u.tempo())))
	u.status.SetText(fmt.Sprintf("Live mix on: the groove keeps changing, with a new one about every %d minute%s. Space pauses, J holds on to this groove", minutes, plural(minutes)))
	u.drawLiveMix()
}

// endLiveMix takes back what was lent. Switching Jam off or opening another
// project ends it too, and the music goes on.
func (u *UI) endLiveMix() {
	if !u.dj.on {
		return
	}
	own := u.ownMixSetup()
	u.dj.on = false
	u.useMixSetup(own)
	u.drawLiveMix()
}

// liveMixButton is green, on or off, so that it is found at a glance: an
// outline while it is off, and filled while it is on.
func (u *UI) liveMixButton() fyne.CanvasObject {
	u.dj.button = widget.NewButtonWithIcon("Live mix", fynetheme.NewSuccessThemedResource(fynetheme.MediaMusicIcon()), u.toggleLiveMix)
	u.dj.outline = canvas.NewRectangle(color.Transparent)
	u.dj.outline.CornerRadius = fynetheme.InputRadiusSize()
	u.drawLiveMix()
	return container.NewStack(u.dj.button, u.dj.outline)
}

func (u *UI) drawLiveMix() {
	b, outline := u.dj.button, u.dj.outline
	if b == nil {
		return
	}
	importance, width := widget.MediumImportance, float32(1.5)
	if u.dj.on {
		importance, width = widget.SuccessImportance, 0
	}
	if b.Importance != importance {
		b.Importance = importance
		b.Refresh()
	}
	if green := colour(u.scheme.Roles().Success); outline.StrokeColor != green || outline.StrokeWidth != width {
		outline.StrokeColor, outline.StrokeWidth = green, width
		outline.Refresh()
	}
}
