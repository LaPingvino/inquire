package odp

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/slides"
)

// roundDeck is what ODP carries without flattening: titles, sections,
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

// shapeOf is a deck's slides as text: master, title, body blocks (as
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

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	img.Set(1, 1, color.RGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func ownDeck(t *testing.T) *bundle.Bundle {
	t.Helper()
	b, err := bundle.Parse(roundDeck)
	if err != nil {
		t.Fatal(err)
	}
	b.Files["assets/cost.png"] = pngBytes(t)
	return b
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

// TestReadOwn: InQuire's own ODP read back gives the same slides.
func TestReadOwn(t *testing.T) {
	b := ownDeck(t)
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
