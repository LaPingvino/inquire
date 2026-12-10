package render

import (
	"bytes"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
)

// A grid of a table style with a border (Word's Table Grid) has its
// cells ruled, those with a border of their own as they have it.
func TestGridTableStyleBorders(t *testing.T) {
	b, err := bundle.Parse(`+++
[styles.table.TableGrid]
border = "1pt #ff0000"
+++
::: TableGrid {table=grid columns="3cm 3cm"}
::: {table=row}
::: {table=cell}
Ruled
:::

::: {table=cell border=none}
Bare
:::
:::
:::
`)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	red := 0
	for _, m := range res.Drawing.Pages[0].Marks {
		if bx, ok := m.(canvas.Box); ok && bx.Fill && bx.FillColor.R == 255 && bx.FillColor.G == 0 {
			red++
		}
	}
	if red != 4 {
		t.Errorf("%d red border sides, want the first cell's 4", red)
	}
}
