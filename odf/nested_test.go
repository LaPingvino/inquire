package odf

import (
	"bytes"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office/officetest"
)

// nestedGrid is a grid with a grid in a cell, a shaded cell in it and a
// paragraph under it.
const nestedGrid = `::: {table=grid columns="5cm 5cm"}
::: {table=row}
::: {table=cell}
Outer
:::

::: {table=cell}
::: {table=grid columns="2cm 2cm"}
::: {table=row}
::: {table=cell background="#d9e2f3"}
A
:::

::: {table=cell}
B
:::
:::
:::

Caption
:::
:::
:::

After.
`

// A table nested in a cell writes and reads back as a grid in the
// cell's div; unedited, the imported file keeps its bytes.
func TestNestedTableODT(t *testing.T) {
	b, err := bundle.Parse(nestedGrid)
	if err != nil {
		t.Fatal(err)
	}
	out := export(t, b)
	plain, err := Read(out, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if plain.Content != nestedGrid {
		t.Errorf("read back:\n%s\nwant:\n%s", plain.Content, nestedGrid)
	}
	b2, err := Read(out, Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := Export(b2, &buf); err != nil {
		t.Fatal(err)
	}
	officetest.SameParts(t, out, buf.Bytes())
}
