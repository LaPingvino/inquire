package render

import (
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

// A table style keeps the header row's default bold unless it says
// otherwise: header-bold = false, or a weight of its cells' own
// (handover 114: a tinted table style lost its header's bold).
func TestTableStyleKeepsHeaderBold(t *testing.T) {
	for _, c := range []struct {
		style string
		plain bool
	}{
		{"", false},
		{"background = \"#DDE8F0\"\n", false},
		{"header-bold = true\n", false},
		{"header-bold = false\n", true},
		{"weight = \"light\"\n", true},
		{"bold = false\n", true},
		{"bold = true\n", false},
	} {
		src := "+++\n[styles.table.Tinted]\n" + c.style + "+++\n{.Tinted}\n| Head A | Head B |\n|---|---|\n| one | two |\n"
		b, err := bundle.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		var tbl *model.Block
		model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
			if bl.Kind == model.Table {
				tbl = bl
			}
			return true
		})
		if tbl == nil {
			t.Fatalf("%q: no table", c.style)
		}
		r := &renderer{b: b}
		if got := r.tableLook(tbl, "").HeaderPlain; got != c.plain {
			t.Errorf("style %q: header plain %v, want %v", c.style, got, c.plain)
		}
	}
}
