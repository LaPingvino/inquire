package markdown

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/cite"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/slides"
)

// fixedPoint: what an import writes reads back to the same text.
func fixedPoint(t *testing.T, b *bundle.Bundle) {
	t.Helper()
	if again := djot.Write(djot.Parse(b.Content).Blocks); again != b.Content {
		t.Errorf("not a fixed point:\n--- written\n%s\n--- again\n%s", b.Content, again)
	}
}

func TestPandocSlides(t *testing.T) {
	src := `---
title: Pilot plan
author:
  - Ana Souza
date: December 2026
---

# Why a pilot

::: incremental
- Six *weeks*
- Two **teams**
:::

::: notes
Stress that the _review_ is built in.
:::

# Budget {#budget}

Before.

. . .

After the pause.[^c]

:::: columns
::: column
Left
:::
::: column
Right
:::
::::

[^c]: Costs \*in\* the appendix &amp; more.
`
	b, err := Import(src)
	if err != nil {
		t.Fatal(err)
	}
	fixedPoint(t, b)
	if b.Meta.Kind != "slides" || b.Meta.Title != "Pilot plan" || b.Meta.Author != "Ana Souza" || b.Meta.Date != "December 2026" {
		t.Errorf("meta %+v", b.Meta)
	}
	for _, want := range []string{
		"# Pilot plan {master=Title}\n\nAna Souza · December 2026\n",
		"::: incremental\n- Six _weeks_\n- Two *teams*\n:::",
		"::: notes\nStress that the _review_ is built in.\n:::",
		"# Budget {#budget}",
		"Before.\n\n. . .\n\nAfter the pause.[^c]",
		"::: columns\n::: column\nLeft\n:::\n\n::: column\nRight\n:::\n:::",
		"[^c]: Costs \\*in\\* the appendix & more.",
	} {
		if !strings.Contains(b.Content, want) {
			t.Errorf("missing %q in\n%s", want, b.Content)
		}
	}
	ss := slides.Split(b)
	if len(ss) != 3 || ss[1].TitleText() != "Why a pilot" || len(ss[1].Notes) != 1 || len(ss[2].Footnotes) != 1 {
		t.Errorf("split: %d slides %+v", len(ss), ss)
	}
}

func TestMarp(t *testing.T) {
	src := `---
marp: true
theme: gaia
paginate: true
---

<!-- _class: lead -->

# Title slide

Subtitle

---

## Two headings

### Stay on one slide

Text with <span>inline html</span> and ` + "`code`{=latex}" + `.

<!--
Speaker notes here,
over two lines.
-->

---

![w:300](assets/pic.png){width=50%}
`
	b, err := Import(src)
	if err != nil {
		t.Fatal(err)
	}
	fixedPoint(t, b)
	if b.Meta.Kind != "slides" || b.Meta.SlideLevel != -1 {
		t.Errorf("meta %+v", b.Meta)
	}
	ss := slides.Split(b)
	if len(ss) != 3 {
		t.Fatalf("%d slides:\n%s", len(ss), b.Content)
	}
	if ss[0].TitleText() != "Title slide" || ss[0].Master != "Title" || len(ss[0].Before) != 1 {
		t.Errorf("slide 1 %+v", ss[0])
	}
	if ss[1].TitleText() != "Two headings" || len(ss[1].Body) != 2 || len(ss[1].Notes) != 1 {
		t.Errorf("slide 2 %+v\n%s", ss[1], b.Content)
	}
	if !strings.Contains(b.Content, "`code`{=latex}") || !strings.Contains(b.Content, "![w:300](assets/pic.png){width=50%}") {
		t.Errorf("inlines:\n%s", b.Content)
	}
	if !strings.Contains(b.Content, "Speaker notes here,\nover two lines.") {
		t.Errorf("notes:\n%s", b.Content)
	}
}

func TestDocument(t *testing.T) {
	src := "# Report\n\nSome *emphasis*, __strong__, snake_case and a [link][r].\n\n<!-- a comment -->\n\n---\n\n| a | b |\n|:--|--:|\n| 1 | 2 |\n\n[r]: https://example.org \"T\"\n"
	b, err := Import(src)
	if err != nil {
		t.Fatal(err)
	}
	fixedPoint(t, b)
	if b.Meta.Kind != "document" {
		t.Errorf("kind %q", b.Meta.Kind)
	}
	want := "# Report\n\nSome _emphasis_, *strong*, snake\\_case and a [link](https://example.org \"T\").\n\n```=html\n<!-- a comment -->\n```\n\n* * *\n\n| a | b |\n|:--|--:|\n| 1 | 2 |\n"
	if b.Content != want {
		t.Errorf("got\n%s\nwant\n%s", b.Content, want)
	}
}

func TestImportFileAssets(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "img"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "img", "a.png"), []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "d.md")
	if err := os.WriteFile(p, []byte("![A](img/a.png)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := ImportFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(b.Files["assets/img/a.png"]) != "png" || !strings.Contains(b.Content, "(assets/img/a.png)") {
		t.Errorf("%v %s", b.Files, b.Content)
	}
}

// GFM: \| in a table cell is a pipe, inside code spans too.
func TestTablePipeInCode(t *testing.T) {
	b, err := Import("| a | b |\n|---|---|\n| `x \\| y` | z |\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.Content, "`x | y`") && !strings.Contains(b.Content, "`x \\| y`") {
		t.Fatalf("%s", b.Content)
	}
	cell := b.Doc.Blocks[0].Rows[1][0]
	if len(cell) != 1 || cell[0].Text != "x | y" {
		t.Errorf("cell %+v", cell)
	}
}

// A deck whose title slide is already there (InQuire writes it, after
// raw text) gets no second one from the front matter.
func TestTitleSlideOnce(t *testing.T) {
	b, err := Import("---\ntitle: Deck\nauthor: Ana\nslide-level: 2\n---\n\n```{=latex}\n% comment\n```\n\n# Deck {master=Title}\n\nAna\n\n## One\n\nText\n")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(b.Content, "# Deck"); n != 1 {
		t.Errorf("%d title slides:\n%s", n, b.Content)
	}
}

// A paragraph cite.Render marks as a bibliography's entry is in the
// Bibliography style (its hanging indent), the mark gone.
func TestBibliographyEntries(t *testing.T) {
	b, err := Import("# Sources\n\n" + cite.EntryMark + "Knuth, D. (1984). *The TeXbook*.\n\nPlain.\n")
	if err != nil {
		t.Fatal(err)
	}
	bs := b.Doc.Blocks
	if len(bs) != 3 || bs[1].Attr.Style() != "Bibliography" || bs[2].Attr.Style() != "" {
		t.Fatalf("blocks: %+v", bs)
	}
	if txt := model.PlainText(bs[1].Inlines); txt != "Knuth, D. (1984). The TeXbook." {
		t.Errorf("entry %q", txt)
	}
}

// A story is imported as a document whatever it holds: its ". . ."
// line stays text, its HTML comment no speaker note.
func TestImportDocument(t *testing.T) {
	src := "# Night\n\nShe waited.\n\n. . .\n\n<!-- revise this -->\n\nDawn.\n"
	b, err := ImportDocument(src, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b.Meta.Kind != "document" || strings.Contains(b.Content, "::: notes") || !strings.Contains(b.Content, ". . .") &&
		!strings.Contains(b.Content, `\. . .`) {
		t.Errorf("kind %q:\n%s", b.Meta.Kind, b.Content)
	}
	for _, bl := range b.Doc.Blocks {
		if bl.Kind == model.Pause || bl.Kind == model.Div {
			t.Errorf("a %v block in a document", bl.Kind)
		}
	}
	if s, _ := Import(src); s.Meta.Kind != "slides" {
		t.Errorf("Import: kind %q (a pause makes slides)", s.Meta.Kind)
	}
}

// A document's headings have GitHub's anchors, as its own links expect.
func TestImportDocumentAnchors(t *testing.T) {
	b, err := ImportDocument("# Chapter Ōne!\n\n# Notes\n\n# Notes\n\n# ¿Qué?\n\n# Don't stop\n\n# Own {#mine}\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, bl := range b.Doc.Blocks {
		ids = append(ids, bl.ID())
	}
	if got := strings.Join(ids, " "); got != "chapter-ōne notes notes-1 qué dont-stop mine" {
		t.Errorf("anchors %q", got)
	}
}
