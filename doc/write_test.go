package doc

import (
	"bytes"
	"image"
	imgcolor "image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/cfb"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
)

// sampleDoc is a document with what the writer writes: styles of its
// own, the page, a header with the page number, lists, a table, a
// footnote, a link, a picture.
const sampleDoc = `+++
[meta]
title = "Ça va: a test"
author = "Zoë Writer"

[styles.page]
paper = "letter"
margins = "1in 1in 1in 1.5in"

[styles.paragraph.Normal]
font = "Courier New"
size = 12
leading = 1.0

[styles.paragraph.Dialogue]
based-on = "Normal"
indent-left = "1in"
indent-right = "1.5in"
keep-with-next = true

[styles.paragraph.Transition]
based-on = "Normal"
align = "right"
bold = true
color = "#cc0000"

[styles.character.Key]
italic = true
size = 14

[[layout.frames]]
name = "Head"
anchor = "page"
page = 1
pages = "after"
region = "header"
+++
# The heading

{.Dialogue}
Some *bold* and _italic_ words, a [link](https://example.org/x) and a [key]{.Key} span.[^n]

{.Transition page-break-before=true}
CUT TO:

1. one
2. two
   - inner

| a | b |
|---|---|
| 1 | 2 |

A picture: ![a dot](assets/dot.png)

[^n]: The note's text.

::: {#Head frame=Head}
{align=right}
{{page}}.
:::
`

func dotPNG() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 4, 3))
	img.Set(1, 1, imgcolor.RGBA{255, 0, 0, 255})
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

func sampleBundle(t *testing.T) *bundle.Bundle {
	t.Helper()
	b, err := bundle.Parse(sampleDoc)
	if err != nil {
		t.Fatal(err)
	}
	b.Files["assets/dot.png"] = dotPNG()
	return b
}

func writeRead(t *testing.T, b *bundle.Bundle) ([]byte, *bundle.Bundle) {
	t.Helper()
	var out bytes.Buffer
	if err := Write(b, &out, Options{}); err != nil {
		t.Fatal(err)
	}
	back, err := Read(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	return out.Bytes(), back
}

func TestWriteRoundTrip(t *testing.T) {
	data, back := writeRead(t, sampleBundle(t))
	f, err := cfb.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"WordDocument", "1Table", "Data", "\x05SummaryInformation"} {
		if !f.Has(s) {
			t.Errorf("no %q stream", s)
		}
	}
	if back.Meta.Title != "Ça va: a test" || back.Meta.Author != "Zoë Writer" {
		t.Errorf("meta %q %q", back.Meta.Title, back.Meta.Author)
	}
	for _, want := range []string{
		"# The heading",
		"{.Dialogue}\nSome *bold* and _italic_ words, a [link](https://example.org/x) and a [key]{.Key} span.[^1]",
		"{.Transition}\nCUT TO:",
		"1. one\n2. two\n   - inner",
		"| a | b |\n|---|---|\n| 1 | 2 |",
		"A picture: ![](assets/image1.png){width=",
		"[^1]: The note's text.",
		"{{page}}.",
	} {
		if !strings.Contains(back.Content, want) {
			t.Errorf("content lacks %q:\n%s", want, back.Content)
		}
	}
	if !bytes.Equal(back.Files["assets/image1.png"], dotPNG()) {
		t.Error("the picture did not come back as it was")
	}
	s := back.Styles
	if s.Page["paper"] != "letter" || s.Page["margins"] != "1in 1in 1in 1.5in" {
		t.Errorf("page %v", s.Page)
	}
	d := s.Get(style.Paragraph, "Dialogue")
	if d == nil || d.IndentLeft == nil || d.IndentLeft.Pt() != 72 || d.IndentRight.Pt() != 108 || d.KeepWithNext == nil || !*d.KeepWithNext {
		t.Errorf("Dialogue %+v", d)
	}
	tr := s.Get(style.Paragraph, "Transition")
	if tr == nil || tr.Align == nil || *tr.Align != "right" || tr.Bold == nil || !*tr.Bold || tr.Color == nil || *tr.Color != "#cc0000" {
		t.Errorf("Transition %+v", tr)
	}
	n := s.Resolve(style.Paragraph, "Normal")
	if n.Font == nil || *n.Font != "Courier New" || n.Size.Pt() != 12 || n.Leading == nil || *n.Leading != 1 {
		t.Errorf("Normal %+v", n)
	}
	k := s.Get(style.Character, "Key")
	if k == nil || k.Italic == nil || !*k.Italic || k.Size == nil || k.Size.Pt() != 14 {
		t.Errorf("Key %+v", k)
	}
	if back.Layout == nil || len(back.Layout.AnchoredFrames) != 1 || back.Layout.AnchoredFrames[0].Pages != "after" ||
		back.Layout.AnchoredFrames[0].Region != "header" {
		t.Errorf("header frames %+v", back.Layout)
	}
}

// TestWriteSection: the page break before, the title page and the first
// page number are in the paragraph's and the section's properties.
func TestWriteSection(t *testing.T) {
	b := sampleBundle(t)
	b.Styles.Page["first-number"] = int64(0)
	data, _ := writeRead(t, b)
	f, _ := cfb.Parse(data)
	wd, _ := f.Stream("WordDocument")
	fb, _ := parseFIB(wd)
	table, _ := f.Stream("1Table")
	d := &reader{wd: wd, table: table, fib: fb}
	got := map[uint16]int{}
	for _, sp := range d.sectionSprms() {
		got[sp.op] = sp.val()
	}
	for op, want := range map[uint16]int{sprmSXaPage: 12240, sprmSYaPage: 15840, sprmSDxaLeft: 2160, sprmSFTitlePage: 1,
		sprmSFPgnRestart: 1, sprmSPgnStart97: 0} {
		if v, ok := got[op]; !ok || v != want {
			t.Errorf("sprm %#x: %d (set: %v), want %d", op, v, ok, want)
		}
	}
}

// TestWriteCorpus reads each .doc of the corpus, writes it and reads it
// again: the same words, the same paragraph styles.
func TestWriteCorpus(t *testing.T) {
	files, _ := filepath.Glob("../testdata/corpus/doc/*.doc")
	if cache := os.Getenv("INQUIRE_CORPUS_CACHE"); cache != "" {
		more, _ := filepath.Glob(filepath.Join(cache, "doc", "*.doc"))
		files = append(files, more...)
	}
	n := 0
	for _, p := range files {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		first, err := Read(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			continue // not read (Word 95, encrypted): nothing to write
		}
		n++
		_, again := writeRead(t, first)
		if w1, w2 := words(first), words(again); !slices.Equal(w1, w2) {
			t.Errorf("%s: words differ:\n%v\n%v", filepath.Base(p), w1, w2)
		}
		if s1, s2 := classes(first), classes(again); !slices.Equal(s1, s2) {
			t.Errorf("%s: styles differ: %v, %v", filepath.Base(p), s1, s2)
		}
	}
	if n < 5 {
		t.Errorf("%d .doc files written again of %d", n, len(files))
	}
	t.Logf("%d .doc files written again", n)
}

func words(b *bundle.Bundle) []string {
	var out []string
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
		if bl.Kind == model.Para || bl.Kind == model.Heading {
			out = append(out, strings.Fields(model.PlainText(bl.Inlines))...)
		}
		if bl.Kind == model.Table {
			out = append(out, strings.Fields(model.BlockText(bl))...)
		}
		return true
	})
	slices.Sort(out)
	return out
}

func classes(b *bundle.Bundle) []string {
	seen := map[string]bool{}
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
		if s := bl.Attr.Style(); s != "" {
			seen[s] = true
		}
		if bl.Kind == model.Heading {
			seen["h"+string(rune('0'+bl.Level))] = true
		}
		return true
	})
	var out []string
	for s := range seen {
		out = append(out, s)
	}
	slices.Sort(out)
	return out
}

// FuzzWriteRead: whatever Djot makes, the writer writes and the reader
// reads without an error.
func FuzzWriteRead(f *testing.F) {
	f.Add(sampleDoc)
	f.Add("# x\n\n- a\n  - b\n\n| 1 |\n|---|\n\n> q[^1]\n\n[^1]: n\n")
	f.Add("a `code` [l](#x) ![p](nowhere.png) {{title}} ~s~ ^u^\n\n```\ncode\n```\n")
	f.Fuzz(func(t *testing.T, src string) {
		b, err := bundle.Parse(src)
		if err != nil {
			return
		}
		var out bytes.Buffer
		if err := Write(b, &out, Options{}); err != nil {
			t.Fatal(err)
		}
		if _, err := Read(bytes.NewReader(out.Bytes()), int64(out.Len())); err != nil {
			t.Fatal(err)
		}
	})
}

// layout.toml's first-number is written as the section's restart and
// read back into it.
func TestFirstNumberRoundTrip(t *testing.T) {
	b, err := bundle.Parse("+++\n[layout.page]\nfirst-number = 0\n+++\nCover.\n")
	if err != nil {
		t.Fatal(err)
	}
	_, back := writeRead(t, b)
	if back.Layout == nil || back.Layout.Page.FirstNumber == nil || *back.Layout.Page.FirstNumber != 0 {
		t.Errorf("first-number read back: %+v", back.Layout)
	}
}
