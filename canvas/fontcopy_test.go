package canvas_test

import (
	"testing"

	"github.com/LaPingvino/inquire/canvas"
	font "github.com/LaPingvino/inquire/hostfonts/courierbadi"
)

// Through a Recorder a font keeps its identity: the drawing holds one
// slice for a font however often it is added (its copy with every glyph
// given a character, made once), and gofpdf still gets a copy.
func TestAddFontKeepsIdentityInARecorder(t *testing.T) {
	var held [][]byte
	for range 2 {
		r := canvas.NewRecorder(canvas.NewDoc("P", "pt", "Letter"))
		canvas.AddFont(r, "CourierBadi", "", font.CourierBadiRegular)
		held = append(held, r.Drawing().Fonts["courierbadi"])
	}
	if len(held[0]) == 0 || &held[0][0] != &held[1][0] {
		t.Error("the drawing's font is not the same bytes each time")
	}
}
