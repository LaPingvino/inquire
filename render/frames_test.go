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

// headedDoc has a header frame on every page (two boxes set as
// characters side by side in it) and a footer at the foot of the text.
var headedDoc = `+++
[[layout.frames]]
name = "head"
anchor = "page"
pages = "all"
region = "header"
x = "2.54cm"
y = "2.54cm"
w = "15.92cm"
grow = true
wrap = "none"
margin = "0 0 0.5cm 0"

[[layout.frames]]
name = "left"
anchor = "char"
w = "3cm"
h = "2cm"

[[layout.frames]]
name = "right"
anchor = "char"
w = "4cm"
h = "1cm"

[[layout.frames]]
name = "foot"
anchor = "page"
pages = "all"
region = "footer"
x = "2.54cm"
w = "15.92cm"
vpos = "bottom"
vrel = "margin"
grow = true
wrap = "none"
+++
::: {frame=head}
::: {frame=left}
Left box
:::

::: {frame=right}
Right box
:::

Issue line
:::

::: {frame=foot}
Foot line
:::

` + strings.Repeat("Body words run on and on down the page and onto the next one. ", 150) + "\n"

func TestHeaderFrames(t *testing.T) {
	b, err := bundle.Parse(headedDoc)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Drawing.Pages) < 2 {
		t.Fatalf("%d pages", len(res.Drawing.Pages))
	}
	cm := 72 / 2.54
	for i, pg := range res.Drawing.Pages[:2] {
		ts := texts(pg)
		l, r, issue, foot := find(ts, "Left"), find(ts, "Right"), find(ts, "Issue"), find(ts, "Foot")
		if l == nil || r == nil || issue == nil || foot == nil {
			t.Fatalf("page %d: header or footer missing", i+1)
		}
		if r.X < l.X+3*cm-1 || r.Y > l.Y+2*cm || issue.Y < l.Y+2*cm {
			t.Errorf("page %d: boxes not side by side over the issue line: %+v %+v %+v", i+1, *l, *r, *issue)
		}
		for _, tx := range ts {
			if strings.HasPrefix(tx.Text, "Body") && (tx.Y < issue.Y+0.5*cm || tx.Y > foot.Y) {
				t.Errorf("page %d: body text at %.0f, header ends %.0f, footer at %.0f", i+1, tx.Y, issue.Y, foot.Y)
				break
			}
		}
	}
}

// A text frame with no size given (a text box whose file names none)
// is as wide as its text, at most the column, and as tall: its text
// on one line, nothing cut.
func TestFrameWithoutSize(t *testing.T) {
	b, err := bundle.Parse(`+++
[[layout.frames]]
name = "box"
anchor = "paragraph"
wrap = "none"
+++
::: {frame=box}
Text inside the floating text box.
:::

After the box.
`)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Cut) > 0 {
		t.Errorf("cut on pages %v", res.Cut)
	}
	ts := texts(res.Drawing.Pages[0])
	in, last, after := find(ts, "Text"), find(ts, "box."), find(ts, "After")
	if in == nil || last == nil || after == nil {
		t.Fatalf("texts: %+v", ts)
	}
	if last.Y != in.Y {
		t.Errorf("the frame's text is not on one line: %.0f to %.0f", in.Y, last.Y)
	}
	if after.Y <= in.Y {
		t.Errorf("the text after the frame is not under it: %.0f vs %.0f", after.Y, in.Y)
	}
}

// A frame's radius rounds its fill's and border's corners.
func TestFrameRadius(t *testing.T) {
	b, err := bundle.Parse("+++\n[[layout.frames]]\nname = \"box\"\nanchor = \"paragraph\"\nw = \"8cm\"\nh = \"3cm\"\n" +
		"background = \"#fff7d6\"\nborder = \"1pt #c89b3c\"\nradius = \"0.5cm\"\nwrap = \"none\"\n+++\n::: {frame=box}\nRounded.\n:::\n")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	rounded := 0
	for _, m := range res.Drawing.Pages[0].Marks {
		if bx, ok := m.(canvas.Box); ok && bx.Radius > 0 {
			rounded++
		}
	}
	if rounded != 2 { // its fill and its border
		t.Errorf("%d rounded boxes", rounded)
	}
}

// A frame at the foot of the text area (wrap none) keeps the text above
// it: the sliver of the area left under it is too short for a line, so
// no line is set there (the text goes on in the next column), as
// LibreOffice does. A padding of four lengths places the frame's text.
func TestFootFrameReserved(t *testing.T) {
	src := `+++
[layout.page]
paper = "a4"
margins = "2cm"
columns = 2
page-numbers = false

[[layout.frames]]
name = "foot"
anchor = "page"
page = 1
x = "2cm"
y = "26.5cm"
w = "17cm"
h = "1cm"
wrap = "none"
padding = "0.1cm 0.3cm 0.1cm 1cm"
+++
::: {frame=foot}
Colophon
:::

` + strings.Repeat("Words of the article run on and on through the columns of the page. ", 200) + "\n"
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	cm := 72 / 2.54
	ts := texts(res.Drawing.Pages[0])
	for _, tx := range ts {
		if tx.Y > 26.5*cm && !strings.Contains(tx.Text, "Colophon") {
			t.Errorf("text under the foot frame: %q at y %.1fcm", tx.Text, tx.Y/cm)
		}
	}
	c := find(ts, "Colophon")
	if c == nil || c.X < 3*cm-0.5 || c.X > 3*cm+0.5 {
		t.Errorf("the frame's text is not 1cm in (its left padding): %+v", c)
	}
}
