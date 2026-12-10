package ooxml

import (
	"strings"
	"testing"
)

// The cell a horizontal merge covers is not a cell: a gridSpan with the
// covered empty cell left after it, a legacy hMerge, or both, read as
// one cell across two columns, "Right" in the third.
func TestHorizontalMergeCovered(t *testing.T) {
	empty := func(pr string) string { return `<w:tc><w:tcPr>` + pr + `</w:tcPr><w:p/></w:tc>` }
	for name, row := range map[string]string{
		"extra":  tc("Merged", `<w:gridSpan w:val="2"/>`) + empty("") + tc("Right", ""),
		"hMerge": tc("Merged", `<w:hMerge w:val="restart"/>`) + empty(`<w:hMerge/>`) + tc("Right", ""),
		"both":   tc("Merged", `<w:gridSpan w:val="2"/><w:hMerge w:val="restart"/>`) + empty(`<w:hMerge/>`) + tc("Right", ""),
	} {
		body := `<w:tbl><w:tblPr/><w:tblGrid><w:gridCol w:w="2880"/><w:gridCol w:w="2880"/><w:gridCol w:w="2880"/></w:tblGrid>` +
			`<w:tr>` + row + `</w:tr><w:tr>` + tc("a1", "") + tc("a2", "") + tc("a3", "") + `</w:tr></w:tbl>`
		got := readBody(t, body)
		want := "::: {table=row}\n::: {table=cell colspan=2}\nMerged\n:::\n\n::: {table=cell}\nRight\n:::\n:::"
		if !strings.Contains(got, want) {
			t.Errorf("%s:\n%s", name, got)
		}
	}
}

// A cell an hMerge continues into that has text of its own keeps it,
// after the merged cell's.
func TestHorizontalMergeKeepsText(t *testing.T) {
	body := `<w:tbl><w:tblPr/><w:tblGrid><w:gridCol w:w="2880"/><w:gridCol w:w="2880"/><w:gridCol w:w="2880"/></w:tblGrid>` +
		`<w:tr>` + tc("Merged", `<w:hMerge w:val="restart"/>`) + tc("Hidden", `<w:hMerge/>`) + tc("Right", "") + `</w:tr>` +
		`<w:tr>` + tc("a1", "") + tc("a2", "") + tc("a3", "") + `</w:tr></w:tbl>`
	got := readBody(t, body)
	want := "::: {table=cell colspan=2}\nMerged\n\nHidden\n:::\n\n::: {table=cell}\nRight\n:::\n:::"
	if !strings.Contains(got, want) {
		t.Errorf("got:\n%s", got)
	}
}
