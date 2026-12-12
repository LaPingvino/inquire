// SPDX-License-Identifier: MIT

package render

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/pdftree"
)

// mapSVG is a map as InqWire draws one: lines, stations, labels in a
// named family with a generic one after it, halos (paint-order stroke).
func mapSVG(name string) []byte {
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="400" height="300" viewBox="0 0 400 300">`)
	b.WriteString(`<path d="M20 150 L380 150" stroke="#c00" stroke-width="6" fill="none"/>`)
	for i := range 6 {
		x := 30 + i*65
		fmt.Fprintf(&b, `<circle cx="%d" cy="150" r="5" fill="white" stroke="black"/>`, x)
		fmt.Fprintf(&b, `<text x="%d" y="135" font-family="Jost, sans-serif" font-size="11" text-anchor="middle" `+
			`stroke="white" stroke-width="3" paint-order="stroke">%s %d</text>`, x, name, i)
	}
	b.WriteString(`<text x="200" y="280" font-family="serif" font-weight="bold" text-anchor="middle">` + name + `</text></svg>`)
	return []byte(b.String())
}

// A guide as Muĉjo's is made (handover 103): maps as SVGs with labels and
// halos over several pages, a table of contents, master frames with a
// running head and foot, a frame of its own, notes and links. Its page
// tree holds pages only, and every page named is one of it: mutool clean
// failed on "non-page object in page tree" in one such PDF.
func TestGuidePageTree(t *testing.T) {
	var src strings.Builder
	src.WriteString(`+++
[layout.page]
paper = "a5"
page-numbers = false
[layout.master.Default]
[[layout.master.Default.frames]]
name = "Text"
x = "40pt"
y = "50pt"
w = "340pt"
h = "480pt"
flow = "main"
[[layout.master.Default.frames]]
name = "Head"
x = "40pt"
y = "20pt"
w = "340pt"
h = "14pt"
text = "{{title}}"
[[layout.master.Default.frames]]
name = "Foot"
x = "40pt"
y = "550pt"
w = "340pt"
h = "14pt"
text = "{{page}} / {{pages}}"
[[layout.frames]]
name = "Side"
anchor = "page"
page = 3
x = "250pt"
y = "200pt"
w = "120pt"
h = "150pt"
wrap = "left"
background = "#e4f2f4"
+++
# The Guide

::: toc
:::

`)
	files := map[string][]byte{}
	for i := range 6 {
		name := fmt.Sprintf("map%d.svg", i)
		files[name] = mapSVG(fmt.Sprintf("Line %d", i))
		fmt.Fprintf(&src, "## Line %d\n\n", i)
		for range 3 {
			src.WriteString("Text about the line, with a [link to the top](#the-guide), one [out](https://example.org)" +
				" and a note.[^n" + fmt.Sprint(i) + "] More words to fill the line and the page as a guide does.\n\n")
		}
		fmt.Fprintf(&src, "![Map of line %d](%s)\n\n[^n%d]: A note on line %d.\n\n", i, name, i, i)
	}
	src.WriteString("::: {#Side frame=Side}\nA sidebar with a [link](#line-2) and a map:\n\n![](map0.svg)\n:::\n")
	b, err := bundle.Parse(src.String())
	if err != nil {
		t.Fatal(err)
	}
	b.Files = files
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Drawing.Pages) < 4 {
		t.Errorf("%d pages, want several", len(res.Drawing.Pages))
	}
	if err := pdftree.Check(buf.Bytes()); err != nil {
		t.Error(err)
	}
	if bytes.Contains(buf.Bytes(), []byte("/Subtype /Type1")) {
		t.Error("a standard font, not embedded")
	}
}
