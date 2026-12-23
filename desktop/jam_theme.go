package desktop

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/groove"
)

const returnNow = "Return now"

// themeChoices are the changes Jam makes between returns; 0 is never.
var themeChoices = []int{0, 6, 12, 24}

func (u *UI) themeRow() fyne.CanvasObject {
	options, chosen := []string{}, 0
	for i, n := range themeChoices {
		name := "never returns"
		if n > 0 {
			name = fmt.Sprintf("every %d changes", n)
		}
		options = append(options, name)
		if n == u.jam.state.Return {
			chosen = i
		}
	}
	every := widget.NewSelect(options, nil)
	every.PlaceHolder = options[len(options)-1] // sets the width
	every.SetSelectedIndex(chosen)
	every.OnChanged = func(string) {
		u.jam.state.Return = themeChoices[every.SelectedIndex()]
		u.saveJamSettings()
		u.updateJam()
	}
	u.jam.themeNow = widget.NewButton(returnNow, func() { u.queueJam(returnNow) })
	u.jam.controls = append(u.jam.controls, u.jam.themeNow)
	keep := widget.NewButton("Set theme", func() {
		u.finishLiveSlider()
		u.setTheme()
		u.status.SetText("Jam now returns to the groove as it is")
		u.updateJam()
	})
	help := u.helpButton("The theme is the groove as it was when you switched Jam on. After this many changes, Jam brings its synth lines back, and its drum patterns at the change after. Then it varies them again.\n\nOnly the notes return. Sounds, effects and faders stay where Jam has taken them. Parts Jam dropped play again, and parts it added to silent tracks go. Held tracks and parts you muted stay as they are.\n\nNotes you edit become part of the theme. Randomise, a restored groove or another pattern pad starts a new one.\n\nReturn now brings the synth lines back at the next bar, and the drums at Jam's next change or when you press it again. With Jam off, both return together.\n\nSet theme makes the groove as it is now the one to return to.")
	return container.NewBorder(nil, nil, container.NewHBox(widget.NewLabel("Theme"), every, u.withLamp(u.jam.themeNow, u.jam.themeNow), keep), help)
}

// hasTheme reports whether there is a theme for the selected pattern.
func (u *UI) hasTheme() bool {
	th := u.session.Theme
	return th != nil && th.Slot == u.session.Project.Pattern
}

// setTheme makes the groove as it is now the one Jam returns to.
func (u *UI) setTheme() {
	u.session.Theme = groove.NewTheme(u.session.Project)
	u.jam.state.Restart()
}

// renewTheme takes parts that were just generated or restored into the theme.
func (u *UI) renewTheme(part groove.GroovePart) {
	u.session.Theme = u.session.Theme.Renew(u.session.Project, part)
	if part == groove.AllParts {
		u.jam.state.Restart()
		u.session.Mix = nil // another groove than the one it brought
		u.dropMix()
		u.mix.kept, u.mix.own = nil, nil
	}
}
