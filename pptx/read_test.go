package pptx

import (
	"bytes"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/slides"
)

// roundDeck is what PPTX carries without flattening: titles, sections,
// paragraphs, nested lists with emphasis, links and code, a table, a
// picture, notes and a master of the bundle's own layout.
const roundDeck = `+++
[meta]
title = "Pilot plan"
author = "Ana"
kind = "slides"
+++
# Pilot plan {master=Title}

Ana Souza · December 2026

# Part one

## Why a pilot {#why}

- Six _weeks_ & *two* teams
  1. nested ` + "`code`" + `
  2. second
- See [the site](https://example.org/?a=1&b=2)

After the list, H~2~O and x^2^.

::: notes
Stress the *review*.

Second note.
:::

## Budget

| Item | Cost |
|---|--:|
| Pilot | 6 |
| Review | _2_ |

## Picture

![Cost per week](assets/cost.png)

* * *

Untitled slide text.
`

// shape is a deck's slides as text: master, title, body blocks (as
// Djot without ids) and notes.
func shapeOf(b *bundle.Bundle) string {
	var out []string
	for _, s := range slides.Split(b) {
		var body []string
		for _, bl := range s.Body {
			c := *bl
			c.Attr.ID = ""
			body = append(body, djot.WriteBlock(&c))
		}
		var notes []string
		for _, bl := range s.Notes {
			notes = append(notes, djot.WriteBlock(bl))
		}
		out = append(out, fmt.Sprintf("[%s] %s\n%s\nnotes: %s", s.Master, djot.WriteInlines(s.Title),
			strings.Join(body, "\n"), strings.Join(notes, " / ")))
	}
	return strings.Join(out, "\n---\n")
}

func readBack(t *testing.T, b *bundle.Bundle) *bundle.Bundle {
	t.Helper()
	data, err := Write(b)
	if err != nil {
		t.Fatal(err)
	}
	nb, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	return nb
}

// TestReadOwn: InQuire's own PPTX read back gives the same slides.
func TestReadOwn(t *testing.T) {
	b, err := bundle.Parse(roundDeck)
	if err != nil {
		t.Fatal(err)
	}
	b.Files["assets/cost.png"] = pngBytes(t)
	nb := readBack(t, b)
	want, got := shapeOf(b), shapeOf(nb)
	got = strings.ReplaceAll(got, "assets/image1.png", "assets/cost.png")
	if got != want {
		t.Errorf("read back:\n%s\n\nwant:\n%s\n\ncontent:\n%s", got, want, nb.Content)
	}
	if nb.Meta.Title != "Pilot plan" || nb.Meta.Author != "Ana" || !nb.Meta.Slides() {
		t.Errorf("meta %+v", nb.Meta)
	}
	for _, m := range []string{"Title", "Section", "Content"} {
		if _, ok := nb.Layout.Masters[m]; !ok {
			t.Errorf("no master %s in layout:\n%s", m, nb.LayoutTOML)
		}
	}
	if strings.Contains(nb.Content, "master=") {
		t.Errorf("default masters written:\n%s", nb.Content)
	}
	if _, ok := nb.Files[Source]; !ok {
		t.Error("source not kept")
	}
	pic := false
	model.WalkInlines(nb.Doc.Blocks, func(in *model.Inline) { pic = pic || in.Kind == model.Image && nb.Files[in.URL] != nil })
	if !pic {
		t.Error("picture not in assets")
	}
}

func imported(t *testing.T) (*bundle.Bundle, []byte) {
	t.Helper()
	b, err := bundle.Parse(roundDeck)
	if err != nil {
		t.Fatal(err)
	}
	b.Files["assets/cost.png"] = pngBytes(t)
	data, err := Write(b)
	if err != nil {
		t.Fatal(err)
	}
	nb, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	return nb, data
}

func export(t *testing.T, b *bundle.Bundle) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := Export(b, &buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// diffParts are the parts that differ between two packages (added,
// removed or changed).
func diffParts(t *testing.T, a, b []byte) []string {
	pa, pb := unzip(t, a), unzip(t, b)
	var out []string
	for n, d := range pa {
		if e, ok := pb[n]; !ok {
			out = append(out, "-"+n)
		} else if !bytes.Equal(d, e) {
			out = append(out, "~"+n)
		}
	}
	for n := range pb {
		if _, ok := pa[n]; !ok {
			out = append(out, "+"+n)
		}
	}
	sort.Strings(out)
	return out
}

func edited(t *testing.T, b *bundle.Bundle, old, new string) {
	t.Helper()
	if !strings.Contains(b.Content, old) {
		t.Fatalf("no %q in\n%s", old, b.Content)
	}
	b.Content = strings.Replace(b.Content, old, new, 1)
	b.Reparse()
}

// sameAsContent: the export read back has the slides content.dj says.
func sameAsContent(t *testing.T, b *bundle.Bundle, data []byte) {
	t.Helper()
	nb, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	norm := func(s string) string {
		return regexp.MustCompile(`assets/[a-z0-9-]+\.png`).ReplaceAllString(s, "assets/P.png")
	}
	if got, want := norm(shapeOf(nb)), norm(shapeOf(b)); got != want {
		t.Errorf("export read back:\n%s\n\nwant:\n%s", got, want)
	}
	for n, d := range unzip(t, data) {
		if strings.HasSuffix(n, ".xml") || strings.HasSuffix(n, ".rels") {
			wellFormed(t, n, d)
		}
	}
}

func TestPassthroughUnedited(t *testing.T) {
	b, src := imported(t)
	out := export(t, b)
	if d := diffParts(t, src, out); len(d) > 0 {
		t.Errorf("unedited export changed %v", d)
	}
}

func TestPassthroughOneParagraph(t *testing.T) {
	b, src := imported(t)
	edited(t, b, "After the list, H~2~O", "After the *list*, CO~2~")
	out := export(t, b)
	if d := diffParts(t, src, out); strings.Join(d, " ") != "~ppt/slides/slide3.xml" {
		t.Fatalf("changed %v", d)
	}
	sameAsContent(t, b, out)
	// one a:p differs
	paras := func(data []byte) []string {
		return regexp.MustCompile(`<a:p>.*?</a:p>`).FindAllString(string(unzip(t, data)["ppt/slides/slide3.xml"]), -1)
	}
	pa, pb := paras(src), paras(out)
	if len(pa) != len(pb) {
		t.Fatalf("%d paragraphs, were %d", len(pb), len(pa))
	}
	n := 0
	for i := range pa {
		if pa[i] != pb[i] {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d paragraphs changed", n)
	}
	// a list item edited: the list's other items keep their bytes
	b2, _ := imported(t)
	edited(t, b2, "  2. second", "  2. second, edited")
	out2 := export(t, b2)
	sameAsContent(t, b2, out2)
	pc := regexp.MustCompile(`<a:p>.*?</a:p>`).FindAllString(string(unzip(t, out2)["ppt/slides/slide3.xml"]), -1)
	n = 0
	for i := range pa {
		if i < len(pc) && pa[i] != pc[i] {
			n++
		}
	}
	if n != 1 || len(pc) != len(pa) {
		t.Errorf("list edit: %d of %d paragraphs changed", n, len(pc))
	}
}

func TestPassthroughSlides(t *testing.T) {
	b, src := imported(t)
	// delete the budget slide, move the picture slide first after the
	// title, add a new slide with notes and edit s3's notes
	start := strings.Index(b.Content, "## Budget")
	end := strings.Index(b.Content, "## Picture")
	pic := strings.Index(b.Content, "{#s6}")
	picSlide := b.Content[end:pic]
	b.Content = b.Content[:start] + b.Content[pic:]
	b.Content = strings.Replace(b.Content, "# Part one", picSlide+"# Part one", 1)
	b.Content += "\n## Brand new {#new}\n\n- one\n- two\n\n::: notes\nNew notes.\n:::\n"
	b.Reparse()
	edited(t, b, "Second note.", "Second note, edited.")
	out := export(t, b)
	sameAsContent(t, b, out)
	d := strings.Join(diffParts(t, src, out), " ")
	for _, want := range []string{"-ppt/slides/slide4.xml", "+ppt/slides/slide7.xml", "~ppt/presentation.xml", "~[Content_Types].xml",
		"~ppt/notesSlides/notesSlide3.xml"} {
		if !strings.Contains(d, want) {
			t.Errorf("no %s in %s", want, d)
		}
	}
	for _, keep := range []string{"ppt/slides/slide5.xml", "ppt/slides/slide1.xml", "ppt/slides/slide3.xml"} {
		if strings.Contains(d, keep) {
			t.Errorf("%s changed: %s", keep, d)
		}
	}
	ct := string(unzip(t, out)["[Content_Types].xml"])
	if strings.Contains(ct, "slide4.xml") || !strings.Contains(ct, "slide7.xml") {
		t.Errorf("content types: %s", ct)
	}
}

// A master changed on a slide moves it to that layout; a title given to
// an untitled slide (a heading right after its break) keeps the slide.
func TestPassthroughMasterAndTitle(t *testing.T) {
	b, src := imported(t)
	edited(t, b, "## Budget {#s4}", "## Budget {#s4 master=Section}")
	edited(t, b, "{#s6}\n* * *\n", "{#s6}\n* * *\n\n## Now titled\n")
	out := export(t, b)
	sameAsContent(t, b, out)
	d := strings.Join(diffParts(t, src, out), " ")
	if d != "~ppt/slides/_rels/slide4.xml.rels ~ppt/slides/slide6.xml" {
		t.Errorf("changed %s", d)
	}
	rels := string(unzip(t, out)["ppt/slides/_rels/slide4.xml.rels"])
	if !strings.Contains(rels, "slideLayout2.xml") || strings.Contains(rels, "slideLayout3.xml") {
		t.Errorf("slide 4's layout: %s", rels)
	}
}

// The writer's whole test deck (columns, builds, a footnote) reads back
// without error, slide for slide, and exports unedited as it was.
func TestReadFullDeck(t *testing.T) {
	b, err := bundle.Parse(deck)
	if err != nil {
		t.Fatal(err)
	}
	b.Files["assets/cost.png"] = pngBytes(t)
	data, err := Write(b)
	if err != nil {
		t.Fatal(err)
	}
	nb, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	a, c := slides.Split(b), slides.Split(nb)
	if len(a) != len(c) {
		t.Fatalf("%d slides, want %d", len(c), len(a))
	}
	for i := range a {
		if a[i].TitleText() != c[i].TitleText() {
			t.Errorf("slide %d: %q, want %q", i+1, c[i].TitleText(), a[i].TitleText())
		}
	}
	if d := diffParts(t, data, export(t, nb)); len(d) > 0 {
		t.Errorf("unedited export changed %v", d)
	}
}
