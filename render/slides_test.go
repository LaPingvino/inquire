package render

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

const deck = `+++
[meta]
title = "Deck"
kind = "slides"
+++
# Deck

Subtitle words

## First {#first}

- alpha
- beta

::: notes
Never printed.
:::

## Full
`

func TestSlidesPDF(t *testing.T) {
	src := deck
	for range 20 {
		src += "- a point long enough to fill a good part of the slide's line, again and again\n"
	}
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Slides) != 3 || res.Slides[0] != 1 || res.Slides[1] != 2 || res.Slides[2] != 3 {
		t.Fatalf("slide pages: %v", res.Slides)
	}
	if len(res.Overflow) != 1 || res.Overflow[0] != 3 || len(res.Drawing.Pages) != 4 {
		t.Errorf("overflow %v, %d pages", res.Overflow, len(res.Drawing.Pages))
	}
	p := res.Drawing.Pages[1]
	if p.Width != 960 || p.Height != 540 {
		t.Errorf("slide size %gx%g", p.Width, p.Height)
	}
	ts := texts(p)
	title, alpha := find(ts, "First"), find(ts, "alpha")
	if title == nil || title.Size != 32 || alpha == nil || alpha.Size != 20 || alpha.Y <= title.Y+50 {
		t.Errorf("title %+v, body %+v", title, alpha)
	}
	for _, pg := range res.Drawing.Pages {
		for _, tx := range texts(pg) {
			if strings.Contains(tx.Text, "Never") {
				t.Error("speaker notes printed")
			}
		}
	}
}
