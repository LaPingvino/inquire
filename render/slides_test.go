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

// TestSlidesTwoBodies: a master with two body frames (Two Content) puts
// the blocks marked frame=body2 in the second, beside the first; a slide
// whose first column is empty still puts the second in its place.
func TestSlidesTwoBodies(t *testing.T) {
	src := `+++
[meta]
title = "Deck"
kind = "slides"

[layout.master.TwoContent]
frames = [
  { name = "title", x = "36pt", y = "20pt", w = "888pt", h = "80pt" },
  { name = "body", x = "36pt", y = "120pt", w = "420pt", h = "380pt" },
  { name = "body2", x = "500pt", y = "120pt", w = "420pt", h = "380pt" },
]
+++
## Two columns {master=TwoContent}

- Leftword

{frame=body2}
- Rightword

## Only right {master=TwoContent}

{frame=body2}
Lonely
`
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Drawing.Pages) != 2 || len(res.Overflow) != 0 {
		t.Fatalf("%d pages, overflow %v", len(res.Drawing.Pages), res.Overflow)
	}
	ts := texts(res.Drawing.Pages[0])
	l, r := find(ts, "Leftword"), find(ts, "Rightword")
	if l == nil || r == nil || l.X > 200 || r.X < 500 || r.Y < 100 || r.Y > l.Y+5 || r.Y < l.Y-5 {
		t.Errorf("left %+v, right %+v", l, r)
	}
	if o := find(texts(res.Drawing.Pages[1]), "Lonely"); o == nil || o.X < 500 || o.Y < 100 {
		t.Errorf("a second column alone: %+v", o)
	}
}
