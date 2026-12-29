package ooxml

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/internal/office/officetest"
)

// messy is a small "client" DOCX written by hand the way word processors
// write them: whitespace between elements, split runs with rsids, empty
// paragraphs, body-level bookmarks and proofing marks, a content
// control, fields, a drawing that is not a picture, a section break in a
// paragraph and the final section properties.
func messy(t *testing.T) []byte {
	doc := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:wpc="http://schemas.microsoft.com/office/word/2010/wordprocessingCanvas" xmlns:w="` + W + `" xmlns:r="` + R + `" xmlns:wp="` + WP + `" xmlns:a="` + A + `" xmlns:w14="http://schemas.microsoft.com/office/word/2010/wordml" xmlns:mc="` + MC + `" mc:Ignorable="w14">
  <w:body>
    <w:sdt><w:sdtPr><w:docPartObj><w:docPartGallery w:val="Table of Contents"/></w:docPartObj></w:sdtPr><w:sdtContent><w:p><w:r><w:t>Contents</w:t></w:r></w:p></w:sdtContent></w:sdt>
    <w:p w:rsidR="00A1" w:rsidRDefault="00A1"><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:bookmarkStart w:id="0" w:name="_Toc1"/><w:r w:rsidRPr="00B2"><w:t>Intro</w:t></w:r><w:r><w:t>duction</w:t></w:r><w:bookmarkEnd w:id="0"/></w:p>
    <w:bookmarkStart w:id="1" w:name="start"/>
    <w:proofErr w:type="spellStart"/>
    <w:p w:rsidR="00A1" w:rsidP="00C3"><w:pPr><w:spacing w:after="120"/><w:jc w:val="both"/></w:pPr><w:r w:rsidR="00D4"><w:rPr><w:rFonts w:ascii="Georgia" w:hAnsi="Georgia"/><w:sz w:val="24"/></w:rPr><w:t xml:space="preserve">Split </w:t></w:r><w:r w:rsidR="00E5"><w:rPr><w:rFonts w:ascii="Georgia" w:hAnsi="Georgia"/><w:b/><w:sz w:val="24"/></w:rPr><w:t>runs</w:t></w:r><w:r><w:rPr><w:rFonts w:ascii="Georgia" w:hAnsi="Georgia"/><w:sz w:val="24"/></w:rPr><w:t xml:space="preserve"> on page </w:t></w:r><w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText xml:space="preserve"> PAGE </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r><w:t>3</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r><w:r><w:t xml:space="preserve">, dated </w:t></w:r><w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText xml:space="preserve"> CREATEDATE \@ "d MMMM yyyy" </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r><w:t>1 May 2026</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r><w:r><w:t>.</w:t></w:r></w:p>
    <w:bookmarkEnd w:id="1"/>
    <w:p/>
    <w:p><w:r><w:t xml:space="preserve">A chart: </w:t></w:r><w:r><w:drawing><wp:inline><wp:extent cx="100" cy="100"/><wp:docPr id="7" name="Chart 1"/><a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/chart"><c:chart xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart" r:id="rId99"/></a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>
    <w:p><w:pPr><w:sectPr><w:pgSz w:w="11906" w:h="16838"/></w:sectPr></w:pPr></w:p>
    <w:p><w:pPr><w:pStyle w:val="ListParagraph"/><w:numPr><w:ilvl w:val="0"/><w:numId w:val="5"/></w:numPr></w:pPr><w:r><w:t>Item one</w:t></w:r></w:p>
    <w:p><w:pPr><w:pStyle w:val="ListParagraph"/><w:numPr><w:ilvl w:val="0"/><w:numId w:val="5"/></w:numPr></w:pPr><w:r><w:t>Item two</w:t></w:r></w:p>
    <w:tbl><w:tblPr><w:tblStyle w:val="TableGrid"/></w:tblPr><w:tblGrid><w:gridCol/><w:gridCol/></w:tblGrid><w:tr><w:tc><w:tcPr><w:gridSpan w:val="2"/></w:tcPr><w:p><w:r><w:t>Merged</w:t></w:r></w:p></w:tc></w:tr></w:tbl>
    <w:p><w:r><w:t>The end.</w:t></w:r></w:p>
    <w:sectPr><w:pgSz w:w="12240" w:h="15840"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440" w:header="720" w:footer="720" w:gutter="0"/></w:sectPr>
  </w:body>
</w:document>`
	styles := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:styles xmlns:w="` + W + `"><w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:ascii="Calibri" w:hAnsi="Calibri"/><w:sz w:val="22"/></w:rPr></w:rPrDefault></w:docDefaults>
<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/><w:qFormat/></w:style>
<w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:pPr><w:keepNext/><w:spacing w:before="240"/><w:outlineLvl w:val="0"/></w:pPr><w:rPr><w:b/><w:sz w:val="32"/></w:rPr></w:style>
<w:style w:type="paragraph" w:styleId="ListParagraph"><w:name w:val="List Paragraph"/><w:basedOn w:val="Normal"/><w:pPr><w:ind w:left="720"/></w:pPr></w:style>
<w:style w:type="table" w:default="1" w:styleId="TableNormal"><w:name w:val="Normal Table"/></w:style>
</w:styles>`
	numbering := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:numbering xmlns:w="` + W + `"><w:abstractNum w:abstractNumId="3"><w:lvl w:ilvl="0"><w:start w:val="1"/><w:numFmt w:val="decimal"/><w:lvlText w:val="%1."/></w:lvl></w:abstractNum><w:num w:numId="5"><w:abstractNumId w:val="3"/></w:num></w:numbering>`
	ct := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="` + CT + `"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/><Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/><Override PartName="/word/numbering.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.numbering+xml"/></Types>`
	rootRels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="` + PR + `"><Relationship Id="rId1" Type="` + relDoc + `" Target="word/document.xml"/></Relationships>`
	docRels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="` + PR + `"><Relationship Id="rId1" Type="` + relStyles + `" Target="styles.xml"/><Relationship Id="rId2" Type="` + relNumbering + `" Target="numbering.xml"/></Relationships>`
	return officetest.Zip(t, false,
		office.Part{Name: "[Content_Types].xml", Data: []byte(ct)},
		office.Part{Name: "_rels/.rels", Data: []byte(rootRels)},
		office.Part{Name: "word/document.xml", Data: []byte(doc)},
		office.Part{Name: "word/_rels/document.xml.rels", Data: []byte(docRels)},
		office.Part{Name: "word/styles.xml", Data: []byte(styles)},
		office.Part{Name: "word/numbering.xml", Data: []byte(numbering)})
}

func TestMessyImport(t *testing.T) {
	b, err := Read(messy(t), Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	want := `{=raw #p1 kind=w:sdt text=Contents}

# Introduction {#p2}

{#start align=justify space-after=6pt}
[Split *runs* on page ]{font=Georgia size=12pt}{{page}}, dated §BT§<!--inquire:field:CREATEDATE \@ "d MMMM yyyy" (start)--><w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText xml:space="preserve"> CREATEDATE \@ &#34;d MMMM yyyy&#34; </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r>§BT§{=openxml}1 May 2026§BT§<!--inquire:field:CREATEDATE \@ "d MMMM yyyy" (end)--><w:r><w:fldChar w:fldCharType="end"/></w:r>§BT§{=openxml}.

{=raw #p4 kind=w:p}

{#p5}
A chart: §BT§<!--inquire:w:drawing--><w:drawing><wp:inline><wp:extent cx="100" cy="100"/><wp:docPr id="7" name="Chart 1"/><a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/chart"><c:chart r:id="rId99"/></a:graphicData></a:graphic></wp:inline></w:drawing>§BT§{=openxml}

{=raw #p6 kind=w:sectPr}

{#p7}
1. Item one
2. Item two

::: {#p9 table=grid}
::: {table=row}
::: {table=cell colspan=2}
Merged
:::
:::
:::

{#p10}
The end.
`
	want = strings.ReplaceAll(want, "§BT§", "`")
	if b.Content != want {
		t.Errorf("content:\n%s\nwant:\n%s", b.Content, want)
	}
	idx, err := office.ReadIndex(b.Files[office.IndexFile])
	if err != nil {
		t.Fatal(err)
	}
	if e := idx.ByID()["start"]; e == nil || len(e.Carried) == 0 || e.Carried[0] != `field:CREATEDATE \@ "d MMMM yyyy" (start)` {
		t.Errorf("carried pieces of #start: %+v", e)
	}
}
