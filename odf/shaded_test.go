package odf

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/internal/office/officetest"
)

// A table with a header row whose cells are shaded is a grid, which
// keeps the shading (a pipe table would drop it).
func TestShadedHeaderODT(t *testing.T) {
	content := `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content ` + rootNS + `>
  <office:automatic-styles>
    <style:style style:name="T.A1" style:family="table-cell"><style:table-cell-properties fo:background-color="#d9e2f3"/></style:style>
  </office:automatic-styles>
  <office:body><office:text>
    <table:table table:name="Table1"><table:table-column table:number-columns-repeated="2"/>
      <table:table-header-rows><table:table-row><table:table-cell table:style-name="T.A1" office:value-type="string"><text:p>Name</text:p></table:table-cell><table:table-cell table:style-name="T.A1" office:value-type="string"><text:p>Value</text:p></table:table-cell></table:table-row></table:table-header-rows>
      <table:table-row><table:table-cell office:value-type="string"><text:p>a</text:p></table:table-cell><table:table-cell office:value-type="string"><text:p>1</text:p></table:table-cell></table:table-row>
    </table:table>
  </office:text></office:body>
</office:document-content>`
	manifest := `<?xml version="1.0" encoding="UTF-8"?>
<manifest:manifest xmlns:manifest="` + Manifest + `" manifest:version="1.3"><manifest:file-entry manifest:full-path="/" manifest:media-type="` + mimeODT + `"/><manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/></manifest:manifest>`
	src := officetest.Zip(t, true,
		office.Part{Name: "mimetype", Data: []byte(mimeODT)},
		office.Part{Name: "content.xml", Data: []byte(content)},
		office.Part{Name: "META-INF/manifest.xml", Data: []byte(manifest)})
	b, err := Read(src, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"header-rows=1", "::: {table=cell background=\"#d9e2f3\"}\nName"} {
		if !strings.Contains(b.Content, want) {
			t.Errorf("no %q:\n%s", want, b.Content)
		}
	}
}
