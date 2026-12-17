package render

import (
	"bytes"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
)

// rowsOf is a render's table rows (not a header drawn again), by
// their row number in the table.
func rowsOf(res *Result) map[int]Line {
	rows := map[int]Line{}
	for _, l := range res.Lines {
		if l.Kind == "row" && !l.Repeat {
			rows[l.Row] = l
		}
	}
	return rows
}

// markY is the Y of the first text mark on page holding word, or -1.
func markY(res *Result, page int, word string) float64 {
	if page >= len(res.Drawing.Pages) {
		return -1
	}
	for _, m := range res.Drawing.Pages[page].Marks {
		if tx, ok := m.(canvas.Text); ok && strings.Contains(tx.Text, word) {
			return tx.Y
		}
	}
	return -1
}

// A cell over rows prints over its rows: its content's height is
// shared over them (the second row grows), its box spans both, and
// its last lines sit in the second row's band. Printed as one row's
// height (the old intention-only span), the box would be the first
// row's height alone and every line would sit in it.
func TestRowspanPrintsAcrossRows(t *testing.T) {
	src := `{#tbl columns="3.2cm 3.2cm"}
| Tall | Side |
|---|---|
| one two three four five six seven eight nine ten eleven twelve thirteen fourteen | a |
| ^ | b |
`
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	res, err := PDF(b, &bytes.Buffer{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	rows := rowsOf(res)
	r1, r2 := rows[1], rows[2]
	if r1.Page != 1 || r2.Page != 1 {
		t.Fatalf("rows on pages %d, %d, want both on 1", r1.Page, r2.Page)
	}
	boxes := res.BoxesOf("tbl/r2c1")
	if len(boxes) != 1 {
		t.Fatalf("the spanned cell has %d boxes, want 1", len(boxes))
	}
	box := boxes[0]
	if math.Abs(box.H-(r1.H+r2.H)) > 1 {
		t.Errorf("the spanned cell's box is %.1f high, its rows together %.1f", box.H, r1.H+r2.H)
	}
	if r2.H <= rows[0].H {
		t.Errorf("the covered row is %.1f high, no taller than a plain row (%.1f): the span's height was not shared over its rows", r2.H, rows[0].H)
	}
	y := markY(res, 0, "fourteen")
	if y < r2.Y-1 || y > r2.Y+r2.H {
		t.Errorf("the spanned cell's last line is at %.1f, outside its second row's band %.1f..%.1f", y, r2.Y, r2.Y+r2.H)
	}
}

// A span's group that fits a page is kept on one page: as filler
// pushes the table down, the group's rows move together (the header
// is drawn again over them) rather than parting at the break.
func TestRowspanGroupKeptTogether(t *testing.T) {
	table := `{#tbl columns="3.2cm 3.2cm"}
| Tall | Side |
|---|---|
| one two three four five six seven eight nine ten eleven twelve thirteen fourteen | a |
| ^ | b |
| last | row |
`
	pushed := false
	for n := 0; n <= 60; n++ {
		var sb strings.Builder
		for i := 0; i < n; i++ {
			fmt.Fprintf(&sb, "Filler line %d.\n\n", i)
		}
		sb.WriteString(table)
		b, err := bundle.Parse(sb.String())
		if err != nil {
			t.Fatal(err)
		}
		res, err := PDF(b, &bytes.Buffer{}, Options{})
		if err != nil {
			t.Fatal(err)
		}
		rows := rowsOf(res)
		if rows[1].Page != rows[2].Page {
			t.Fatalf("with %d filler lines the span's rows parted: pages %d and %d", n, rows[1].Page, rows[2].Page)
		}
		if rows[0].Page == 1 && rows[1].Page == 2 {
			pushed = true
		}
	}
	if !pushed {
		t.Error("the group was never pushed whole to page 2: the break was never exercised")
	}
}

// A span's group taller than a page splits at the break: the cell is
// drawn in segments, its early lines on the first page and its late
// lines on the next.
func TestRowspanGroupTallerThanPageSplits(t *testing.T) {
	words := strings.TrimSpace(strings.Repeat("alpha bravo charlie delta echo foxtrot ", 30))
	src := fmt.Sprintf(`{#tbl columns="3cm 3cm"}
| Tall | Side |
|---|---|
| %s | a |
| ^ | b |
| ^ | c |
| ^ | d |
`, words)
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	res, err := PDF(b, &bytes.Buffer{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	rows := rowsOf(res)
	if rows[1].Page != 1 {
		t.Errorf("the group's first row is on page %d, want 1", rows[1].Page)
	}
	last := rows[4].Page
	if last < 2 {
		t.Errorf("the group's last row is on page %d, want a later page (the group should split, not overflow one page)", last)
	}
	if markY(res, 0, "alpha") < 0 {
		t.Error("no early line of the spanned cell on page 1")
	}
	if markY(res, last-1, "foxtrot") < 0 {
		t.Error("no late line of the spanned cell on its last page: the cell did not continue over the break")
	}
}
