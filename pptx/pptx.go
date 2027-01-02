//nolint:lll // XML templates read best on one line each
package pptx

import (
	"fmt"
	"os"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/slides"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// WriteFile writes a bundle as a .pptx file.
func WriteFile(b *bundle.Bundle, path string) error {
	data, err := Write(b)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

type writer struct {
	b                   *bundle.Bundle
	p                   *pkg
	l                   *layout.Layout
	w, h                float64
	titleSize, bodySize float64
	font, lang          string
	masters             []string
	layoutOf            map[string]int
	media               map[string]string
	mediaBase           string // new media parts are ppt/media/<mediaBase>N.ext
	notesMaster         string // the notes master part
}

func newWriter(b *bundle.Bundle) *writer {
	w := &writer{b: b, p: newPkg(), l: slides.Layout(b), layoutOf: map[string]int{}, media: map[string]string{},
		mediaBase: "image", notesMaster: "ppt/notesMasters/notesMaster1.xml"}
	w.w, w.h = slides.Size(b)
	w.titleSize, w.bodySize, w.font = 32, 20, "Noto Sans"
	if s := b.Styles.Resolve(style.Paragraph, "SlideTitle").Size; s != nil {
		w.titleSize = s.Pt()
	}
	body := b.Styles.Resolve(style.Paragraph, "SlideBody")
	if body.Size != nil {
		w.bodySize = body.Size.Pt()
	}
	if body.Font != nil {
		w.font = *body.Font
	}
	w.lang = b.Meta.Lang
	if w.lang == "" {
		w.lang = "en-US"
	}
	return w
}

// Write is a bundle as a .pptx package (always a fresh one; Export
// patches an imported package).
func Write(b *bundle.Bundle) ([]byte, error) {
	w := newWriter(b)
	ss := slides.Split(b)

	w.masters = slides.Masters(w.l)

	var pres rels
	pres.add(relMaster, "slideMasters/slideMaster1.xml")
	w.p.add("ppt/theme/theme1.xml", []byte(theme(w.font)), ctTheme)
	w.p.add("ppt/theme/theme2.xml", []byte(theme(w.font)), ctTheme)
	w.writeMaster()
	notesM := pres.add(relNotesM, "notesMasters/notesMaster1.xml")
	w.p.add("ppt/notesMasters/notesMaster1.xml", []byte(notesMaster(w.w, w.h)), ctNotesM)
	var nm rels
	nm.add(relTheme, "../theme/theme2.xml")
	w.p.add(relsName("ppt/notesMasters/notesMaster1.xml"), nm.xml(), "")

	var ids strings.Builder
	notes := 0
	for n, s := range ss {
		if err := w.writeSlide(n+1, s); err != nil {
			return nil, err
		}
		if len(s.Notes) > 0 {
			notes++
		}
		fmt.Fprintf(&ids, `<p:sldId id="%d" r:id="%s"/>`, 256+n, pres.add(relSlide, fmt.Sprintf("slides/slide%d.xml", n+1)))
	}
	pres.add(relPres, "presProps.xml")
	pres.add(relView, "viewProps.xml")
	pres.add(relTheme, "theme/theme1.xml")
	pres.add(relTables, "tableStyles.xml")
	w.p.add("ppt/presProps.xml", []byte(presProps()), ctProps)
	w.p.add("ppt/viewProps.xml", []byte(viewProps()), ctView)
	w.p.add("ppt/tableStyles.xml", []byte(tableStyles()), ctTables)

	var x strings.Builder
	x.WriteString(xmlHead + `<p:presentation ` + nsDecl + ` saveSubsetFonts="1">`)
	x.WriteString(`<p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="rId1"/></p:sldMasterIdLst>`)
	x.WriteString(`<p:notesMasterIdLst><p:notesMasterId r:id="` + notesM + `"/></p:notesMasterIdLst>`)
	if ids.Len() > 0 {
		x.WriteString(`<p:sldIdLst>` + ids.String() + `</p:sldIdLst>`)
	}
	fmt.Fprintf(&x, `<p:sldSz cx="%d" cy="%d"/><p:notesSz cx="6858000" cy="9144000"/>`, e(w.w), e(w.h))
	x.WriteString(`<p:defaultTextStyle><a:defPPr><a:defRPr lang="` + w.lang + `"/></a:defPPr>` + levels(18, false, "") + `</p:defaultTextStyle>`)
	x.WriteString(`</p:presentation>`)
	w.p.add("ppt/presentation.xml", []byte(x.String()), ctPres)
	w.p.add("ppt/_rels/presentation.xml.rels", pres.xml(), "")

	w.writeDocProps(len(ss), notes)
	return w.p.zip()
}

func (w *writer) writeDocProps(slidesN, notes int) {
	var root rels
	root.add(relOffice, "ppt/presentation.xml")
	root.add(relCore, "docProps/core.xml")
	root.add(relApp, "docProps/app.xml")
	w.p.add("_rels/.rels", root.xml(), "")
	m := w.b.Meta
	w.p.add("docProps/core.xml", []byte(xmlHead+`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" `+
		`xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" `+
		`xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><dc:title>`+esc(m.Title)+`</dc:title><dc:creator>`+esc(m.Author)+
		`</dc:creator></cp:coreProperties>`), ctCore)
	w.p.add("docProps/app.xml", []byte(fmt.Sprintf(xmlHead+`<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties">`+
		`<Application>InQuire</Application><Slides>%d</Slides><Notes>%d</Notes></Properties>`, slidesN, notes)), ctApp)
}

// writeMaster writes the slide master and a layout a master of the
// layout.
func (w *writer) writeMaster() {
	var mr rels
	var ids strings.Builder
	for i, name := range w.masters {
		n := i + 1
		w.layoutOf[name] = n
		part := fmt.Sprintf("ppt/slideLayouts/slideLayout%d.xml", n)
		w.p.add(part, []byte(w.layoutXML(name)), ctLayout)
		var lr rels
		lr.add(relMaster, "../slideMasters/slideMaster1.xml")
		w.p.add(relsName(part), lr.xml(), "")
		fmt.Fprintf(&ids, `<p:sldLayoutId id="%d" r:id="%s"/>`, int64(2147483649)+int64(i), mr.add(relLayout, fmt.Sprintf("../slideLayouts/slideLayout%d.xml", n)))
	}
	mr.add(relTheme, "../theme/theme1.xml")
	content := slides.MasterOf(w.l, slides.ContentMaster)
	tb, _ := slides.FrameBox(w.l, content, "title", w.w, w.h)
	bb, _ := slides.FrameBox(w.l, content, "body", w.w, w.h)
	var x strings.Builder
	x.WriteString(xmlHead + `<p:sldMaster ` + nsDecl + `><p:cSld><p:bg><p:bgRef idx="1001"><a:schemeClr val="bg1"/></p:bgRef></p:bg><p:spTree>` + grpSp)
	x.WriteString(shape(2, "Title Placeholder 1", `type="title"`, &tb, `<a:bodyPr anchor="b"><a:normAutofit/></a:bodyPr>`, emptyPara(w.lang)))
	x.WriteString(shape(3, "Text Placeholder 2", `type="body" idx="1"`, &bb, `<a:bodyPr><a:normAutofit/></a:bodyPr>`, emptyPara(w.lang)))
	x.WriteString(`</p:spTree></p:cSld>` + clrMap + `<p:sldLayoutIdLst>` + ids.String() + `</p:sldLayoutIdLst><p:txStyles>`)
	fmt.Fprintf(&x, `<p:titleStyle><a:lvl1pPr algn="l" rtl="0" eaLnBrk="1" latinLnBrk="0" hangingPunct="1"><a:spcBef><a:spcPct val="0"/></a:spcBef>`+
		`<a:buNone/><a:defRPr sz="%d" b="1" kern="1200"><a:solidFill><a:schemeClr val="tx1"/></a:solidFill><a:latin typeface="+mj-lt"/>`+
		`<a:ea typeface="+mj-ea"/><a:cs typeface="+mj-cs"/></a:defRPr></a:lvl1pPr></p:titleStyle>`, int(w.titleSize*100))
	x.WriteString(`<p:bodyStyle>` + levels(w.bodySize, true, "") + `</p:bodyStyle>`)
	x.WriteString(`<p:otherStyle>` + levels(18, false, "") + `</p:otherStyle></p:txStyles></p:sldMaster>`)
	w.p.add("ppt/slideMasters/slideMaster1.xml", []byte(x.String()), ctMaster)
	w.p.add(relsName("ppt/slideMasters/slideMaster1.xml"), mr.xml(), "")
}

// layoutXML is a master of the layout as a slide layout: its title and
// body frames as placeholders, its fixed-text frames as text boxes.
func (w *writer) layoutXML(name string) string {
	frames := w.l.Frames(name)
	kind := "cust"
	hasTitle, hasBody := false, false
	for _, f := range frames {
		hasTitle = hasTitle || f.Name == "title"
		hasBody = hasBody || f.Name == "body"
	}
	switch {
	case name == slides.TitleMaster:
		kind = "title"
	case name == slides.SectionMaster:
		kind = "secHead"
	case hasTitle && hasBody:
		kind = "obj"
	case hasTitle:
		kind = "titleOnly"
	}
	var x strings.Builder
	fmt.Fprintf(&x, xmlHead+`<p:sldLayout `+nsDecl+` type="%s" preserve="1"><p:cSld name="%s">`, kind, esc(name))
	if bg := w.l.Masters[name].Background; bg != "" {
		if r, g, b, ok := units.Color(bg); ok {
			fmt.Fprintf(&x, `<p:bg><p:bgPr><a:solidFill><a:srgbClr val="%02X%02X%02X"/></a:solidFill><a:effectLst/></p:bgPr></p:bg>`, r, g, b)
		}
	}
	x.WriteString(`<p:spTree>` + grpSp)
	id := 2
	for _, f := range frames {
		box := slides.Box{X: f.X.Pt(), Y: f.Y.Pt(), W: f.W.Pt(), H: f.H.Pt()}
		switch {
		case f.Name == "title":
			ph := `type="title"`
			if name == slides.TitleMaster {
				ph = `type="ctrTitle"`
			}
			x.WriteString(shape(id, "Title", ph, &box, `<a:bodyPr/>`, emptyPara(w.lang)))
		case f.Name == "body":
			ph, lst := `idx="1"`, ""
			if name == slides.TitleMaster {
				ph, lst = `type="subTitle" idx="1"`, levels(w.bodySize, false, "")
			}
			x.WriteString(shapeLst(id, "Body", ph, &box, `<a:bodyPr/>`, lst, emptyPara(w.lang)))
		case slides.BodyIndex(f.Name) > 1: // a second column's body: its own idx
			n := slides.BodyIndex(f.Name)
			x.WriteString(shapeLst(id, fmt.Sprintf("Body %d", n), fmt.Sprintf(`idx="%d"`, n), &box, `<a:bodyPr/>`, "", emptyPara(w.lang)))
		case f.Text != "":
			x.WriteString(w.fixedText(id, f, box))
		default:
			continue
		}
		id++
	}
	x.WriteString(`</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sldLayout>`)
	return x.String()
}

// fixedText is a frame with fixed text ({{page}} a slide number field).
func (w *writer) fixedText(id int, f layout.Frame, box slides.Box) string {
	size := 12.0
	if s := w.b.Styles.Resolve(style.Paragraph, f.Style).Size; s != nil {
		size = s.Pt()
	}
	p := slides.Para{Inlines: djot.ParseInlines(f.Text)}
	var r rels // fixed text has no links
	fill := ""
	if rr, g, b, ok := units.Color(f.Background); ok {
		fill = fmt.Sprintf(`<a:solidFill><a:srgbClr val="%02X%02X%02X"/></a:solidFill>`, rr, g, b)
	}
	return fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="%d" name="%s"/><p:cNvSpPr txBox="1"/><p:nvPr userDrawn="1"/></p:nvSpPr>`+
		`<p:spPr>%s<a:prstGeom prst="rect"><a:avLst/></a:prstGeom>%s</p:spPr><p:txBody><a:bodyPr wrap="square" rtlCol="0"/><a:lstStyle/>%s</p:txBody></p:sp>`,
		id, esc(f.Name), xfrm(box), fill, w.para(p, &r, size, "r"))
}
