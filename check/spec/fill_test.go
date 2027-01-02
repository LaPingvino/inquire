package spec

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/render"
)

// magazineDoc is a magazine in miniature, laid out by hand so every
// fill is exact: a sparse cover, two features opening on the Opener
// master, body pages held to 95%, and each feature ending on a
// sparse page of its own.
func magazineDoc() Doc {
	h := func(id, text string) *model.Block {
		return &model.Block{Kind: model.Heading, Level: 1,
			Attr:    model.Attr{ID: id},
			Inlines: []model.Inline{{Kind: model.Text, Text: text}}}
	}
	p := func(id string, classes ...string) *model.Block {
		return &model.Block{Kind: model.Para,
			Attr:    model.Attr{ID: id, Classes: classes},
			Inlines: []model.Inline{{Kind: model.Text, Text: "words"}}}
	}
	blocks := []*model.Block{h("one", "First Feature"), p("one-body"), p("plate", "plate"),
		h("two", "Second Feature"), p("two-body")}
	lines := []render.Line{
		{Kind: "line", ID: "one", Page: 2},
		{Kind: "line", ID: "one-body", Page: 2},
		{Kind: "line", ID: "one-body", Page: 3},
		{Kind: "line", ID: "one-body", Page: 4},
		{Kind: "line", ID: "plate", Page: 4},
		{Kind: "line", ID: "two", Page: 5},
		{Kind: "line", ID: "two-body", Page: 5},
		{Kind: "line", ID: "two-body", Page: 6},
		{Kind: "line", ID: "two-body", Page: 7},
	}
	pg := func(n int, master string, fill float64) render.Page {
		page := render.Page{N: n, Master: master, Used: fill * 100, Free: (1 - fill) * 100}
		if master == "Opener" {
			// a head frame 40% full over two full columns: 80% in
			// its frames together, though the page reads 85%
			page.Frames = []render.FrameFill{
				{Name: "top", Covered: 40, Area: 100},
				{Name: "col1", Covered: 100, Area: 100},
				{Name: "col2", Covered: 100, Area: 100},
			}
		} else {
			page.Frames = []render.FrameFill{{Name: "body", Covered: fill * 100, Area: 100}}
		}
		return page
	}
	res := &render.Result{
		Pages: []render.Page{
			pg(1, "Cover", 0.10), pg(2, "Opener", 0.85), pg(3, "Body", 0.96),
			pg(4, "Body", 0.60), pg(5, "Opener", 0.85), pg(6, "Body", 0.97),
			pg(7, "Body", 0.55),
		},
		Lines: lines,
	}
	return Doc{Res: res, Blocks: blocks}
}

const magazineSpec = `
min-fill = 0.95
[[fill]]
master = "Cover"
exempt = true
[[fill]]
master = "Opener"
min-fill = 0.8
[[fill]]
page = "section-last"
exempt = true
`

// The magazine's own spec: 95% body, cover and section ends exempt,
// openers at 80%. Removing any rule fails it, naming the page, its
// fill, the threshold and the rule that set it.
func TestFillStylesMagazine(t *testing.T) {
	d := magazineDoc()
	mustPass(t, run(t, d, magazineSpec))
	// no section-end exemption: page 4 (60%) fails under min-fill
	os := run(t, d, strings.Replace(magazineSpec, `page = "section-last"`, `page = 7`, 1))
	mustFail(t, os, "style asks")
	for _, o := range os {
		if !o.OK && !strings.Contains(o.Detail, "page 4 is 60% filled, under 95% (min-fill 95%)") {
			t.Errorf("failure does not name page/fill/threshold/rule: %q", o.Detail)
		}
	}
	// no cover exemption: page 1 fails
	mustFail(t, run(t, d, strings.Replace(magazineSpec, `master = "Cover"`, `master = "Body"`, 1)), "style asks")
	// openers held to the body's 95%: page 2 fails, by its master rule
	os = run(t, d, strings.Replace(magazineSpec, "min-fill = 0.8", "min-fill = 0.95", 1))
	for _, o := range os {
		if !o.OK && !strings.Contains(o.Detail, "page 2 is 85% filled, under 95% (master Opener min-fill 95%)") {
			t.Errorf("opener failure does not name its master rule: %q", o.Detail)
		}
	}
}

// The cascade: page over section/match over master over the
// document's min-fill; later wins within a tier.
func TestFillStylesCascade(t *testing.T) {
	d := magazineDoc()
	// a section rule lowers the second feature; its opener and end
	// keep their master/page rules, page 6 is held to 50% and passes
	mustPass(t, run(t, d, magazineSpec+`
[[fill]]
in = "#two"
min-fill = 0.5
`))
	// match: the plate's page exempt by the block standing on it,
	// instead of by being a section end (page 7 then fails)
	os := run(t, d, strings.Replace(magazineSpec, `page = "section-last"`, `match = ".plate"`, 1))
	mustFail(t, os, "style asks")
	for _, o := range os {
		if !o.OK && strings.Contains(o.Detail, "page 4") {
			t.Errorf("plate page 4 should be exempt by match: %q", o.Detail)
		}
	}
	// page beats master: page 2 exempt outright, page 5 still opener-held
	mustPass(t, run(t, d, strings.Replace(magazineSpec, "min-fill = 0.8", "min-fill = 0.95", 1)+`
[[fill]]
page = 2
exempt = true
[[fill]]
page = "section-first"
min-fill = 0.8
`))
	// later wins within a tier
	mustPass(t, run(t, d, magazineSpec+`
[[fill]]
master = "Opener"
min-fill = 0.99
[[fill]]
master = "Opener"
min-fill = 0.8
`))
	// an explicit per-page threshold last of all
	mustPass(t, run(t, d, `
min-fill = 0.95
[[fill]]
master = "Cover"
exempt = true
[[fill]]
master = "Opener"
min-fill = 0.8
[[fill]]
page = "4"
min-fill = 0.5
[[fill]]
page = "last"
exempt = true
`))
}

// A rule reaching no page fails, and a blank-on-purpose page is
// exempt whatever the rules say.
func TestFillStylesNoSilentPass(t *testing.T) {
	d := magazineDoc()
	for _, spec := range []string{
		"[[fill]]\nmaster = \"Covr\"\nexempt = true\n",
		"[[fill]]\nmatch = \".missing\"\nexempt = true\n",
		"[[fill]]\nin = \"#missing\"\nmin-fill = 0.5\n",
		"[[fill]]\npage = 99\nexempt = true\n",
	} {
		mustFail(t, run(t, d, "min-fill = 0.5\n"+spec), "style asks")
	}
	d.Res.Blank = []int{1, 4, 7}
	mustPass(t, run(t, d, `
min-fill = 0.95
[[fill]]
master = "Opener"
min-fill = 0.8
`))
}

func TestFillStylesParse(t *testing.T) {
	for _, spec := range []string{
		"[[fill]]\nexempt = true\n",                                     // governs nothing
		"[[fill]]\nmaster = \"Cover\"\npage = 1\nexempt = true\n",       // governs two ways
		"[[fill]]\nmaster = \"Cover\"\n",                                // asks nothing
		"[[fill]]\nmaster = \"Cover\"\nmin-fill = 0.5\nexempt = true\n", // asks both
		"[[fill]]\nmaster = \"Cover\"\nmin-fill = 1.5\n",
		"[[fill]]\npage = \"middle\"\nexempt = true\n",
		"[[fill]]\nmatch = \"..\"\nexempt = true\n",
	} {
		if _, err := Parse(spec); err == nil {
			t.Errorf("Parse(%q) passed, want an error", spec)
		}
	}
}

// Scope is its own dimension: the same threshold measured in the
// page, in its frames together, or in one named frame.
func TestFillScope(t *testing.T) {
	d := magazineDoc()
	// openers: 85% of the page, 80% in their frames, 40% in the head
	mustPass(t, run(t, d, strings.Replace(magazineSpec,
		"master = \"Opener\"\nmin-fill = 0.8",
		"master = \"Opener\"\nmin-fill = 0.8\nscope = \"frames\"", 1)))
	os := run(t, d, strings.Replace(magazineSpec,
		"master = \"Opener\"\nmin-fill = 0.8",
		"master = \"Opener\"\nmin-fill = 0.8\nscope = \"frame:top\"", 1))
	mustFail(t, os, "style asks")
	for _, o := range os {
		if !o.OK && !strings.Contains(o.Detail, "page 2 is 40% filled in frame top, under 80% (master Opener min-fill 80% in frame top)") {
			t.Errorf("frame-scope failure does not name frame/fill/threshold/rule: %q", o.Detail)
		}
	}
	// the spec's min-fill-scope governs the document fill and rules
	// without their own scope; a rule's scope wins over it
	mustPass(t, run(t, d, "min-fill-scope = \"frames\"\n"+magazineSpec))
	mustFail(t, run(t, d, "min-fill-scope = \"frame:top\"\n"+magazineSpec), "style asks")
	// a governed page without the named frame fails, named
	os = run(t, d, magazineSpec+`
[[fill]]
page = 3
min-fill = 0.5
scope = "frame:top"
`)
	mustFail(t, os, "style asks")
	for _, o := range os {
		if !o.OK && !strings.Contains(o.Detail, "page 3 has no frame top to measure") {
			t.Errorf("missing-frame failure not named: %q", o.Detail)
		}
	}
	for _, spec := range []string{
		"min-fill-scope = \"margin\"\n",
		"[[fill]]\nmaster = \"Cover\"\nexempt = true\nscope = \"frames\"\n",
		"[[fill]]\nmaster = \"Cover\"\nmin-fill = 0.5\nscope = \"frame:\"\n",
	} {
		if _, err := Parse(spec); err == nil {
			t.Errorf("Parse(%q) passed, want an error", spec)
		}
	}
}

// End to end on a rendered magazine: master names flow from the
// layout into the fill rules.
func TestFillStylesRendered(t *testing.T) {
	src := `+++
[layout.page]
paper = "a5"
page-numbers = false
[layout.master.Cover]
frames = [{ name = "body", x = "40pt", y = "40pt", w = "340pt", h = "500pt", flow = "main" }]
[layout.master.Body]
frames = [{ name = "body", x = "40pt", y = "40pt", w = "340pt", h = "500pt", flow = "main" }]
[[layout.sequence]]
master = "Cover"
pages = 1
[[layout.sequence]]
master = "Body"
+++
{.Cover}
A sparse cover.

{.PageBreak}
# Feature

` + strings.Repeat("Body words to fill the page with, plainly and at length. ", 60) + `

Short tail.
`
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	res, err := render.PDF(b, &bytes.Buffer{}, render.Options{Resident: true})
	if err != nil {
		t.Fatal(err)
	}
	d := Doc{Res: res, Blocks: b.Doc.Blocks}
	for _, pg := range res.Pages {
		t.Logf("page %d master %q fill %.0f%%", pg.N, pg.Master, fillOf(pg)*100)
	}
	// the cover exempt by master, the feature's end by section-last
	mustPass(t, run(t, d, `
min-fill = 0.5
[[fill]]
master = "Cover"
exempt = true
[[fill]]
page = "section-last"
exempt = true
`))
	// without the cover rule the sparse cover fails, named
	os := run(t, d, "min-fill = 0.5\n[[fill]]\npage = \"section-last\"\nexempt = true\n")
	mustFail(t, os, "style asks")
	// measured in its frames, and in the named body frame: the
	// section's end stays exempt over the master rule
	mustPass(t, run(t, d, `
min-fill = 0.5
min-fill-scope = "frames"
[[fill]]
master = "Cover"
exempt = true
[[fill]]
master = "Body"
min-fill = 0.95
scope = "frame:body"
[[fill]]
page = "section-last"
exempt = true
`))
}
