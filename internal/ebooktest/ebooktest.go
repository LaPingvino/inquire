// Package ebooktest holds what the ebook formats' tests share: a rich
// sample document and a comparison of documents by what an export keeps.
package ebooktest

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os/exec"
	"regexp"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/model"
)

// SampleText is the sample document: headings in two chapters, styled
// paragraphs and spans, lists, a quote, a table, footnotes, a picture,
// links inside and out, ids, a field and tracked changes.
const SampleText = `+++
[meta]
title = "Sample book"
author = "Ana Autora"
lang = "en"
date = "2026-12-09"

[data]
client = "Acme & Co"

[styles.paragraph.Lead]
based-on = "Body"
size = 13
italic = true
color = "#334455"

[styles.character.Term]
italic = true
color = "#225588"
+++
# Introduction {#intro}

{.Lead #lead}
This book is for {{data.client}}, a _small_ *test* of the formats.[^one]

Text with {-struck-}, H~2~O, x^2^, ` + "`code <b>`" + `, a [link](https://example.org "Ex") and a [Term]{.Term #t1}.
{~~Ten~>Twelve~~}{author=Muse} people take part.{>>check<<} See [the table](#budget).

- one
- two
  - nested
- three

1. first
2. second

> A quoted _line_.

## Details

{#budget}
| Phase | Weeks |
|---|--:|
| Pilot | 6 |
| Review | 2 |

![A dot](assets/dot.png)

` + "```go\nfmt.Println(\"hi\")\n```" + `

# Second chapter {#second}

Back to [the start](#intro).[^two]

* * *

The end.

[^one]: The first note.

[^two]: The second note, with *bold*.
`

// Sample is the sample as a bundle, with its picture.
func Sample() *bundle.Bundle {
	b, err := bundle.Parse(SampleText)
	if err != nil {
		panic(err)
	}
	b.Files["assets/dot.png"] = Dot()
	return b
}

// Dot is a small PNG.
func Dot() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for i := range 4 {
		img.Set(i, i, color.RGBA{200, 30, 30, 255})
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// Compare says how documents are compared.
type Compare struct {
	// TextOnly compares the text of blocks, not their inline marks.
	TextOnly bool
	// NoClasses leaves classes out.
	NoClasses bool
	// NoIDs leaves the ids of paragraphs and other non-heading blocks out.
	NoIDs bool
	// FlatLists compares list items as paragraphs.
	FlatLists bool
}

// Lines are a document's blocks as one line each, as an export keeps
// them: fields filled, tracked changes accepted, comments left out.
func (c Compare) Lines(b *bundle.Bundle) []string {
	var out []string
	var walk func(bs []*model.Block, depth int)
	walk = func(bs []*model.Block, depth int) {
		for _, bl := range bs {
			head := bl.Kind.String()
			if bl.Kind == model.Heading {
				head += fmt.Sprint(bl.Level)
			}
			if bl.Kind == model.Footnote {
				head += " " + bl.Label
			}
			if c.FlatLists && (bl.Kind == model.List || bl.Kind == model.Item) {
				walk(bl.Children, depth)
				continue
			}
			if bl.Kind == model.Raw || bl.Kind == model.Pause {
				continue
			}
			if !c.NoClasses && bl.Attr.Style() != "" {
				head += " ." + bl.Attr.Style()
			}
			if id := bl.ID(); id != "" && (!c.NoIDs || bl.Kind == model.Heading) {
				head += " #" + id
			}
			line := strings.Repeat("  ", depth) + head
			switch bl.Kind {
			case model.Para, model.Heading:
				line += " | " + c.text(b, bl.Inlines)
			case model.Code:
				line += " | " + bl.Lang + " | " + bl.Text
			case model.Table:
				for _, r := range bl.Rows {
					var cells []string
					for _, cell := range r {
						cells = append(cells, c.text(b, cell))
					}
					line += " | " + strings.Join(cells, " ; ")
				}
			}
			out = append(out, line)
			walk(bl.Children, depth+1)
		}
	}
	walk(b.Doc.Blocks, 0)
	return out
}

var spaces = regexp.MustCompile(`\s+`)

func (c Compare) text(b *bundle.Bundle, ins []model.Inline) string {
	acc := Accept(b, ins, c.NoClasses)
	if c.TextOnly {
		return strings.TrimSpace(spaces.ReplaceAllString(model.PlainText(acc), " "))
	}
	return strings.TrimSpace(spaces.ReplaceAllString(djot.WriteInlines(acc), " "))
}

// Accept is inlines as an export shows them.
func Accept(b *bundle.Bundle, ins []model.Inline, noClasses bool) []model.Inline {
	var out []model.Inline
	add := func(t string) {
		if n := len(out); n > 0 && out[n-1].Kind == model.Text {
			out[n-1].Text += t
			return
		}
		out = append(out, model.T(t))
	}
	for _, in := range ins {
		switch in.Kind {
		case model.Text:
			add(in.Text)
		case model.SoftBreak:
			add(" ")
		case model.Field:
			v, _ := b.Field(in.Text)
			add(v)
		case model.Delete, model.Comment, model.RawInline:
		case model.Insert, model.Mark:
			for _, x := range Accept(b, in.Children, noClasses) {
				if x.Kind == model.Text {
					add(x.Text)
				} else {
					out = append(out, x)
				}
			}
		case model.Span:
			if noClasses {
				out = append(out, Accept(b, in.Children, noClasses)...)
				continue
			}
			in.Children = Accept(b, in.Children, noClasses)
			out = append(out, in)
		default:
			in.Children = Accept(b, in.Children, noClasses)
			in.Attr = model.Attr{Classes: in.Attr.Classes, ID: in.Attr.ID}
			if in.Kind == model.Image {
				in.URL = ""
			}
			out = append(out, in)
		}
	}
	return out
}

// Pandoc is pandoc's path ("" when it is not installed).
func Pandoc() string {
	p, err := exec.LookPath("pandoc")
	if err != nil {
		return ""
	}
	return p
}

// IsDot says whether data is Dot's picture, pixel for pixel: a PNG made by
// another program, or another Go, may be compressed differently.
func IsDot(data []byte) bool {
	got, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return false
	}
	want, _ := png.Decode(bytes.NewReader(Dot()))
	if got.Bounds() != want.Bounds() {
		return false
	}
	for y := got.Bounds().Min.Y; y < got.Bounds().Max.Y; y++ {
		for x := got.Bounds().Min.X; x < got.Bounds().Max.X; x++ {
			r1, g1, b1, a1 := got.At(x, y).RGBA()
			r2, g2, b2, a2 := want.At(x, y).RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 || a1 != a2 {
				return false
			}
		}
	}
	return true
}
