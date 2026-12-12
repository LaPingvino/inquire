package render

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/model"
)

const writingSrc = `+++
[styles.paragraph.Normal]
size = "12pt"
align = "left"
[styles.paragraph.Right]
based-on = "Normal"
align = "right"
[layout.page]
paper = "360pt×576pt"
margins = "24pt"
page-numbers = false
+++
Above.

__________

________________________________________________________________________________

{.Right}
__________
`

// A paragraph of underscores is a writing line: as long as its
// underscores, aligned as its paragraph; one longer than the measure is
// set in one line exactly as wide, every underscore kept (finding 091 §7:
// it was a short centred rule whatever its length).
func TestWritingLines(t *testing.T) {
	b, err := bundle.Parse(writingSrc)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	type run struct{ x, w float64 }
	var lines []run
	for _, m := range res.Drawing.Pages[0].Marks {
		if tx, ok := m.(canvas.Text); ok && tx.Text != "" && tx.Text[0] == '_' {
			lines = append(lines, run{tx.X, tx.Width})
		}
	}
	if len(lines) != 3 {
		t.Fatalf("writing lines drawn %+v, want 3 (the long one in one line)", lines)
	}
	short, long, right := lines[0], lines[1], lines[2]
	if short.x > 24.5 || short.w < 20 || short.w > 100 {
		t.Errorf("10 underscores at %+v: want from the left margin, their own width", short)
	}
	if long.x > 24.5 || long.w < 300 || long.w > 312.5 {
		t.Errorf("80 underscores at %+v: want the measure (312pt) in one line", long)
	}
	if right.x+right.w < 335 || right.w != short.w {
		t.Errorf("right-aligned line at %+v: want it ending at the right margin (336)", right)
	}
	if len(res.fits) != 1 {
		t.Errorf("fits %+v, want the long line's", res.fits)
	}
	// an office file gets a letter spacing for the long line only
	fb := FitWritingLines(b)
	var spaced []string
	model.Walk(fb.Doc.Blocks, func(x, _ *model.Block) bool {
		if v := x.Attr.Get("letter-spacing"); v != "" {
			spaced = append(spaced, v)
		}
		return true
	})
	if len(spaced) != 1 || spaced[0][0] != '-' {
		t.Errorf("office letter spacing %v, want one, negative", spaced)
	}
	if b.Doc.Blocks[2].Attr.Get("letter-spacing") != "" {
		t.Error("FitWritingLines changed the document itself")
	}
	if l := WritingLineLosses(b); len(l) != 0 {
		t.Errorf("losses %q, want none (LibreOffice draws this spacing)", l)
	}
	twice, err := bundle.Parse(strings.Replace(writingSrc, "Above.", strings.Repeat("_", 200), 1))
	if err != nil {
		t.Fatal(err)
	}
	if l := WritingLineLosses(twice); len(l) != 1 {
		t.Errorf("losses %q, want the 200 underscores' (tighter than LibreOffice draws)", l)
	}
}
