package render

import (
	"bytes"
	"math"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// Mirrored margins with a gutter (KDP's upload turned down for an
// "insufficient gutter", findings 091): a recto's text starts at its
// inside margin plus the gutter, a verso's at its outside margin; a
// frame aligned to the outside of the margins swaps sides with them.
func TestMirroredMargins(t *testing.T) {
	b, err := bundle.Parse(`+++
[styles.paragraph.Break]
page-break-before = true
[layout.page]
paper = "432pt×648pt"
margins = "36pt 36pt 36pt 72pt"
mirror-margins = true
gutter = "18pt"
page-numbers = false
[[layout.frames]]
name = "Tab"
anchor = "page"
page = 1
pages = "all"
hrel = "margin"
hpos = "outside"
y = "300pt"
w = "20pt"
h = "20pt"
background = "#ff0000"
+++
::: {#Tab frame=Tab}
:::

Recto.

{.Break}
Verso.
`)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Drawing.Pages) != 2 {
		t.Fatalf("%d pages", len(res.Drawing.Pages))
	}
	for i, want := range []struct {
		text   string
		x, tab float64
	}{{"Recto", 90, 432 - 36 - 20}, {"Verso", 36, 36}} {
		pg := res.Drawing.Pages[i]
		tx := find(texts(pg), want.text)
		if tx == nil || math.Abs(tx.X-want.x) > 0.5 {
			t.Errorf("page %d: %s at %v, want x %v", i+1, want.text, tx, want.x)
		}
		var tab *float64
		for _, m := range res.BoxesOf("Tab") {
			if m.Page == i+1 {
				x := m.X
				tab = &x
			}
		}
		if tab == nil || math.Abs(*tab-want.tab) > 0.5 {
			t.Errorf("page %d: the outside tab at %v, want x %v", i+1, tab, want.tab)
		}
	}
}
