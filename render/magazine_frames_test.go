package render

import (
	"fmt"
	"image/color"
	"sort"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/canvas"
)

// textMarks are page n's text marks, in drawing order.
func textMarks(res *Result, n int) []canvas.Text {
	var out []canvas.Text
	for _, m := range res.Drawing.Pages[n].Marks {
		if tx, ok := m.(canvas.Text); ok {
			out = append(out, tx)
		}
	}
	return out
}

// lineStarts are the leftmost text x of each distinct line top y on
// page n, in y order, for marks no larger than maxSize (a drop cap's
// initial is larger and is not a line start).
func lineStarts(res *Result, n int, maxSize float64) []struct{ X, Y float64 } {
	byY := map[float64]float64{}
	var ys []float64
	for _, tx := range textMarks(res, n) {
		if tx.Size > maxSize || strings.TrimSpace(tx.Text) == "" {
			continue
		}
		y := float64(int(tx.Y*2)) / 2
		if _, ok := byY[y]; !ok {
			ys = append(ys, y)
			byY[y] = tx.X
		} else if tx.X < byY[y] {
			byY[y] = tx.X
		}
	}
	sort.Float64s(ys)
	out := make([]struct{ X, Y float64 }, len(ys))
	for i, y := range ys {
		out[i] = struct{ X, Y float64 }{byY[y], y}
	}
	return out
}

const dropCapText = "The harbour wakes before the town does, and the first ferry crosses " +
	"in a light that makes every rope and gull look newly drawn for the day. " +
	"By the time the cafés open their shutters the water is already busy with " +
	"small boats, and the whole front smells of coffee, salt and warm stone."

// A drop cap spans its lines: the initial large at the paragraph's
// left, the first lines wrapping round it, then full width. A narrow
// initial takes narrow room; a paragraph too short for the cap, or a
// column too narrow, sets plain.
func TestDropCap(t *testing.T) {
	src := `+++
[layout.page]
paper = "372pt×420pt"
margins = "36pt"
page-numbers = false
[styles.paragraph.Lead]
based-on = "Body"
drop-cap = 3
+++
{.Lead}
` + dropCapText + `
`
	res := calloutPDF(t, src)
	var cap *canvas.Text
	for i, tx := range textMarks(res, 0) {
		if tx.Text == "T" && tx.Size > 30 {
			cap = &textMarks(res, 0)[i]
		}
	}
	if cap == nil {
		t.Fatalf("no large initial T in %+v", textMarks(res, 0)[:5])
	}
	near(t, "initial x", cap.X, 36)
	if cap.Size < 40 || cap.Size > 60 {
		t.Errorf("initial size %.1f, want about three lines tall", cap.Size)
	}
	starts := lineStarts(res, 0, 20)
	if len(starts) < 5 {
		t.Fatalf("%d lines, want at least 5: %+v", len(starts), starts)
	}
	for i := 0; i < 3; i++ {
		if starts[i].X < 36+cap.Width {
			t.Errorf("line %d starts at %.1f, inside the initial (36+%.1f)", i+1, starts[i].X, cap.Width)
		}
	}
	near(t, "fourth line x (full width again)", starts[3].X, 36)

	// a narrow initial, by direct attribute
	res = calloutPDF(t, strings.Replace(src, "{.Lead}\nThe", "{drop-cap=3}\nIn", 1))
	cap = nil
	for i, tx := range textMarks(res, 0) {
		if tx.Text == "I" && tx.Size > 30 {
			cap = &textMarks(res, 0)[i]
		}
	}
	if cap == nil {
		t.Fatal("no large initial I")
	}
	starts = lineStarts(res, 0, 20)
	if starts[0].X > 36+cap.Width+8 || starts[0].X < 36+cap.Width {
		t.Errorf("narrow initial: first line at %.1f, initial width %.1f", starts[0].X, cap.Width)
	}
	near(t, "narrow fourth line x", starts[3].X, 36)

	// too short: plain, the text whole
	res = calloutPDF(t, strings.Replace(src, dropCapText, "Short one.", 1))
	for _, tx := range textMarks(res, 0) {
		if tx.Size > 20 {
			t.Errorf("short paragraph got a drop cap: %+v", tx)
		}
	}
	if _, tx := firstText(res, 0, "Short"); tx.Text == "" {
		t.Error("short paragraph's text missing")
	}
}

// A drop cap near a column's foot moves with the lines it spans:
// the initial never strands at the foot with its text in the next
// column.
func TestDropCapColumnKeep(t *testing.T) {
	for gap := 90; gap <= 175; gap += 5 {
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
[styles.paragraph.Lead]
based-on = "Body"
drop-cap = 3
+++
{.Gap}
TOPHEADING.

{.Lead}
%s
`, gap, dropCapText)
		res := calloutPDF(t, src)
		var cap *canvas.Text
		for i, tx := range textMarks(res, 0) {
			if tx.Text == "T" && tx.Size > 30 {
				cap = &textMarks(res, 0)[i]
			}
		}
		if cap == nil {
			t.Fatalf("gap %d: no initial", gap)
		}
		// the lines beside it are in its column: no body text at the
		// other column's left within the cap's span
		for _, tx := range textMarks(res, 0) {
			if tx.Size > 20 || strings.TrimSpace(tx.Text) == "" || tx.Text == "TOPHEADING." {
				continue
			}
			if tx.Y > cap.Y-5 && tx.Y < cap.Y+45 && (tx.X < 190) != (cap.X < 190) {
				t.Errorf("gap %d: text %q at %.0f,%.0f across the gutter from the initial at %.0f,%.0f",
					gap, tx.Text, tx.X, tx.Y, cap.X, cap.Y)
			}
		}
	}
}

// A table style's header-background tiles the header row, its
// background the body cells, and a cell's own {background=…} wins
// over both, across its span and its padding.
func TestTableCellBackgrounds(t *testing.T) {
	res := calloutPDF(t, `+++
[styles.table.Tiles]
background = "#ddeeff"
header-background = "#224466"
border = "1pt #224466"
padding = "8pt"
+++
{.Tiles}
| Name | Value | Note |
|------|-------|------|
| {background=#f2a541} Wide | > | plain |
| One | two | three |
`)
	blue, _ := fills(res, 0, color.RGBA{0x22, 0x44, 0x66, 255})
	light, _ := fills(res, 0, color.RGBA{0xdd, 0xee, 0xff, 255})
	orange, _ := fills(res, 0, color.RGBA{0xf2, 0xa5, 0x41, 255})
	if len(blue) != 3 {
		t.Errorf("%d header tiles, want 3: %+v", len(blue), blue)
	}
	if len(orange) != 1 {
		t.Fatalf("%d orange cells, want the spanned one: %+v", len(orange), orange)
	}
	// the spanned cell covers its two columns: wider than a header tile
	if len(blue) == 3 && orange[0].W < blue[0].W+blue[1].W-1 {
		t.Errorf("spanned cell %.1f wide, its columns %.1f+%.1f", orange[0].W, blue[0].W, blue[1].W)
	}
	if len(light) != 4 {
		t.Errorf("%d body cells on the table background, want 4: %+v", len(light), light)
	}
	_, tx := firstText(res, 0, "Wide")
	if tx.X < orange[0].X+8-0.5 {
		t.Errorf("text at %.1f, not in the cell's 8pt padding from %.1f", tx.X, orange[0].X)
	}
}

// keep-with-next on a picture paragraph binds its caption paragraph
// to it: picture and caption move together, the caption never
// stranding at a column's head alone (its title caption already
// travels inside the picture's room, mat or not).
func TestFigureCaptionKeep(t *testing.T) {
	for gap := 60; gap <= 170; gap += 5 {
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
[styles.paragraph.Fig]
keep-with-next = true
space-after = "0pt"
[styles.paragraph.Cap]
size = 9
space-before = "2pt"
+++
{.Gap}
TOPHEADING.

{.Fig}
![Alt](art.png){width=100pt height=60pt}

{.Cap}
CAPTIONLINE here.

After text follows here.
`, gap)
		_, res, _ := magazineDoc(t, src, map[string][]byte{"art.png": solidPNG(t, 100, 60, color.RGBA{30, 30, 200, 255})})
		imgs := imagesOf(res.Drawing.Pages[0])
		_, cap := firstText(res, 0, "CAPTIONLINE")
		if len(imgs) != 1 || cap.Text == "" {
			t.Fatalf("gap %d: image %v caption %v", gap, imgs, cap)
		}
		if (imgs[0].X < 190) != (cap.X < 190) {
			t.Errorf("gap %d: picture at x=%.0f, caption stranded at x=%.0f", gap, imgs[0].X, cap.X)
		}
		if cap.Y < imgs[0].Y+imgs[0].H {
			t.Errorf("gap %d: caption at y=%.0f over the picture (%.0f+%.0f)", gap, cap.Y, imgs[0].Y, imgs[0].H)
		}
	}
}

// Two boxed paragraphs in a row whose style asks space-before are
// two boxes with that space between them, unfilled — not one merged
// box with the space inside its fill. (Without space-before they
// still join: TestJoinedBoxes; a joined group advancing a column is
// TestBoxOpenColumnAdvance.)
func TestAdjacentBoxesSeparate(t *testing.T) {
	res := calloutPDF(t, `+++
[styles.paragraph.Sidebar]
background = "#EEF6F3"
border = "1pt #007A33"
padding = "6pt"
space-before = "18pt"
space-after = "0pt"
+++
Intro.

{.Sidebar}
First sidebar.

{.Sidebar}
Second sidebar.

After.
`)
	bs, _ := fills(res, 0, tint)
	if len(bs) != 2 {
		t.Fatalf("%d fills, want two separate boxes: %+v", len(bs), bs)
	}
	near(t, "space between the boxes", bs[1].Y-(bs[0].Y+bs[0].H), 18)

	// a direct space-before on the second separates too
	res = calloutPDF(t, `+++
[styles.paragraph.Sidebar]
background = "#EEF6F3"
padding = "6pt"
space-after = "0pt"
+++
{.Sidebar}
First sidebar.

{.Sidebar space-before=14pt}
Second sidebar.
`)
	bs, _ = fills(res, 0, tint)
	if len(bs) != 2 {
		t.Fatalf("direct: %d fills, want two: %+v", len(bs), bs)
	}
	near(t, "direct space between the boxes", bs[1].Y-(bs[0].Y+bs[0].H), 14)
}

// A picture exactly a page tall fits its page exactly: no shrink, no
// picture_shrunk. One a hair taller (under half a percent) is set to
// the page without the warning either; a plainly taller one is said.
func TestExactPagePicture(t *testing.T) {
	mk := func(h int) *Result {
		src := fmt.Sprintf(`+++
[layout.page]
paper = "595pt×842pt"
margins = "0pt"
page-numbers = false
+++
![Art](art.png){width=595pt height=%dpt}
`, h)
		_, res, _ := magazineDoc(t, src, map[string][]byte{"art.png": solidPNG(t, 595, 842, color.RGBA{30, 30, 200, 255})})
		return res
	}
	res := mk(842)
	imgs := imagesOf(res.Drawing.Pages[0])
	if len(imgs) != 1 {
		t.Fatalf("%d images", len(imgs))
	}
	near(t, "exact image width", imgs[0].W, 595)
	near(t, "exact image height", imgs[0].H, 842)
	for _, l := range res.Lines {
		if l.Kind == "shrunk" {
			t.Errorf("exact fit said shrunk: %s", l.Note)
		}
	}
	res = mk(845) // 0.4% over: set to the page, not said
	for _, l := range res.Lines {
		if l.Kind == "shrunk" {
			t.Errorf("hair over said shrunk: %s", l.Note)
		}
	}
	near(t, "hair-over image height", imagesOf(res.Drawing.Pages[0])[0].H, 842)
	res = mk(900) // plainly over: said
	said := false
	for _, l := range res.Lines {
		said = said || l.Kind == "shrunk"
	}
	if !said {
		t.Error("900pt picture on an 842pt page: no shrunk said")
	}
}

// A kicker kept with its headline: the headline style's
// page-break-before goes before the kicker, not between them — no
// near-blank kicker page, whichever of the two styles carries the
// break, and none at the document's start either.
func TestKickerBeforeHeading(t *testing.T) {
	head := `+++
[layout.page]
paper = "372pt×260pt"
margins = "36pt"
page-numbers = false
[styles.paragraph.Kicker]
size = 9
keep-with-next = true
%s
[styles.paragraph.Head]
size = 24
%s
+++
`
	cases := []struct {
		name, kicker, head, body string
		pages                    int
	}{
		{"both break", "page-break-before = true", "page-break-before = true",
			"Before text here.\n\n{.Kicker}\nKICKERLINE\n\n{.Head}\nHEADLINE\n\nBody follows.\n", 2},
		{"headline breaks", "", "page-break-before = true",
			"Before text here.\n\n{.Kicker}\nKICKERLINE\n\n{.Head}\nHEADLINE\n\nBody follows.\n", 2},
		{"kicker breaks", "page-break-before = true", "",
			"Before text here.\n\n{.Kicker}\nKICKERLINE\n\n{.Head}\nHEADLINE\n\nBody follows.\n", 2},
		{"at the start, both break", "page-break-before = true", "page-break-before = true",
			"{.Kicker}\nKICKERLINE\n\n{.Head}\nHEADLINE\n\nBody follows.\n", 1},
		{"at the start, headline breaks", "", "page-break-before = true",
			"{.Kicker}\nKICKERLINE\n\n{.Head}\nHEADLINE\n\nBody follows.\n", 1},
		// but a headline's break is not absorbed across its chapter's
		// text: the next headline breaks again
		{"chapters still break", "", "page-break-before = true",
			"{.Head}\nHEADLINE\n\nBody follows.\n\n{.Head}\nSECONDHEAD\n\nMore body.\n", 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res := calloutPDF(t, fmt.Sprintf(head, c.kicker, c.head)+c.body)
			if len(res.Drawing.Pages) != c.pages {
				t.Fatalf("%d pages, want %d", len(res.Drawing.Pages), c.pages)
			}
			last := len(res.Drawing.Pages) - 1
			_, k := firstText(res, last, "KICKERLINE")
			_, h := firstText(res, last, "HEADLINE")
			if strings.Contains(c.body, "SECONDHEAD") {
				if _, h2 := firstText(res, last, "SECONDHEAD"); h2.Text == "" || h.Text != "" {
					t.Fatalf("second headline not alone on the last page: %v %v", h.Text, h2.Text)
				}
				return
			}
			if k.Text == "" || h.Text == "" {
				t.Fatalf("kicker %v headline %v not together on the last page", k.Text, h.Text)
			}
			if k.Y >= h.Y {
				t.Errorf("kicker at y=%.0f, headline at y=%.0f: kicker not above", k.Y, h.Y)
			}
		})
	}
}

// A pull-quote straddling the gutter: an anchored paragraph frame
// placed across both columns (hrel = "page"), wrap = "around", put
// before the text that wraps round it. The text runs on both sides
// of it and never through it.
func TestPullQuoteStraddle(t *testing.T) {
	long := strings.Repeat("alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu nu xi omicron pi rho sigma tau. ", 8)
	src := `+++
[layout.page]
paper = "372pt×420pt"
page-numbers = false
[layout.master.Two]
frames = [
  { name = "col1", x = "36pt",  y = "36pt", w = "140pt", h = "348pt", flow = "main" },
  { name = "col2", x = "196pt", y = "36pt", w = "140pt", h = "348pt", flow = "main" },
]
[[layout.sequence]]
master = "Two"
pages = 1
[styles.paragraph.Pull]
size = 16
bold = true
align = "center"
[[layout.frames]]
name = "pull"
anchor = "paragraph"
hrel = "page"
x = "126pt"
y = "10pt"
w = "120pt"
h = "70pt"
wrap = "around"
background = "#ddeeff"
padding = "8pt"
margin = "6pt"
+++
Intro paragraph here.

::: {frame=pull}
{.Pull}
PULLQUOTE words here
:::

` + long + `
`
	res := calloutPDF(t, src)
	bs, _ := fills(res, 0, color.RGBA{0xdd, 0xee, 0xff, 255})
	if len(bs) != 1 {
		t.Fatalf("%d pull fills: %+v", len(bs), bs)
	}
	pull := bs[0]
	if pull.X >= 176 || pull.X+pull.W <= 196 {
		t.Errorf("pull at %.0f..%.0f does not straddle the gutter (176..196)", pull.X, pull.X+pull.W)
	}
	left, right := false, false
	for _, tx := range textMarks(res, 0) {
		if strings.Contains(tx.Text, "PULLQUOTE") || tx.Size > 14 {
			continue
		}
		if tx.Y+tx.Size < pull.Y || tx.Y > pull.Y+pull.H {
			continue // above or below it
		}
		if tx.X < pull.X && tx.X+tx.Width > pull.X-5 {
			t.Errorf("body text %q at %.0f..%.0f runs into the pull-quote at %.0f", tx.Text, tx.X, tx.X+tx.Width, pull.X)
		}
		if tx.X > pull.X && tx.X < pull.X+pull.W+5 {
			t.Errorf("body text %q at %.0f runs into the pull-quote (ends %.0f)", tx.Text, tx.X, pull.X+pull.W)
		}
		left = left || tx.X+tx.Width <= pull.X-5
		right = right || tx.X >= pull.X+pull.W+5
	}
	if !left || !right {
		t.Errorf("text beside the pull-quote: left %v, right %v; want both", left, right)
	}
}

// A barcode field prints its bars as a picture, its value as the
// caption; one that cannot be encoded prints as written. In a
// rotated frame it is the cover's spine furniture.
func TestBarcodeField(t *testing.T) {
	res := calloutPDF(t, "Before.\n\n{{barcode:5901234123457}}\n\nAfter {{barcode:code128:HELLO}} inline.\n")
	imgs := imagesOf(res.Drawing.Pages[0])
	if len(imgs) != 2 {
		t.Fatalf("%d barcode pictures, want 2", len(imgs))
	}
	// EAN-13: 95 modules and quiet zones at 0.75pt
	near(t, "ean13 width", imgs[0].W, 115*0.75)
	if _, tx := firstText(res, 0, "5901234123457"); tx.Text == "" {
		t.Error("the value is not printed as the caption")
	}
	res = calloutPDF(t, "{{barcode:5901234123458}}\n")
	if imgs := imagesOf(res.Drawing.Pages[0]); len(imgs) != 0 {
		t.Errorf("a wrong check digit printed %d pictures", len(imgs))
	}
	if _, tx := firstText(res, 0, "barcode"); tx.Text == "" {
		t.Error("an unencodable barcode does not print as written")
	}

	res = calloutPDF(t, `+++
[layout.page]
paper = "432pt×648pt"
page-numbers = false
[[layout.frames]]
name = "Spine"
anchor = "page"
page = 1
x = "360pt"
y = "520pt"
w = "100pt"
h = "55pt"
rotate = 90
wrap = "through"
+++
::: {frame=Spine}
{{barcode:5901234123457}}
:::
`)
	if imgs := imagesOf(res.Drawing.Pages[0]); len(imgs) != 1 {
		t.Errorf("rotated frame: %d barcode pictures, want 1", len(imgs))
	}
}

// A dark header-background tiles the header row and its text reads on
// it (white, not black-on-black eating the row); header-color as
// written wins over the readable default.
func TestTableHeaderInkReadsOnTiles(t *testing.T) {
	table := "\n{.Tiles}\n| Fact | Detail |\n|------|--------|\n| Alpha | first fact row |\n"
	res := calloutPDF(t, `+++
[styles.table.Tiles]
background = "#FFFFFF"
header-background = "#111111"
padding = "7pt"
border = "2pt #111111"
+++`+table)
	_, head := firstText(res, 0, "Fact")
	if head.Color != (color.RGBA{255, 255, 255, 255}) {
		t.Errorf("header text ink %+v on #111111 tiles, want white", head.Color)
	}
	_, body := firstText(res, 0, "Alpha")
	if body.Color != (color.RGBA{0, 0, 0, 255}) {
		t.Errorf("body text ink %+v on white cells, want black", body.Color)
	}
	res = calloutPDF(t, `+++
[styles.table.Tiles]
background = "#FFFFFF"
header-background = "#111111"
header-color = "#f2a541"
+++`+table)
	_, head = firstText(res, 0, "Fact")
	if head.Color != (color.RGBA{0xf2, 0xa5, 0x41, 255}) {
		t.Errorf("header-color ink %+v, want #f2a541 as written", head.Color)
	}
}
