package ooxml

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// tc is a cell of one paragraph of text, pr its w:tcPr's inside.
func tc(text, pr string) string {
	return `<w:tc><w:tcPr>` + pr + `</w:tcPr><w:p><w:r><w:t>` + text + `</w:t></w:r></w:p></w:tc>`
}

// Shaded cells (a header row in a colour of its own) make a grid, which
// keeps the shading: a pipe table has no room for it.
func TestShadedCellsRead(t *testing.T) {
	shd := `<w:shd w:val="clear" w:color="auto" w:fill="D9E2F3"/>`
	body := `<w:tbl><w:tblPr/><w:tblGrid><w:gridCol w:w="3000"/><w:gridCol w:w="3000"/></w:tblGrid>` +
		`<w:tr><w:trPr><w:tblHeader/></w:trPr>` + tc("Name", shd) + tc("Value", shd) + `</w:tr>` +
		`<w:tr>` + tc("a", "") + tc("1", "") + `</w:tr></w:tbl>`
	got := readBody(t, body)
	for _, want := range []string{`header-rows=1`, `::: {table=cell background="#d9e2f3"}` + "\nName"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q:\n%s", want, got)
		}
	}
	b, err := bundle.Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := Read(export(t, b), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if b2.Content != got {
		t.Errorf("round trip:\n%s\nwant:\n%s", b2.Content, got)
	}
}
