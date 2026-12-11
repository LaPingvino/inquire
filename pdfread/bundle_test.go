package pdfread

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/render"
)

// pdfOf is a document in Djot printed by InQuire (a tagged PDF).
func pdfOf(t *testing.T, src string) []byte {
	t.Helper()
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if _, err := render.PDF(b, &buf, render.Options{Final: true}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// readBack is a PDF read as Djot.
func readBack(t *testing.T, pdf []byte, opts Options) string {
	t.Helper()
	b, err := ReadBundle(bytes.NewReader(pdf), int64(len(pdf)), opts)
	if err != nil {
		t.Fatal(err)
	}
	return djot.Write(b.Doc.Blocks)
}

const structured = `+++
title = "A tagged test"
+++
# The first chapter

A paragraph with *bold*, _italic_, a [link](https://example.org/) and
H~2~O and E = mc^2^, then a note.[^n]

- one
- two

3. three
4. four

| Name | Count |
|------|-------|
| a    | 1     |
| b    | 2     |

> A quotation.

` + "```" + `
func main() {
    print("hi")
}
` + "```" + `

## A section

Its own paragraph.

[^n]: The note's text.
`

func TestTaggedRoundTrip(t *testing.T) {
	got := readBack(t, pdfOf(t, structured), Options{})
	for _, want := range []string{
		"# The first chapter\n",
		"*bold*", "_italic_", "[link](https://example.org/)",
		"H~2~O", "mc^2^", "a note.[^1]",
		"- one\n- two\n",
		"3. three\n4. four\n",
		"| Name | Count |", "| b | 2 |",
		"> A quotation.",
		"func main() {\n    print(\"hi\")\n}",
		"## A section\n",
		"[^1]: The note's text.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "\n1\n") {
		t.Errorf("the page number is read as text:\n%s", got)
	}
}

// The same PDF read as though it had no structure: the structure
// guessed from how it looks.
func TestUntaggedGuess(t *testing.T) {
	got := readBack(t, pdfOf(t, structured), Options{Untagged: true})
	for _, want := range []string{"# The first chapter", "A section", "- one", "Its own paragraph."} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
}

func TestUntaggedColumns(t *testing.T) {
	var src strings.Builder
	src.WriteString("+++\n[layout.page]\ncolumns = 2\ncolumn-gap = \"1cm\"\n+++\n")
	for i := range 40 {
		src.WriteString("Paragraph number " + string(rune('A'+i%26)) + string(rune('a'+i/26)) +
			" runs on for a while so that it fills a few lines of its column.\n\n")
	}
	got := readBack(t, pdfOf(t, src.String()), Options{Untagged: true})
	last := -1
	for i := range 40 {
		name := "Paragraph number " + string(rune('A'+i%26)) + string(rune('a'+i/26))
		at := strings.Index(got, name)
		if at < 0 {
			t.Fatalf("%s missing in\n%s", name, got)
		}
		if at < last {
			t.Fatalf("%s out of order in\n%s", name, got)
		}
		last = at
	}
}

func TestLayoutGeometry(t *testing.T) {
	pdf := pdfOf(t, "# Big title\n\nSome *bold* body text.\n")
	lay, err := ReadLayout(bytes.NewReader(pdf), int64(len(pdf)), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if lay.Root == nil || len(lay.Pages) != 1 {
		t.Fatalf("root %v, %d pages", lay.Root, len(lay.Pages))
	}
	p := lay.Pages[0]
	if p.Width < 8 || p.Height < 11 {
		t.Errorf("page %.2f × %.2f", p.Width, p.Height)
	}
	var title, body *Line
	for i, l := range p.Lines {
		switch {
		case l.Text() == "Big title":
			title = &p.Lines[i]
		case strings.HasPrefix(l.Text(), "Some bold"):
			body = &p.Lines[i]
		}
	}
	if title == nil || body == nil {
		t.Fatalf("lines %v", p.Lines)
	}
	if title.Elem == nil || title.Elem.Type != "H1" || body.Elem == nil || body.Elem.Type != "P" {
		t.Errorf("tags %v %v", title.Elem, body.Elem)
	}
	tb, bb := title.Box(), body.Box()
	if !(tb.Bottom < bb.Top && tb.Left < tb.Right && bb.Left < bb.Right) {
		t.Errorf("boxes %+v %+v", tb, bb)
	}
	if title.Runs[0].Size <= body.Runs[0].Size {
		t.Errorf("sizes %v %v", title.Runs[0].Size, body.Runs[0].Size)
	}
	bold := false
	for _, r := range body.Runs {
		for _, sp := range r.Spans {
			if strings.Contains(sp.Text, "bold") {
				bold = sp.Bold && sp.Font != ""
			}
		}
	}
	if !bold {
		t.Errorf("no bold span in %+v", body.Runs)
	}
}

// A picture on the web is not fetched: its stand-in reads back as the
// picture, named by its address (the Figure's associated URL).
func TestWebPictureStandIn(t *testing.T) {
	got := readBack(t, pdfOf(t, "Before ![a badge](https://example.org/badge.svg) after.\n"), Options{})
	if !strings.Contains(got, "![a badge](https://example.org/badge.svg)") || strings.Contains(got, "[a badge]\n") {
		t.Errorf("got\n%s", got)
	}
}

// A right-to-left paragraph with left-to-right words in it reads back in
// the order it is written, each word's marks with it.
func TestTaggedMixedDirection(t *testing.T) {
	got := readBack(t, pdfOf(t, "استخدمْ XeLaTeX أو LuaLaTeX لتشغيلِ Beamer العربيّ.\n"), Options{})
	if !strings.Contains(got, "استخدمْ XeLaTeX أو LuaLaTeX لتشغيلِ Beamer العربيّ.") {
		t.Errorf("got\n%s", got)
	}
}

// A link's text is what its annotation's rectangle covers: text the
// structure puts in the link elsewhere on the page is not linked.
func TestLinkCovers(t *testing.T) {
	areas := []Area{{Page: 2, Box: Box{Left: 4.2, Top: 1.1, Right: 5.5, Bottom: 1.4}}}
	l := Line{Page: 2, Y: 1.33}
	in := Span{X: 4.23, End: 5.49, Size: 16}
	if !covers(areas, l, in) {
		t.Error("the text under the rectangle is not linked")
	}
	if covers(areas, l, Span{X: 1, End: 3, Size: 16}) {
		t.Error("text beside the rectangle is linked")
	}
	if covers(areas, Line{Page: 2, Y: 3}, in) || covers(areas, Line{Page: 3, Y: 1.33}, in) {
		t.Error("text below the rectangle, or on another page, is linked")
	}
	if !covers(nil, l, Span{X: 1, End: 3}) {
		t.Error("a link without a rectangle links its text")
	}
}

// A frame tagged after its page's text (a banner over the columns)
// goes where it stands: before the blocks under it. One beside the text
// before it, or under it, stays.
func TestFrameInPlace(t *testing.T) {
	blk := func(s string) *model.Block {
		return &model.Block{Kind: model.Para, Inlines: []model.Inline{model.T(s)}}
	}
	prev, left, right, banner, low := blk("prev"), blk("left"), blk("right"), blk("banner"), blk("low")
	tg := &tagged{place: map[*model.Block]Area{
		prev:   {Page: 2, Box: Box{Left: 1, Top: 5, Right: 4, Bottom: 6}},
		left:   {Page: 3, Box: Box{Left: 0.8, Top: 1.6, Right: 4, Bottom: 9}},
		right:  {Page: 3, Box: Box{Left: 4.2, Top: 1.6, Right: 7.5, Bottom: 9}},
		banner: {Page: 3, Box: Box{Left: 0.8, Top: 1, Right: 3.6, Bottom: 1.3}},
		low:    {Page: 3, Box: Box{Left: 0.8, Top: 9.5, Right: 3.6, Bottom: 10}},
	}, frame: map[*model.Block]*Elem{banner: {Type: "Div"}, low: {Type: "Div"}}}
	got := tg.inPlace([]*model.Block{prev, left, right, banner, low})
	var names []string
	for _, b := range got {
		names = append(names, plain(b.Inlines))
	}
	if strings.Join(names, " ") != "prev banner left right low" {
		t.Errorf("got %v", names)
	}
}

// A heading a word processor set as two paragraphs is one.
func TestJoinHeadings(t *testing.T) {
	h := func(s string) *model.Block {
		return &model.Block{Kind: model.Heading, Level: 2, Inlines: []model.Inline{model.T(s)}}
	}
	got := joinHeadings([]*model.Block{h("A message on the day of peace,"), h("the 21st of September"), h("Next")})
	if len(got) != 2 || plain(got[0].Inlines) != "A message on the day of peace, the 21st of September" {
		t.Errorf("got %d: %q", len(got), plain(got[0].Inlines))
	}
}
