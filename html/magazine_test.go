package html

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

func writeSrc(t *testing.T, src string) string {
	t.Helper()
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := Write(b, &buf, Options{}); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// A drop cap is CSS initial-letter, on the style's class and on a
// paragraph's own data-drop-cap; a table style's backgrounds tile
// its cells and header, a cell's own background is its style; a
// barcode field is its bars inline.
func TestMagazineHTML(t *testing.T) {
	out := writeSrc(t, `+++
[styles.paragraph.Lead]
drop-cap = 3
[styles.table.Tiles]
background = "#ddeeff"
header-background = "#224466"
padding = "8pt"
+++
{.Lead}
The harbour wakes.

{drop-cap=2}
Another start.

{.Tiles}
| Name | Value |
|------|-------|
| {background=#f2a541} Wide | two |

{{barcode:5901234123457}}
`)
	for _, want := range []string{
		`.Lead::first-letter { initial-letter: 3; }`,
		`[data-drop-cap="2"]::first-letter { initial-letter: 2; }`,
		`table.Tiles th, table.Tiles td { background-color: #ddeeff; }`,
		`table.Tiles th { background-color: #224466; }`,
		`table.Tiles th { color: #ffffff; }`,
		`style="background-color: #f2a541"`,
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 115 55"`,
		`aria-label="Barcode 5901234123457"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	// and the cell background reads back
	rb, err := Read(strings.NewReader(out), int64(len(out)), ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, blk := range rb.Doc.Blocks {
		if blk.HasCellBackgrounds() && blk.CellBackgroundAt(1, 0) == "#f2a541" {
			found = true
		}
	}
	if !found {
		t.Errorf("cell background did not read back: %+v", rb.Doc.Blocks)
	}
}
