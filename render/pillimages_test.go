package render

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
)

// pillSVG is a line's coloured pill as a small SVG, as Muĉjo's guide
// draws them.
func pillSVG(color, label string) []byte {
	return fmt.Appendf(nil, `<svg xmlns="http://www.w3.org/2000/svg" width="34" height="14" viewBox="0 0 34 14">`+
		`<rect width="34" height="14" rx="7" fill="%s"/>`+
		`<text x="17" y="10.5" font-size="9" font-weight="bold" fill="#fff" text-anchor="middle">%s</text></svg>`, color, label)
}

// Consecutive inline pill pictures in a list item, with nothing between
// them, once panicked laying the list out (pdfWriter.flowHanging, 0.11.0;
// Muĉjo's repros/pill-images.dj): an item of pills and text, an item of
// pills alone, a run of pills that wraps, a numbered list. All render,
// every pill drawn.
func TestConsecutivePillImages(t *testing.T) {
	pills := map[string][]byte{"pills/a.svg": pillSVG("#C61D23", "A"), "pills/b.svg": pillSVG("#1D6FC6", "B"),
		"pills/c.svg": pillSVG("#2E9E44", "C")}
	run := strings.Repeat("![A](pills/a.svg)![B](pills/b.svg)![C](pills/c.svg)", 8) // wider than the line
	src := `+++
[meta]
title = "repro"
[layout.page]
paper = "360pt×576pt"
+++
- Trains: ![A](pills/a.svg)![B](pills/b.svg) from Cais do Sodré.
- ![A](pills/a.svg)![B](pills/b.svg)![C](pills/c.svg)
- ` + run + `
- ![C](pills/c.svg)![A](pills/a.svg) and text after, long enough to wrap onto a second line of the item.

1. ![B](pills/b.svg)![C](pills/c.svg)
2. ![A](pills/a.svg)
`
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range pills {
		b.Files[k] = v
	}
	res, err := PDF(b, &bytes.Buffer{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	labels := 0 // each pill, drawn as vectors (recorded as its picture)
	for _, pg := range res.Drawing.Pages {
		for _, m := range canvas.Unturned(pg.Marks) {
			if im, ok := m.(canvas.Image); ok && strings.HasPrefix(im.Name, "vector#") {
				labels++
			}
		}
	}
	if want := 2 + 3 + 24 + 2 + 2 + 1; labels != want {
		t.Errorf("%d pills drawn, want %d", labels, want)
	}
	for _, w := range res.Warnings {
		t.Errorf("warning: %s %s", w.Code, w.Message)
	}
}
