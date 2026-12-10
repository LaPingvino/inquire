//nolint:lll // office XML written out as Word, LibreOffice and PowerPoint write it
package workbook

// CertificateDOCX is a certificate for a children's class, made for
// mail merge: Word MERGEFIELDs (a complex field and a simple one), a
// {{title}} Word split over two runs in the header, a {{content}}
// paragraph where a text is poured, an {{#if}} paragraph, a content
// control bound by its tag to data.place, {{date}} and {{author}}.
func CertificateDOCX() []byte {
	s := English
	mergeField := func(name string) string {
		return `<w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText xml:space="preserve"> MERGEFIELD ` + name +
			` \* MERGEFORMAT </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r>` +
			run("«"+name+"»", "<w:b/>") + `<w:r><w:fldChar w:fldCharType="end"/></w:r>`
	}
	body := para(s.Title, "", run("Certificate of Participation", "")) +
		para("", `<w:jc w:val="center"/>`, run("This certificate is given to ", ""), mergeField("name"),
			run(" for taking part in the class ", ""),
			`<w:fldSimple w:instr=" MERGEFIELD class "><w:r><w:t>«class»</w:t></w:r></w:fldSimple>`, run(".", "")) +
		para("", "", run("{{content}}", "")) +
		para("", `<w:jc w:val="center"/>`, run("{{#if teacher}}Teacher: ", ""), run("{{data.teacher}}", "<w:i/>"), run("{{/if}}", "")) +
		para("", `<w:jc w:val="center"/>`, run("Place: ", ""), `<w:sdt>`+sdtPr(Sample, "Place", "data.place", 401, `<w:text/>`)+
			`<w:sdtContent>`+plcRun(Sample, "Click or tap here to enter text.")+`</w:sdtContent></w:sdt>`) +
		para("", `<w:jc w:val="center"/>`, run("Given on {{date}}.", "")) +
		`<w:sectPr><w:headerReference w:type="default" r:id="rIdHeader"/><w:footerReference w:type="default" r:id="rIdFooter"/>` +
		`<w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440" w:header="708" w:footer="708" w:gutter="0"/></w:sectPr>`
	doc := xmlHead + `<w:document ` + docNS + `><w:body>` + body + `</w:body></w:document>`
	header := xmlHead + `<w:hdr ` + docNS + `>` + para(s.Header, "", run("{{ti", ""), run("tle}}", "<w:b/>"), run(" — {{date}}", "")) + `</w:hdr>`
	footer := xmlHead + `<w:ftr ` + docNS + `>` + para(s.Footer, `<w:jc w:val="center"/>`, run("Signed: {{author}}", "")) + `</w:ftr>`
	parts := []part{
		{"[Content_Types].xml", contentTypes(true)},
		{"_rels/.rels", pkgRels},
		{"word/document.xml", doc},
		{"word/_rels/document.xml.rels", docRels(`<Relationship Id="rIdHeader" Type="` + relBase + `header" Target="header1.xml"/>` +
			`<Relationship Id="rIdFooter" Type="` + relBase + `footer" Target="footer1.xml"/>` +
			`<Relationship Id="rIdNumbering" Type="` + relBase + `numbering" Target="numbering.xml"/>`)},
		{"word/styles.xml", stylesXML(s)},
		{"word/settings.xml", settings},
		{"word/numbering.xml", numbering},
		{"word/header1.xml", header},
		{"word/footer1.xml", footer},
		{"docProps/core.xml", core("")},
		{"docProps/app.xml", app},
	}
	return pack(parts, nil)
}

// CertificateRows are the rows the certificate is merged with (CSV).
const CertificateRows = "name,class,teacher,place\n" +
	"Ana,The Little River,Mrs. Okafor,Riverside Hall\n" +
	"Bilal,The Little River,,Hilltop School\n" +
	"Chen Wei,Bridges and Boats,Mr. Novak,Riverside Hall\n"
