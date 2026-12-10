package render

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
)

// framedDoc has a frame on the page the text wraps on the left of, and
// a frame anchored to a paragraph that the text goes on under, in two
// columns.
var framedDoc = `+++
[layout.page]
columns = 2
column-gap = "0.5cm"

[[layout.frames]]
name = "side"
anchor = "page"
page = 1
x = "14cm"
y = "8cm"
w = "5cm"
h = "12cm"
wrap = "left"
background = "#e4f2f4"
border = "1pt #469fbe"
padding = "4pt"

[[layout.frames]]
name = "photo"
anchor = "paragraph"
w = "4cm"
h = "3cm"
grow = true
hpos = "center"
wrap = "none"
margin = "6pt 0 6pt 0"
+++
::: {frame=side}
Councillors in a box.
:::

` + strings.Repeat("Words of the article run on and on through the columns of the page. ", 60) + `

::: {frame=photo}
Photo caption
:::

Under the photo.

` + strings.Repeat("More words to fill the rest of the page and wrap around the box. ", 80) + "\n"

// inside reports whether a text's start is in the rectangle.
func inside(t canvas.Text, x, y, w, h float64) bool {
	return t.X >= x-0.5 && t.X < x+w && t.Y >= y && t.Y <= y+h
}

func TestFramesWrapAndAnchor(t *testing.T) {
	b, err := bundle.Parse(framedDoc)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	pg := res.Drawing.Pages[0]
	cm := 72 / 2.54
	ts := texts(pg)
	box := find(ts, "Councillors")
	if box == nil || !inside(*box, 14*cm, 8*cm, 5*cm, 12*cm) {
		t.Fatalf("the side frame's text is not in it: %+v", box)
	}
	// no line of the article starts in the box or runs into it
	for _, tx := range ts {
		if tx.Y > 8*cm && tx.Y < 20*cm+10 && tx.X < 14*cm && tx.X+tx.Width > 14*cm+1 {
			t.Errorf("text runs into the side frame: %q at %.0f,%.0f (w %.0f)", tx.Text, tx.X, tx.Y, tx.Width)
			break
		}
	}
	var all []canvas.Text
	for _, p := range res.Drawing.Pages {
		all = append(all, texts(p)...)
	}
	caption, under := find(all, "caption"), find(all, "Under")
	if caption == nil || under == nil {
		t.Fatal("photo frame or its paragraph missing")
	}
	if under.Y < caption.Y+3*cm-12 {
		t.Errorf("the paragraph after the frame starts beside it, not under it: caption %.0f, text %.0f", caption.Y, under.Y)
	}
	var filled bool
	for _, m := range pg.Marks {
		if bx, ok := m.(canvas.Box); ok && bx.Fill && int(bx.X) == int(14*cm) {
			filled = true
		}
	}
	if !filled {
		t.Error("the side frame's background is not drawn")
	}
}
