package odf

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/internal/office/officetest"
)

// gridded is a small ODT with a colofon table: no header row, two set
// columns, a title cell across both, rows of a fixed height with a
// photo (a picture anchored in its paragraph) beside a cell of several
// paragraphs (a name, a role, a link, an empty line), the cells with a
// background, a border and padding of their own.
func gridded(t *testing.T) []byte {
	png := officetest.PNG(40, 60)
	content := `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content ` + rootNS + `>
  <office:automatic-styles>
    <style:style style:name="Board" style:family="table"><style:table-properties style:width="5cm" table:align="margins"/></style:style>
    <style:style style:name="Board.A" style:family="table-column"><style:table-column-properties style:column-width="1.5cm"/></style:style>
    <style:style style:name="Board.B" style:family="table-column"><style:table-column-properties style:column-width="3.5cm"/></style:style>
    <style:style style:name="Board.1" style:family="table-row"><style:table-row-properties style:min-row-height="0.45cm"/></style:style>
    <style:style style:name="Board.2" style:family="table-row"><style:table-row-properties style:row-height="1.65cm"/></style:style>
    <style:style style:name="Board.A1" style:family="table-cell"><style:table-cell-properties fo:background-color="#e4f2f4" fo:padding="0.1cm" fo:border="none" fo:border-bottom="0.035cm solid #469fbe"/></style:style>
    <style:style style:name="P1" style:family="paragraph" style:parent-style-name="Standard"><style:text-properties fo:font-size="8pt" fo:font-weight="bold"/></style:style>
    <style:style style:name="P2" style:family="paragraph" style:parent-style-name="Standard"><style:text-properties fo:font-size="7pt"/></style:style>
    <style:style style:name="fr1" style:family="graphic" style:parent-style-name="Graphics"><style:graphic-properties style:horizontal-pos="center" style:horizontal-rel="paragraph"/></style:style>
  </office:automatic-styles>
  <office:body>
    <office:text>
      <table:table table:name="Board" table:style-name="Board">
        <table:table-column table:style-name="Board.A"/><table:table-column table:style-name="Board.B"/>
        <table:table-row table:style-name="Board.1"><table:table-cell table:style-name="Board.A1" table:number-columns-spanned="2" office:value-type="string"><text:p text:style-name="P1">Councillors</text:p></table:table-cell><table:covered-table-cell/></table:table-row>
        <table:table-row table:style-name="Board.2"><table:table-cell table:style-name="Board.A1" office:value-type="string"><text:p text:style-name="Standard"><draw:frame draw:style-name="fr1" draw:name="Photo1" text:anchor-type="paragraph" svg:width="1cm" svg:height="1.5cm" draw:z-index="1"><draw:image xlink:href="Pictures/ana.png" xlink:type="simple" xlink:show="embed" xlink:actuate="onLoad"/></draw:frame></text:p></table:table-cell><table:table-cell table:style-name="Board.A1" office:value-type="string"><text:p text:style-name="P1">Ana Example</text:p><text:p text:style-name="P2">(chair)</text:p><text:p text:style-name="P2"><text:a xlink:type="simple" xlink:href="mailto:ana@example.org">ana@example.org</text:a></text:p><text:p text:style-name="P2"/></table:table-cell></table:table-row>
      </table:table>
      <text:p text:style-name="Standard">After the board.</text:p>
    </office:text>
  </office:body>
</office:document-content>`
	styles := `<?xml version="1.0" encoding="UTF-8"?>
<office:document-styles ` + rootNS + `><office:styles>
<style:default-style style:family="paragraph"><style:text-properties fo:font-size="12pt"/></style:default-style>
<style:style style:name="Standard" style:family="paragraph"/>
<style:style style:name="Graphics" style:family="graphic"><style:graphic-properties style:wrap="none" style:vertical-pos="top" style:vertical-rel="paragraph"/></style:style>
</office:styles></office:document-styles>`
	manifest := `<?xml version="1.0" encoding="UTF-8"?>
<manifest:manifest xmlns:manifest="` + Manifest + `" manifest:version="1.3"><manifest:file-entry manifest:full-path="/" manifest:media-type="` + mimeODT + `"/><manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/><manifest:file-entry manifest:full-path="styles.xml" manifest:media-type="text/xml"/><manifest:file-entry manifest:full-path="Pictures/ana.png" manifest:media-type="image/png"/></manifest:manifest>`
	return officetest.Zip(t, true,
		office.Part{Name: "mimetype", Data: []byte(mimeODT)},
		office.Part{Name: "content.xml", Data: []byte(content)},
		office.Part{Name: "styles.xml", Data: []byte(styles)},
		office.Part{Name: "Pictures/ana.png", Data: png},
		office.Part{Name: "META-INF/manifest.xml", Data: []byte(manifest)})
}

const gridWant = `::: {#p1 table=grid name=Board columns="1.5cm 3.5cm"}
::: {table=row min-height=0.45cm}
::: {table=cell colspan=2 background="#e4f2f4" border-bottom="0.035cm #469fbe" padding=0.1cm}
{size=8pt bold=true}
Councillors
:::
:::

::: {table=row height=1.65cm}
::: {table=cell background="#e4f2f4" border-bottom="0.035cm #469fbe" padding=0.1cm}
![](assets/ana.png){width=1cm anchor=paragraph x=0cm y=0cm}
:::

::: {table=cell background="#e4f2f4" border-bottom="0.035cm #469fbe" padding=0.1cm}
{size=8pt bold=true}
Ana Example

{size=7pt}
(chair)

{size=7pt}
[ana@example.org](mailto:ana@example.org)

{=raw kind=text:p size=7pt}
:::
:::
:::`

func TestGridImport(t *testing.T) {
	b, err := Read(gridded(t), Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.Content, gridWant) {
		t.Errorf("content lacks\n%s\nin\n%s", gridWant, b.Content)
	}
}

func TestGridUnchangedIsIdentical(t *testing.T) {
	src := gridded(t)
	b, err := Read(src, Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := Export(b, &buf); err != nil {
		t.Fatal(err)
	}
	officetest.SameParts(t, src, buf.Bytes())
}

// An edit in a cell writes the table over (its columns, rows, cells and
// their looks as they were); the paragraph after it is kept.
func TestGridEdit(t *testing.T) {
	src := gridded(t)
	removed, added, out := edited(t, src, func(b *bundle.Bundle) {
		b.Content = strings.Replace(b.Content, "(chair)", "(vice-chair)", 1)
		b.Reparse()
	})
	was, is := changed(t, removed, added)
	if !strings.Contains(was, "(chair)") || !strings.Contains(is, "(vice-chair)") {
		t.Fatalf("not the table:\n%s\n%s", was, is)
	}
	b, err := Read(out, Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Replace(b.Content, "assets/2-ana.png", "assets/ana.png", 1) // (the picture embedded again, as frames' are)
	if want := strings.Replace(gridWant, "(chair)", "(vice-chair)", 1); !strings.Contains(got, want) {
		t.Errorf("read back lacks\n%s\nin\n%s", want, b.Content)
	}
}

// A fresh ODT writes the grid as a table that reads back the same.
func TestGridFresh(t *testing.T) {
	b, err := Read(gridded(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	b2, err := Read(export(t, b), Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(strings.Replace(gridWant, "#p1 ", "", 1), "\n\n{=raw kind=text:p size=7pt}", "", 1)
	if !strings.Contains(b2.Content, strings.Replace(want, "{#p1 ", "{", 1)) {
		t.Errorf("read back lacks\n%s\nin\n%s", want, b2.Content)
	}
}
