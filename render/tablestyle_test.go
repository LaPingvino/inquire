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

// A simple table's cells print in the body's paragraph style (Muĉjo's
// Normal at 9.3pt, not the PDF's own 11pt), its table style's text,
// padding and border over it, and its columns as wide as columns= asks.
func TestPipeTableStyle(t *testing.T) {
	render := func(src string) *Result {
		b, err := bundle.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		res, err := PDF(b, &bytes.Buffer{}, Options{})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	res := render(`+++
[layout.page]
paper = "360pt×576pt"
[styles.paragraph.Normal]
size = "9.3pt"
+++
{#t}
| Route | Price |
|---|---|
| Trafaria / Porto Brandão | €1.50 |
`)
	if tx := find(texts(res.Drawing.Pages[0]), "Trafaria"); tx == nil || tx.Size != 9.3 {
		t.Errorf("cell text not in Normal's 9.3pt: %+v", tx)
	}
	res = render(`+++
[layout.page]
paper = "360pt×576pt"
[styles.table.Fares]
size = "8pt"
color = "#1A2E6E"
padding = "2pt 10pt"
border = "1pt #ff0000"
+++
{.Fares #t columns="3cm 1*"}
| Route | Price |
|---|---|
| Trafaria | €1.50 |
`)
	tx := find(texts(res.Drawing.Pages[0]), "Trafaria")
	if tx == nil || tx.Size != 8 || tx.Color.B != 0x6E {
		t.Fatalf("cell text not in the table style's 8pt navy: %+v", tx)
	}
	c1, c2 := res.BoxesOf("t/r2c1")[0], res.BoxesOf("t/r2c2")[0]
	if d := c1.W - 3/2.54*72; d < -0.2 || d > 0.2 {
		t.Errorf("first column %.1fpt, want 3cm", c1.W)
	}
	if want := 360 - 2*54 - c1.W; c2.W < want-0.2 || c2.W > want+0.2 {
		t.Errorf("second column %.1fpt, want the rest %.1f", c2.W, want)
	}
	if tx.X < c1.X+9.9 {
		t.Errorf("text at %.1f, the cell at %.1f: not its 10pt padding in", tx.X, c1.X)
	}
	red := 0
	for _, m := range res.Drawing.Pages[0].Marks {
		if bx, ok := m.(canvas.Box); ok && bx.Stroke && bx.StrokeColor.R == 255 && bx.LineWidth == 1 {
			red++
		}
	}
	if red == 0 {
		t.Error("the table style's border is not drawn")
	}
}
