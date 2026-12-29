package officetest

import (
	"regexp"
	"strconv"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// MarginSource has margin notes on a recto and a verso of mirrored
// pages (the outside margin is 72pt, the inside 52pt).
const MarginSource = `+++
[styles.paragraph.Break]
based-on = "Body"
page-break-before = true
[layout.page]
paper = "432pt×648pt"
margins = "58pt 72pt 62pt 52pt"
mirror-margins = true
page-numbers = false
+++
{margin-note="1"}
First numbered paragraph of the book, its number in the outer margin.
More text so that it wraps over a few lines.

{margin-note="2" .Break}
On a verso, the number on the left.
`

// MarginNotes checks that margin notes come back from an office file as
// they were and that LibreOffice prints them in the outside margin, by
// their paragraphs' first lines. The print check is ODT-only: LibreOffice's
// DOCX filter (seen on 24.2.7.2) drops wp:align inside/outside on import —
// the note frame lands at the text area's left edge on recto and verso
// alike, and its own DOCX export flattens outside to right — while the
// encoding is Word's (positionH relativeFrom="page", align outside; pinned
// by the ooxml package's tests). The read-back check runs for both.
func MarginNotes(t *testing.T, ext string, export func(*bundle.Bundle) ([]byte, error), read func([]byte) (*bundle.Bundle, error)) {
	t.Helper()
	b, err := bundle.Parse(MarginSource)
	if err != nil {
		t.Fatal(err)
	}
	data, err := export(b)
	if err != nil {
		t.Fatal(err)
	}
	back, err := read(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Layout.AnchoredFrames) != 0 {
		t.Errorf("%s: frames read back: %v", ext, back.Layout.AnchoredFrames)
	}
	if n := len(back.Doc.Blocks); n != 2 || back.Doc.Blocks[0].Attr.Get("margin-note") != "1" ||
		back.Doc.Blocks[1].Attr.Get("margin-note") != "2" {
		t.Errorf("%s: read back:\n%s", ext, back.Content)
	}
	if ext == ".docx" {
		t.Run("LibreOffice print", func(t *testing.T) {
			t.Skipf("LibreOffice %s DOCX filter drops wp:align outside on import (note pinned to the text area's left edge); encoding pinned in ooxml tests, print checked via ODT", LibreOfficeVersion())
		})
		return
	}
	pages := PDFText(t, LibreOfficePDF(t, data, ext), "-bbox")
	word := func(page int, w string) (x, y float64, ok bool) {
		m := regexp.MustCompile(`xMin="([\d.]+)" yMin="[\d.]+" xMax="[\d.]+" yMax="([\d.]+)">` + w + `<`).FindStringSubmatch(pages[page])
		if m == nil {
			return 0, 0, false
		}
		x, _ = strconv.ParseFloat(m[1], 64)
		y, _ = strconv.ParseFloat(m[2], 64)
		return x, y, true
	}
	if len(pages) != 2 {
		t.Fatalf("%s: LibreOffice printed %d pages", ext, len(pages))
	}
	for i, c := range []struct {
		note, first string
		from, to    float64 // the margin
	}{{"1", "First", 360, 432}, {"2", "On", 0, 72}} {
		nx, ny, ok1 := word(i, c.note)
		_, fy, ok2 := word(i, c.first)
		if !ok1 || !ok2 || nx < c.from || nx > c.to || ny-fy > 3 || fy-ny > 3 {
			t.Errorf("%s page %d: note %s at x %v (foot %v), its paragraph's first line's foot %v; want x in %v–%v",
				ext, i+1, c.note, nx, ny, fy, c.from, c.to)
		}
	}
}
