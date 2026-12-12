package render

import (
	"bytes"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
)

const pillDoc = `+++
[layout.page]
paper = "360pt×576pt"
[styles.character.Pill]
background = "#C61D23"
color = "#FFFFFF"
bold = true
padding = "1pt 4pt"
radius = "6pt"
+++
Before [4600]{.Pill} after — the pill paints red behind white text.
`

// A character style's background paints a box behind its text (a pill:
// rounded, its padding beside the text, taken into the line), so white
// text on it is seen.
func TestCharacterBackgroundPaints(t *testing.T) {
	render := func(src string) canvas.DrawnPage {
		b, err := bundle.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		res, err := PDF(b, &buf, Options{})
		if err != nil {
			t.Fatal(err)
		}
		return res.Drawing.Pages[0]
	}
	pg := render(pillDoc)
	num := find(texts(pg), "4600")
	if num == nil {
		t.Fatal("no 4600")
	}
	var pill *canvas.Box
	for _, m := range pg.Marks {
		if bx, ok := m.(canvas.Box); ok && bx.Fill && bx.FillColor.R == 0xC6 && bx.FillColor.G == 0x1D {
			pill = &bx
		}
	}
	if pill == nil {
		t.Fatal("no red box behind the pill's text")
	}
	if pill.Radius <= 0 {
		t.Errorf("pill not rounded: %+v", *pill)
	}
	if num.X < pill.X+3.9 || num.X+num.Width > pill.X+pill.W-3.9 {
		t.Errorf("text %v..%v not inside the box %v..%v with its 4pt padding", num.X, num.X+num.Width, pill.X, pill.X+pill.W)
	}
	if num.Y < pill.Y || num.Y > pill.Y+pill.H {
		t.Errorf("baseline %v outside the box %v..%v", num.Y, pill.Y, pill.Y+pill.H)
	}
	// the padding is room in the line: the text after the pill moves on
	after := find(texts(pg), "after")
	if after == nil || after.X < pill.X+pill.W {
		t.Errorf("the text after the pill overlaps it")
	}
}
