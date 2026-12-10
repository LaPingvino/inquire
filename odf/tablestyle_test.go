package odf

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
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
