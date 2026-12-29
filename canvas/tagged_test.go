package canvas

import (
	"bytes"
	"compress/zlib"
	"io"
	"strings"
	"testing"
)

// taggedDoc is a tagged document on one page, helvetica 11, no cell margin.
func taggedDoc() *Doc {
	d := NewDocSize(595, 842)
	d.Tag("en")
	d.AddPage()
	d.SetFont("helvetica", "", 11)
	d.SetCellMargin(0)
	return d
}

// words draws each word in its own cell on the line at y, as the
// typesetter draws a paragraph's pieces.
func words(d *Doc, x, y float64, ws ...string) {
	for _, w := range ws {
		d.SetXY(x, y)
		d.Cell(d.GetStringWidth(w), 14, w)
		x += d.GetStringWidth(w + " ")
	}
}

func pageContent(d *Doc, i int) string {
	return string(d.pdf.Pages()[i].Content())
}

// A paragraph's words share one MCID (its underline rects artifacts
// inside it), and a paragraph's lines one text object (T* between
// them): not one of each a word, nor one a line.
func TestTaggedParagraphCoalesces(t *testing.T) {
	d := taggedDoc()
	d.OpenStruct("P")
	words(d, 72, 72, "one", "two", "three", "four", "five")
	words(d, 72, 90, "six", "seven", "eight", "nine", "ten")
	d.CloseStruct()
	d.OpenStruct("P")
	d.SetFont("helvetica", "U", 11)
	words(d, 72, 120, "under", "lined", "words")
	d.CloseStruct()
	var out bytes.Buffer
	if err := d.Output(&out); err != nil {
		t.Fatal(err)
	}
	c := pageContent(d, 0)
	if n := strings.Count(c, "/MCID"); n != 2 {
		t.Errorf("%d MCIDs, want 2 (one a paragraph):\n%s", n, c)
	}
	// the plain paragraph's two lines in one text object, then an
	// underlined word a text object (its rect between them is
	// another operator)
	if n := strings.Count(c, "BT "); n != 4 {
		t.Errorf("%d text objects, want 4 (one the plain paragraph, one an underlined word):\n%s", n, c)
	}
	if n := strings.Count(c, "/Artifact BMC"); n != 3 {
		t.Errorf("%d artifacts, want the 3 underline rects:\n%s", n, c)
	}
	// the artifacts nest inside the second paragraph's MCID
	mcid := strings.LastIndex(c, "/MCID")
	art := strings.Index(c, "/Artifact BMC")
	if !(mcid < art && strings.HasSuffix(strings.TrimSpace(c), "EMC")) {
		t.Errorf("underline artifacts not inside the paragraph's MCID:\n%s", c)
	}
}

// A raw ActualText span around a piece nests inside the paragraph's
// MCID, even when the piece is the paragraph's first: the words after
// it are the paragraph's still, in the same MCID, not the span's.
func TestTaggedRawSpanCoalesces(t *testing.T) {
	d := taggedDoc()
	d.OpenStruct("P")
	d.RawWriteStr("/Span <</ActualText (first)>> BDC")
	words(d, 72, 72, "first")
	d.RawWriteStr("EMC")
	words(d, 130, 72, "second", "third")
	d.CloseStruct()
	var out bytes.Buffer
	if err := d.Output(&out); err != nil {
		t.Fatal(err)
	}
	c := pageContent(d, 0)
	if n := strings.Count(c, "/MCID"); n != 1 {
		t.Errorf("%d MCIDs, want 1:\n%s", n, c)
	}
	if strings.Index(c, "/P <<") > strings.Index(c, "/Span <<") {
		t.Errorf("span not inside the MCID:\n%s", c)
	}
	if n := strings.Count(c, "EMC"); n != 2 {
		t.Errorf("%d EMC, want the span's and the MCID's:\n%s", n, c)
	}
}

// Here still finds its place while a paragraph's MCID is open (it
// closes it), and DrawUnder's background lands before the words drawn
// after the place, outside their MCID.
func TestTaggedHereDrawUnder(t *testing.T) {
	d := taggedDoc()
	d.OpenStruct("P")
	words(d, 72, 72, "before", "the", "box")
	u := d.Here()
	if u == nil {
		t.Fatal("Here inside a paragraph: nil")
	}
	words(d, 72, 90, "in", "the", "box")
	d.SetFillInk(RGBInk(255, 0, 0))
	d.DrawUnder(u, func() { d.Rect(60, 85, 200, 24, "F") })
	d.SetFillInk(RGBInk(0, 0, 0))
	words(d, 72, 120, "after")
	d.CloseStruct()
	var out bytes.Buffer
	if err := d.Output(&out); err != nil {
		t.Fatal(err)
	}
	c := pageContent(d, 0)
	red := strings.Index(c, "1.000 0.000 0.000 rg")
	box := strings.Index(c[red:], "/MCID") + red
	if red < 0 || box <= red {
		t.Errorf("background not before the boxed words' MCID:\n%s", c)
	}
	if n := strings.Count(c, "/MCID"); n != 3 {
		t.Errorf("%d MCIDs, want 3 (before, in and after the box):\n%s", n, c)
	}
	if n := strings.Count(c, "BDC") + strings.Count(c, "BMC"); n != strings.Count(c, "EMC") {
		t.Errorf("marked content unbalanced:\n%s", c)
	}
}

// A paragraph over a page break is one MCID a page, each closed on its
// own page.
func TestTaggedPageBreak(t *testing.T) {
	d := taggedDoc()
	d.OpenStruct("P")
	words(d, 72, 72, "first", "page")
	d.AddPage()
	words(d, 72, 72, "second", "page")
	d.CloseStruct()
	var out bytes.Buffer
	if err := d.Output(&out); err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		c := pageContent(d, i)
		if n := strings.Count(c, "/MCID"); n != 1 {
			t.Errorf("page %d: %d MCIDs, want 1:\n%s", i+1, n, c)
		}
		if n := strings.Count(c, "BDC") + strings.Count(c, "BMC"); n != strings.Count(c, "EMC") {
			t.Errorf("page %d: marked content unbalanced:\n%s", i+1, c)
		}
	}
}

// A link in a paragraph: the paragraph's MCID closes for the link's,
// the annotation is the link element's kid, and the paragraph resumes
// in a new MCID after it.
func TestTaggedLink(t *testing.T) {
	d := taggedDoc()
	d.OpenStruct("P")
	words(d, 72, 72, "see")
	d.OpenStruct("Link")
	d.SetXY(110, 72)
	d.CellFormat(d.GetStringWidth("here"), 14, "here", "", 0, "L", false, 0, "https://example.org/")
	d.CloseStruct()
	words(d, 160, 72, "now")
	d.CloseStruct()
	var out bytes.Buffer
	if err := d.Output(&out); err != nil {
		t.Fatal(err)
	}
	c := pageContent(d, 0)
	if n := strings.Count(c, "/MCID"); n != 3 {
		t.Errorf("%d MCIDs, want 3 (paragraph, link, paragraph):\n%s", n, c)
	}
	if whole := inflated(t, out.Bytes()); !bytes.Contains(whole, []byte("/OBJR")) || !bytes.Contains(whole, []byte("/StructParent")) {
		t.Error("link annotation is not in the structure")
	}
}

// inflated is the PDF's bytes with every compressed stream's contents
// appended: dictionary objects are packed into object streams, so a
// structure entry is not in the raw bytes to be searched for.
func inflated(t *testing.T, data []byte) []byte {
	t.Helper()
	whole := append([]byte{}, data...)
	for {
		i := bytes.Index(data, []byte("\nstream\n"))
		if i < 0 {
			return whole
		}
		data = data[i+len("\nstream\n"):]
		j := bytes.Index(data, []byte("\nendstream"))
		if j < 0 {
			return whole
		}
		if z, err := zlib.NewReader(bytes.NewReader(data[:j])); err == nil {
			if plain, err := io.ReadAll(z); err == nil {
				whole = append(whole, plain...)
			}
			z.Close()
		}
		data = data[j+len("\nendstream"):]
	}
}
