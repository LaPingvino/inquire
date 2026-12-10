package odf

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office/officetest"
)

// A grid without a name is written with one ODF wants (Grid1), which is
// not read back as its own; a grid's table style is written with it.
func TestGridMadeNameAndStyle(t *testing.T) {
	const src = `+++
[styles.table.Ruled]
border = "1pt #000000"
+++
::: Ruled {table=grid columns="3cm 3cm"}
::: {table=row}
::: {table=cell colspan=2}
Across
:::
:::
:::
`
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	out := export(t, b)
	b2, err := Read(out, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b2.Content, "name=Grid") || !strings.Contains(b2.Content, "::: Ruled {table=grid") {
		t.Errorf("read back:\n%s", b2.Content)
	}
}

// A grid of a table style with a border has it on every cell in the ODT
// (ODF's table styles do not rule cells), read back as the cells' own;
// a cell without a border keeps none.
func TestGridStyleBorderODT(t *testing.T) {
	const src = `+++
[styles.table.Ruled]
border = "1pt #ff0000"
+++
::: Ruled {table=grid columns="3cm 3cm"}
::: {table=row}
::: {table=cell}
a
:::

::: {table=cell border=none}
b
:::
:::
:::
`
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	out := export(t, b)
	if _, parts := officetest.Parts(t, out); !strings.Contains(string(parts["content.xml"]), `fo:border="1pt solid #ff0000"`) {
		t.Error("the cells are not ruled")
	}
	b2, err := Read(out, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b2.Content, "::: {table=cell border=\"1pt #ff0000\"}\na\n:::\n\n::: {table=cell}\nb") {
		t.Errorf("read back:\n%s", b2.Content)
	}
}
