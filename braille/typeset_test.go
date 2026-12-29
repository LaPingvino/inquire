package braille

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

func writeBundle(t *testing.T, b *bundle.Bundle, opt Options) string {
	t.Helper()
	var buf bytes.Buffer
	if err := Write(b, &buf, opt); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func para(s string) *model.Block {
	return &model.Block{Kind: model.Para, Inlines: []model.Inline{model.T(s)}}
}

func heading(level int, s string) *model.Block {
	return &model.Block{Kind: model.Heading, Level: level, Inlines: []model.Inline{model.T(s)}}
}

// Golden file: testdata/book.dj (Czech, title page, TOC, chapters,
// lists, footnote) -> testdata/book.brf, byte for byte. Regenerate by
// converting the fixture (inquire convert braille/testdata/book.dj
// braille/testdata/book.brf) and reading the diff before accepting it.
func TestGoldenBook(t *testing.T) {
	src, err := os.ReadFile("testdata/book.dj")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/book.brf")
	if err != nil {
		t.Fatal(err)
	}
	b, err := bundle.Parse(string(src))
	if err != nil {
		t.Fatal(err)
	}
	got := writeBundle(t, b, Options{})
	if got != string(want) {
		t.Errorf("golden mismatch:\n got %q\nwant %q", got, want)
	}
	if !strings.Contains(got, "\r\n") || strings.Count(got, "\f") < 3 {
		t.Errorf("expected CRLF + form feeds, got %q", got)
	}
}

func TestCellsAndLinesRespected(t *testing.T) {
	b := &bundle.Bundle{Meta: bundle.Meta{Title: "T", Lang: "en"}, Doc: &model.Doc{}}
	for i := 0; i < 6; i++ {
		b.Doc.Blocks = append(b.Doc.Blocks,
			heading(1, "Chapter heading here"),
			para(strings.Repeat("word ", 60)))
	}
	out := writeBundle(t, b, Options{Cells: 32, Lines: 10})
	for pi, page := range strings.Split(out, "\f") {
		lines := strings.Split(strings.TrimRight(page, "\r\n"), "\r\n")
		if len(lines) > 10 {
			t.Errorf("page %d has %d lines, want <= 10", pi, len(lines))
		}
		for _, l := range lines {
			if len(l) > 32 {
				t.Errorf("page %d line %q is %d cells, want <= 32", pi, l, len(l))
			}
		}
	}
}

// TOC page numbers must name the body page each heading lands on.
func TestTOCPageNumbersMatch(t *testing.T) {
	b := &bundle.Bundle{Meta: bundle.Meta{Lang: "en"}, Doc: &model.Doc{Blocks: []*model.Block{
		{Kind: model.Div, Attr: model.Attr{Classes: []string{"toc"}}},
	}}}
	for _, name := range []string{"Alpha", "Beta", "Gamma"} {
		b.Doc.Blocks = append(b.Doc.Blocks,
			heading(1, name),
			para(strings.Repeat("filler text here. ", 30)))
	}
	out := writeBundle(t, b, Options{Cells: 40, Lines: 12})
	pages := strings.Split(out, "\f")
	if len(pages) < 4 {
		t.Fatalf("want TOC + 3 chapter pages at least, got %d pages", len(pages))
	}
	toc := pages[0]
	for _, name := range []string{"ALPHA", "BETA", "GAMMA"} {
		bodyPage := -1
		for i := 1; i < len(pages); i++ {
			if strings.Contains(pages[i], name) {
				bodyPage = i // pages[1] is body page 1
				break
			}
		}
		if bodyPage < 0 {
			t.Fatalf("heading %s not found in body", name)
		}
		digit := string(rune('A' + bodyPage - 1))
		found := false
		for _, l := range strings.Split(toc, "\r\n") {
			if strings.Contains(l, name) && strings.HasSuffix(strings.TrimRight(l, " "), "#"+digit) {
				found = true
			}
		}
		if !found {
			t.Errorf("TOC entry for %s does not end with #%s (body page %d):\n%s",
				name, digit, bodyPage, toc)
		}
	}
}

func TestParagraphBlankLineOption(t *testing.T) {
	b := &bundle.Bundle{Meta: bundle.Meta{Lang: "en"}, Doc: &model.Doc{Blocks: []*model.Block{
		para("One."), para("Two."),
	}}}
	indented := writeBundle(t, b, Options{NoPageNumbers: true})
	if !strings.Contains(indented, "  ,ONE") {
		t.Errorf("default paragraph indent missing: %q", indented)
	}
	blank := writeBundle(t, b, Options{NoPageNumbers: true, ParagraphIndent: -1})
	if !strings.Contains(blank, ",ONE4\r\n\r\n,TWO") {
		t.Errorf("blank-line paragraphs wrong: %q", blank)
	}
}

// A lang= span is set in its own table: Czech háčky inside an English
// document keep their Czech cells.
func TestLangSpan(t *testing.T) {
	b := &bundle.Bundle{Meta: bundle.Meta{Lang: "en"}, Doc: &model.Doc{Blocks: []*model.Block{
		{Kind: model.Para, Inlines: []model.Inline{
			model.T("She read "),
			{Kind: model.Span, Attr: model.Attr{KV: []model.KV{{Key: "lang", Value: "cs"}}},
				Children: []model.Inline{model.T("kůň")}},
			model.T(" aloud."),
		}},
	}}}
	out := writeBundle(t, b, Options{NoPageNumbers: true})
	// k=13 K, ů=23456 ), ň=1246 $ in NABCC.
	if !strings.Contains(out, "K)$") {
		t.Errorf("cs span cells missing in %q", out)
	}
}
