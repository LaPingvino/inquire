package ooxml

import (
	"fmt"
	"path"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/units"
)

// Headers and footers (docs/DESIGN.md §5.0): a DOCX's are page frames in
// the header or footer region, as an ODT's are: the last section's
// default ones on every page, or its first-page ones on page 1 and the
// default ones after (w:titlePg). A fresh DOCX writes such frames as
// its header and footer parts again; a patched one keeps its own parts
// as they were (an edit to them is not exported).

const relFooter = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer"

// headerFooters reads the section's headers and footers as region frames.
func (r *reader) headerFooters(sect *office.Node) []*model.Block {
	tp := onOff(sect.Child(W, "titlePg"))
	first := tp != nil && *tp
	pt := func(n *office.Node, k string) units.Length { f, _ := twipsPt(n.Get(W, k)); return units.Length(f) }
	pw := pt(sect.Child(W, "pgSz"), "w")
	m := sect.Child(W, "pgMar")
	var out []*model.Block
	for _, region := range []string{layout.RegionHeader, layout.RegionFooter} {
		refs := map[string]string{}
		for _, ref := range sect.Children(W, region+"Reference") {
			refs[cmpOr(ref.Get(W, "type"), "default")] = ref.Get(R, "id")
		}
		type use struct {
			typ   string
			page  int
			pages string
		}
		uses := []use{{"default", 1, "all"}}
		if first { // page 1 has its own (none when the section gives none)
			uses = []use{{"first", 1, ""}, {"default", 1, "after"}}
		}
		for _, u := range uses {
			src, ok := r.hfPart(refs[u.typ])
			if !ok {
				continue
			}
			els, rels := src.els, src.rels
			label := strings.ToUpper(region[:1]) + region[1:] + map[string]string{"first": " First", "default": ""}[u.typ]
			name := r.uniqueName(layout.FrameName(label))
			lf := layout.Frame{Name: name, Anchor: layout.AnchorPage, Page: u.page, Pages: u.pages, Region: region,
				X: pt(m, "left"), W: pw - pt(m, "left") - pt(m, "right"), Grow: true, Wrap: layout.WrapNone}
			if region == layout.RegionHeader {
				lf.Y = pt(m, "header")
			} else {
				lf.VPos, lf.VRel = "bottom", "page"
				lf.Margin = "0cm 0cm " + layout.Cm(pt(m, "footer")) + " 0cm"
			}
			if d := regionBox(els); d != nil { // a box of its own (a region with a look, as written so): the frame itself
				delete(r.used, name)
				name = r.frameName(d)
				box := r.geometry(d, name)
				box.Anchor, box.Page, box.Pages, box.Region, box.HRel, box.VRel = layout.AnchorPage, u.page, u.pages, region, "", ""
				lf, els = box, majors(d.Find(W, "txbxContent"))
				src.els = els // (patched as the box's text)
			}
			saved := r.rels
			r.rels = rels
			b := &model.Block{Kind: model.Div, Children: r.frameBody(els, name)}
			r.rels = saved
			b.Attr.ID = name
			b.Attr.Set("frame", name)
			r.regionSrc[name] = src
			r.layout.AnchoredFrames = append(r.layout.AnchoredFrames, lf)
			out = append(out, r.top([]item{{kind: "frame", block: b, slot: -1}}))
		}
	}
	return out
}

// regionBox is the text box a header's or footer's only paragraph holds
// and nothing else, placed on the page (a region frame with a fill,
// border or corners, as a fresh DOCX writes it), else nil.
func regionBox(els []*office.Node) *office.Node {
	if len(els) != 1 || !els[0].Is(W, "p") {
		return nil
	}
	for _, run := range els[0].Children(W, "r") { // no text beside the box
		if strings.TrimSpace(run.Child(W, "t").InnerText()) != "" || run.Child(W, "tab") != nil {
			return nil
		}
	}
	hosted := hostedFrames(els[0])
	if len(hosted) != 1 {
		return nil
	}
	d := frameDrawing(hosted[0])
	if d == nil || isVMLBox(d) || drawingKind(d) != "text" {
		return nil
	}
	a := d.Child(WP, "anchor")
	if a == nil || a.Child(WP, "positionH").Get("", "relativeFrom") != "page" || a.Child(WP, "positionV").Get("", "relativeFrom") != "page" ||
		a.Path(WP, "positionH", "posOffset") == nil || a.Path(WP, "positionV", "posOffset") == nil {
		return nil
	}
	return d
}

// regionPart is a header or footer part as read: its name, bytes, body
// elements and relationships (targets relative to word/, as the
// reader takes them).
type regionPart struct {
	part string
	data []byte
	els  []*office.Node
	rels *rels
}

// hfPart is a header or footer part; false when it is missing or holds
// nothing but a master's background.
func (r *reader) hfPart(rid string) (regionPart, bool) {
	target, external := r.rels.target(rid)
	if rid == "" || target == "" || external {
		return regionPart{}, false
	}
	part := path.Clean(path.Join("word", target))
	data, err := r.pkg.Read(part)
	if err != nil {
		return regionPart{}, false
	}
	t, err := office.Parse(data)
	if err != nil || t.Root() == nil {
		return regionPart{}, false
	}
	hrels := newRels("rId")
	if d, err := r.pkg.Read(path.Join(path.Dir(part), "_rels", path.Base(part)+".rels")); err == nil {
		hrels = readRels(d, "rId")
	}
	// targets relative to word/, as the reader takes them
	dir := path.Dir(target)
	for i := range hrels.items {
		if !hrels.items[i].External && dir != "." {
			hrels.items[i].Target = path.Join(dir, hrels.items[i].Target)
		}
	}
	els := majors(t.Root())
	empty := true
	for _, e := range els {
		if strings.TrimSpace(wText(e)) != "" || hasOwnDrawing(e) {
			empty = false
		}
	}
	return regionPart{part: part, data: data, els: els, rels: hrels}, !empty
}

// patchRegions writes the header and footer frames' edits into their
// parts, as the body's are patched: an unchanged paragraph as it was.
func (p *patcher) patchRegions(sect *office.Node) {
	if sect == nil {
		return
	}
	p.r.headerFooters(sect)
	if len(p.r.regionSrc) == 0 {
		return
	}
	for _, top := range p.b.Doc.Blocks {
		if top.Kind != model.Div || !isFrame(top) {
			continue
		}
		name := layout.FrameOf(top)
		src, ok := p.r.regionSrc[name]
		if !ok || p.frameOf(top).Region == "" || p.changed[src.part] != nil {
			continue
		}
		relsPart := path.Join(path.Dir(src.part), "_rels", path.Base(src.part)+".rels")
		saved, savedRels, savedHold := p.cur, p.r.rels, p.holdFrames
		p.cur, p.r.rels, p.holdFrames = readRels(p.read(relsPart), "rIdInq"), src.rels, false
		text := office.Reassemble(office.CutBody(src.data, src.els), p.idx.Sub(office.FrameBody(name), len(src.els)), top.Children, unitsOf,
			func(u unit) string { return key(u, p.b) },
			func(u unit, slot int) string {
				if slot < 0 {
					return p.unitXML(u, nil)
				}
				t := p.tmplFor(src.els[slot])
				t.src = src.data
				return p.unitXML(u, t)
			})
		if text != string(src.data) {
			p.changed[src.part] = []byte(text)
			p.patchRels(relsPart, p.cur)
		}
		p.cur, p.r.rels, p.holdFrames = saved, savedRels, savedHold
	}
}

// hasOwnDrawing reports whether an element holds a drawing that is not a
// master's background.
func hasOwnDrawing(e *office.Node) bool {
	for _, k := range e.Elements() {
		if k.Is(W, "drawing") || k.Is(W, "pict") || k.Is(W, "object") {
			if !isMasterDrawing(k) {
				return true
			}
			continue
		}
		if hasOwnDrawing(k) {
			return true
		}
	}
	return false
}

// isMasterDrawing reports whether a drawing is a layout master's
// background (masterHeader's): not a frame or picture of the text.
func isMasterDrawing(d *office.Node) bool {
	return strings.HasPrefix(d.Find(WP, "docPr").Get("", "name"), masterPrefix)
}

// hasRegions reports whether a bundle has header or footer frames.
func hasRegions(b *bundle.Bundle) bool {
	if b.Layout == nil {
		return false
	}
	for _, lf := range b.Layout.AnchoredFrames {
		if lf.Region != "" && lf.Anchor == layout.AnchorPage {
			return true
		}
	}
	return false
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

const relHeader = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/header"

// regionParts writes the region frames a fresh document has (w.regions)
// as header and footer parts, the master's picture in the headers: the
// sectPr references, whether page 1 has its own (w:titlePg), the parts.
func (w *writer) regionParts(pw, ph float64) (refs string, titlePg bool, parts []office.Part) {
	type key struct{ region, typ string }
	frames := map[key]*model.Block{}
	for _, b := range w.regions {
		f := w.frameOf(b)
		typ := "default"
		if f.Pages == "" && f.Page <= 1 {
			typ = "first"
		}
		if frames[key{f.Region, typ}] == nil {
			frames[key{f.Region, typ}] = b
		}
	}
	titlePg = frames[key{layout.RegionHeader, "first"}] != nil || frames[key{layout.RegionFooter, "first"}] != nil
	_, m := firstMaster(w.b.Layout)
	hasMaster := m != nil && m.Image != ""
	n := 0
	for _, region := range []string{layout.RegionHeader, layout.RegionFooter} {
		for _, typ := range []string{"default", "first"} {
			b := frames[key{region, typ}]
			master := region == layout.RegionHeader && hasMaster && (typ == "default" || titlePg)
			if typ == "first" && !titlePg || b == nil && !master && typ != "first" {
				continue // (page 1's own, when it has one, may be empty)
			}
			n++
			rl := newRels("rId")
			body := w.regionBody(b, master, rl, pw, ph)
			el, rel := "w:hdr", relHeader
			if region == layout.RegionFooter {
				el, rel = "w:ftr", relFooter
			}
			name := fmt.Sprintf("%s%d.xml", region, n)
			rid := w.docRels.id(rel, name, false)
			refs += fmt.Sprintf(`<w:%sReference w:type="%s" r:id="%s"/>`, region, typ, rid)
			xml := xmlHeader + `<` + el + ` ` + docNS + `>` + body + `</` + el + `>`
			parts = append(parts, office.Part{Name: "word/" + name, Data: []byte(xml)})
			if len(rl.added) > 0 {
				parts = append(parts, office.Part{Name: "word/_rels/" + name + ".rels", Data: rl.xml()})
			}
		}
	}
	return refs, titlePg, parts
}

// uniqueName is a name no block has taken yet.
func (r *reader) uniqueName(name string) string {
	for r.used[name] {
		name += "x"
	}
	r.used[name] = true
	return name
}

// regionBody is a header's or footer's paragraphs: the master's picture
// (in a header) and the frame's blocks, their relationships in rl.
func (w *writer) regionBody(b *model.Block, master bool, rl *rels, pw, ph float64) string {
	saved, hold := w.cur, w.holdFrames
	w.cur, w.holdFrames = rl, true
	defer func() { w.cur, w.holdFrames = saved, hold }()
	var body strings.Builder
	if master {
		body.WriteString(w.masterPara(pw, ph))
	}
	if b != nil && regionLook(w.frameOf(b)) {
		// a fill, border or corners: a box on the page holding the text,
		// as the frame is (a header's own paragraphs have no box)
		f := w.frameOf(b)
		f.Anchor, f.HRel, f.VRel, f.HPos = layout.AnchorPage, "", "", ""
		if f.Wrap == "" {
			f.Wrap = layout.WrapNone // (a region keeps the text off it)
		}
		if v := w.frameOf(b); v.VPos != "" {
			_, _, m := office.Page(w.b, w.sheet)
			f.Y = units.Length(ph) - f.H // at the foot: of the page, or of its margin
			if v.VRel == "margin" || v.VRel == "" {
				f.Y -= units.Length(m[2])
			}
			if v.VPos == "top" {
				f.Y = units.Length(m[0])
			}
			f.VPos = ""
		}
		if v := w.frameOf(b); v.HPos != "" || v.W <= 0 {
			_, _, m := office.Page(w.b, w.sheet)
			if f.W <= 0 {
				f.W = units.Length(pw - m[1] - m[3])
			}
			f.X = units.Length(m[3])
			switch v.HPos {
			case "center":
				f.X = units.Length(pw-float64(f.W)) / 2
			case "right":
				f.X = units.Length(pw-m[1]) - f.W
			}
		}
		if x := w.drawFrame(b, f); x != "" {
			body.WriteString(`<w:p><w:pPr><w:spacing w:before="0" w:after="0" w:line="20" w:lineRule="exact"/></w:pPr><w:r>` + x + `</w:r></w:p>`)
			return body.String()
		}
	}
	if b != nil {
		for _, c := range b.Children {
			for _, u := range unitsOf(c) {
				if !isFrame(u.b) && u.b.Kind != model.Para && u.b.Kind != model.Heading {
					body.WriteString(w.flushPending())
				}
				body.WriteString(w.unitXML(u, nil))
			}
		}
		body.WriteString(w.flushPending())
	}
	if body.Len() == 0 {
		return "<w:p/>"
	}
	return body.String()
}

// regionLook reports whether a region frame has a look of its own: a
// fill, a border, rounded corners.
func regionLook(f layout.Frame) bool {
	return f.Background != "" || f.Border != "" || f.Radius > 0
}

// otherHeaders notes the headers and footers the model has no place for:
// even pages' (the last section's) and earlier sections' own. A
// passthrough export keeps them as they were.
func (r *reader) otherHeaders(body *office.Node) {
	var sects []*office.Node
	for _, e := range body.Elements() {
		if s := e.Path(W, "pPr", "sectPr"); s != nil {
			sects = append(sects, s)
		}
	}
	earlier := false
	for _, s := range sects {
		if len(s.Children(W, "headerReference"))+len(s.Children(W, "footerReference")) > 0 {
			earlier = true
		}
	}
	if earlier {
		r.losses = append(r.losses, "an earlier section's own headers or footers left out (the last section's are read)")
	}
	if s := body.Elements(); len(s) > 0 && s[len(s)-1].Is(W, "sectPr") {
		for _, ref := range append(s[len(s)-1].Children(W, "headerReference"), s[len(s)-1].Children(W, "footerReference")...) {
			if ref.Get(W, "type") == "even" {
				r.losses = append(r.losses, "the even pages' header or footer left out (the odd pages' are read)")
				return
			}
		}
	}
}
