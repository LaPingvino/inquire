package render

import (
	"bytes"
	"math"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// A grid in a cell is laid out in the cell: its cells side by side in
// the outer cell's column, the outer row as tall as it.
func TestNestedGridLayout(t *testing.T) {
	b, err := bundle.Parse(`::: {table=grid columns="4cm 8cm"}
::: {table=row}
::: {table=cell}
Outer
:::

::: {table=cell}
::: {table=grid columns="4cm 4cm"}
::: {table=row}
::: {table=cell}
InnerA
:::

::: {table=cell}
InnerB
:::
:::

::: {table=row}
::: {table=cell}
InnerC
:::
:::
:::

Caption
:::
:::
:::

Below.
`)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	ts := texts(res.Drawing.Pages[0])
	outer, a, bb, c, capt, below := find(ts, "Outer"), find(ts, "InnerA"), find(ts, "InnerB"), find(ts, "InnerC"), find(ts, "Caption"), find(ts, "Below.")
	if outer == nil || a == nil || bb == nil || c == nil || capt == nil || below == nil {
		t.Fatal("text missing")
	}
	cm := 72 / 2.54
	switch {
	case a.X < outer.X+3.9*cm || math.Abs(bb.X-a.X-4*cm) > 0.1*cm:
		t.Errorf("inner cells not in the outer's second column: outer %.1f, A %.1f, B %.1f", outer.X, a.X, bb.X)
	case math.Abs(a.Y-bb.Y) > 0.5 || c.Y <= a.Y || capt.Y <= c.Y || below.Y <= capt.Y:
		t.Errorf("rows out of order: A %.1f B %.1f C %.1f caption %.1f below %.1f", a.Y, bb.Y, c.Y, capt.Y, below.Y)
	}
}
