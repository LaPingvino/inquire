package ooxml

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/internal/office"
)

// docxOfStyles is docxOf with a styles part.
func docxOfStyles(t *testing.T, body, styles string) []byte {
	t.Helper()
	return docxOf(t, body, W, R, office.Part{Name: "word/styles.xml", Data: []byte(styles)})
}

// A grid keeps its table style's name, Word's Table Grid too when the
// file defines it (its borders are the grid's), and the style is in
// styles.toml.
func TestGridKeepsTableGrid(t *testing.T) {
	styles := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:styles xmlns:w="` + W + `"><w:style w:type="table" w:styleId="TableGrid"><w:name w:val="Table Grid"/><w:tblPr><w:tblBorders>` +
		`<w:top w:val="single" w:sz="4" w:space="0" w:color="auto"/><w:left w:val="single" w:sz="4" w:space="0" w:color="auto"/>` +
		`<w:bottom w:val="single" w:sz="4" w:space="0" w:color="auto"/><w:right w:val="single" w:sz="4" w:space="0" w:color="auto"/>` +
		`<w:insideH w:val="single" w:sz="4" w:space="0" w:color="auto"/><w:insideV w:val="single" w:sz="4" w:space="0" w:color="auto"/>` +
		`</w:tblBorders></w:tblPr></w:style></w:styles>`
	cell := func(text, pr string) string {
		return `<w:tc><w:tcPr>` + pr + `</w:tcPr><w:p><w:r><w:t>` + text + `</w:t></w:r></w:p></w:tc>`
	}
	body := `<w:tbl><w:tblPr><w:tblStyle w:val="TableGrid"/></w:tblPr><w:tblGrid><w:gridCol w:w="3000"/><w:gridCol w:w="3000"/></w:tblGrid>` +
		`<w:tr>` + cell("Across", `<w:gridSpan w:val="2"/>`) + `</w:tr><w:tr>` + cell("a", "") + cell("b", "") + `</w:tr></w:tbl>`
	b, err := Read(docxOfStyles(t, body, styles), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.Content, "::: TableGrid {table=grid") {
		t.Errorf("no TableGrid grid:\n%s", b.Content)
	}
	if !b.Styles.Has("table", "TableGrid") {
		t.Errorf("no TableGrid in styles")
	}
}
