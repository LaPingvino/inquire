package layoutcheck

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/check"
	"github.com/LaPingvino/inquire/render"
)

// run lays src out and reports on it under the settings.
func run(t *testing.T, src string, files map[string][]byte, s check.Settings) []check.Problem {
	t.Helper()
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range files {
		b.Files[k] = v
	}
	res, err := render.PDF(b, &bytes.Buffer{}, render.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return Run(res, s)
}

// has is the first problem of a code (nil: none).
func has(ps []check.Problem, code string) *check.Problem {
	for i := range ps {
		if ps[i].Code == code {
			return &ps[i]
		}
	}
	return nil
}

var layoutProfile = check.Settings{Profile: "layout"}

const lorem = "Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor incididunt ut labore et dolore " +
	"magna aliqua. Ut enim ad minim veniam, quis nostrud exercitation ullamco laboris nisi ut aliquip ex ea commodo consequat."

// A heading whose keep with the next block is switched off, pushed to a
// page's foot, is said with its page and box; before a table it is
// table_apart; with the keep on (the default) nothing is said.
func TestHeadingAtFoot(t *testing.T) {
	doc := func(keep, after string) string {
		return fmt.Sprintf(`+++
[layout.page]
paper = "288pt×288pt"
margins = "36pt"
page-numbers = false
[styles.paragraph.Gap]
based-on = "Body"
space-after = "170pt"
[styles.paragraph.Heading3]
based-on = "Normal"
bold = true
keep-with-next = %s
+++
{.Gap}
Spacer.

### Single tickets

%s
`, keep, after)
	}
	table := "| Route | Price |\n|---|---|\n| Trafaria | €1.50 |\n| Cacilhas | €1.40 |\n"
	ps := run(t, doc("false", table), nil, layoutProfile)
	p := has(ps, CodeTableApart)
	if p == nil || p.Page != 1 || p.Box == nil || p.Box.Y < 150 || !strings.Contains(p.Message, "Single tickets") {
		t.Errorf("no table_apart on page 1: %+v", ps)
	}
	ps = run(t, doc("false", lorem+"\n\n"+lorem), nil, layoutProfile)
	if p := has(ps, CodeHeadingAtFoot); p == nil || p.Page != 1 {
		t.Errorf("no heading_at_foot on page 1: %+v", ps)
	}
	if ps := run(t, doc("true", table), nil, layoutProfile); has(ps, CodeTableApart) != nil || has(ps, CodeHeadingAtFoot) != nil {
		t.Errorf("kept, yet said: %+v", ps)
	}
	if ps := run(t, doc("false", table), nil, check.Settings{}); has(ps, CodeTableApart) != nil {
		t.Errorf("said without the layout profile: %+v", ps)
	}
	if ps := run(t, doc("false", table), nil, check.Settings{Profile: "print"}); has(ps, CodeTableApart) == nil {
		t.Errorf("the print profile does not take in layout's: %+v", ps)
	}
}

// A table's header row alone at a page's foot (its first row too tall
// to go with it) is said, and the row taller than a page too.
func TestHeaderAtFoot(t *testing.T) {
	ps := run(t, `+++
[layout.page]
paper = "288pt×200pt"
margins = "18pt 36pt"
page-numbers = false
+++
| Route | Notes |
|---|---|
| Trafaria | `+lorem+" "+lorem+` |
| Cacilhas | €1.40 |
`, nil, layoutProfile)
	if p := has(ps, CodeHeaderAtFoot); p == nil || p.Page != 1 {
		t.Errorf("no header_at_foot on page 1: %+v", ps)
	}
	if p := has(ps, CodeCellOverflow); p == nil || !strings.Contains(p.Message, "tall, a page holds") {
		t.Errorf("the row taller than a page is not said: %+v", ps)
	}
}

// Widows and orphans a page too short for them cannot keep are said.
func TestWidowOrphan(t *testing.T) {
	ps := run(t, `+++
[layout.page]
paper = "288pt×66pt"
margins = "18pt 36pt"
page-numbers = false
[styles.paragraph.Body]
based-on = "Normal"
widows = 3
orphans = 3
+++
`+lorem+"\n", nil, layoutProfile)
	if has(ps, CodeOrphan) == nil || has(ps, CodeWidow) == nil {
		t.Errorf("no orphan_line and widow_line: %+v", ps)
	}
}

// A page filled under min-fill (not the last, nor one allowed) is
// sparse.
func TestSparsePage(t *testing.T) {
	src := "+++\n[layout.page]\npaper = \"288pt×288pt\"\n+++\nShort.\n\n{.PageBreak}\n" + lorem + "\n\n{.PageBreak}\nEnd.\n"
	ps := run(t, src, nil, layoutProfile)
	if p := has(ps, CodeSparsePage); p == nil || p.Page != 1 {
		t.Fatalf("no sparse_page on page 1: %+v", ps)
	}
	for _, p := range ps {
		if p.Code == CodeSparsePage && p.Page == 3 {
			t.Error("the last page is said sparse")
		}
	}
	if ps := run(t, src, nil, check.Settings{Profile: "layout", SparsePages: []int{1}}); has(ps, CodeSparsePage) != nil {
		t.Errorf("sparse-pages = [1] does not allow it: %+v", ps)
	}
	if ps := run(t, src, nil, check.Settings{Profile: "layout", MinFill: 0.05}); has(ps, CodeSparsePage) != nil {
		t.Errorf("min-fill = 0.05 does not allow it: %+v", ps)
	}
}

// A page whose content sits in its own anchored frames is not sparse
// (finding 094 §1: a planner's frame pages said 0% full); a frame with
// little in it, unpainted, counts only its text.
func TestSparsePageFrames(t *testing.T) {
	frame := func(h, extra string) string {
		return "[[layout.frames]]\nname = \"P2\"\nanchor = \"page\"\npage = 2\nx = \"20pt\"\ny = \"68pt\"\nw = \"248pt\"\nh = \"" + h + "\"\n" + extra
	}
	src := func(fr, body string) string {
		return "+++\n[layout.page]\npaper = \"288pt×288pt\"\nmargins = \"20pt\"\n" + fr + "+++\n" + lorem + "\n\n::: {frame=P2}\n" + body + "\n:::\n\n{.PageBreak}\nTwo.\n\n{.PageBreak}\nEnd.\n"
	}
	sparseOn2 := func(ps []check.Problem) bool {
		for _, p := range ps {
			if p.Code == CodeSparsePage && p.Page == 2 {
				return true
			}
		}
		return false
	}
	if ps := run(t, src(frame("200pt", ""), lorem+"\n\n"+lorem+"\n\n"+lorem+"\n\n"+lorem), nil, layoutProfile); sparseOn2(ps) {
		t.Errorf("a page full of its frame's text said sparse: %+v", ps)
	}
	if ps := run(t, src(frame("200pt", "background = \"#eeeeee\"\n"), "Short."), nil, layoutProfile); sparseOn2(ps) {
		t.Errorf("a painted full-page frame said sparse: %+v", ps)
	}
	if ps := run(t, src(frame("200pt", ""), "Short."), nil, layoutProfile); !sparseOn2(ps) {
		t.Errorf("an unpainted frame with one line made its page full: %+v", ps)
	}
	// a frame on every page is furniture: its first page is not full by it
	if ps := run(t, src(frame("200pt", "background = \"#eeeeee\"\npages = \"all\"\nwrap = \"through\"\n"), "Short."), nil, layoutProfile); !sparseOn2(ps) {
		t.Errorf("a frame on every page made a page full: %+v", ps)
	}
	// a frame holding frames counts whole
	inner := "[[layout.frames]]\nname = \"In\"\nanchor = \"paragraph\"\nw = \"100pt\"\nh = \"150pt\"\nbackground = \"#cccccc\"\n"
	if ps := run(t, src(frame("200pt", "")+inner, "::: {frame=In}\nIn.\n:::\n"), nil, layoutProfile); sparseOn2(ps) {
		t.Errorf("a frame of frames said sparse: %+v", ps)
	}
}

// A cell's word wider than its column (a declared width) is said once a
// column, with its pages; every check says it, no profile needed.
func TestCellOverflow(t *testing.T) {
	ps := run(t, "{columns=\"1cm 5cm\"}\n| Supercalifragilistic | b |\n|---|---|\n| Expialidocious | y |\n", nil, check.Settings{})
	p := has(ps, CodeCellOverflow)
	if p == nil || p.Page != 1 || !strings.Contains(p.Message, "Supercalifragilistic") || !strings.Contains(p.Message, "2 cells") {
		t.Errorf("no cell_overflow: %+v", ps)
	}
}

// An SVG whose labels overlap or run past its edges is said once, with
// its page and the pages it is on again.
func TestSVGLabels(t *testing.T) {
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 100" width="200" height="100">
<text x="10" y="30" font-size="14">Azambuja</text><text x="40" y="34" font-size="14">Castanheira</text>
<text x="150" y="80" font-size="14">Setúbal Sul</text></svg>`)
	src := "![Map](map.svg)\n\n{.PageBreak}\n![Map again](map.svg)\n"
	ps := run(t, src, map[string][]byte{"map.svg": svg}, check.Settings{})
	p := has(ps, CodeSVGLabels)
	if p == nil || p.Page != 1 || p.Box == nil || !strings.Contains(p.Message, `"Azambuja" overlaps "Castanheira"`) ||
		!strings.Contains(p.Message, `"Setúbal Sul" runs past the picture's right edge`) || !strings.Contains(p.Message, "also on pages 2") {
		t.Errorf("no svg_labels: %+v", ps)
	}
	n := 0
	for _, q := range ps {
		if q.Code == CodeSVGLabels {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d svg_labels, want 1", n)
	}
}

// A picture asked wider than the text is set to its width and said.
func TestPictureShrunk(t *testing.T) {
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 10" width="20" height="10"><rect width="20" height="10"/></svg>`)
	ps := run(t, "![Wide](w.svg){width=30cm}\n", map[string][]byte{"w.svg": svg}, check.Settings{})
	if p := has(ps, CodePictureShrunk); p == nil || p.Page != 1 || !strings.Contains(p.Message, "set") {
		t.Errorf("no picture_shrunk: %+v", ps)
	}
}

// A picture in a line wider than its column runs past it (text_outside,
// with page and box); a word too long for its line is broken across
// lines and said (word_broken).
func TestTextOutside(t *testing.T) {
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="300" height="20" viewBox="0 0 300 20"><rect width="300" height="20"/></svg>`)
	ps := run(t, `+++
[layout.page]
paper = "200pt×300pt"
margins = "36pt"
+++
Text ![bar](wide.svg) more text.

See https://example.org/a/very/long/address/without/any/place/to/break/it for more.
`, map[string][]byte{"wide.svg": svg}, check.Settings{})
	p := has(ps, CodeTextOutside)
	if p == nil || p.Page != 1 || p.Box == nil || p.Box.X+p.Box.W > 165 || !strings.Contains(p.Message, "past its column") {
		t.Errorf("no text_outside: %+v", ps)
	}
	if p := has(ps, CodeWordBroken); p == nil || p.Page != 1 || !strings.Contains(p.Message, `"https://example.org/`) {
		t.Errorf("no word_broken: %+v", ps)
	}
}

// A heading before a break the document asks (a PageBreak, a style's
// page-break-before) is not stranded by layout: nothing is said.
func TestForcedBreakNotStranded(t *testing.T) {
	ps := run(t, `+++
[layout.page]
paper = "288pt×288pt"
[styles.paragraph.Chapter]
based-on = "Heading1"
page-break-before = true
+++
# Part One

{.PageBreak}
Text of part one.

## A heading

{.Chapter}
Next chapter

Text.
`, nil, layoutProfile)
	if p := has(ps, CodeHeadingAtFoot); p != nil {
		t.Errorf("said: %+v", p)
	}
}

// A one-letter heading at the foot of a right column, kept with what
// follows it onto the next page, is measured in the column it lands
// in: no text_outside, no word_broken (handover 116: a dictionary's
// letter headings and its generated «Referências» warned as running
// tens of points past a column they visibly fit, the heading's left
// taken from the column before the keep moved it).
func TestKeptHeadingNextPageFits(t *testing.T) {
	src := "+++\n[meta]\nlang = \"pt\"\n[layout.page]\npaper = \"400pt×300pt\"\nmargins = \"36pt\"\ncolumns = 2\ncolumn-gap = \"20pt\"\n" +
		"[styles.paragraph.Heading1]\nsize = 28\nbold = true\nkeep-with-next = true\n+++\n" +
		strings.Repeat("Filler text here.\n\n", 19) +
		"# F\n\nEntry text following the heading with enough words to need its orphans kept with it on the page.\n"
	ps := run(t, src, nil, check.Settings{})
	if p := has(ps, CodeTextOutside); p != nil {
		t.Errorf("text_outside: %+v", p)
	}
	if p := has(ps, CodeWordBroken); p != nil {
		t.Errorf("word_broken: %+v", p)
	}
}
