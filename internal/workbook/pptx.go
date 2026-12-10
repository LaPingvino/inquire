//nolint:lll // office XML written out as Word, LibreOffice and PowerPoint write it
package workbook

import (
	"fmt"
	"strings"
)

const (
	pNS = `xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" ` +
		`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" ` +
		`xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"`
	pRels = `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`
)

// phShape is a placeholder shape: its ph element's attributes, a box
// (EMU; none when off is ""), its text paragraphs (none: an empty
// placeholder, which shows its layout's prompt).
func phShape(id int, name, ph, off, ext string, paras ...string) string {
	xfrm := ""
	if off != "" {
		xfrm = `<a:xfrm><a:off ` + off + `/><a:ext ` + ext + `/></a:xfrm>`
	}
	var body strings.Builder
	for _, p := range paras {
		body.WriteString(`<a:p><a:r><a:rPr lang="en-GB" dirty="0"/><a:t>` + esc(p) + `</a:t></a:r></a:p>`)
	}
	if len(paras) == 0 {
		body.WriteString(`<a:p><a:endParaRPr lang="en-GB"/></a:p>`)
	}
	return fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="%d" name="%s"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph %s/></p:nvPr></p:nvSpPr>`+
		`<p:spPr>%s</p:spPr><p:txBody><a:bodyPr/><a:lstStyle/>%s</p:txBody></p:sp>`, id, name, ph, xfrm, body.String())
}

// picPh is an empty picture placeholder on a slide.
func picPh(id int, ph string) string {
	return fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="%d" name="Picture Placeholder %d"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr>`+
		`<p:nvPr><p:ph %s/></p:nvPr></p:nvSpPr><p:spPr/></p:sp>`, id, id, ph)
}

func spTree(shapes ...string) string {
	return `<p:cSld><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr>` +
		`<p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/><a:chOff x="0" y="0"/><a:chExt cx="0" cy="0"/></a:xfrm></p:grpSpPr>` +
		strings.Join(shapes, "") + `</p:spTree></p:cSld>`
}

const clrMap = `bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" ` +
	`accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"`

// SamplePPTX is a lesson deck from a template gallery: a title slide
// and two "title and content" slides whose placeholders are empty (they
// show their layout's prompts, one a custom prompt) or hold Lorem Ipsum,
// and a picture placeholder.
func SamplePPTX() []byte {
	title := `x="457200" y="274638"`
	titleExt := `cx="8229600" cy="1143000"`
	body := `x="457200" y="1600200"`
	bodyExt := `cx="5029200" cy="4525963"`
	pic := `x="5715000" y="1600200"`
	picExt := `cx="2971800" cy="4525963"`
	master := xmlHead + `<p:sldMaster ` + pNS + `>` + spTree(
		phShape(2, "Title Placeholder 1", `type="title"`, title, titleExt, "Click to edit Master title style"),
		phShape(3, "Text Placeholder 2", `type="body" idx="1"`, body, `cx="8229600" cy="4525963"`, "Click to edit Master text styles"),
	) + `<p:clrMap ` + clrMap + `/><p:sldLayoutIdLst><p:sldLayoutId id="2147483649" r:id="rId1"/><p:sldLayoutId id="2147483650" r:id="rId2"/></p:sldLayoutIdLst>` +
		`<p:txStyles><p:titleStyle><a:lvl1pPr><a:defRPr sz="4000"/></a:lvl1pPr></p:titleStyle><p:bodyStyle><a:lvl1pPr><a:defRPr sz="2400"/></a:lvl1pPr></p:bodyStyle>` +
		`<p:otherStyle><a:lvl1pPr><a:defRPr sz="1800"/></a:lvl1pPr></p:otherStyle></p:txStyles></p:sldMaster>`
	layout1 := xmlHead + `<p:sldLayout ` + pNS + ` type="title" preserve="1">` + spTree(
		phShape(2, "Title 1", `type="ctrTitle"`, `x="685800" y="2130425"`, `cx="7772400" cy="1470025"`, "Click to edit Master title style"),
		phShape(3, "Subtitle 2", `type="subTitle" idx="1"`, `x="1371600" y="3886200"`, `cx="6400800" cy="1752600"`, "Click to edit Master subtitle style"),
	) + `<p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sldLayout>`
	layout2 := xmlHead + `<p:sldLayout ` + pNS + ` type="twoObj" preserve="1">` + spTree(
		phShape(2, "Title 1", `type="title"`, "", "", "Click to edit Master title style"),
		phShape(3, "Content Placeholder 2", `idx="1" hasCustomPrompt="1"`, body, bodyExt, "Type the lesson's key points here"),
		phShape(4, "Picture Placeholder 3", `type="pic" idx="2" hasCustomPrompt="1"`, pic, picExt, "Insert a picture of the river"),
	) + `<p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sldLayout>`
	slide := func(shapes ...string) string {
		return xmlHead + `<p:sld ` + pNS + `>` + spTree(shapes...) + `<p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sld>`
	}
	slide1 := slide(phShape(2, "Title 1", `type="ctrTitle"`, "", ""), phShape(3, "Subtitle 2", `type="subTitle" idx="1"`, "", ""))
	slide2 := slide(phShape(2, "Title 1", `type="title"`, "", "", "Lorem ipsum dolor"),
		phShape(3, "Content Placeholder 2", `idx="1"`, "", "", "Lorem ipsum dolor sit amet, consectetur adipiscing elit.", "Sed do eiusmod tempor incididunt ut labore."),
		picPh(4, `type="pic" idx="2"`))
	slide3 := slide(phShape(2, "Title 1", `type="title"`, "", ""), phShape(3, "Content Placeholder 2", `idx="1"`, "", ""), picPh(4, `type="pic" idx="2"`))

	ct := xmlHead + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>` +
		`<Override PartName="/ppt/presentation.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"/>` +
		`<Override PartName="/ppt/slideMasters/slideMaster1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slideMaster+xml"/>` +
		`<Override PartName="/ppt/slideLayouts/slideLayout1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slideLayout+xml"/>` +
		`<Override PartName="/ppt/slideLayouts/slideLayout2.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slideLayout+xml"/>` +
		`<Override PartName="/ppt/slides/slide1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slide+xml"/>` +
		`<Override PartName="/ppt/slides/slide2.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slide+xml"/>` +
		`<Override PartName="/ppt/slides/slide3.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slide+xml"/>` +
		`<Override PartName="/ppt/theme/theme1.xml" ContentType="application/vnd.openxmlformats-officedocument.theme+xml"/>` +
		`<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>` +
		`<Override PartName="/docProps/app.xml" ContentType="application/vnd.openxmlformats-officedocument.extended-properties+xml"/></Types>`
	pres := xmlHead + `<p:presentation ` + pNS + ` saveSubsetFonts="1"><p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="rId1"/></p:sldMasterIdLst>` +
		`<p:sldIdLst><p:sldId id="256" r:id="rId2"/><p:sldId id="257" r:id="rId3"/><p:sldId id="258" r:id="rId4"/></p:sldIdLst>` +
		`<p:sldSz cx="9144000" cy="6858000" type="screen4x3"/><p:notesSz cx="6858000" cy="9144000"/></p:presentation>`
	rel := func(id, typ, target string) string {
		return `<Relationship Id="` + id + `" Type="` + relBase + typ + `" Target="` + target + `"/>`
	}
	toLayout := func(n int) string {
		return xmlHead + pRels + rel("rId1", "slideLayout", fmt.Sprintf("../slideLayouts/slideLayout%d.xml", n)) + `</Relationships>`
	}
	parts := []part{
		{"[Content_Types].xml", ct},
		{"_rels/.rels", strings.Replace(pkgRels, "word/document.xml", "ppt/presentation.xml", 1)},
		{"ppt/presentation.xml", pres},
		{"ppt/_rels/presentation.xml.rels", xmlHead + pRels + rel("rId1", "slideMaster", "slideMasters/slideMaster1.xml") +
			rel("rId2", "slide", "slides/slide1.xml") + rel("rId3", "slide", "slides/slide2.xml") + rel("rId4", "slide", "slides/slide3.xml") +
			rel("rId5", "theme", "theme/theme1.xml") + `</Relationships>`},
		{"ppt/slideMasters/slideMaster1.xml", master},
		{"ppt/slideMasters/_rels/slideMaster1.xml.rels", xmlHead + pRels + rel("rId1", "slideLayout", "../slideLayouts/slideLayout1.xml") +
			rel("rId2", "slideLayout", "../slideLayouts/slideLayout2.xml") + rel("rId3", "theme", "../theme/theme1.xml") + `</Relationships>`},
		{"ppt/slideLayouts/slideLayout1.xml", layout1},
		{"ppt/slideLayouts/_rels/slideLayout1.xml.rels", xmlHead + pRels + rel("rId1", "slideMaster", "../slideMasters/slideMaster1.xml") + `</Relationships>`},
		{"ppt/slideLayouts/slideLayout2.xml", layout2},
		{"ppt/slideLayouts/_rels/slideLayout2.xml.rels", xmlHead + pRels + rel("rId1", "slideMaster", "../slideMasters/slideMaster1.xml") + `</Relationships>`},
		{"ppt/slides/slide1.xml", slide1},
		{"ppt/slides/_rels/slide1.xml.rels", toLayout(1)},
		{"ppt/slides/slide2.xml", slide2},
		{"ppt/slides/_rels/slide2.xml.rels", toLayout(2)},
		{"ppt/slides/slide3.xml", slide3},
		{"ppt/slides/_rels/slide3.xml.rels", toLayout(2)},
		{"ppt/theme/theme1.xml", theme},
		{"docProps/core.xml", core("")},
		{"docProps/app.xml", app},
	}
	return pack(parts, nil)
}

// theme is the smallest whole theme PowerPoint opens.
const theme = xmlHead + `<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="Workbook"><a:themeElements>` +
	`<a:clrScheme name="Workbook"><a:dk1><a:srgbClr val="000000"/></a:dk1><a:lt1><a:srgbClr val="FFFFFF"/></a:lt1>` +
	`<a:dk2><a:srgbClr val="1F4E79"/></a:dk2><a:lt2><a:srgbClr val="EAF3FB"/></a:lt2><a:accent1><a:srgbClr val="4A90C2"/></a:accent1>` +
	`<a:accent2><a:srgbClr val="E68C28"/></a:accent2><a:accent3><a:srgbClr val="5AA050"/></a:accent3><a:accent4><a:srgbClr val="F0C828"/></a:accent4>` +
	`<a:accent5><a:srgbClr val="286EBE"/></a:accent5><a:accent6><a:srgbClr val="7F7F7F"/></a:accent6><a:hlink><a:srgbClr val="0563C1"/></a:hlink>` +
	`<a:folHlink><a:srgbClr val="954F72"/></a:folHlink></a:clrScheme>` +
	`<a:fontScheme name="Workbook"><a:majorFont><a:latin typeface="Liberation Sans"/><a:ea typeface=""/><a:cs typeface=""/></a:majorFont>` +
	`<a:minorFont><a:latin typeface="Liberation Serif"/><a:ea typeface=""/><a:cs typeface=""/></a:minorFont></a:fontScheme>` +
	`<a:fmtScheme name="Workbook"><a:fillStyleLst><a:solidFill><a:schemeClr val="phClr"/></a:solidFill><a:solidFill><a:schemeClr val="phClr"/></a:solidFill>` +
	`<a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:fillStyleLst><a:lnStyleLst><a:ln w="6350"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:ln>` +
	`<a:ln w="12700"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:ln><a:ln w="19050"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:ln></a:lnStyleLst>` +
	`<a:effectStyleLst><a:effectStyle><a:effectLst/></a:effectStyle><a:effectStyle><a:effectLst/></a:effectStyle><a:effectStyle><a:effectLst/></a:effectStyle></a:effectStyleLst>` +
	`<a:bgFillStyleLst><a:solidFill><a:schemeClr val="phClr"/></a:solidFill><a:solidFill><a:schemeClr val="phClr"/></a:solidFill>` +
	`<a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:bgFillStyleLst></a:fmtScheme></a:themeElements></a:theme>`
