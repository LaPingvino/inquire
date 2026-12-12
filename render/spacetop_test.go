package render

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
)

const spaceTopHead = `+++
[styles.paragraph.Normal]
size = "12pt"
[styles.paragraph.Pushed]
based-on = "Normal"
space-before = "144pt"
[styles.paragraph.PushedBreak]
based-on = "Normal"
space-before = "144pt"
page-break-before = true
[layout.page]
paper = "288pt×432pt"
margins = "36pt"
page-numbers = false
+++
`

// spaceTopPages lays src out (after spaceTopHead).
func spaceTopPages(t *testing.T, src string) []canvas.DrawnPage {
	t.Helper()
	b, err := bundle.Parse(spaceTopHead + src)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	return res.Drawing.Pages
}

// startsPage is where the text holding s is drawn (its page, from 0, and
// its baseline) and whether it is the first text on its page.
func startsPage(t *testing.T, pages []canvas.DrawnPage, s string) (int, float64, bool) {
	t.Helper()
	for i, pg := range pages {
		ts := texts(pg)
		if x := find(ts, s); x != nil {
			for _, o := range ts {
				if o.Y < x.Y-0.5 {
					return i, x.Y, false
				}
			}
			return i, x.Y, true
		}
	}
	t.Fatalf("no %q", s)
	return 0, 0, false
}

// space-before at a page's top: kept at the document's start and after a
// break the document asks for (whatever sets it), and wherever the block
// lands when it is set on the block itself; collapsed where the flow's
// own page break pushes a block over (finding 091 §4: 144pt vanished at
// the start and after page-break-before).
func TestSpaceBeforeAtPageTop(t *testing.T) {
	_, at, _ := startsPage(t, spaceTopPages(t, "PLAIN\n"), "PLAIN") // a first line's baseline, no space over it
	near := func(y, want float64) bool { return y > want-0.5 && y < want+0.5 }
	pages := spaceTopPages(t, "{.Pushed}\nFIRSTPAGE at the start.\n\n{.PushedBreak}\nSECONDPAGE after a break.\n")
	if pg, y, _ := startsPage(t, pages, "FIRSTPAGE"); pg != 0 || !near(y, at+144) {
		t.Errorf("at the document's start: page %d, y %.1f; want %.1f", pg, y, at+144)
	}
	if pg, y, _ := startsPage(t, pages, "SECONDPAGE"); pg != 1 || !near(y, at+144) {
		t.Errorf("after page-break-before: page %d, y %.1f; want %.1f", pg, y, at+144)
	}
	// pushed over by the flow: as much filler before it as puts it at a
	// page's top
	for _, c := range []struct {
		block string
		want  float64
	}{{"{.Pushed}\nTHEBLOCK pushed over.\n", at}, {"{space-before=50pt}\nTHEBLOCK set on itself.\n", at + 50}} {
		found := false
		for n := 1; n < 80 && !found; n++ {
			pages := spaceTopPages(t, "Start.\n\n"+strings.Repeat("Filler that fills the page with lines. ", n)+"\n\n"+c.block)
			pg, y, first := startsPage(t, pages, "THEBLOCK")
			if !first || pg == 0 {
				continue
			}
			found = true
			if !near(y, c.want) {
				t.Errorf("%q at a page's top: y %.1f, want %.1f", c.block, y, c.want)
			}
		}
		if !found {
			t.Errorf("%q never starts a page", c.block)
		}
	}
}

// A standalone {.PageBreak} line before a block with a style of its own
// gives the block both: the style's space-before is kept at the new
// page's top, for a heading and a paragraph (finding 096: the break
// class was taken for the style, the space lost).
func TestSpaceBeforeAfterPageBreakLine(t *testing.T) {
	_, at, _ := startsPage(t, spaceTopPages(t, "PLAIN\n"), "PLAIN")
	pages := spaceTopPages(t, "Start.\n\n{.PageBreak}\n\n# HEADING {.Pushed}\n\nBody.\n\n{.PageBreak}\n\n{.Pushed}\nPARAGRAPH\n")
	for i, s := range []string{"HEADING", "PARAGRAPH"} {
		if pg, y, first := startsPage(t, pages, s); pg != i+1 || !first || y < at+143.5 || y > at+144.5 {
			t.Errorf("%s after {.PageBreak}: page %d, y %.1f; want page %d, y %.1f", s, pg, y, i+1, at+144)
		}
	}
}
