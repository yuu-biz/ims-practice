package layout

import (
	"encoding/hex"
	"math"
	"testing"
)

// The WCAG luminance formula uses linear RGB, not the stored sRGB bytes.
func relativeLuminance(rgb string) float64 {
	channels, err := hex.DecodeString(rgb)
	if err != nil || len(channels) != 3 {
		panic("invalid RGB: " + rgb)
	}
	var luminance float64
	for i, weight := range []float64{0.2126, 0.7152, 0.0722} {
		v := float64(channels[i]) / 255
		if v <= 0.04045 {
			v /= 12.92
		} else {
			v = math.Pow((v+0.055)/1.055, 2.4)
		}
		luminance += weight * v
	}
	return luminance
}

func TestThemeContrast(t *testing.T) {
	for _, name := range ThemeNames() {
		t.Run(name, func(t *testing.T) {
			colors, err := LoadColors(name)
			if err != nil {
				t.Fatal(err)
			}
			check := func(label, ink, surface string, minimum float64) {
				t.Helper()
				a, b := relativeLuminance(ink), relativeLuminance(surface)
				ratio := (max(a, b) + 0.05) / (min(a, b) + 0.05)
				if ratio < minimum {
					t.Errorf("%s #%s on #%s: %.2f < %.1f", label, ink, surface, ratio, minimum)
				}
			}
			for _, bg := range []string{colors.ColorPaper, colors.ColorNodeFill, colors.ColorStage, colors.ColorHeaderFill, colors.ColorFocusFill, colors.ColorProcessFill} {
				check("body", colors.ColorInk, bg, 4.5)
				check("secondary", colors.ColorMuted, bg, 4.5)
				check("context", colors.ColorDimText, bg, 4.5)
			}
			for _, bg := range []string{colors.ColorStage, colors.ColorPaper, colors.ColorNodeFill} {
				for family, rgb := range colors.FamilyColors {
					check(family, rgb, bg, 4.5)
				}
				check("link", colors.ColorLink, bg, 4.5)
				check("success", colors.ColorSuccess, bg, 4.5)
				check("failure", colors.ColorError, bg, 4.5)
				check("accent", colors.ColorAccent, bg, 4.5)
				check("outline", colors.ColorNodeLine, bg, 3)
			}
			check("selected node", colors.ColorFocusLine, colors.ColorFocusFill, 3)
			check("navigation", colors.ColorOnChrome, colors.ColorChrome, 4.5)
			check("section", colors.ColorOnAccent, colors.ColorAccent, 4.5)
		})
	}
}
