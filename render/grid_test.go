package render

import (
	"bytes"
	"math"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office/officetest"
)

// board is a colofon table: a title across two set columns, rows of a
// fixed height with a photo beside a name, a row as tall as its cells;
// then a picture with a caption under it in a paragraph.
const board = `+++
[layout.page]
space-at-top = true
+++
::: {table=grid columns="2cm 4cm"}
::: {table=row min-height=1cm}
::: {table=cell colspan=2 background="#e4f2f4" padding=0.1cm}
{align=right}
Councillors
:::
:::

::: {table=row height=2cm}
::: {table=cell}
![](assets/ana.png){width=1cm anchor=paragraph x=0cm y=0cm}
:::

::: {table=cell border-bottom="1pt #469fbe"}
Ana Example

(chair)
:::
:::

::: {table=row}
::: {table=cell}
![](assets/ana.png){width=1cm anchor=paragraph x=0cm y=0cm}
:::

::: {table=cell}
Ben Example
:::
:::
:::

![](assets/ana.png){width=3cm anchor=paragraph x=0cm y=0cm}Photo: Carl Example

After the photo.
`

func TestGridLayout(t *testing.T) {
	b, err := bundle.Parse(board)
	if err != nil {
		t.Fatal(err)
	}
	b.Files["assets/ana.png"] = officetest.PNG(40, 60)
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	ts := texts(res.Drawing.Pages[0])
	cm := 72 / 2.54
	get := func(s string) float64 {
		t.Helper()
		x := find(ts, s)
		if x == nil {
			t.Fatalf("no %q", s)
		}
		return x.Y
	}
	near := func(what string, got, want float64) {
		t.Helper()
		if math.Abs(got-want) > 0.05*cm {
			t.Errorf("%s: %.2fcm, want %.2fcm", what, got/cm, want/cm)
		}
	}
	title, ana, ben := get("Councillors"), get("Ana"), get("Ben")
	near("the title row (at least 1cm, its text padded 0.1cm) to Ana's row", ana-title, 0.9*cm)
	near("Ana's row (2cm exactly) to Ben's", ben-ana, 2*cm)
	tw := find(ts, "Councillors")
	near("the title's right edge (across both columns, padded)", tw.X+tw.Width, 2.54*cm+6*cm-0.1*cm)
	// Ben's row is as tall as its photo (1.5cm): the caption's paragraph
	// is under it, and the caption under its own photo (4.5cm)
	near("the photo's caption under it", get("Photo:")-ben, 1.5*cm+4.5*cm)
}

// A cell merged over two rows leaves its column to it in the second: the
// cell after it there is in the second column.
func TestGridRowSpan(t *testing.T) {
	b, err := bundle.Parse(`::: {table=grid columns="3cm 3cm"}
::: {table=row}
::: {table=cell rowspan=2}
Tall
:::

::: {table=cell}
Rightone
:::
:::

::: {table=row}
::: {table=cell}
Righttwo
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
	ts := texts(res.Drawing.Pages[0])
	one, two := find(ts, "Rightone"), find(ts, "Righttwo")
	if one == nil || two == nil || math.Abs(one.X-two.X) > 0.5 || two.Y <= one.Y {
		t.Errorf("the second row's cell is not under the first's: %+v %+v", one, two)
	}
}
