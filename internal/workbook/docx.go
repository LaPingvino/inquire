//nolint:lll // office XML written out as Word, LibreOffice and PowerPoint write it
package workbook

import (
	"fmt"
	"strings"
)

// Text is what the workbook's places hold: the filler of the sample or
// the filled book's text.
type Text struct {
	Filler bool // content controls show their placeholder
	Title, Subtitle,
	Heading, Body1, Body2,
	Caption, Quote, Source,
	SideHead, SideBody,
	Exercise, Instruction string
	Items             []string
	AnswerLabel       string
	Cells             [3][2]string // a header row and two rows
	Header            string
	PictureIsRiver    bool
	Heading2, Closing string
}

// Sample is the gallery template's filler.
var Sample = Text{
	Filler:      true,
	Title:       "Click here to enter a title.",
	Subtitle:    "Lorem ipsum dolor sit amet",
	Heading:     "Lorem ipsum dolor",
	Body1:       "Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor incididunt ut labore et dolore magna aliqua. Ut enim ad minim veniam, quis nostrud exercitation ullamco laboris nisi ut aliquip.",
	Body2:       "Duis aute irure dolor in reprehenderit in voluptate velit esse cillum dolore eu fugiat nulla pariatur.",
	Caption:     "Lorem ipsum dolor sit",
	Quote:       "Excepteur sint occaecat cupidatat non proident, sunt in culpa qui officia deserunt.",
	Source:      "— Lorem Ipsum",
	SideHead:    "Click here to enter text.",
	SideBody:    "Nam libero tempore, cum soluta nobis est eligendi optio cumque nihil impedit quo minus id quod maxime placeat facere possimus.",
	Exercise:    "Lorem ipsum",
	Instruction: "Click or tap here to enter text.",
	Items:       []string{"Lorem ipsum dolor sit amet.", "Consectetur adipiscing elit.", "Sed do eiusmod tempor incididunt."},
	AnswerLabel: "Lorem ipsum:",
	Cells:       [3][2]string{{"Lorem", "Ipsum"}, {"Dolor sit", "Amet, consectetur adipiscing elit."}, {"Sed do eiusmod", "Click or tap here to enter text."}},
	Header:      "Lorem ipsum dolor sit amet",
	Heading2:    "Lorem ipsum dolor",
	Closing:     "Ut enim ad minim veniam, quis nostrud exercitation ullamco laboris nisi ut aliquip ex ea commodo consequat.",
}

// Filled is the same book in English (invented text).
var Filled = Text{
	Title:          "The Little River",
	Subtitle:       "A workbook for young explorers",
	Heading:        "Lesson 1: Water on the move",
	Body1:          "Every river starts small. High in the hills, rain gathers in tiny streams that run downhill and join together. By the time the water reaches the valley, it has become a river wide enough for boats.",
	Body2:          "Along the way, the river gives water to fields, animals and towns. People build bridges so they can cross it.",
	Caption:        "A bridge over the little river",
	Quote:          "A river never hurries, and it never stops.",
	Source:         "— A saying of the valley people",
	SideHead:       "Did you know?",
	SideBody:       "Some rivers are so long that their water takes many weeks to travel from the hills to the sea.",
	Exercise:       "Exercise 1: Words about water",
	Instruction:    "Draw a line from each word to its meaning.",
	Items:          []string{"A stream is a very small river.", "A bridge helps people cross the water.", "A valley is low land between hills."},
	AnswerLabel:    "My answer:",
	Cells:          [3][2]string{{"Word", "Meaning"}, {"Bank", "The land along the side of a river."}, {"Source", "The place where a river begins."}},
	Header:         "The Little River — Book 3",
	PictureIsRiver: true,
	Heading2:       "Think about it",
	Closing:        "Where does the water in your town come from? Ask someone at home and write down what you find out.",
}

// Styles names the workbook's built-in styles: Word's English ids, or
// the ids and names a Dutch Word gives them.
type Styles struct {
	Title, Subtitle, H1, H2, Quote, Caption, List, Header, Footer string
	// names are the styles' display names, by id
	names map[string]string
}

// English are Word's style ids in an English template.
var English = Styles{Title: "Title", Subtitle: "Subtitle", H1: "Heading1", H2: "Heading2", Quote: "Quote", Caption: "Caption",
	List: "ListParagraph", Header: "Header", Footer: "Footer",
	names: map[string]string{"Title": "Title", "Subtitle": "Subtitle", "Heading1": "heading 1", "Heading2": "heading 2",
		"Quote": "Quote", "Caption": "caption", "ListParagraph": "List Paragraph", "Header": "header", "Footer": "footer"}}

// Dutch are the ids and display names a template made in a Dutch
// office program has (no English name anywhere).
var Dutch = Styles{Title: "Titel", Subtitle: "Ondertitel", H1: "Kop1", H2: "Kop2", Quote: "Citaat", Caption: "Bijschrift",
	List: "Lijstalinea", Header: "Koptekst", Footer: "Voettekst",
	names: map[string]string{"Titel": "Titel", "Ondertitel": "Ondertitel", "Kop1": "Kop 1", "Kop2": "Kop 2",
		"Citaat": "Citaat", "Bijschrift": "Bijschrift", "Lijstalinea": "Lijstalinea", "Koptekst": "Koptekst", "Voettekst": "Voettekst"}}

const (
	nsW   = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
	docNS = `xmlns:w="` + nsW + `" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" ` +
		`xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" ` +
		`xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" ` +
		`xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture" ` +
		`xmlns:wps="http://schemas.microsoft.com/office/word/2010/wordprocessingShape" ` +
		`xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"`
)

func esc(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

// run is a w:r with text and run properties (inner XML of w:rPr).
func run(text, rPr string) string {
	if rPr != "" {
		rPr = "<w:rPr>" + rPr + "</w:rPr>"
	}
	return `<w:r>` + rPr + `<w:t xml:space="preserve">` + esc(text) + `</w:t></w:r>`
}

// para is a w:p of a style (its pPr's further children in extra).
func para(style, extra string, runs ...string) string {
	pPr := ""
	if style != "" || extra != "" {
		pPr = "<w:pPr>"
		if style != "" {
			pPr += `<w:pStyle w:val="` + style + `"/>`
		}
		pPr += extra + "</w:pPr>"
	}
	return "<w:p>" + pPr + strings.Join(runs, "") + "</w:p>"
}

// plcRun is a content control's text: the PlaceholderText look while it
// shows its placeholder.
func plcRun(t Text, text string) string {
	if t.Filler {
		return run(text, `<w:rStyle w:val="PlaceholderText"/>`)
	}
	return run(text, "")
}

// sdtPr is a content control's properties.
func sdtPr(t Text, alias, tag string, id int, kind string) string {
	s := fmt.Sprintf(`<w:sdtPr><w:alias w:val="%s"/><w:tag w:val="%s"/><w:id w:val="%d"/>`, alias, tag, id)
	if t.Filler {
		s += `<w:showingPlcHdr/>`
	}
	return s + kind + `</w:sdtPr>`
}

// inlineSdt is a content control inside a paragraph.
func inlineSdt(t Text, alias, tag string, id int, text string) string {
	return `<w:sdt>` + sdtPr(t, alias, tag, id, `<w:text/>`) + `<w:sdtContent>` + plcRun(t, text) + `</w:sdtContent></w:sdt>`
}

// picture is an inline picture (cx, cy in EMU).
func picture(id int, name, rid string, cx, cy int) string {
	return fmt.Sprintf(`<w:r><w:drawing><wp:inline distT="0" distB="0" distL="0" distR="0"><wp:extent cx="%d" cy="%d"/>`+
		`<wp:docPr id="%d" name="%s"/><a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture">`+
		`<pic:pic><pic:nvPicPr><pic:cNvPr id="%d" name="%s"/><pic:cNvPicPr/></pic:nvPicPr><pic:blipFill><a:blip r:embed="%s"/>`+
		`<a:stretch><a:fillRect/></a:stretch></pic:blipFill><pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm>`+
		`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r>`,
		cx, cy, id, name, id, name, rid, cx, cy)
}

// sidebar is a text box anchored to its paragraph, on the right of the
// column, with a pale fill and a border.
func sidebar(t Text) string {
	const cx, cy = 2057400, 1600200 // 2.25in × 1.75in
	body := para("Sidebar", "", run(t.SideHead, "<w:b/>")) + para("Sidebar", "", run(t.SideBody, ""))
	return fmt.Sprintf(`<w:r><mc:AlternateContent><mc:Choice Requires="wps"><w:drawing>`+
		`<wp:anchor distT="45720" distB="45720" distL="114300" distR="114300" simplePos="0" relativeHeight="251659264" behindDoc="0" locked="0" layoutInCell="1" allowOverlap="1">`+
		`<wp:simplePos x="0" y="0"/><wp:positionH relativeFrom="margin"><wp:align>right</wp:align></wp:positionH>`+
		`<wp:positionV relativeFrom="paragraph"><wp:posOffset>0</wp:posOffset></wp:positionV>`+
		`<wp:extent cx="%d" cy="%d"/><wp:effectExtent l="0" t="0" r="0" b="0"/><wp:wrapSquare wrapText="bothSides"/>`+
		`<wp:docPr id="20" name="Sidebar"/><wp:cNvGraphicFramePr/><a:graphic>`+
		`<a:graphicData uri="http://schemas.microsoft.com/office/word/2010/wordprocessingShape"><wps:wsp><wps:cNvSpPr txBox="1"/>`+
		`<wps:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom>`+
		`<a:solidFill><a:srgbClr val="EAF3FB"/></a:solidFill><a:ln w="9525"><a:solidFill><a:srgbClr val="4A90C2"/></a:solidFill></a:ln></wps:spPr>`+
		`<wps:txbx><w:txbxContent>%s</w:txbxContent></wps:txbx>`+
		`<wps:bodyPr rot="0" vert="horz" wrap="square" lIns="91440" tIns="45720" rIns="91440" bIns="45720" anchor="t"/></wps:wsp>`+
		`</a:graphicData></a:graphic></wp:anchor></w:drawing></mc:Choice></mc:AlternateContent></w:r>`, cx, cy, cx, cy, body)
}

// table is the vocabulary table: a header row and two rows, the last
// cell of the sample a content control.
func table(t Text) string {
	cell := func(w int, content string) string {
		return fmt.Sprintf(`<w:tc><w:tcPr><w:tcW w:w="%d" w:type="dxa"/></w:tcPr>%s</w:tc>`, w, content)
	}
	row := func(i int, header bool) string {
		rPr, trPr := "", ""
		if header {
			rPr, trPr = "<w:b/>", `<w:trPr><w:tblHeader/></w:trPr>`
		}
		second := para("", "", run(t.Cells[i][1], rPr))
		if i == 2 {
			second = "<w:p>" + inlineSdt(t, "Meaning", "meaning", 301, t.Cells[i][1]) + "</w:p>"
		}
		return "<w:tr>" + trPr + cell(2400, para("", "", run(t.Cells[i][0], rPr))) + cell(6600, second) + "</w:tr>"
	}
	return `<w:tbl><w:tblPr><w:tblStyle w:val="TableGrid"/><w:tblW w:w="9000" w:type="dxa"/><w:tblLook w:val="04A0" w:firstRow="1" w:lastRow="0" w:firstColumn="1" w:lastColumn="0" w:noHBand="0" w:noVBand="1"/></w:tblPr>` +
		`<w:tblGrid><w:gridCol w:w="2400"/><w:gridCol w:w="6600"/></w:tblGrid>` + row(0, true) + row(1, false) + row(2, false) + `</w:tbl>`
}

// answerLine is a label and a line to write on: a tab to the right
// margin with an underscore leader.
func answerLine(label string) string {
	return para("", `<w:tabs><w:tab w:val="right" w:leader="underscore" w:pos="9000"/></w:tabs><w:spacing w:before="240"/>`,
		run(label, ""), `<w:r><w:tab/></w:r>`)
}

// WorkbookDOCX is the workbook as a DOCX, its text t and its styles s.
func WorkbookDOCX(t Text, s Styles) []byte {
	pictureRID := "rIdPlaceholder"
	if t.PictureIsRiver {
		pictureRID = "rIdRiver"
	}
	var body strings.Builder
	body.WriteString(para(s.Title, "", inlineSdt(t, "Title", "title", 101, t.Title)))
	body.WriteString(para(s.Subtitle, "", run(t.Subtitle, "")))
	body.WriteString(para(s.H1, "", run(t.Heading, "")))
	body.WriteString(para("", "", sidebar(t), run(t.Body1, "")))
	body.WriteString(para("", "", run(t.Body2, "")))
	body.WriteString(`<w:sdt>` + sdtPr(t, "Picture", "picture", 201, `<w:picture/>`) + `<w:sdtContent>` +
		para("", `<w:jc w:val="center"/>`, picture(2, "Picture", pictureRID, 2743200, 1828800)) + `</w:sdtContent></w:sdt>`)
	body.WriteString(para(s.Caption, `<w:jc w:val="center"/>`, run(t.Caption, "")))
	body.WriteString(para(s.Quote, "", run(t.Quote, "")))
	body.WriteString(para("QuoteSource", "", run(t.Source, "")))
	body.WriteString(para(s.H2, "", run(t.Exercise, "")))
	body.WriteString(para("", "", inlineSdt(t, "Instruction", "instruction", 102, t.Instruction)))
	for _, it := range t.Items {
		body.WriteString(para(s.List, `<w:numPr><w:ilvl w:val="0"/><w:numId w:val="1"/></w:numPr>`, run(it, "")))
	}
	body.WriteString(answerLine(t.AnswerLabel))
	body.WriteString(answerLine(t.AnswerLabel))
	body.WriteString(para("", "", run("", "")))
	body.WriteString(table(t))
	body.WriteString(para(s.H2, "", run(t.Heading2, "")))
	body.WriteString(para("", "", run(t.Closing, "")))
	body.WriteString(para("", `<w:jc w:val="center"/>`, picture(3, "Stars", "rIdStars", 1828800, 365760)))
	body.WriteString(`<w:sectPr><w:headerReference w:type="default" r:id="rIdHeader"/><w:footerReference w:type="default" r:id="rIdFooter"/>` +
		`<w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440" w:header="708" w:footer="708" w:gutter="0"/></w:sectPr>`)
	doc := xmlHead + `<w:document ` + docNS + `><w:body>` + body.String() + `</w:body></w:document>`

	header := xmlHead + `<w:hdr ` + docNS + `>` + para(s.Header, "", picture(1, "Logo", "rIdLogo", 182880, 182880), run(" "+t.Header, "")) + `</w:hdr>`
	footer := xmlHead + `<w:ftr ` + docNS + `>` + para(s.Footer, `<w:jc w:val="center"/>`, run("Page ", ""),
		`<w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText xml:space="preserve"> PAGE </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r>`,
		run("1", ""), `<w:r><w:fldChar w:fldCharType="end"/></w:r>`, run(" of ", ""),
		`<w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText xml:space="preserve"> NUMPAGES </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r>`,
		run("2", ""), `<w:r><w:fldChar w:fldCharType="end"/></w:r>`) + `</w:ftr>`

	parts := []part{
		{"[Content_Types].xml", contentTypes(true)},
		{"_rels/.rels", pkgRels},
		{"word/document.xml", doc},
		{"word/_rels/document.xml.rels", docRels(`<Relationship Id="rIdHeader" Type="` + relBase + `header" Target="header1.xml"/>` +
			`<Relationship Id="rIdFooter" Type="` + relBase + `footer" Target="footer1.xml"/>` +
			`<Relationship Id="rIdNumbering" Type="` + relBase + `numbering" Target="numbering.xml"/>` +
			`<Relationship Id="rIdPlaceholder" Type="` + relBase + `image" Target="media/placeholder.png"/>` +
			`<Relationship Id="rIdRiver" Type="` + relBase + `image" Target="media/river.png"/>` +
			`<Relationship Id="rIdStars" Type="` + relBase + `image" Target="media/stars.png"/>`)},
		{"word/styles.xml", stylesXML(s)},
		{"word/settings.xml", settings},
		{"word/numbering.xml", numbering},
		{"word/header1.xml", header},
		{"word/_rels/header1.xml.rels", xmlHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rIdLogo" Type="` + relBase + `image" Target="media/logo.png"/></Relationships>`},
		{"word/footer1.xml", footer},
		{"docProps/core.xml", core(map[bool]string{true: "", false: t.Title}[t.Filler])},
		{"docProps/app.xml", app},
	}
	media := map[string][]byte{"word/media/logo.png": LogoPNG(), "word/media/stars.png": StarsPNG(), "word/media/river.png": RiverPNG(),
		"word/media/placeholder.png": PlaceholderPNG()}
	if t.Filler {
		delete(media, "word/media/river.png")
	} else {
		delete(media, "word/media/placeholder.png")
	}
	return pack(parts, media)
}

const relBase = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"

const pkgRels = xmlHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
	`<Relationship Id="rId1" Type="` + relBase + `officeDocument" Target="word/document.xml"/>` +
	`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/>` +
	`<Relationship Id="rId3" Type="` + relBase + `extended-properties" Target="docProps/app.xml"/></Relationships>`

// docRels are document.xml's relationships: styles and settings, and
// more.
func docRels(more string) string {
	return xmlHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rIdStyles" Type="` + relBase + `styles" Target="styles.xml"/>` +
		`<Relationship Id="rIdSettings" Type="` + relBase + `settings" Target="settings.xml"/>` + more + `</Relationships>`
}

func contentTypes(headers bool) string {
	s := xmlHead + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/><Default Extension="png" ContentType="image/png"/>` +
		`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>` +
		`<Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>` +
		`<Override PartName="/word/settings.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.settings+xml"/>` +
		`<Override PartName="/word/numbering.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.numbering+xml"/>`
	if headers {
		s += `<Override PartName="/word/header1.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.header+xml"/>` +
			`<Override PartName="/word/footer1.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.footer+xml"/>`
	}
	return s + `<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>` +
		`<Override PartName="/docProps/app.xml" ContentType="application/vnd.openxmlformats-officedocument.extended-properties+xml"/></Types>`
}

const settings = xmlHead + `<w:settings xmlns:w="` + nsW + `"><w:defaultTabStop w:val="708"/>` +
	`<w:compat><w:compatSetting w:name="compatibilityMode" w:uri="http://schemas.microsoft.com/office/word" w:val="15"/></w:compat></w:settings>`

const numbering = xmlHead + `<w:numbering xmlns:w="` + nsW + `"><w:abstractNum w:abstractNumId="0"><w:multiLevelType w:val="hybridMultilevel"/>` +
	`<w:lvl w:ilvl="0"><w:start w:val="1"/><w:numFmt w:val="decimal"/><w:lvlText w:val="%1."/><w:lvlJc w:val="left"/>` +
	`<w:pPr><w:ind w:left="720" w:hanging="360"/></w:pPr></w:lvl></w:abstractNum><w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num></w:numbering>`

func core(title string) string {
	t := ""
	if title != "" {
		t = "<dc:title>" + esc(title) + "</dc:title>"
	}
	return xmlHead + `<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" ` +
		`xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">` +
		t + `<dc:creator>Workbook fixtures</dc:creator></cp:coreProperties>`
}

const app = xmlHead + `<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties"><Application>InQuire fixtures</Application></Properties>`

// stylesXML are the workbook's styles under the ids s gives them.
func stylesXML(s Styles) string {
	st := func(typ, id, name, basedOn, pPr, rPr string, extra string) string {
		if n, ok := s.names[id]; ok {
			name = n
		}
		x := fmt.Sprintf(`<w:style w:type="%s" w:styleId="%s"%s><w:name w:val="%s"/>`, typ, id, extra, name)
		if basedOn != "" {
			x += `<w:basedOn w:val="` + basedOn + `"/>`
		}
		x += `<w:qFormat/>`
		if pPr != "" {
			x += "<w:pPr>" + pPr + "</w:pPr>"
		}
		if rPr != "" {
			x += "<w:rPr>" + rPr + "</w:rPr>"
		}
		return x + "</w:style>"
	}
	font := func(f string) string { return `<w:rFonts w:ascii="` + f + `" w:hAnsi="` + f + `" w:cs="` + f + `"/>` }
	var b strings.Builder
	b.WriteString(xmlHead + `<w:styles xmlns:w="` + nsW + `"><w:docDefaults><w:rPrDefault><w:rPr>` + font("Liberation Serif") +
		`<w:sz w:val="24"/><w:szCs w:val="24"/><w:lang w:val="en-GB"/></w:rPr></w:rPrDefault><w:pPrDefault><w:pPr>` +
		`<w:spacing w:after="160" w:line="264" w:lineRule="auto"/></w:pPr></w:pPrDefault></w:docDefaults>`)
	b.WriteString(st("paragraph", "Normal", "Normal", "", "", "", ` w:default="1"`))
	b.WriteString(st("paragraph", s.Title, "Title", "Normal", `<w:spacing w:after="80"/><w:jc w:val="center"/>`,
		font("Liberation Sans")+`<w:b/><w:color w:val="1F4E79"/><w:sz w:val="56"/>`, ""))
	b.WriteString(st("paragraph", s.Subtitle, "Subtitle", "Normal", `<w:spacing w:after="360"/><w:jc w:val="center"/>`,
		font("Liberation Sans")+`<w:i/><w:color w:val="4A90C2"/><w:sz w:val="30"/>`, ""))
	b.WriteString(st("paragraph", s.H1, "heading 1", "Normal", `<w:keepNext/><w:spacing w:before="360" w:after="120"/><w:outlineLvl w:val="0"/>`,
		font("Liberation Sans")+`<w:b/><w:color w:val="1F4E79"/><w:sz w:val="36"/>`, ""))
	b.WriteString(st("paragraph", s.H2, "heading 2", "Normal", `<w:keepNext/><w:spacing w:before="240" w:after="80"/><w:outlineLvl w:val="1"/>`,
		font("Liberation Sans")+`<w:b/><w:color w:val="2E75B6"/><w:sz w:val="28"/>`, ""))
	b.WriteString(st("paragraph", s.Quote, "Quote", "Normal", `<w:ind w:left="864" w:right="864"/>`, `<w:i/><w:color w:val="404040"/>`, ""))
	b.WriteString(st("paragraph", "QuoteSource", "Quote Source", s.Quote, `<w:jc w:val="right"/>`, `<w:i w:val="0"/><w:sz w:val="20"/>`, ""))
	b.WriteString(st("paragraph", s.Caption, "caption", "Normal", `<w:spacing w:after="200"/>`, `<w:i/><w:color w:val="44546A"/><w:sz w:val="18"/>`, ""))
	b.WriteString(st("paragraph", s.List, "List Paragraph", "Normal", `<w:ind w:left="720"/><w:contextualSpacing/>`, "", ""))
	b.WriteString(st("paragraph", "Sidebar", "Sidebar", "Normal", `<w:spacing w:after="80"/>`, font("Liberation Sans")+`<w:sz w:val="20"/>`, ""))
	b.WriteString(st("paragraph", s.Header, "header", "Normal", `<w:tabs><w:tab w:val="center" w:pos="4513"/><w:tab w:val="right" w:pos="9026"/></w:tabs><w:spacing w:after="0"/>`,
		font("Liberation Sans")+`<w:color w:val="7F7F7F"/><w:sz w:val="18"/>`, ""))
	b.WriteString(st("paragraph", s.Footer, "footer", "Normal", `<w:spacing w:after="0"/>`, `<w:sz w:val="18"/>`, ""))
	b.WriteString(st("character", "PlaceholderText", "Placeholder Text", "", "", `<w:color w:val="808080"/>`, ""))
	b.WriteString(`<w:style w:type="table" w:styleId="TableGrid"><w:name w:val="Table Grid"/><w:tblPr><w:tblBorders>` +
		`<w:top w:val="single" w:sz="4" w:space="0" w:color="auto"/><w:left w:val="single" w:sz="4" w:space="0" w:color="auto"/>` +
		`<w:bottom w:val="single" w:sz="4" w:space="0" w:color="auto"/><w:right w:val="single" w:sz="4" w:space="0" w:color="auto"/>` +
		`<w:insideH w:val="single" w:sz="4" w:space="0" w:color="auto"/><w:insideV w:val="single" w:sz="4" w:space="0" w:color="auto"/>` +
		`</w:tblBorders></w:tblPr></w:style>`)
	b.WriteString(`</w:styles>`)
	return b.String()
}
