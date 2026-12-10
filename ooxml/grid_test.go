package ooxml

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// boardGrid is a colofon table as a grid: set columns, a title across
// both, a cell merged over two rows, rows of a set height, cells with a
// look and several paragraphs.
const boardGrid = `::: {table=grid columns="1.5cm 3.5cm"}
::: {table=row min-height=0.45cm}
::: {table=cell colspan=2 background="#e4f2f4" padding-top=0.1cm}
{size=8pt}
Councillors
:::
:::

::: {table=row height=1.65cm}
::: {table=cell rowspan=2 border-bottom="1pt #469fbe" valign=middle}
Photo
:::

::: {table=cell}
{size=8pt color="#336699"}
Ana Example

{size=7pt}
(chair)
:::
:::

::: {table=row}
::: {table=cell}
Ben Example
:::
:::
:::

After the board.
`

func TestGridFreshDOCX(t *testing.T) {
	b, err := bundle.Parse(boardGrid)
	if err != nil {
		t.Fatal(err)
	}
	out := export(t, b)
	b2, err := Read(out, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b2.Content, strings.TrimSuffix(boardGrid, "\n")) {
		t.Errorf("read back:\n%s\nwant:\n%s", b2.Content, boardGrid)
	}
}
