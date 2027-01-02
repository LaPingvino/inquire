package render

import (
	"bytes"
	"fmt"
	"image/color"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
)

// calloutPDF renders src, failing the test on an error.
func calloutPDF(t *testing.T, src string) *Result {
	t.Helper()
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	res, err := PDF(b, &bytes.Buffer{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// fills are the boxes filled in c on page n (from 0), and the index of
// each among the page's marks.
func fills(res *Result, n int, c color.RGBA) (out []canvas.Box, at []int) {
	for i, m := range res.Drawing.Pages[n].Marks {
		if bx, ok := m.(canvas.Box); ok && bx.Fill && bx.FillColor == c {
			out = append(out, bx)
			at = append(at, i)
		}
	}
	return out, at
}

// firstText is the index of the first text mark on page n holding s,
// and the mark.
func firstText(res *Result, n int, s string) (int, canvas.Text) {
	for i, m := range res.Drawing.Pages[n].Marks {
		if tx, ok := m.(canvas.Text); ok && strings.Contains(tx.Text, s) {
			return i, tx
		}
	}
	return -1, canvas.Text{}
}

var tint = color.RGBA{0xee, 0xf6, 0xf3, 255}

// A paragraph's background is one box behind all its lines and the
// leading between them, not a band a line (white gaps at leading 1.5:
// handover 112), drawn under its text.
func TestParagraphBackgroundOneBox(t *testing.T) {
	res := calloutPDF(t, `+++
[styles.paragraph.Tip]
background = "#EEF6F3"
leading = 1.5
+++
{.Tip}
Lisbon and Porto each have one card system covering almost everything; everywhere else, find the regional
and city networks and you can figure out almost any journey in the country, by train or by bus or on foot.
`)
	bs, at := fills(res, 0, tint)
	if len(bs) != 1 {
		t.Fatalf("%d fills, want one box for the paragraph: %+v", len(bs), bs)
	}
	i, first := firstText(res, 0, "Lisbon")
	if i < 0 || at[0] > i {
		t.Errorf("the fill (mark %d) is drawn after the text (mark %d)", at[0], i)
	}
	if bs[0].H < 3*first.Size*1.5-1 {
		t.Errorf("the box is %v pt tall: not round the paragraph's lines", bs[0].H)
	}
}

// A paragraph style's border (one side: an accent bar), padding and
// radius draw its box: the text inside the padding, the bar on its side.
func TestParagraphBorderPadding(t *testing.T) {
	res := calloutPDF(t, `+++
[styles.paragraph.TipB]
background = "#EEF6F3"
border-left = "4pt solid #007A33"
padding = "6pt 8pt"
+++
Before.

{.TipB}
Solid block with border-left and padding.
`)
	bs, _ := fills(res, 0, tint)
	bars, _ := fills(res, 0, color.RGBA{0x00, 0x7a, 0x33, 255})
	if len(bs) != 1 || len(bars) != 1 {
		t.Fatalf("%d fills, %d bars, want 1 and 1", len(bs), len(bars))
	}
	box, bar := bs[0], bars[0]
	if bar.W != 4 || bar.X != box.X || bar.H != box.H {
		t.Errorf("bar %+v, box %+v: want a 4pt bar down the box's left", bar, box)
	}
	_, tx := firstText(res, 0, "Solid")
	if tx.X < box.X+4+8-0.5 || tx.Y < box.Y+6 {
		t.Errorf("text at %v,%v: not inside the padding of %+v", tx.X, tx.Y, box)
	}
}

// A div of a box style is one box round all its blocks: its paragraphs
// do not draw their own, and the room between them is filled too.
func TestDivOneBox(t *testing.T) {
	res := calloutPDF(t, `+++
[styles.paragraph.TipA]
background = "#EEF6F3"
indent-left = "7pt"
space-after = "7pt"
+++
:::: TipA
First paragraph inside the div.

Second paragraph inside the div, to see whether the background is one solid block.
::::

After.
`)
	bs, at := fills(res, 0, tint)
	if len(bs) != 1 {
		t.Fatalf("%d fills, want one for the div", len(bs))
	}
	i1, a := firstText(res, 0, "First")
	_, b := firstText(res, 0, "Second")
	if at[0] > i1 || bs[0].Y > a.Y-a.Size*0.7 || bs[0].Y+bs[0].H < b.Y {
		t.Errorf("box %+v (mark %d) is not under both paragraphs (%v, %v; mark %d)", bs[0], at[0], a.Y, b.Y, i1)
	}
	if a.X < bs[0].X || a.X > bs[0].X+0.5 {
		t.Errorf("the div's indent is its box's: text at %v, box at %v", a.X, bs[0].X)
	}
}

// A callout taller than what is left of its page breaks with the text:
// its fill and its side bar go on on the next page, the top border on
// its first part only; it keeps together when it fits on a page.
func TestCalloutSplits(t *testing.T) {
	long := strings.Repeat("Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor. ", 6)
	src := `+++
[layout.page]
paper = "300pt×300pt"
margins = "30pt"
[styles.paragraph.Warn]
background = "#EEF6F3"
border-left = "4pt #C75109"
border-top = "2pt #C75109"
padding = "6pt 8pt"
keep-together = false
[styles.paragraph.Tip]
background = "#EEF6F3"
+++
Before.

::: Warn
` + long + `

` + long + `
:::

` + long + `

::: Tip
Short tip that fits on a page whole.

` + long + `
:::
`
	res := calloutPDF(t, src)
	if len(res.Drawing.Pages) < 3 {
		t.Fatalf("%d pages, want the warning split over two and more", len(res.Drawing.Pages))
	}
	bar := color.RGBA{0xc7, 0x51, 0x09, 255}
	p1, _ := fills(res, 0, bar)
	p2, _ := fills(res, 1, bar)
	if len(p1) != 2 || len(p2) != 1 {
		t.Errorf("bars on page 1 %d (want the top and the side), on page 2 %d (the side alone): %+v %+v", len(p1), len(p2), p1, p2)
	}
	if f1, _ := fills(res, 0, tint); len(f1) != 1 {
		t.Errorf("page 1: %d fills, want the warning's first part", len(f1))
	}
	// the tip, kept together, starts on a page of its own part
	for n := range res.Drawing.Pages {
		if i, _ := firstText(res, n, "Short tip"); i >= 0 {
			if f, _ := fills(res, n, tint); len(f) == 0 {
				t.Errorf("page %d: the tip has no fill", n+1)
			}
		}
	}
}

// A badge is drawn over its box's corner: a circle of its fill centred
// on the corner, its glyph in it, over the box's fill; in a table's
// cell too (a box laid out to be drawn later).
func TestCalloutBadge(t *testing.T) {
	res := calloutPDF(t, `+++
[styles.paragraph.Tip]
background = "#EEF6F3"
border = "1pt #007A33"
radius = "6pt"
padding = "8pt 8pt 8pt 16pt"
badge = "!"
badge-fill = "#007A33"
badge-color = "#ffffff"
badge-size = "16pt"
+++
::: Tip
A tip with a badge.
:::

::: {table=grid columns="4cm 4cm"}
::: {table=row}
::: {table=cell}
::: Tip
In a cell.
:::
:::
::: {table=cell}
Plain.
:::
:::
:::
`)
	green := color.RGBA{0x00, 0x7a, 0x33, 255}
	var circles []canvas.Box
	for _, m := range res.Drawing.Pages[0].Marks {
		if bx, ok := m.(canvas.Box); ok && bx.Fill && bx.FillColor == green && bx.Radius == 8 && bx.W == 16 {
			circles = append(circles, bx)
		}
	}
	bs, at := fills(res, 0, tint)
	if len(bs) != 2 || len(circles) != 2 {
		t.Fatalf("%d fills, %d badges: want 2 and 2", len(bs), len(circles))
	}
	if c := circles[0]; c.X+8 != bs[0].X || c.Y+8 != bs[0].Y {
		t.Errorf("badge %+v not centred on the box's corner %v,%v", c, bs[0].X, bs[0].Y)
	}
	if bs[0].Radius != 6 {
		t.Errorf("box radius %v, want 6", bs[0].Radius)
	}
	if i, _ := firstText(res, 0, "!"); i < at[0] {
		t.Errorf("the badge's glyph (mark %d) is under the box (mark %d)", i, at[0])
	}
	if c, cell := circles[1], bs[1]; c.X+8 != cell.X || c.Y+8 != cell.Y {
		t.Errorf("the cell's badge %+v is not on its box's corner %+v", c, cell)
	}
}

// A table style's background fills its cells (a simple table's, its
// header row's too, and a grid's that have none of their own), its
// padding is their room, its border their rules.
func TestTableStyleBackground(t *testing.T) {
	res := calloutPDF(t, `+++
[styles.table.TipTable]
background = "#EEF6F3"
border = "1pt #007A33"
padding = "8pt"
+++
{.TipTable}
| Head |
|---|
| Body cell |

::: TipTable {table=grid columns="4cm"}
::: {table=row}
::: {table=cell}
Grid cell.
:::
:::
:::
`)
	bs, _ := fills(res, 0, tint)
	if len(bs) != 3 {
		t.Fatalf("%d cells filled, want the header, the body cell and the grid's: %+v", len(bs), bs)
	}
	_, tx := firstText(res, 0, "Body")
	if tx.X < bs[1].X+8-0.5 {
		t.Errorf("text at %v: not in the cell's 8pt padding from %v", tx.X, bs[1].X)
	}
}

// Paragraphs in a row with the same box are one box, as Word and
// LibreOffice join their borders and shading (what a callout written to
// DOCX or ODT reads back as); a paragraph of another box starts its own.
func TestJoinedBoxes(t *testing.T) {
	res := calloutPDF(t, `+++
[styles.paragraph.Tip]
background = "#EEF6F3"
padding = "6pt"
[styles.paragraph.Other]
background = "#EEF6F3"
padding = "2pt"
+++
{.Tip}
One.

{.Tip}
Two.

{.Other}
Three.
`)
	if bs, _ := fills(res, 0, tint); len(bs) != 2 {
		t.Errorf("%d fills, want the two Tips joined and the Other alone: %+v", len(bs), bs)
	}
}

// A boxed paragraph or joined box group whose openBox keep advances from
// one flow column to the next must lay its text out in the new column,
// not at the previous column's X over the column's top.
func TestBoxOpenColumnAdvance(t *testing.T) {
	for _, kind := range []string{"single", "group"} {
		t.Run(kind, func(t *testing.T) {
			moved := 0
			for gap := 130; gap <= 185; gap += 3 {
				body := "{.Tip}\nMOVEDTEXT alpha beta gamma delta epsilon zeta eta theta iota kappa lambda.\n"
				if kind == "group" {
					body += "\n{.Tip}\nSecond joined paragraph inside the same box.\n"
				}
				src := fmt.Sprintf(`+++
[layout.page]
paper = "372pt×260pt"
page-numbers = false
[layout.master.Two]
frames = [
  { name = "col1", x = "36pt",  y = "36pt", w = "140pt", h = "188pt", flow = "main" },
  { name = "col2", x = "196pt", y = "36pt", w = "140pt", h = "188pt", flow = "main" },
]
[[layout.sequence]]
master = "Two"
pages = 1
[styles.paragraph.Gap]
based-on = "Body"
space-after = "%dpt"
[styles.paragraph.Tip]
background = "#EEF6F3"
border = "0.6pt #007A33"
padding = "6pt 8pt"
+++
{.Gap}
TOPHEADING.

%s`, gap, body)
				res := calloutPDF(t, src)
				_, top := firstText(res, 0, "TOPHEADING")
				_, tx := firstText(res, 0, "MOVEDTEXT")
				if tx.Text == "" {
					t.Fatalf("gap %d: MOVEDTEXT missing on page 1", gap)
				}
				if tx.Y < top.Y+20 {
					// Advanced to the top of the next column: X must be in col2 (>= 196), never col1.
					moved++
					if tx.X < 196 {
						t.Fatalf("gap %d: MOVEDTEXT moved to top (y=%.1f) but drew in col1 (x=%.1f, want >= 196)", gap, tx.Y, tx.X)
					}
				}
			}
			if moved == 0 {
				t.Fatalf("%s: box never advanced to col2; test did not exercise column break", kind)
			}
		})
	}
}

// A boxed heading with keep-with-next followed by a boxed group (e.g.
// BoxHead + joined BoxText) must keep the heading with the group's first
// text lines, not count the group's top padding strip as a text line and
// orphan the heading at the column's foot.
func TestKeepWithNextOverBoxGroup(t *testing.T) {
	moved := 0
	for gap := 110; gap <= 185; gap += 2 {
		src := fmt.Sprintf(`+++
[layout.page]
paper = "372pt×260pt"
page-numbers = false
[layout.master.Two]
frames = [
  { name = "col1", x = "36pt",  y = "36pt", w = "140pt", h = "188pt", flow = "main" },
  { name = "col2", x = "196pt", y = "36pt", w = "140pt", h = "188pt", flow = "main" },
]
[[layout.sequence]]
master = "Two"
pages = 1
[styles.paragraph.Gap]
based-on = "Body"
space-after = "%dpt"
[styles.paragraph.BoxHead]
background = "#101926"
color = "#ffffff"
padding = "4pt 7pt"
space-after = "0pt"
keep-with-next = true
[styles.paragraph.BoxText]
background = "#EEF6F3"
border = "0.6pt #007A33"
padding = "6pt 7pt"
space-before = "0pt"
+++
{.Gap}
TOPHEADING.

{.BoxHead}
BOXHEADER

{.BoxText}
FIRSTBODY alpha beta gamma delta epsilon zeta eta theta iota kappa lambda.

{.BoxText}
Second paragraph inside the joined box.
`, gap)
		res := calloutPDF(t, src)
		_, head := firstText(res, 0, "BOXHEADER")
		_, body := firstText(res, 0, "FIRSTBODY")
		if head.Text == "" || body.Text == "" {
			t.Fatalf("gap %d: missing text (head=%+v body=%+v)", gap, head, body)
		}
		headCol2 := head.X >= 190
		bodyCol2 := body.X >= 190
		if headCol2 != bodyCol2 {
			t.Fatalf("gap %d: BOXHEADER (x=%.1f, y=%.1f) orphaned from FIRSTBODY (x=%.1f, y=%.1f)",
				gap, head.X, head.Y, body.X, body.Y)
		}
		if bodyCol2 {
			moved++
		}
	}
	if moved == 0 {
		t.Fatal("BoxHead+BoxText never moved to col2; test did not exercise column break")
	}
}
