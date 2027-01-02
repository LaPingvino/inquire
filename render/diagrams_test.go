package render

import (
	"bytes"
	"fmt"
	"image/png"
	"os"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/check"
	"github.com/LaPingvino/inquire/pdfparse"
)

// diagramBundle is a document with a map from a file and an inline DOT
// diagram.
func diagramBundle(t *testing.T) *bundle.Bundle {
	t.Helper()
	b, err := bundle.Parse("# Diagrams\n\nA map of the harbour.\n\n" +
		"::: diagram {#harbour spec=maps/harbour.toml caption=\"The harbour\"}\n:::\n\n" +
		"``` dot {#flow caption=\"How a request is handled\"}\n" +
		"digraph { node [shape=box]; Parse -> Check -> Render; Check -> Report [label=\"no\"] }\n```\n")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("../diagram/testdata/harbour.toml")
	if err != nil {
		t.Fatal(err)
	}
	b.Files = map[string][]byte{"maps/harbour.toml": data}
	return b
}

// Diagram blocks print as vectors drawn by InQuire: their labels as
// text in embedded faces, measured with the faces that print them,
// fitted to the column; render --png shows them too.
func TestDiagramsInPDF(t *testing.T) {
	var buf bytes.Buffer
	res, err := PDF(diagramBundle(t), &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Diagrams) != 2 {
		t.Fatalf("%d diagrams drawn, want 2", len(res.Diagrams))
	}
	w, _ := PageSize(diagramBundle(t))
	m := Margins(diagramBundle(t))
	column := w - m[1] - m[3]
	for _, d := range res.Diagrams {
		if d.Drawn.Err != nil {
			t.Fatalf("%s: %v", d.Block.ID(), d.Drawn.Err)
		}
		if d.Drawn.Room.W < column-1 || d.Drawn.Room.W > column+1 || d.Drawn.W > column+0.01 {
			t.Errorf("%s: room %v, printed %v wide, column %v", d.Block.ID(), d.Drawn.Room, d.Drawn.W, column)
		}
	}
	if f := res.Diagrams[0].Drawn.Result.Fit; f == nil || f.Width < column-1 {
		t.Errorf("the map is not fitted to its column: %+v", f)
	}
	vectors := 0
	for _, mk := range res.Drawing.Pages[0].Marks {
		if im, ok := mk.(canvas.Image); ok && strings.HasPrefix(im.Name, "vector#") {
			vectors++
		}
	}
	if vectors < 1 {
		t.Error("no diagram drawn as vectors on page 1")
	}
	r, err := pdfparse.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	for n := 1; n <= r.NumPage(); n++ {
		s, _ := r.Page(n).GetPlainText(nil)
		text.WriteString(s)
	}
	all := strings.Join(strings.Fields(text.String()), " ")
	for _, want := range []string{"Market", "Docks", "Ferry Pier", "The harbour", "Parse", "Report", "How a request is handled"} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in the PDF's text:\n%s", want, all)
		}
	}
	pdf := buf.String()
	if strings.Contains(pdf, "/BaseFont /Helvetica") || strings.Contains(pdf, "/BaseFont/Helvetica") {
		t.Error("a diagram prints in a standard font")
	}
	for _, w := range res.Warnings {
		if strings.HasPrefix(w.Message, "diagram") {
			t.Errorf("warned: %s %s", w.Code, w.Message)
		}
	}
	for _, l := range res.Lines { // measured as printed: no label prints over another
		if l.Kind == "labels" {
			t.Errorf("labels overlap as printed: %s", l.Note)
		}
	}
	var pngBuf bytes.Buffer
	if err := PNG(res, 1, 1, &pngBuf); err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(&pngBuf)
	if err != nil {
		t.Fatal(err)
	}
	// the map's red line somewhere on the page
	red := false
	bd := img.Bounds()
	for y := bd.Min.Y; y < bd.Max.Y && !red; y++ {
		for x := bd.Min.X; x < bd.Max.X; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if r>>8 > 180 && g>>8 < 80 && b>>8 < 80 {
				red = true
				break
			}
		}
	}
	if !red {
		t.Error("the map's red line is not in the PNG")
	}
}

// On a slide a diagram is fitted to the body frame: its width, and its
// height under the title.
func TestDiagramOnSlide(t *testing.T) {
	b, err := bundle.Parse("+++\n[meta]\nkind = \"slides\"\n+++\n# Flow\n\n``` dot {#flow}\n" +
		"digraph { rankdir=TB; a -> b -> c -> d -> e -> f -> g -> h }\n```\n")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Diagrams) != 1 || res.Diagrams[0].Drawn.Err != nil {
		t.Fatalf("diagrams %+v", res.Diagrams)
	}
	d := res.Diagrams[0].Drawn
	if d.Room.H <= 0 || d.H > d.Room.H+0.01 || len(res.Overflow) > 0 {
		t.Errorf("room %+v, printed %v × %v, overflow %v; frame %v", d.Room, d.W, d.H, res.Overflow, d.Frame)
	}
}

// A diagram in an anchored frame is fitted to the frame's box; one
// without a caption fitted to its column's height prints at the size it
// was drawn (not shrunk again).
func TestDiagramInFrame(t *testing.T) {
	b, err := bundle.Parse("+++\n[layout.page]\npaper = \"288pt×432pt\"\npage-numbers = false\n[[layout.frames]]\nname = \"Pic\"\n" +
		"anchor = \"page\"\npage = 1\nx = \"24pt\"\ny = \"24pt\"\nw = \"120pt\"\nh = \"120pt\"\nwrap = \"through\"\n+++\n" +
		"::: {#Pic frame=Pic}\n``` dot {#inframe fit=frame}\ndigraph { a -> b -> c }\n```\n:::\n\n" +
		"``` dot {#tall}\ndigraph { a -> b -> c -> d -> e -> f -> g -> h -> i -> j -> k -> l }\n```\n")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Diagrams) != 2 {
		t.Fatalf("%d diagrams", len(res.Diagrams))
	}
	if r := res.Diagrams[0].Drawn.Room; r.W < 119 || r.W > 121 || r.H < 110 || r.H > 121 {
		t.Errorf("in the frame: room %+v, want the frame's 120 × 120", r)
	}
	tall := res.Diagrams[1].Drawn
	if len(tall.Frame) == 0 || !strings.Contains(strings.Join(tall.Frame, " "), "scaled into the ") {
		t.Errorf("the tall diagram was not fitted to the column's height: %v (room %+v, %v × %v)", tall.Frame, tall.Room, tall.W, tall.H)
	}
	found := false
	for _, pg := range res.Drawing.Pages {
		for _, mk := range pg.Marks {
			if im, ok := mk.(canvas.Image); ok && strings.HasPrefix(im.Name, "vector#") && im.H > tall.H-0.5 && im.H < tall.H+0.5 {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("no vector picture %v pt tall: shrunk again after it was drawn", tall.H)
	}
	for _, l := range res.Lines {
		if l.Kind == "shrunk" {
			t.Errorf("shrunk: %s", l.Note)

		}
	}
}

// A map drawn at its own size (fit=content) wider than its column is
// shrunk to it, and its type printed under the floor is a warning.
func TestDiagramContentUnderFloor(t *testing.T) {
	b, err := bundle.Parse("+++\n[layout.page]\npaper = \"300pt×400pt\"\nmargins = \"30pt\"\n+++\n" +
		"``` inqwire {#wide fit=content}\n[map]\nwidth = 900\nheight = 300\n[station.a]\nname = \"Alpha\"\nat = [9.70, 47.55]\n" +
		"[station.b]\nname = \"Beta\"\nat = [9.80, 47.56]\n[line.r]\nname = \"Red\"\ncolour = \"#E2001A\"\nstations = [\"a\", \"b\"]\n```\n")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Diagrams) != 1 || res.Diagrams[0].Drawn.Err != nil {
		t.Fatalf("%+v", res.Diagrams)
	}
	d := res.Diagrams[0].Drawn
	if d.W > 240.01 || d.Type >= d.Floor {
		t.Errorf("printed %v wide, type %v, floor %v", d.W, d.Type, d.Floor)
	}
	floors := 0
	for _, p := range check.DiagramProblems(d, res.Diagrams[0].Address) {
		if p.Code == "diagram.fit_floor" && p.Severity == check.Warning {
			floors++
		}
	}
	if floors != 1 {
		t.Errorf("%d diagram.fit_floor warnings, want 1", floors)
	}
}

// negotiated lays out a 300 × 400 pt page (30 pt margins, no page
// numbers) holding fill paragraphs and then body; its diagrams, their
// vector marks by page, and their fit notes.
func negotiated(t *testing.T, fill int, body string) (*Result, map[int][]canvas.Image) {
	t.Helper()
	return negotiatedIn(t, "", fill, body)
}

// negotiatedIn is negotiated with more [layout.page] keys (page holds
// them) and [meta]; marks are by the PDF's page.
func negotiatedIn(t *testing.T, page string, fill int, body string) (*Result, map[int][]canvas.Image) {
	t.Helper()
	src := "+++\n[meta]\ntitle = \"Negotiated\"\n[layout.page]\npaper = \"300pt×400pt\"\nmargins = \"30pt\"\npage-numbers = false\n" + page + "+++\n"
	for range fill {
		src += "A line of text that fills the page.\n\n"
	}
	b, err := bundle.Parse(src + body)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	marks := map[int][]canvas.Image{}
	for i, pg := range res.Drawing.Pages {
		for _, mk := range pg.Marks {
			if im, ok := mk.(canvas.Image); ok && strings.HasPrefix(im.Name, "vector#") {
				marks[i+1] = append(marks[i+1], im)
			}
		}
	}
	for _, d := range res.Diagrams {
		if d.Drawn.Err != nil {
			t.Fatalf("%s: %v", d.Address, d.Drawn.Err)
		}
	}
	return res, marks
}

const chain = "``` dot {#chain caption=\"A chain\"}\ndigraph { a -> b -> c -> d -> e -> f }\n```\n"

// A diagram prints at the size InqWire reports, its margin included:
// the PDF's picture is its printed size (a scaled diagram, so a double
// scale would show).
func TestDiagramPrintedSize(t *testing.T) {
	res, marks := negotiated(t, 0, "``` dot {#wide width=60%}\ndigraph { rankdir=LR; a -> b -> c -> d -> e -> f -> g }\n```\n")
	d := res.Diagrams[0].Drawn
	sz := d.Result.Size
	if sz.Scale > 0.999 && sz.Scale < 1.001 {
		t.Fatalf("scale %v: the test needs a scaled diagram", sz.Scale)
	}
	if len(marks[1]) != 1 {
		t.Fatalf("pictures on page 1: %v", marks)
	}
	if m := marks[1][0]; m.W < sz.PrintWidth-0.05 || m.W > sz.PrintWidth+0.05 || m.H < sz.PrintHeight-0.05 || m.H > sz.PrintHeight+0.05 {
		t.Errorf("printed %v × %v, InqWire's print size %v × %v", m.W, m.H, sz.PrintWidth, sz.PrintHeight)
	}
}

// The document gives a diagram room before it gives way: one that does
// not fit what is left of its page, even at what it needs with nothing
// given, moves with its caption to the next page and prints there as it
// prints on a page of its own, said in the fit note; one that fits
// stays, fitted exactly; one whose drawing is taller than what is left
// but whose need is not is fitted to what is left.
func TestDiagramNegotiatesPage(t *testing.T) {
	alone, marks := negotiated(t, 0, chain)
	a := alone.Diagrams[0].Drawn
	note := a.FitNote()
	if len(marks[1]) != 1 || !strings.Contains(note, "placed: fitted exactly (page 1)") {
		t.Fatalf("alone: pictures %v, note %q", marks, note)
	}
	moved, marks := negotiated(t, 12, chain)
	m := moved.Diagrams[0].Drawn
	note = m.FitNote()
	if !strings.Contains(note, "placed: moved to page 2 (") || !strings.Contains(note, "it needs") { // (DOT: asked, as cheap)
		t.Errorf("moved: note %q", note)
	}
	if len(marks[1]) != 0 || len(marks[2]) != 1 {
		t.Errorf("moved: pictures by page %v", marks)
	}
	if m.Type != a.Type || m.W != a.W || m.H != a.H {
		t.Errorf("moved: prints %v × %v at %v pt, on a page of its own %v × %v at %v pt", m.W, m.H, m.Type, a.W, a.H, a.Type)
	}
	if !captionOn(moved, 2) || captionOn(moved, 1) {
		t.Error("the caption did not move with it")
	}
	left, marks := negotiated(t, 3, chain)
	l := left.Diagrams[0].Drawn
	note = l.FitNote()
	if !strings.Contains(note, "placed: fitted to the ") || len(marks[1]) != 1 || l.H >= a.H || l.Type < l.Floor {
		t.Errorf("fitted to what is left: pictures %v, %v × %v at %v pt; note %q", marks, l.W, l.H, l.Type, note)
	}
}

// captionOn reports whether page n of a rendered PDF holds a caption's
// line.
func captionOn(res *Result, n int) bool {
	for _, l := range res.Lines {
		if l.Page == n && l.Kind == "caption" {
			return true
		}
	}
	return false
}

// A frame of a fixed height grows within its page for the diagram in
// it, said in the fit note; one fixed by fit=frame does not
// (TestDiagramInFrame).
func TestDiagramGrowsFrame(t *testing.T) {
	b, err := bundle.Parse("+++\n[layout.page]\npaper = \"288pt×432pt\"\nmargins = \"36pt\"\npage-numbers = false\n[[layout.frames]]\nname = \"Pic\"\n" +
		"anchor = \"page\"\npage = 1\nx = \"36pt\"\ny = \"36pt\"\nw = \"150pt\"\nh = \"50pt\"\nwrap = \"through\"\n+++\n" +
		"::: {#Pic frame=Pic}\n``` dot {#grow}\ndigraph { a -> b -> c -> d }\n```\n:::\n")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Diagrams) != 1 || res.Diagrams[0].Drawn.Err != nil {
		t.Fatalf("%+v", res.Diagrams)
	}
	d := res.Diagrams[0].Drawn
	note := d.FitNote()
	// grown from the frame's own 50pt: no caption room is reserved
	// under a diagram with no caption
	if !strings.Contains(note, "placed: frame grown from 150 × 50 to ") || d.Room.H <= 50 || d.Room.H > 432-72 {
		t.Errorf("room %+v; note %q", d.Room, note)
	}
	if !d.Result.Fit.Fits || len(d.Result.Fit.Gave) > 0 || d.H > d.Room.H+0.01 {
		t.Errorf("in its grown frame it still gives: %q", note)
	}
}

// Wherever a diagram falls on its page, the fit note names the page it
// prints on, and says the same in every rendering: never moved on
// unsaid (nothing left on the page, a sliver short). Pages as check
// counts them: a title page not counted.
func TestDiagramPlacementSweep(t *testing.T) {
	for _, title := range []bool{false, true} {
		page, skip := "", 0
		if title {
			page, skip = "title-page = true\n", 1
		}
		moved, fitted := 0, 0
		for fill := 0; fill <= 17; fill++ {
			res, marks := negotiatedIn(t, page, fill, chain)
			note := res.Diagrams[0].Drawn.FitNote()
			again, _ := negotiatedIn(t, page, fill, chain)
			if n := again.Diagrams[0].Drawn.FitNote(); n != note {
				t.Errorf("fill %d: two renderings say\n%s\n%s", fill, note, n)
			}
			on := 0
			for pg, ms := range marks {
				if len(ms) > 0 {
					on = pg - skip
				}
			}
			if !strings.Contains(note, fmt.Sprintf("page %d", on)) || strings.Contains(note, "moved") && !strings.Contains(note, fmt.Sprintf("moved to page %d", on)) {
				t.Errorf("title page %v, fill %d: prints on page %d, the note says %q", title, fill, on, note)
			}
			if strings.Contains(note, "moved to page") {
				moved++
			}
			if strings.Contains(note, "fitted to the") {
				fitted++
			}
		}
		if moved == 0 || fitted == 0 {
			t.Errorf("title page %v: %d moved, %d fitted to what was left: the sweep does not reach both", title, moved, fitted)
		}
	}
}
