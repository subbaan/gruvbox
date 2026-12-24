package desktop

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
)

// Fyne gives the keyboard to a slider, menu or tick box that is clicked, and
// they drop the keys they have no use for. Space would then not play, and a
// letter would do nothing, until something else was clicked. The controls here
// keep only the keys they need and pass the rest on to the window. Use them
// instead of Fyne's own (TestControlsPassKeysOn).

// passKey hands a key press to the window's own handler.
func passKey(o fyne.CanvasObject, e *fyne.KeyEvent) {
	if c := fyne.CurrentApp().Driver().CanvasForObject(o); c != nil && c.OnTypedKey() != nil {
		c.OnTypedKey()(e)
	}
}

// passKeyDown and passKeyUp do the same for a key going down and up: a pad
// played from its key must hear that it was let go.
func passKeyDown(o fyne.CanvasObject, e *fyne.KeyEvent) {
	if c, ok := fyne.CurrentApp().Driver().CanvasForObject(o).(desktop.Canvas); ok && c.OnKeyDown() != nil {
		c.OnKeyDown()(e)
	}
}
func passKeyUp(o fyne.CanvasObject, e *fyne.KeyEvent) {
	if c, ok := fyne.CurrentApp().Driver().CanvasForObject(o).(desktop.Canvas); ok && c.OnKeyUp() != nil {
		c.OnKeyUp()(e)
	}
}

// keysReach reports whether the window hears its keys go down and up: nothing
// has the keyboard, or one of the controls here has.
func keysReach(c fyne.Canvas) bool {
	switch c.Focused().(type) {
	case nil, *keySlider, *keySelect, *keyCheck:
		return true
	}
	return false
}

// spaceIsOurs reports whether Space still works the control: on a card, and in
// a window without keys of its own, where it has nothing to play.
func spaceIsOurs(o fyne.CanvasObject) bool {
	c := fyne.CurrentApp().Driver().CanvasForObject(o)
	return c == nil || c.OnTypedKey() == nil || c.Overlays().Top() != nil
}

// keySlider keeps the two arrow keys along its track.
type keySlider struct{ widget.Slider }

func newSlider(low, high float64) *keySlider {
	s := &keySlider{widget.Slider{Min: low, Max: high, Step: 1, Orientation: widget.Horizontal}}
	s.ExtendBaseWidget(s)
	return s
}

func (s *keySlider) TypedKey(e *fyne.KeyEvent) {
	along := e.Name == fyne.KeyLeft || e.Name == fyne.KeyRight
	if s.Orientation == widget.Vertical {
		along = e.Name == fyne.KeyUp || e.Name == fyne.KeyDown
	}
	if along {
		s.Slider.TypedKey(e)
		return
	}
	passKey(s, e)
}
func (s *keySlider) KeyDown(e *fyne.KeyEvent) { passKeyDown(s, e) }
func (s *keySlider) KeyUp(e *fyne.KeyEvent)   { passKeyUp(s, e) }

// keySelect keeps the arrow keys, which open it or step through its choices.
type keySelect struct{ widget.Select }

func newSelect(options []string, changed func(string)) *keySelect {
	s := &keySelect{widget.Select{Options: options, OnChanged: changed, PlaceHolder: "(Select one)"}}
	s.ExtendBaseWidget(s)
	return s
}

func (s *keySelect) TypedKey(e *fyne.KeyEvent) {
	switch e.Name {
	case fyne.KeyLeft, fyne.KeyRight, fyne.KeyUp, fyne.KeyDown:
		s.Select.TypedKey(e)
	case fyne.KeySpace:
		if spaceIsOurs(s) {
			s.Select.TypedKey(e)
			return
		}
		passKey(s, e)
	default:
		passKey(s, e)
	}
}
func (s *keySelect) KeyDown(e *fyne.KeyEvent) { passKeyDown(s, e) }
func (s *keySelect) KeyUp(e *fyne.KeyEvent)   { passKeyUp(s, e) }

// keyCheck keeps none, except Space on a card.
type keyCheck struct{ widget.Check }

func newCheck(text string, changed func(bool)) *keyCheck {
	c := &keyCheck{widget.Check{Text: text, OnChanged: changed}}
	c.ExtendBaseWidget(c)
	return c
}

func (c *keyCheck) TypedKey(e *fyne.KeyEvent) {
	if e.Name != fyne.KeySpace || !spaceIsOurs(c) {
		passKey(c, e)
	}
}

// TypedRune is where a tick box hears Space.
func (c *keyCheck) TypedRune(r rune) {
	if r != ' ' || spaceIsOurs(c) {
		c.Check.TypedRune(r)
	}
}
func (c *keyCheck) KeyDown(e *fyne.KeyEvent) { passKeyDown(c, e) }
func (c *keyCheck) KeyUp(e *fyne.KeyEvent)   { passKeyUp(c, e) }
