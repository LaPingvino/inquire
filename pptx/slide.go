//nolint:lll // XML templates read best on one line each
package pptx

import (
	"bytes"
	"fmt"
	"image/png"
	"path"
	"strings"

	"github.com/LaPingvino/inquire/images"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/metafile"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/slides"
)

func xfrm(b slides.Box) string {
	return fmt.Sprintf(`<a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm>`, e(b.X), e(b.Y), e(max(b.W, 1)), e(max(b.H, 1)))
}

func emptyPara(lang string) string { return `<a:p><a:endParaRPr lang="` + lang + `"/></a:p>` }

// shape is a placeholder shape (ph the p:ph attributes) with its box
// (nil: the layout's) and paragraphs.
func shape(id int, name, ph string, box *slides.Box, bodyPr, paras string) string {
	return shapeLst(id, name, ph, box, bodyPr, "", paras)
}

func shapeLst(id int, name, ph string, box *slides.Box, bodyPr, lst, paras string) string {
	sp := `<p:spPr/>`
	if box != nil {
		sp = `<p:spPr>` + xfrm(*box) + `</p:spPr>`
	}
	if lst != "" {
		lst = `<a:lstStyle>` + lst + `</a:lstStyle>`
	} else {
		lst = `<a:lstStyle/>`
	}
	return fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="%d" name="%s"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph %s/></p:nvPr></p:nvSpPr>`+
		`%s<p:txBody>%s%s%s</p:txBody></p:sp>`, id, esc(name), ph, sp, bodyPr, lst, paras)
}

// target is what a build step shows: a shape, or paragraphs of it.
type target struct {
	spid     int
	from, to int // paragraph range; -1: the whole shape
}

type slideW struct {
	*writer
	r      rels
	id     int
	builds map[int][]target
	x      strings.Builder
}

func (s *slideW) next() int { s.id++; return s.id }

// writeSlide writes slide n and its notes.
func (w *writer) writeSlide(n int, s slides.Slide) error {
	master := slides.MasterOf(w.l, s.Master)
	w.writeSlidePart(fmt.Sprintf("ppt/slides/slide%d.xml", n), fmt.Sprintf("../slideLayouts/slideLayout%d.xml", w.layoutOf[master]),
		fmt.Sprintf("ppt/notesSlides/notesSlide%d.xml", n), s)
	return nil
}

// writeSlidePart writes a slide as part on the layout (a target
// relative to the slide), its notes, if any, as notesPart.
func (w *writer) writeSlidePart(part, layoutTarget, notesPart string, s slides.Slide) {
	sw := &slideW{writer: w, id: 1, builds: map[int][]target{}}
	master := slides.MasterOf(w.l, s.Master)
	sw.r.add(relLayout, layoutTarget)
	_, hasTitle := w.l.Frame(master, "title")
	tb, _ := slides.FrameBox(w.l, master, "title", w.w, w.h)
	bb, hasBody := slides.FrameBox(w.l, master, "body", w.w, w.h)
	sw.x.WriteString(xmlHead + `<p:sld ` + nsDecl + `><p:cSld><p:spTree>` + grpSp)
	if len(s.Title) > 0 {
		ph := `type="title"`
		if master == slides.TitleMaster {
			ph = `type="ctrTitle"`
		}
		var box *slides.Box
		if !hasTitle {
			box = &tb
		}
		para := w.para(slides.Para{Inlines: s.Title}, &sw.r, 0, "")
		sw.x.WriteString(shape(sw.next(), "Title", ph, box, `<a:bodyPr/>`, para))
	}
	for _, part := range slides.ByFrame(w.l, master, s) {
		ph := `idx="1"`
		if master == slides.TitleMaster {
			ph = `type="subTitle" idx="1"`
		}
		box, has := bb, hasBody
		if n := slides.BodyIndex(part.Name); n > 1 {
			box, has = slides.FrameBox(w.l, master, part.Name, w.w, w.h)
			ph = fmt.Sprintf(`idx="%d"`, n)
		}
		sw.frame(part.Slide, box, has, ph)
	}
	sw.x.WriteString(`</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr>`)
	sw.x.WriteString(sw.timing())
	sw.x.WriteString(`</p:sld>`)
	if len(s.Notes) > 0 {
		w.writeNotes(notesPart, part, s, &sw.r)
	}
	w.p.add(part, []byte(sw.x.String()), ctSlide)
	w.p.add(relsName(part), sw.r.xml(), "")
}

// frame writes the part of a slide one body frame holds, arranged in
// its box: the first text in the frame's placeholder (ph its p:ph
// attributes; has: the layout has the frame), the rest in shapes of
// their own.
func (sw *slideW) frame(s slides.Slide, bb slides.Box, has bool, ph string) {
	w := sw.writer
	regions := slides.Arrange(s, bb, w.bodySize)
	usedPh := !has
	for _, rg := range regions {
		switch {
		case rg.Picture != nil:
			sw.picture(rg)
		case rg.Table != nil:
			sw.table(rg)
		case !usedPh && !rg.Footnotes:
			usedPh = true
			var box *slides.Box
			if len(regions) > 1 || rg.Box != bb {
				box = &rg.Box
			}
			id := sw.next()
			sw.x.WriteString(shape(id, "Body", ph, box, `<a:bodyPr><a:normAutofit/></a:bodyPr>`, sw.paras(id, rg.Paras, w.bodySize)))
		default:
			id := sw.next()
			name := fmt.Sprintf("Text %d", id)
			if rg.Footnotes {
				name = slides.FootnotesName
			}
			fmt.Fprintf(&sw.x, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="%s"/><p:cNvSpPr txBox="1"/><p:nvPr/></p:nvSpPr>`+
				`<p:spPr>%s<a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:noFill/></p:spPr>`+
				`<p:txBody><a:bodyPr wrap="square" rtlCol="0"><a:normAutofit/></a:bodyPr><a:lstStyle/>%s</p:txBody></p:sp>`,
				id, name, xfrm(rg.Box), sw.paras(id, rg.Paras, w.bodySize))
		}
	}
}

// paras writes a text shape's paragraphs, noting their build steps.
func (s *slideW) paras(spid int, ps []slides.Para, size float64) string {
	var b strings.Builder
	for i, p := range ps {
		if p.Step > 0 {
			ts := s.builds[p.Step]
			if k := len(ts) - 1; k >= 0 && ts[k].spid == spid && ts[k].to == i-1 {
				ts[k].to = i
			} else {
				ts = append(ts, target{spid, i, i})
			}
			s.builds[p.Step] = ts
		}
		b.WriteString(s.para(p, &s.r, size, ""))
	}
	if len(ps) == 0 {
		b.WriteString(emptyPara(s.lang))
	}
	return b.String()
}

// para is one paragraph: its bullet, level and runs; size is the text
// size in points (0: the placeholder's own), algn an alignment.
//
//nolint:gocyclo // one flag a look
func (w *writer) para(p slides.Para, r *rels, size float64, algn string) string {
	var b strings.Builder
	lvl := min(p.Level, 8)
	b.WriteString(`<a:p><a:pPr`)
	quote := 0.0
	if p.Quote {
		quote = indent
	}
	switch p.Bullet {
	case "bullet", "number":
		fmt.Fprintf(&b, ` marL="%d" lvl="%d" indent="%d"`, e(indent*float64(lvl+1)+quote), lvl, -e(indent))
	default:
		fmt.Fprintf(&b, ` marL="%d" lvl="%d" indent="0"`, e(indent*float64(lvl)+quote), lvl)
	}
	if algn != "" {
		fmt.Fprintf(&b, ` algn="%s"`, algn)
	}
	b.WriteString(`>`)
	switch p.Bullet {
	case "bullet":
		char := "•"
		if lvl%2 == 1 {
			char = "–"
		}
		if p.Char != "" {
			char = p.Char
		}
		b.WriteString(`<a:buFont typeface="Arial"/><a:buChar char="` + office.Attr(char) + `"/>`)
	case "number":
		start := ""
		if p.Start > 1 {
			start = fmt.Sprintf(` startAt="%d"`, p.Start)
		}
		b.WriteString(`<a:buFont typeface="+mj-lt"/><a:buAutoNum type="` + autoNum(p.Numbering, p.Marker) + `"` + start + `/>`)
	default:
		b.WriteString(`<a:buNone/>`)
	}
	b.WriteString(`</a:pPr>`)
	runSize := 0.0
	switch {
	case p.Small && size > 0:
		runSize = size * 0.6
	case p.Code && size > 0:
		runSize = size * 0.85
	}
	for _, run := range slides.Runs(p.Inlines, w.b) {
		run.Bold = run.Bold || p.Heading
		run.Italic = run.Italic || p.Quote
		run.Code = run.Code || p.Code
		b.WriteString(w.run(run, r, runSize))
	}
	b.WriteString(`<a:endParaRPr lang="` + w.lang + `" dirty="0"/></a:p>`)
	return b.String()
}

func (w *writer) run(run slides.Run, r *rels, size float64) string {
	if run.Break {
		return `<a:br><a:rPr lang="` + w.lang + `"/></a:br>`
	}
	var a strings.Builder
	a.WriteString(`<a:rPr lang="` + w.lang + `"`)
	if size > 0 {
		fmt.Fprintf(&a, ` sz="%d"`, int(size*100))
	}
	for _, f := range []struct {
		on   bool
		attr string
	}{{run.Bold, ` b="1"`}, {run.Italic, ` i="1"`}, {run.Underline, ` u="sng"`}, {run.Strike, ` strike="sngStrike"`},
		{run.Sup && !run.Note, ` baseline="30000"`}, {run.Note, fmt.Sprintf(` baseline="%d"`, slides.NoteRaise*1000)}, {run.Sub, ` baseline="-25000"`}} {
		if f.on {
			a.WriteString(f.attr)
		}
	}
	a.WriteString(` dirty="0"`)
	var kids string
	if run.Code {
		kids += `<a:latin typeface="Courier New"/><a:cs typeface="Courier New"/>`
	}
	if run.URL != "" {
		kids += `<a:hlinkClick r:id="` + r.external(relLink, run.URL) + `"/>`
	}
	if kids == "" {
		a.WriteString(`/>`)
	} else {
		a.WriteString(`>` + kids + `</a:rPr>`)
	}
	if run.Field == "page" {
		return `<a:fld id="{B6F15528-21DE-4FAA-801E-634DDDAF4B2B}" type="slidenum">` + a.String() + `<a:t>‹#›</a:t></a:fld>`
	}
	return `<a:r>` + a.String() + `<a:t>` + esc(run.Text) + `</a:t></a:r>`
}

// imageTypes are the content types of the pictures PPTX embeds, those
// PowerPoint is known to draw (an SVG only with its PNG drawing beside
// it); another picture is its PNG drawing when it is a metafile drawn
// here, else a placeholder shape (placeholder).
var imageTypes = map[string]string{"png": "image/png", "jpeg": "image/jpeg", "gif": "image/gif",
	"bmp": "image/bmp", "tif": "image/tiff", "tiff": "image/tiff", "emf": "image/x-emf", "wmf": "image/x-wmf", "svg": "image/svg+xml"}

// The original of a picture PowerPoint cannot draw is kept beside its
// placeholder: a part of its own (an octet stream), named by a
// relationship of InQuire's type from an a:ext of InQuire's URI on the
// placeholder's cNvPr, which PowerPoint ignores (Google Slides drops
// it; the placeholder stays).
const (
	relOriginal = "https://github.com/LaPingvino/inquire/relationships/original-picture"
	extOriginal = "{6F1C0D2A-9B4E-4C7A-8E3D-1A5B2C9F7E40}" // InQuire: the original picture
	nsInquire   = "https://github.com/LaPingvino/inquire/pptx"
)

// PlaceholderPrefix starts the name of the shape that stands for a
// picture PowerPoint cannot draw (SVM, PICT, …): the picture's path
// follows, and the reader takes the shape back as that picture.
const PlaceholderPrefix = "Picture placeholder: "

// embed adds a picture's bytes as a media part once, its relationship
// on the slide, and gives the relationship's id.
func (s *slideW) embed(key string, data []byte, ext string) string {
	media, ok := s.media[key]
	if !ok {
		media = fmt.Sprintf("ppt/media/%s%d.%s", s.mediaBase, len(s.media)+1, ext)
		s.media[key] = media
		s.p.add(media, data, "")
		s.p.defaults[ext] = imageTypes[ext]
	}
	return s.r.add(relImage, "../media/"+path.Base(media))
}

// picture fits a picture into its region, keeping its aspect: embedded
// when the bundle has it (an SVG with a PNG drawing of it for
// applications without SVG; a metafile PowerPoint cannot draw, an SVM,
// as its PNG drawing, the original kept beside it as a placeholder
// keeps it), linked when it is named by a URL or a path
// the bundle lacks; a link it stood in is the picture's click.
func (s *slideW) picture(rg slides.Region) {
	pic := *rg.Picture
	id := s.next()
	if rg.Step > 0 {
		s.builds[rg.Step] = append(s.builds[rg.Step], target{id, -1, -1})
	}
	box := rg.Box
	blip, orig := `<a:blip/>`, ""
	if data, ext, ok := slides.PictureData(s.b, pic.URL); ok && !pic.Linked() {
		if ext == "jpg" {
			ext = "jpeg"
		}
		box = slides.Fit(box, data, ext)
		png, drawn := svgPNG(data, ext)
		if imageTypes[ext] == "" {
			if drawing, ok := metafilePNG(data, box.W); ok { // drawn here, the original kept beside it
				blip = `<a:blip r:embed="` + s.embed(pic.URL+"#png", drawing, "png") + `"/>`
				orig = s.original(pic.URL)
			} else {
				s.placeholder(id, pic, box)
				return
			}
		} else if ext == "svg" && !drawn {
			s.placeholder(id, pic, box)
			return
		}
		switch {
		case orig != "":
		case drawn:
			blip = `<a:blip r:embed="` + s.embed(pic.URL+"#png", png, "png") + `"><a:extLst><a:ext uri="{96DAC541-7B7A-43D3-8B79-37D633B846F1}">` +
				`<asvg:svgBlip xmlns:asvg="http://schemas.microsoft.com/office/drawing/2016/SVG/main" r:embed="` + s.embed(pic.URL, data, ext) + `"/></a:ext></a:extLst></a:blip>`
		default:
			blip = `<a:blip r:embed="` + s.embed(pic.URL, data, ext) + `"/>`
		}
	} else if pic.URL != "" {
		blip = `<a:blip r:link="` + s.r.external(relImage, pic.URL) + `"/>`
	}
	click := ""
	if rg.Link != "" {
		click = `<a:hlinkClick r:id="` + s.r.external(relLink, rg.Link) + `"/>`
	}
	fmt.Fprintf(&s.x, `<p:pic><p:nvPicPr><p:cNvPr id="%d" name="Picture %d" descr="%s">%s%s</p:cNvPr><p:cNvPicPr><a:picLocks noChangeAspect="1"/></p:cNvPicPr><p:nvPr/></p:nvPicPr>`+
		`<p:blipFill>%s<a:stretch><a:fillRect/></a:stretch></p:blipFill>`+
		`<p:spPr>%s<a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr></p:pic>`, id, id, esc(pic.Text), click, orig, blip, xfrm(box))
}

// placeholder is a light outlined box with a picture's description (its
// path if it has none), named for the reader to take it back as the
// picture, the original's bytes kept beside it (original): for pictures
// PowerPoint cannot draw.
func (s *slideW) placeholder(id int, pic model.Inline, box slides.Box) {
	alt := pic.Text
	if alt == "" {
		alt = path.Base(pic.URL)
	}
	var r rels
	fmt.Fprintf(&s.x, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="%s" descr="%s">%s</p:cNvPr><p:cNvSpPr/><p:nvPr/></p:nvSpPr>`+
		`<p:spPr>%s<a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:noFill/><a:ln w="9525"><a:solidFill><a:srgbClr val="BFBFBF"/></a:solidFill></a:ln></p:spPr>`+
		`<p:txBody><a:bodyPr anchor="ctr"><a:normAutofit/></a:bodyPr><a:lstStyle/>%s</p:txBody></p:sp>`,
		id, esc(PlaceholderPrefix+pic.URL), esc(pic.Text), s.original(pic.URL), xfrm(box), s.para(slides.Para{Inlines: []model.Inline{model.T(alt)}}, &r, 0, "ctr"))
}

// original keeps a picture's bytes as a part of its own, not an image
// to PowerPoint, and is the cNvPr extension that names it ("" when the
// bundle lacks it).
func (s *slideW) original(url string) string {
	data, ext, ok := slides.PictureData(s.b, url)
	if !ok {
		return ""
	}
	if ext == "" || imageTypes[ext] != "" {
		ext = "bin"
	}
	media, ok := s.media[url]
	if !ok {
		media = fmt.Sprintf("ppt/media/%s%d.%s", s.mediaBase, len(s.media)+1, ext)
		s.media[url] = media
		s.p.add(media, data, "")
		if s.p.defaults[ext] == "" {
			s.p.defaults[ext] = "application/octet-stream"
		}
	}
	rid := s.r.add(relOriginal, "../media/"+path.Base(media))
	return `<a:extLst><a:ext uri="` + extOriginal + `"><inq:original xmlns:inq="` + nsInquire + `" r:id="` + rid + `"/></a:ext></a:extLst>`
}

// metafilePNG is a metafile PowerPoint cannot draw (an SVM) drawn as a
// PNG for a box w points wide; ok false when it draws nothing here
// (EMF+ only, damaged, no metafile).
func metafilePNG(data []byte, w float64) ([]byte, bool) {
	p := metafile.Drawable(data)
	if p == nil {
		return nil, false
	}
	drawing, err := p.StandIn(w)
	return drawing, err == nil
}

// svgPNG is an SVG picture drawn as PNG (ok false for other pictures,
// or an SVG that cannot be drawn).
func svgPNG(data []byte, ext string) ([]byte, bool) {
	if ext != "svg" {
		return nil, false
	}
	if p := metafile.DrawableSVG(data); p != nil { // with its text, in its fonts
		if drawing, err := p.StandIn(0); err == nil {
			return drawing, true
		}
	}
	img, err := images.DrawSVG(data, 1600)
	if err != nil {
		return nil, false
	}
	var buf bytes.Buffer
	if png.Encode(&buf, img) != nil {
		return nil, false
	}
	return buf.Bytes(), true
}

// table writes a table as a graphic frame with PowerPoint's default
// table style.
func (s *slideW) table(rg slides.Region) {
	t := rg.Table
	cols := 0
	for _, r := range t.Rows {
		cols = max(cols, len(r))
	}
	if cols == 0 {
		return
	}
	id := s.next()
	if rg.Step > 0 {
		s.builds[rg.Step] = append(s.builds[rg.Step], target{id, -1, -1})
	}
	size := min(s.bodySize, 18)
	rowH := size * 1.9
	h := min(rowH*float64(len(t.Rows)), rg.Box.H)
	first := ""
	if t.Header {
		first = ` firstRow="1"`
	}
	var x strings.Builder
	fmt.Fprintf(&x, `<p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="%d" name="Table %d"/><p:cNvGraphicFramePr><a:graphicFrameLocks noGrp="1"/></p:cNvGraphicFramePr><p:nvPr/></p:nvGraphicFramePr>`+
		`<p:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></p:xfrm><a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/table">`+
		`<a:tbl><a:tblPr%s bandRow="1"><a:tableStyleId>%s</a:tableStyleId></a:tblPr><a:tblGrid>`,
		id, id, e(rg.Box.X), e(rg.Box.Y), e(rg.Box.W), e(h), first, tableStyle)
	colW := e(rg.Box.W) / int64(cols)
	for c := 0; c < cols; c++ {
		fmt.Fprintf(&x, `<a:gridCol w="%d"/>`, colW)
	}
	x.WriteString(`</a:tblGrid>`)
	for _, row := range t.Rows {
		fmt.Fprintf(&x, `<a:tr h="%d">`, e(h/float64(len(t.Rows))))
		for c := 0; c < cols; c++ {
			var cell []model.Inline
			if c < len(row) {
				cell = row[c]
			}
			algn := ""
			if c < len(t.Align) {
				algn = map[string]string{"left": "l", "center": "ctr", "right": "r"}[t.Align[c]]
			}
			x.WriteString(`<a:tc><a:txBody><a:bodyPr/><a:lstStyle/>` + s.para(slides.Para{Inlines: cell}, &s.r, size, algn) + `</a:txBody><a:tcPr/></a:tc>`)
		}
		x.WriteString(`</a:tr>`)
	}
	x.WriteString(`</a:tbl></a:graphicData></a:graphic></p:graphicFrame>`)
	s.x.WriteString(x.String())
}

// timing is the slide's builds: a click a step, each showing its
// shapes or paragraphs with PowerPoint's "appear" effect.
func (s *slideW) timing() string {
	if len(s.builds) == 0 {
		return ""
	}
	steps := 0
	for k := range s.builds {
		steps = max(steps, k)
	}
	var x strings.Builder
	ctn := 2
	next := func() int { ctn++; return ctn }
	bld := map[int]bool{}
	for k := 1; k <= steps; k++ {
		ts := s.builds[k]
		if len(ts) == 0 {
			continue
		}
		fmt.Fprintf(&x, `<p:par><p:cTn id="%d" fill="hold"><p:stCondLst><p:cond delay="indefinite"/></p:stCondLst><p:childTnLst>`, next())
		fmt.Fprintf(&x, `<p:par><p:cTn id="%d" fill="hold"><p:stCondLst><p:cond delay="0"/></p:stCondLst><p:childTnLst>`, next())
		for i, t := range ts {
			node := "clickEffect"
			if i > 0 {
				node = "withEffect"
			}
			tgt := fmt.Sprintf(`<p:spTgt spid="%d"/>`, t.spid)
			if t.from >= 0 {
				tgt = fmt.Sprintf(`<p:spTgt spid="%d"><p:txEl><p:pRg st="%d" end="%d"/></p:txEl></p:spTgt>`, t.spid, t.from, t.to)
				bld[t.spid] = true
			}
			fmt.Fprintf(&x, `<p:par><p:cTn id="%d" presetID="1" presetClass="entr" presetSubtype="0" fill="hold" grpId="0" nodeType="%s">`+
				`<p:stCondLst><p:cond delay="0"/></p:stCondLst><p:childTnLst><p:set><p:cBhvr><p:cTn id="%d" dur="1" fill="hold">`+
				`<p:stCondLst><p:cond delay="0"/></p:stCondLst></p:cTn><p:tgtEl>%s</p:tgtEl><p:attrNameLst><p:attrName>style.visibility</p:attrName>`+
				`</p:attrNameLst></p:cBhvr><p:to><p:strVal val="visible"/></p:to></p:set></p:childTnLst></p:cTn></p:par>`, next(), node, next(), tgt)
		}
		x.WriteString(`</p:childTnLst></p:cTn></p:par></p:childTnLst></p:cTn></p:par>`)
	}
	var bl strings.Builder // text shapes built by paragraph; pictures and tables need no entry
	for k := 1; k <= steps; k++ {
		for _, t := range s.builds[k] {
			if t.from >= 0 && bld[t.spid] {
				fmt.Fprintf(&bl, `<p:bldP spid="%d" grpId="0" build="p"/>`, t.spid)
				bld[t.spid] = false
			}
		}
	}
	bldLst := ""
	if bl.Len() > 0 {
		bldLst = `<p:bldLst>` + bl.String() + `</p:bldLst>`
	}
	return `<p:timing><p:tnLst><p:par><p:cTn id="1" dur="indefinite" restart="never" nodeType="tmRoot"><p:childTnLst>` +
		`<p:seq concurrent="1" nextAc="seek"><p:cTn id="2" dur="indefinite" nodeType="mainSeq"><p:childTnLst>` + x.String() +
		`</p:childTnLst></p:cTn><p:prevCondLst><p:cond evt="onPrev" delay="0"><p:tgtEl><p:sldTgt/></p:tgtEl></p:cond></p:prevCondLst>` +
		`<p:nextCondLst><p:cond evt="onNext" delay="0"><p:tgtEl><p:sldTgt/></p:tgtEl></p:cond></p:nextCondLst></p:seq>` +
		`</p:childTnLst></p:cTn></p:par></p:tnLst>` + bldLst + `</p:timing>`
}

// writeNotes writes a slide's notes slide as part.
func (w *writer) writeNotes(part, slidePart string, s slides.Slide, slideRels *rels) {
	slideRels.add(relNotes, "../notesSlides/"+path.Base(part))
	var r rels
	r.add(relNotesM, "../"+strings.TrimPrefix(w.notesMaster, "ppt/"))
	r.add(relSlide, "../slides/"+path.Base(slidePart))
	var paras strings.Builder
	for _, p := range slides.Paras(s.Notes) {
		paras.WriteString(w.para(p, &r, 12, ""))
	}
	x := xmlHead + `<p:notes ` + nsDecl + `><p:cSld><p:spTree>` + grpSp +
		`<p:sp><p:nvSpPr><p:cNvPr id="2" name="Slide Image Placeholder 1"/><p:cNvSpPr><a:spLocks noGrp="1" noRot="1" noChangeAspect="1"/></p:cNvSpPr>` +
		`<p:nvPr><p:ph type="sldImg" idx="2"/></p:nvPr></p:nvSpPr><p:spPr/></p:sp>` +
		shape(3, "Notes Placeholder 2", `type="body" idx="3"`, nil, `<a:bodyPr/>`, paras.String()) +
		`</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:notes>`
	w.p.add(part, []byte(x), ctNotes)
	w.p.add(relsName(part), r.xml(), "")
}
