package desktop

import (
	"fmt"
	"image/color"
	"os"
	"testing"

	"fyne.io/fyne/v2"
	ftheme "fyne.io/fyne/v2/theme"
	"github.com/subbaan/gruvbox/theme"
)

func hexOf(c color.Color) string {
	n := color.NRGBAModel.Convert(c).(color.NRGBA)
	return fmt.Sprintf("#%02x%02x%02x", n.R, n.G, n.B)
}

// Fyne draws ordinary text on the focus colour (a focused select, the
// highlighted menu item) and on hover and selection, and the on-primary
// colour on primary buttons. Every pair must stay readable in every theme. Some
// themes in the collection have dim text to begin with: there a highlight must
// not take more than a third of that away.
func TestThemeTextStaysReadableOnHighlights(t *testing.T) {
	schemes := map[string]theme.Scheme{}
	all, err := theme.Library{Dir: t.TempDir()}.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range all {
		schemes[entry.ID] = entry.Scheme
	}
	if data, err := os.ReadFile("../theme/testdata/light.yaml"); err == nil {
		if s, err := theme.Parse(data); err == nil {
			schemes["testdata-light"] = s
		}
	}
	// A dim, low-contrast dark theme like some downloaded ones.
	dim := schemes["gruvbox-dark"]
	dim.Palette[1], dim.Palette[2], dim.Palette[5], dim.Palette[10] = "#3b4252", "#4c566a", "#9aa3b5", "#9aa3b5"
	schemes["dim"] = dim
	for name, scheme := range schemes {
		th := paletteTheme{scheme}
		text := hexOf(th.Color(ftheme.ColorNameForeground, 0))
		r := scheme.Roles()
		dimmed := .7 * max(theme.Contrast(r.Text, r.Background), theme.Contrast(r.Text, r.Panel))
		for _, pair := range []struct {
			fg, bg fyne.ThemeColorName
			min    float64
		}{
			{ftheme.ColorNameForeground, ftheme.ColorNameFocus, 4.5},
			{ftheme.ColorNameForeground, ftheme.ColorNameSelection, 4.5},
			{ftheme.ColorNameForegroundOnPrimary, ftheme.ColorNamePrimary, 4.5},
			{ftheme.ColorNameForegroundOnSuccess, ftheme.ColorNameSuccess, 4.5},
		} {
			fg, bg := hexOf(th.Color(pair.fg, 0)), hexOf(th.Color(pair.bg, 0))
			least := pair.min
			if pair.fg == ftheme.ColorNameForeground {
				least = min(least, dimmed)
			}
			if c := theme.Contrast(fg, bg); c < least {
				t.Errorf("%s: %s on %s is %.1f:1 (text %s)", name, pair.fg, pair.bg, c, text)
			}
		}
		// The hover tint goes over plain and lit buttons alike.
		hover := color.NRGBAModel.Convert(th.Color(ftheme.ColorNameHover, 0)).(color.NRGBA)
		for _, pair := range [][2]fyne.ThemeColorName{
			{ftheme.ColorNameForeground, ftheme.ColorNameButton},
			{ftheme.ColorNameForeground, ftheme.ColorNameBackground},
			{ftheme.ColorNameForegroundOnPrimary, ftheme.ColorNamePrimary},
			{ftheme.ColorNameForegroundOnError, ftheme.ColorNameError},
			{ftheme.ColorNameForegroundOnSuccess, ftheme.ColorNameSuccess},
		} {
			fg, bg := hexOf(th.Color(pair[0], 0)), hexOf(th.Color(pair[1], 0))
			under := mixHex(bg, hexOf(hover), float64(hover.A)/255)
			if plain, c := theme.Contrast(fg, bg), theme.Contrast(fg, under); c < min(4.5, .85*plain) {
				t.Errorf("%s: %s on a hovered %s is %.1f:1, from %.1f", name, pair[0], pair[1], c, plain)
			}
			if under == bg && theme.Contrast(bg, text) > 1.1 { // some have a highlight and text alike
				t.Errorf("%s: hovering %s shows nothing", name, pair[1])
			}
		}
	}
}
