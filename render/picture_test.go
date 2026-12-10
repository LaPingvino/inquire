package render

import (
	"bytes"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/internal/office/officetest"
)

// picInRow renders src (a table with a 1.5cm picture in a cell between
// "Above." and "Below.") and fails unless the picture is inside its row.
func picInRow(t *testing.T, src string) {
	t.Helper()
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	b.Files["assets/star.png"] = officetest.PNG(40, 40)
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	ts := texts(res.Drawing.Pages[0])
	above, below := find(ts, "Above."), find(ts, "Below.")
	var pic *canvas.Image
	for _, m := range res.Drawing.Pages[0].Marks {
		if im, ok := m.(canvas.Image); ok {
			pic = &im
		}
	}
	if above == nil || below == nil || pic == nil {
		t.Fatal("text or picture missing")
	}
	if pic.Y < above.Y+2 || pic.Y+pic.H > below.Y-8 {
		t.Errorf("the picture (%.1f–%.1f) is not in its row, between %.1f and %.1f", pic.Y, pic.Y+pic.H, above.Y, below.Y)
	}
}

// A picture in a cell (in its line, not anchored) makes its row as tall
// as the picture: the paragraph after the table is under it.
func TestGridPictureGrowsRow(t *testing.T) {
	picInRow(t, `Above.

::: {table=grid columns="3cm 3cm"}
::: {table=row}
::: {table=cell}
Star
:::

::: {table=cell}
![](assets/star.png){width=1.5cm}
:::
:::
:::

Below.
`)
}

// So in a pipe table's cell (as a word processor's 1×2 table reads).
func TestTablePictureGrowsRow(t *testing.T) {
	picInRow(t, `Above.

| Star | ![](assets/star.png){width=1.5cm} |
|:--|:--|

Below.
`)
}
