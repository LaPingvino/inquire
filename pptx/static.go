//nolint:lll // XML templates read best on one line each
package pptx

import (
	"fmt"
	"strings"
)

const nsDecl = `xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" ` +
	`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" ` +
	`xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"`

const grpSp = `<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr>` +
	`<p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/><a:chOff x="0" y="0"/><a:chExt cx="0" cy="0"/></a:xfrm></p:grpSpPr>`

const clrMap = `<p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" ` +
	`accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>`

// theme is a plain theme: InQuire's colours, the deck's font.
func theme(font string) string {
	fill := `<a:solidFill><a:schemeClr val="phClr"/></a:solidFill>`
	ln := func(w int) string {
		return fmt.Sprintf(`<a:ln w="%d" cap="flat" cmpd="sng" algn="ctr"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill>`+
			`<a:prstDash val="solid"/></a:ln>`, w)
	}
	effect := `<a:effectStyle><a:effectLst/></a:effectStyle>`
	f := esc(font)
	return xmlHead + `<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="InQuire">` +
		`<a:themeElements><a:clrScheme name="InQuire">` +
		`<a:dk1><a:srgbClr val="000000"/></a:dk1><a:lt1><a:srgbClr val="FFFFFF"/></a:lt1>` +
		`<a:dk2><a:srgbClr val="223344"/></a:dk2><a:lt2><a:srgbClr val="EEEEEE"/></a:lt2>` +
		`<a:accent1><a:srgbClr val="225588"/></a:accent1><a:accent2><a:srgbClr val="C0504D"/></a:accent2>` +
		`<a:accent3><a:srgbClr val="6A8F3A"/></a:accent3><a:accent4><a:srgbClr val="7A5C99"/></a:accent4>` +
		`<a:accent5><a:srgbClr val="2F8FA8"/></a:accent5><a:accent6><a:srgbClr val="D9822B"/></a:accent6>` +
		`<a:hlink><a:srgbClr val="225588"/></a:hlink><a:folHlink><a:srgbClr val="7A5C99"/></a:folHlink></a:clrScheme>` +
		`<a:fontScheme name="InQuire"><a:majorFont><a:latin typeface="` + f + `"/><a:ea typeface=""/><a:cs typeface=""/></a:majorFont>` +
		`<a:minorFont><a:latin typeface="` + f + `"/><a:ea typeface=""/><a:cs typeface=""/></a:minorFont></a:fontScheme>` +
		`<a:fmtScheme name="InQuire"><a:fillStyleLst>` + fill + fill + fill + `</a:fillStyleLst>` +
		`<a:lnStyleLst>` + ln(9525) + ln(25400) + ln(38100) + `</a:lnStyleLst>` +
		`<a:effectStyleLst>` + effect + effect + effect + `</a:effectStyleLst>` +
		`<a:bgFillStyleLst>` + fill + fill + fill + `</a:bgFillStyleLst></a:fmtScheme></a:themeElements>` +
		`<a:objectDefaults/><a:extraClrSchemeLst/></a:theme>`
}

// levels are the nine list levels' paragraph properties for a text
// style: bullets (or none) with the indent growing by level; attrs are
// more attributes of the runs (` b="1"`).
func levels(size float64, bullets bool, attrs string) string {
	var b strings.Builder
	for l := 1; l <= 9; l++ {
		sz := size * max(1-0.08*float64(min(l-1, 3)), 0.7)
		fmt.Fprintf(&b, `<a:lvl%dpPr`, l)
		if bullets {
			fmt.Fprintf(&b, ` marL="%d" indent="%d"`, e(indent*float64(l)), -e(indent))
		} else {
			fmt.Fprintf(&b, ` marL="%d" indent="0"`, e(indent*float64(l-1)))
		}
		b.WriteString(` algn="l" rtl="0" eaLnBrk="1" latinLnBrk="0" hangingPunct="1">`)
		fmt.Fprintf(&b, `<a:spcBef><a:spcPts val="%d"/></a:spcBef>`, int(size*40))
		if bullets {
			b.WriteString(`<a:buFont typeface="Arial"/><a:buChar char="•"/>`)
		} else {
			b.WriteString(`<a:buNone/>`)
		}
		fmt.Fprintf(&b, `<a:defRPr sz="%d" kern="1200"%s><a:solidFill><a:schemeClr val="tx1"/></a:solidFill>`+
			`<a:latin typeface="+mn-lt"/><a:ea typeface="+mn-ea"/><a:cs typeface="+mn-cs"/></a:defRPr></a:lvl%dpPr>`,
			int(sz*100), attrs, l)
	}
	return b.String()
}

// indent is a list level's indent in points.
const indent = 27

func presProps() string {
	return xmlHead + `<p:presentationPr ` + nsDecl + `/>`
}

func viewProps() string {
	return xmlHead + `<p:viewPr ` + nsDecl + `><p:normalViewPr><p:restoredLeft sz="15620"/><p:restoredTop sz="94660"/></p:normalViewPr>` +
		`<p:gridSpacing cx="76200" cy="76200"/></p:viewPr>`
}

// tableStyle is PowerPoint's built-in "Medium Style 2 – Accent 1".
const tableStyle = "{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}"

func tableStyles() string {
	return xmlHead + `<a:tblStyleLst xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" def="` + tableStyle + `"/>`
}

// notesMaster is the notes pages' master: the slide's picture above,
// the notes under it, on a portrait page.
func notesMaster(slideW, slideH float64) string {
	const pw, ph = 540.0, 720.0 // notesSz: 7.5in × 10in
	iw := pw - 108
	ih := iw * slideH / slideW
	return xmlHead + `<p:notesMaster ` + nsDecl + `><p:cSld><p:bg><p:bgRef idx="1001"><a:schemeClr val="bg1"/></p:bgRef></p:bg><p:spTree>` + grpSp +
		fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="2" name="Slide Image Placeholder 1"/><p:cNvSpPr><a:spLocks noGrp="1" noRot="1" noChangeAspect="1"/></p:cNvSpPr>`+
			`<p:nvPr><p:ph type="sldImg" idx="2"/></p:nvPr></p:nvSpPr><p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm>`+
			`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:noFill/><a:ln w="12700"><a:solidFill><a:prstClr val="black"/></a:solidFill></a:ln></p:spPr></p:sp>`,
			e(54), e(54), e(iw), e(ih)) +
		fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="3" name="Notes Placeholder 2"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr>`+
			`<p:nvPr><p:ph type="body" sz="quarter" idx="3"/></p:nvPr></p:nvSpPr><p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm>`+
			`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:endParaRPr lang="en-US"/></a:p></p:txBody></p:sp>`,
			e(54), e(54+ih+27), e(iw), e(ph-ih-54-27-54)) +
		`</p:spTree></p:cSld>` + clrMap + `<p:notesStyle>` + levels(12, false, "") + `</p:notesStyle></p:notesMaster>`
}
