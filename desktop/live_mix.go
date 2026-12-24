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
	outline *canvas.Rectangle  // over the button, while it is off
	tab     *container.TabItem // Perform, where everything it does can be seen
	green   bool               // the icon on that tab
	seen    bool               // the user has been there
	early   bool               // the first mix, which comes sooner, is still to come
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
	u.drawPace()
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
	u.dj.on, u.dj.early = true, u.dj.own.from == mixOff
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
	next := "a new one about every " + u.minutes(u.mix.every)
	if u.dj.early {
		next = "a new one in about a minute, then every " + u.minutes(u.mix.every)
	}
	u.status.SetText(fmt.Sprintf("Live mix on: the groove keeps changing, with %s. Space pauses, J holds on to this groove", next))
	u.drawLiveMix()
}

// endLiveMix takes back what was lent. Switching Jam off or opening another
// project ends it too, and the music goes on.
func (u *UI) endLiveMix() {
	if !u.dj.on {
		return
	}
	own := u.ownMixSetup()
	u.dj.on, u.dj.early = false, false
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

var tabIcon, tabIconGreen = fynetheme.NewThemedResource(fynetheme.MediaMusicIcon()), fynetheme.NewSuccessThemedResource(fynetheme.MediaMusicIcon())

// performTab has the icon of the Live mix button.
func (u *UI) performTab(content fyne.CanvasObject) *container.TabItem {
	u.dj.tab = container.NewTabItemWithIcon("Perform", tabIcon, content)
	return u.dj.tab
}

// drawPerformTab leads from Live mix to Perform: the icon on the tab is green
// while it is on. Until the user has been there it is green every other beat.
// That is not smooth like a lamp because Fyne redraws every tab for it (7 ms).
func (u *UI) drawPerformTab() {
	if u.dj.tab == nil || u.editorTabs == nil {
		return
	}
	green := u.dj.on
	if green && !u.dj.seen && u.player.Playing() {
		green = math.Mod(math.Floor(u.player.AudibleBarClock(u.tempo())*4), 2) == 0
	}
	if green == u.dj.green {
		return
	}
	u.dj.green, u.dj.tab.Icon = green, tabIcon
	if green {
		u.dj.tab.Icon = tabIconGreen
	}
	u.editorTabs.Refresh()
}

// seePerform ends the pulse for good once Perform has been opened.
func (u *UI) seePerform() {
	if u.dj.seen || !u.performing() {
		return
	}
	u.dj.seen = true
	if !u.auto.readOnly {
		u.saveJamSettings()
	}
	u.drawPerformTab()
}

func (u *UI) drawLiveMix() {
	u.drawPerformTab()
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
