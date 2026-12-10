package ooxml

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office/officetest"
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

// A DOCX's grid unedited is its own bytes; a cell's text edited writes
// the table anew (one unit) and leaves the paragraph after it.
func TestGridPassthroughDOCX(t *testing.T) {
	b, err := bundle.Parse(boardGrid)
	if err != nil {
		t.Fatal(err)
	}
	src := export(t, b)
	b2, err := Read(src, Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := Export(b2, &buf); err != nil {
		t.Fatal(err)
	}
	officetest.SameParts(t, src, buf.Bytes())

	removed, added, _ := edited(t, src, func(b *bundle.Bundle) {
		b.Content = strings.Replace(b.Content, "Ben Example", "Cy Example", 1)
		b.Reparse()
	})
	if len(removed) != 1 || len(added) != 1 || !strings.HasPrefix(removed[0], "<w:tbl>") ||
		strings.Replace(removed[0], "Ben Example", "Cy Example", 1) != added[0] {
		t.Errorf("the edit changed more than the cell's text:\nremoved %q\nadded %q", removed, added)
	}
}

// A frame waiting for the paragraph after it does not go into the next
// frame's table: each stays a frame of its own.
func TestFrameBeforeFrameWithGrid(t *testing.T) {
	b, err := bundle.Parse(`::: {#Masthead frame=Masthead}
Alpha Gazette
:::

::: {#Colophon frame=Colophon}
::: {table=grid columns="2cm 3cm"}
::: {table=row}
::: {table=cell}
Editor
:::

::: {table=cell}
Ana Example
:::
:::
:::
:::

Body text.
`)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := Read(export(t, b), Options{})
	if err != nil {
		t.Fatal(err)
	}
	masthead := strings.Index(b2.Content, "frame=Masthead")
	colophon := strings.Index(b2.Content, "frame=Colophon")
	alpha := strings.Index(b2.Content, "Alpha Gazette")
	if masthead < 0 || colophon < 0 || alpha < masthead || alpha > colophon && colophon > masthead {
		t.Errorf("the first frame went into the second:\n%s", b2.Content)
	}
}
