package odf

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/edit"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/internal/office/officetest"
)

// messy is a small "client" ODT written by hand the way word processors
// write them: declarations and tracked changes at the start, soft page
// breaks, automatic styles over named ones, empty paragraphs, a section,
// a field InQuire does not know, a text frame (a block of its own).
func messy(t *testing.T) []byte {
	content := `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content ` + rootNS + `>
  <office:automatic-styles>
    <style:style style:name="P1" style:family="paragraph" style:parent-style-name="Text_20_body"><style:paragraph-properties fo:text-align="justify"/></style:style>
    <style:style style:name="T1" style:family="text"><style:text-properties fo:font-weight="bold"/></style:style>
  </office:automatic-styles>
  <office:body>
    <office:text>
      <text:tracked-changes>
        <text:changed-region text:id="ct1"><text:insertion><office:change-info><dc:creator>Ana</dc:creator><dc:date>2026-05-01T10:00:00</dc:date></office:change-info></text:insertion></text:changed-region>
      </text:tracked-changes>
      <text:sequence-decls><text:sequence-decl text:display-outline-level="0" text:name="Table"/></text:sequence-decls>
      <text:h text:style-name="Heading_20_1" text:outline-level="1">Intro<text:soft-page-break/>duction</text:h>
      <text:p text:style-name="P1"><text:bookmark text:name="start"/>Split <text:span text:style-name="T1">runs</text:span> on page <text:page-number>3</text:page-number>, dated <text:date text:date-value="2026-05-01">1 May 2026</text:date>, <text:change-start text:change-id="ct1"/>inserted<text:change-end text:change-id="ct1"/>.</text:p>
      <text:soft-page-break/>
      <text:p text:style-name="Standard"/>
      <text:section text:name="Section1"><text:p>In a section</text:p></text:section>
      <text:p>A frame: <draw:frame draw:name="Shape"><draw:text-box><text:p>boxed</text:p></draw:text-box></draw:frame></text:p>
      <text:p text:style-name="Standard">The end.</text:p>
    </office:text>
  </office:body>
</office:document-content>`
	styles := `<?xml version="1.0" encoding="UTF-8"?>
<office:document-styles ` + rootNS + `><office:styles>
<style:style style:name="Standard" style:family="paragraph"><style:text-properties fo:font-size="12pt"/></style:style>
<style:style style:name="Text_20_body" style:display-name="Text body" style:family="paragraph" style:parent-style-name="Standard"><style:paragraph-properties fo:margin-bottom="0.247cm"/></style:style>
<style:style style:name="Heading_20_1" style:display-name="Heading 1" style:family="paragraph" style:parent-style-name="Standard" style:default-outline-level="1"><style:text-properties fo:font-size="18pt" fo:font-weight="bold"/></style:style>
</office:styles></office:document-styles>`
	manifest := `<?xml version="1.0" encoding="UTF-8"?>
<manifest:manifest xmlns:manifest="` + Manifest + `" manifest:version="1.3"><manifest:file-entry manifest:full-path="/" manifest:media-type="` + mimeODT + `"/><manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/><manifest:file-entry manifest:full-path="styles.xml" manifest:media-type="text/xml"/></manifest:manifest>`
	return officetest.Zip(t, true,
		office.Part{Name: "mimetype", Data: []byte(mimeODT)},
		office.Part{Name: "content.xml", Data: []byte(content)},
		office.Part{Name: "styles.xml", Data: []byte(styles)},
		office.Part{Name: "META-INF/manifest.xml", Data: []byte(manifest)})
}

func TestMessyImport(t *testing.T) {
	b, err := Read(messy(t), Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	want := `# Introduction {#p1}

{.Text_20_body #start align=justify}
Split *runs* on page {{page}}, dated §BT§<!--inquire:text:date (start)--><text:date text:date-value="2026-05-01">§BT§{=odt}1 May 2026§BT§<!--inquire:text:date (end)--></text:date>§BT§{=odt}, {++inserted++}{author=Ana date=2026-05-01T10:00:00}.

{=raw #p3 kind=text:p}

{#p4}
In a section

::: {#Shape frame=Shape}
{#Shape-p1}
boxed
:::

{#p5}
A frame:

{#p6}
The end.
`
	want = strings.ReplaceAll(want, "§BT§", "`")
	if b.Content != want {
		t.Errorf("content:\n%s\nwant:\n%s", b.Content, want)
	}
}

// A section's paragraphs are read as body blocks; an edit inside keeps
// the section, and deleting its only paragraph still writes valid XML.
func TestSectionBlocks(t *testing.T) {
	_, added, out := edited(t, messy(t), func(b *bundle.Bundle) {
		if err := edit.Set(b, "#p4", "Edited in a section"); err != nil {
			t.Fatal(err)
		}
	})
	if len(added) != 1 || !strings.Contains(added[0], `<text:section text:name="Section1"><text:p>Edited in a section</text:p></text:section>`) {
		t.Errorf("added %v", added)
	}
	_, _, out = edited(t, out, func(b *bundle.Bundle) {
		if err := edit.Delete(b, "#p4"); err != nil {
			t.Fatal(err)
		}
	})
	back, err := Read(out, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(back.Content, "section") || !strings.Contains(back.Content, "The end.") {
		t.Errorf("after delete:\n%s", back.Content)
	}
}
