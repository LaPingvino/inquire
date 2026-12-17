package spec

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/render"
	"github.com/LaPingvino/inquire/units"
)

// book is a small book: two chapters, a figure, a classed paragraph.
const book = `# First chapter

Words to open the first chapter with, plainly and at some length so the page has something on it.

{.warning .reviewed}
Careful: this paragraph carries two classes and a style of its own.

{#fig}
![A map of the town](map.png)

## A section

The section's own words, under the second level of heading, with a [link back](#fig) for the reference test.

{.PageBreak}
# Second chapter

The last chapter's words close the book, again at some length so the final page is not bare.
`

func bookDoc(t *testing.T) (Doc, *bundle.Bundle) {
	t.Helper()
	b, err := bundle.Parse(book)
	if err != nil {
		t.Fatal(err)
	}
	res, err := render.PDF(b, &bytes.Buffer{}, render.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return Doc{Res: res, Margins: units.Box{72, 72, 72, 72}, Blocks: b.Doc.Blocks, TOC: render.TOCPages(b)}, b
}

func run(t *testing.T, d Doc, src string) []Outcome {
	t.Helper()
	sp, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	return Run(d, sp)
}

func mustPass(t *testing.T, os []Outcome) {
	t.Helper()
	if f := failed(os); f != "" {
		t.Errorf("failures:\n%s", f)
	}
}

func mustFail(t *testing.T, os []Outcome, namePart string) {
	t.Helper()
	for _, o := range os {
		if !o.OK && strings.Contains(o.Name, namePart) {
			return
		}
	}
	t.Errorf("no failed outcome naming %q in %v", namePart, os)
}

func TestWordsAndCounts(t *testing.T) {
	d, _ := bookDoc(t)
	mustPass(t, run(t, d, `words = "10-500"`))
	mustFail(t, run(t, d, `words = "9000-"`), "words")
	// counts by kind, class, style, compound, group, descendant
	mustPass(t, run(t, d, "[[count]]\nmatch = \"heading\"\ncount = \"3\""))
	mustPass(t, run(t, d, "[[count]]\nmatch = \"picture\"\ncount = \"1\""))
	mustPass(t, run(t, d, "[[count]]\nmatch = \".reviewed\"\ncount = \"1\""))
	mustPass(t, run(t, d, "[[count]]\nmatch = \"para.reviewed\"\ncount = \"1\""))
	mustPass(t, run(t, d, "[[count]]\nmatch = \"table, picture\"\ncount = \"1\""))
	mustFail(t, run(t, d, "[[count]]\nmatch = \"table\"\ncount = \"1\""), "count")
	// scoped counts and words: the second chapter only
	mustPass(t, run(t, d, "[[count]]\nmatch = \"heading\"\ncount = \"1\"\nin = \"\\\"Second chapter\\\"\""))
	mustPass(t, run(t, d, "words = \"5-60\"\nin = \"\\\"Second chapter\\\"\""))
	mustFail(t, run(t, d, "words = \"500-\"\nin = \"\\\"Second chapter\\\"\""), "words")
	// an unresolvable scope is a failure, not a pass
	mustFail(t, run(t, d, "words = \"1-\"\nin = \"#nope\""), "words")
}

func TestPlaceAndTogether(t *testing.T) {
	d, _ := bookDoc(t)
	mustPass(t, run(t, d, "[[place]]\nmatch = \"\\\"First chapter\\\"\"\npage = 1"))
	mustFail(t, run(t, d, "[[place]]\nmatch = \"\\\"Second chapter\\\"\"\npage = 1\n"), "place")
	mustPass(t, run(t, d, "[[place]]\nmatch = \"\\\"First chapter\\\"\"\nstarts-page = true"))
	mustPass(t, run(t, d, "[[place]]\nmatch = \"\\\"First chapter\\\"\"\nside = \"recto\""))
	mustPass(t, run(t, d, "[[together]]\na = \"#fig\"\nb = \"\\\"First chapter\\\"\""))
	mustFail(t, run(t, d, "[[together]]\na = \"#fig\"\nb = \"\\\"Second chapter\\\"\"\nwithin = 0"), "together")
}

func TestFillTypeSize(t *testing.T) {
	d, _ := bookDoc(t)
	mustPass(t, run(t, d, "page-size = \"a4\""))
	mustFail(t, run(t, d, "page-size = \"a5\""), "page size")
	mustPass(t, run(t, d, "min-type = 1"))
	mustFail(t, run(t, d, "min-type = 99"), "no type under")
	mustPass(t, run(t, d, "min-fill = 0.001\nlast-page-fill = 0.001"))
	mustFail(t, run(t, d, "min-fill = 0.999"), "filled")
	mustFail(t, run(t, d, "last-page-fill = 0.999"), "filled")
	mustPass(t, run(t, d, "toc = true"))
	mustPass(t, run(t, d, "page-numbers = true"))
	mustPass(t, run(t, d, "headings = true"))
	mustPass(t, run(t, d, "duplicates = true"))
	mustPass(t, run(t, d, "leftovers = true"))
}

func TestTOCFailure(t *testing.T) {
	d, b := bookDoc(t)
	id := ""
	for _, blk := range b.Doc.Blocks {
		if blk.ID() != "" {
			id = blk.ID()
			break
		}
	}
	d.TOC = map[string]string{id: "99"}
	os := run(t, d, "toc = true")
	mustFail(t, os, "table of contents")
}

func TestAnchors(t *testing.T) {
	d, _ := bookDoc(t)
	mustPass(t, run(t, d, "[[anchor]]\nmatch = \"\\\"First chapter\\\"\"\nbefore = \"\\\"Second chapter\\\"\""))
	mustFail(t, run(t, d, "[[anchor]]\nmatch = \"\\\"Second chapter\\\"\"\nbefore = \"\\\"First chapter\\\"\""), "order")
	mustPass(t, run(t, d, "[[anchor]]\nmatch = \"\\\"First chapter\\\"\"\nsection-words = \"10-500\""))
	mustFail(t, run(t, d, "[[anchor]]\nmatch = \"\\\"First chapter\\\"\"\nsection-words = \"9000-\""), "section-words")
	mustPass(t, run(t, d, "[[anchor]]\nmatch = \"\\\"First chapter\\\"\"\nposition = \"first\""))
	mustPass(t, run(t, d, "[[anchor]]\nmatch = \"#fig\"\nreferenced = true"))
	mustPass(t, run(t, d, "[[anchor]]\nmatch = \"\\\"Second chapter\\\"\"\nreferenced = false"))
	mustPass(t, run(t, d, "[[anchor]]\nmatch = \"\\\"First chapter\\\"\"\ntext = \"First chapter\""))
	mustFail(t, run(t, d, "[[anchor]]\nmatch = \"\\\"First chapter\\\"\"\ntext = \"Wrong\""), "text")
	mustPass(t, run(t, d, "[[anchor]]\nmatch = \"\\\"A section\\\"\"\nin-toc = true"))
	mustPass(t, run(t, d, "[[anchor]]\nmatch = \"\\\"First chapter\\\"\"\nwith = \"picture\""))
	mustPass(t, run(t, d, "[[anchor]]\nmatch = \"\\\"Second chapter\\\"\"\nnear = \"\\\"A section\\\"\"\nwords = 500"))
	mustFail(t, run(t, d, "[[anchor]]\nmatch = \"\\\"Second chapter\\\"\"\nnear = \"\\\"First chapter\\\"\"\nwords = 2"), "near")
}

func TestClassRules(t *testing.T) {
	d, _ := bookDoc(t)
	mustPass(t, run(t, d, "[[class]]\nhas = \"warning\"\nalso = \"reviewed\""))
	mustFail(t, run(t, d, "[[class]]\nhas = \"reviewed\"\nalso = \"missing\""), "class")
}

func TestHeadingsDuplicatesLeftovers(t *testing.T) {
	skip, err := bundle.Parse("# Top\n\n### Skipped\n")
	if err != nil {
		t.Fatal(err)
	}
	res, err := render.PDF(skip, &bytes.Buffer{}, render.Options{})
	if err != nil {
		t.Fatal(err)
	}
	d := Doc{Res: res, Blocks: skip.Doc.Blocks, Margins: units.Box{72, 72, 72, 72}}
	mustFail(t, run(t, d, "headings = true"), "heading structure")

	dup, err := bundle.Parse("# Top\n\nA paragraph that is long enough to count for the duplicate test, word for word.\n\nA paragraph that is long enough to count for the duplicate test, word for word.\n\nTODO: fix this.\n")
	if err != nil {
		t.Fatal(err)
	}
	res, err = render.PDF(dup, &bytes.Buffer{}, render.Options{})
	if err != nil {
		t.Fatal(err)
	}
	d = Doc{Res: res, Blocks: dup.Doc.Blocks, Margins: units.Box{72, 72, 72, 72}}
	mustFail(t, run(t, d, "duplicates = true"), "duplicate")
	mustFail(t, run(t, d, "leftovers = true"), "leftovers")
}

func TestPageNumbersFabricated(t *testing.T) {
	res := &render.Result{}
	pg := canvas.DrawnPage{Width: 595, Height: 842}
	pg.Marks = append(pg.Marks, canvas.Text{Text: "page {{page}}"})
	res.Drawing.Pages = append(res.Drawing.Pages, pg)
	d := Doc{Res: res}
	os := pageNumbersOutcome(d)
	if os.OK {
		t.Error("an unfilled {{page}} passed")
	}
	os = leftoversOutcome(d)
	if os.OK {
		t.Error("an unfilled {{…}} passed the leftover scan")
	}
}

func TestStrandedAndTableHeaders(t *testing.T) {
	two, three := 2, 3
	res := &render.Result{Lines: []render.Line{
		{Kind: "line", Block: 1, Page: 1, Line: 1, Lines: 3, Text: "one"},
		{Kind: "line", Block: 1, Page: 1, Line: 2, Lines: 3, Text: "two"},
		{Kind: "line", Block: 1, Page: 2, Line: 3, Lines: 3, Text: "three"},
	}}
	if o := strandedOutcome(res, &two, nil); o.OK {
		t.Error("one line over the break passed widows = 2")
	}
	if o := strandedOutcome(res, nil, &three); o.OK {
		t.Error("two lines under the break passed orphans = 3")
	}
	one := 1
	if o := strandedOutcome(res, &one, &two); !o.OK {
		t.Errorf("1 over and 2 under should pass: %s", o.Detail)
	}
	rows := &render.Result{Lines: []render.Line{
		{Kind: "row", Block: 7, Page: 1, Header: true},
		{Kind: "row", Block: 7, Page: 1},
		{Kind: "row", Block: 7, Page: 2},
	}}
	if o := tableHeadersOutcome(rows); o.OK {
		t.Error("a split table without a repeated header passed")
	}
	rows.Lines[2].Repeat = true
	rows.Lines[2].Header = true
	if o := tableHeadersOutcome(rows); !o.OK {
		t.Errorf("a repeated header should pass: %s", o.Detail)
	}
}

func TestMinDPI(t *testing.T) {
	d := Doc{PicDPI: map[string]float64{"fig": 72}}
	if o := minDPIOutcome(d, Spec{MinDPI: 300}); o.OK {
		t.Error("72 dpi passed a 300 floor")
	}
	if o := minDPIOutcome(d, Spec{MinDPI: 72}); !o.OK {
		t.Error("72 dpi failed a 72 floor")
	}
}

func TestParseValidatesAssertions(t *testing.T) {
	for _, bad := range []string{
		"words = \"lots\"",
		"min-fill = 1.5",
		"page-size = \"envelope\"",
		"in = \"#\"",
		"[[count]]\nmatch = \"para > p\"\ncount = \"1\"",
		"[[place]]\nmatch = \"para\"\nside = \"top\"",
		"[[anchor]]\nmatch = \"para\"\nnear = \"#x\"",
		"[[class]]\nhas = \"a\"",
		"[[class]]\nhas = \"a\"\nalso = \"b\"\nstyle = \"c\"",
	} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) passed, want an error", bad)
		}
	}
}
