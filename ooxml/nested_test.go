package ooxml

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office/officetest"
)

// A table inside a cell is a grid inside the cell's div: the outer
// table and everything around the inner one stay.
func TestNestedTableRead(t *testing.T) {
	inner := `<w:tbl><w:tblPr/><w:tblGrid><w:gridCol w:w="1000"/><w:gridCol w:w="1000"/></w:tblGrid>` +
		`<w:tr>` + tc("Inner A", "") + tc("Inner B", "") + `</w:tr><w:tr>` + tc("Inner C", "") + tc("Inner D", "") + `</w:tr></w:tbl>`
	body := `<w:tbl><w:tblPr/><w:tblGrid><w:gridCol w:w="3000"/><w:gridCol w:w="3000"/></w:tblGrid>` +
		`<w:tr>` + tc("Outer top left", "") + `<w:tc><w:tcPr/>` + inner + `<w:p><w:r><w:t>Caption under the inner table</w:t></w:r></w:p></w:tc></w:tr>` +
		`<w:tr>` + tc("Outer bottom left", "") + tc("Outer bottom right", "") + `</w:tr></w:tbl><w:p><w:r><w:t>After.</w:t></w:r></w:p>`
	got := readBody(t, body)
	for _, want := range []string{"Outer top left", "Inner A", "Inner D", "Caption under the inner table", "Outer bottom right"} {
		if !strings.Contains(got, want) {
			t.Errorf("lost %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "=raw") {
		t.Errorf("a raw block:\n%s", got)
	}
}

// A grid with a grid in a cell writes and reads back — the inner
// grid, one shaded header row, as the pipe table it now is (its
// cell's background kept), stably — and an imported one unedited
// keeps its bytes.
func TestNestedTableRoundTrip(t *testing.T) {
	const src = `::: {table=grid columns="5cm 5cm"}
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
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	out := export(t, b)
	plain, err := Read(out, Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := `::: {table=grid columns="5cm 5cm"}
::: {table=row}
::: {table=cell}
Outer
:::

::: {table=cell}
{columns="2cm 2cm"}
| {background="#d9e2f3"} A | B |
|---|---|

Caption
:::
:::
:::

After.
`
	if plain.Content != want {
		t.Errorf("read back:\n%s\nwant:\n%s", plain.Content, want)
	}
	again, err := Read(export(t, plain), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if again.Content != want {
		t.Errorf("second read back:\n%s\nwant:\n%s", again.Content, want)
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
