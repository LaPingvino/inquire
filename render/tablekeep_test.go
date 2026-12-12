package render

import (
	"strings"
	"testing"
)

// fareRows are n rows of a fare table.
func fareRows(n int) string {
	var b strings.Builder
	b.WriteString("| Route | Price |\n|---|---|\n")
	for i := range n {
		b.WriteString("| Trafaria " + string(rune('A'+i%26)) + " | €1.50 |\n")
	}
	return b.String()
}

// A table kept together goes to the next page whole when it does not fit
// where the text has got to (Muĉjo's single tickets); taller than a page
// it is split, said (keep_too_tall), its header row drawn again at the
// top of the next page.
func TestTableKeepTogether(t *testing.T) {
	for gap := 60; gap < 200; gap += 10 {
		res := keepDoc(t, "", gap, "### Single tickets\n\n{#t keep-together=true}\n"+fareRows(6))
		if len(res.BoxesOf("t")) != 1 {
			t.Fatalf("gap %d: the kept table is on %d pages", gap, len(res.BoxesOf("t")))
		}
		head := res.BoxesOf("t/r1c1")
		if head[0].Page != res.BoxesOf("t")[0].Page {
			t.Fatalf("gap %d: header apart", gap)
		}
	}
	res := keepDoc(t, "", 20, "{#t keep-together=true}\n"+fareRows(30))
	warned := false
	for _, w := range res.Warnings {
		warned = warned || w.Code == "keep_too_tall"
	}
	if !warned {
		t.Error("a kept table taller than a page is not said")
	}
	pages := map[int]int{}
	for _, b := range res.Boxes {
		if b.ID == "t/r1c1" {
			pages[b.Page]++
		}
	}
	if len(res.BoxesOf("t")) < 2 {
		t.Fatal("the tall table did not split")
	}
	// the header row (told once) and a page's first text under the repeated header
	p2 := res.BoxesOf("t")[1]
	found := false
	for _, tx := range texts(res.Drawing.Pages[p2.Page-1]) {
		if tx.Text == "Route" && tx.Y < p2.Y+20 {
			found = true
		}
	}
	if !found {
		t.Error("the header row is not drawn again at the next page's top")
	}
}

// A table style's keep-together keeps every table in it together, and a
// heading goes with the table after it (its header and first row).
func TestTableStyleKeep(t *testing.T) {
	for gap := 60; gap < 200; gap += 10 {
		res := keepDoc(t, "[styles.table.Kept]\nkeep-together = true\n", gap, "{.Kept #t}\n"+fareRows(6))
		if len(res.BoxesOf("t")) != 1 {
			t.Fatalf("gap %d: the table style's keep-together does not hold", gap)
		}
		res = keepDoc(t, "", gap, "### Fares {#h}\n\n{#t}\n"+fareRows(12))
		if h, r := res.BoxesOf("h"), res.BoxesOf("t/r2c1"); h[len(h)-1].Page != r[0].Page {
			t.Fatalf("gap %d: the heading on page %d, the table's first row on %d", gap, h[len(h)-1].Page, r[0].Page)
		}
	}
}
