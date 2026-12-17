package spec

import (
	"bytes"
	"strconv"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/render"
	"github.com/LaPingvino/inquire/units"
)

func TestCrossrefsFabricated(t *testing.T) {
	stale := &render.Result{
		Refs:     []render.Ref{{Target: "later", Printed: "1"}},
		RefPages: map[string]string{"later": "2"},
	}
	if o := crossrefsOutcome(Doc{Res: stale}); o.OK {
		t.Error("a reference printing 1 for a block on 2 passed")
	}
	stale.Refs[0].Printed = "2"
	if o := crossrefsOutcome(Doc{Res: stale}); !o.OK {
		t.Errorf("a reference printing its block's page failed: %s", o.Detail)
	}
	stale.Refs[0].Target = "gone"
	if o := crossrefsOutcome(Doc{Res: stale}); o.OK {
		t.Error("a reference to no block passed")
	}
}

func TestCrossrefsReal(t *testing.T) {
	b, err := bundle.Parse("# Start\n\nSee the later chapter on page {{pageref:later}}.\n\n{.PageBreak}\n{#later}\n# Later\n\nThe later chapter's words.\n")
	if err != nil {
		t.Fatal(err)
	}
	res, err := render.PDF(b, &bytes.Buffer{}, render.Options{})
	if err != nil {
		t.Fatal(err)
	}
	d := Doc{Res: res, Blocks: b.Doc.Blocks, Margins: units.Box{72, 72, 72, 72}}
	mustPass(t, run(t, d, "crossrefs = true"))
	// the same document, its reference made stale by hand
	res.Refs[0].Printed = "1"
	mustFail(t, run(t, d, "crossrefs = true"), "cross-references")
}

func TestFootnotesFabricated(t *testing.T) {
	end := &render.Result{NotesPlaced: false}
	if o := footnotesOutcome(Doc{Res: end}); !o.OK {
		t.Errorf("endnotes failed the footnotes assertion instead of standing exempt: %s", o.Detail)
	}
	carried := &render.Result{NotesPlaced: true, Notes: []render.NotePage{{Label: "2", Call: 1, Page: 2}}}
	if o := footnotesOutcome(Doc{Res: carried}); o.OK {
		t.Error("a note set a page after its call passed")
	}
	carried.Notes[0].Page = 1
	if o := footnotesOutcome(Doc{Res: carried}); !o.OK {
		t.Errorf("a note on its call's page failed: %s", o.Detail)
	}
}

func TestFootnotesReal(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("lorem ipsum dolor sit amet ", 150))
	carried, err := bundle.Parse("A first paragraph with a note.[^1]\n\nA second paragraph with another.[^2]\n\n[^1]: " + long + "\n\n[^2]: Short.\n")
	if err != nil {
		t.Fatal(err)
	}
	res, err := render.PDF(carried, &bytes.Buffer{}, render.Options{})
	if err != nil {
		t.Fatal(err)
	}
	d := Doc{Res: res, Blocks: carried.Doc.Blocks, Margins: units.Box{72, 72, 72, 72}}
	mustFail(t, run(t, d, "footnotes = true"), "footnotes")

	plain, err := bundle.Parse("A paragraph with a note.[^1]\n\n[^1]: Short and on the page.\n")
	if err != nil {
		t.Fatal(err)
	}
	res, err = render.PDF(plain, &bytes.Buffer{}, render.Options{})
	if err != nil {
		t.Fatal(err)
	}
	d = Doc{Res: res, Blocks: plain.Doc.Blocks, Margins: units.Box{72, 72, 72, 72}}
	mustPass(t, run(t, d, "footnotes = true"))
}

func TestHyphensFabricated(t *testing.T) {
	res := &render.Result{Lines: []render.Line{
		{Kind: "line", Block: 1, Page: 1, Hyphen: true, Text: "one"},
		{Kind: "line", Block: 1, Page: 1, Hyphen: true, Text: "two"},
		{Kind: "line", Block: 1, Page: 1, Hyphen: true, Text: "three"},
		{Kind: "line", Block: 1, Page: 1, Text: "four"},
		{Kind: "line", Block: 2, Page: 1, Hyphen: true, Text: "a new block starts a new run"},
		{Kind: "line", Block: 2, Page: 1, Collected: true, Hyphen: true, Text: "a note's line is not the paragraph's"},
		{Kind: "line", Block: 2, Page: 1, Collected: true, Hyphen: true, Text: "nor this"},
	}}
	if o := hyphensOutcome(Doc{Res: res}, 2); o.OK {
		t.Error("three hyphenated lines in a row passed hyphens = 2")
	}
	if o := hyphensOutcome(Doc{Res: res}, 3); !o.OK {
		t.Errorf("three in a row failed hyphens = 3 (a new block's run, or a note's lines, counted on): %s", o.Detail)
	}
	if _, err := Parse("hyphens = -1"); err == nil {
		t.Error("hyphens = -1 parsed, want an error")
	}
}

// A narrow page with hyphenation on: the fixture must hyphenate at
// least twice in a row (else it proves nothing); the limit at the
// run passes, one under it fails.
func TestHyphensReal(t *testing.T) {
	src := `+++
[meta]
lang = "eo"
[layout.page]
paper = "288pt×432pt"
margins = "36pt"
page-numbers = false
[styles.paragraph.Body]
size = "11pt"
align = "justify"
hyphenation = true
+++
La komprenas signifon profetaĵoj malkaŝitaj versoj pasinteco religio
komprenas signifon profetaĵoj malkaŝitaj versoj pasinteco religio
komprenas signifon profetaĵoj malkaŝitaj versoj pasinteco religio
komprenas signifon profetaĵoj malkaŝitaj versoj pasinteco religio.
`
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	res, err := render.PDF(b, &bytes.Buffer{}, render.Options{})
	if err != nil {
		t.Fatal(err)
	}
	seq, best, block := 0, 0, -1
	for _, l := range res.Lines {
		if l.Kind != "line" || l.Collected {
			continue
		}
		if l.Block != block {
			block, seq = l.Block, 0
		}
		if l.Hyphen {
			seq++
			best = max(best, seq)
		} else {
			seq = 0
		}
	}
	if best < 2 {
		t.Fatalf("the fixture hyphenated %d lines in a row at most: it proves nothing", best)
	}
	d := Doc{Res: res, Blocks: b.Doc.Blocks, Margins: units.Box{36, 36, 36, 36}}
	mustPass(t, run(t, d, "hyphens = "+strconv.Itoa(best)))
	mustFail(t, run(t, d, "hyphens = "+strconv.Itoa(best-1)), "hyphenated")
}

func TestFontsFabricated(t *testing.T) {
	res := &render.Result{}
	pg := canvas.DrawnPage{Width: 595, Height: 842}
	pg.Marks = append(pg.Marks, canvas.Text{Text: "words", Font: "notosans"})
	res.Drawing.Pages = append(res.Drawing.Pages, pg)
	if o := fontsOutcome(Doc{Res: res}); o.OK {
		t.Error("a font with no file in the drawing passed as embedded")
	}
	res.Drawing.Fonts = map[string][]byte{"notosans": []byte("a font")}
	if o := fontsOutcome(Doc{Res: res}); !o.OK {
		t.Errorf("an embedded font failed: %s", o.Detail)
	}
	res.Warnings = []render.Warning{{Code: "font_substituted", Message: "font X is not on this computer"}}
	if o := fontsOutcome(Doc{Res: res}); o.OK {
		t.Error("a substituted font passed")
	}
}

func TestFontsReal(t *testing.T) {
	d, _ := bookDoc(t)
	mustPass(t, run(t, d, "fonts = true"))

	b, err := bundle.Parse("+++\n[styles.paragraph.Body]\nfont = \"No Such Family At All\"\n+++\nSome text to print.\n")
	if err != nil {
		t.Fatal(err)
	}
	res, err := render.PDF(b, &bytes.Buffer{}, render.Options{})
	if err != nil {
		t.Fatal(err)
	}
	d = Doc{Res: res, Blocks: b.Doc.Blocks, Margins: units.Box{72, 72, 72, 72}}
	mustFail(t, run(t, d, "fonts = true"), "fonts")
}
