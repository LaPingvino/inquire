package ooxml

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/units"
)

// Anchored frames (docs/DESIGN.md §5): a drawing anchored in a paragraph
// (wp:anchor) holding a picture or a text box (wps:txbx) becomes a block
// of its own before the paragraph, named by frame=name, its place and
// size in layout.toml's [[frames]]. A text box Word writes twice (the
// DrawingML shape and the VML fallback in mc:AlternateContent) is read
// once, from the shape, and both are written again on an edit.

// WPS is the namespace of Word's DrawingML shapes.
const WPS = "http://schemas.microsoft.com/office/word/2010/wordprocessingShape"

// frameDrawing is the w:drawing a run's element holds that becomes a
// frame (an anchored picture or text box, an inline text box), else nil.
func frameDrawing(c *office.Node) *office.Node {
	d := c
	if c.Is(MC, "AlternateContent") {
		d = nil
		if ch := c.Child(MC, "Choice"); ch != nil {
			d = ch.Child(W, "drawing")
		}
	}
	if isVMLBox(d) {
		return d
	}
	if d == nil || !d.Is(W, "drawing") || isMasterDrawing(d) {
		return nil
	}
	switch drawingKind(d) {
	case "text":
		return d
	case "picture":
		if d.Child(WP, "anchor") != nil {
			return d
		}
	}
	return nil
}

// drawingKind is what a drawing holds that maps: "text", "picture", "".
func drawingKind(d *office.Node) string {
	switch {
	case d.Find(WPS, "txbx") != nil && d.Find(W, "txbxContent") != nil, isVMLBox(d):
		return "text"
	case d.Find(PIC, "pic") != nil && d.Find(A, "blip") != nil:
		return "picture"
	}
	return ""
}

// hostedFrames are the run elements of a paragraph that become frames,
// in order.
func hostedFrames(p *office.Node) []*office.Node {
	var out []*office.Node
	var walk func(n *office.Node)
	walk = func(n *office.Node) {
		for _, k := range n.Elements() {
			switch {
			case k.Is(W, "r"):
				for _, c := range k.Elements() {
					if frameDrawing(c) != nil {
						out = append(out, c)
					}
				}
			case k.Is(W, "hyperlink"), k.Is(W, "smartTag"), k.Is(W, "customXml"), k.Is(W, "ins"):
				walk(k)
			}
		}
	}
	walk(p)
	return out
}

// anyAttr is an attribute by its local name, unqualified or (as some
// tools write it) prefixed.
func anyAttr(n *office.Node, local string) string {
	if v := n.Get("", local); v != "" || n == nil {
		return v
	}
	for _, a := range n.Attr {
		if a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

func emu(s string) units.Length {
	v, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return units.Length(v / emuPerPt)
}

var relIn = map[string]string{"page": "page", "margin": "margin", "leftMargin": "page", "rightMargin": "page",
	"topMargin": "page", "bottomMargin": "page", "insideMargin": "page", "outsideMargin": "page"}

// cmpLen is a, or b when a is zero.
func cmpLen(a, b units.Length) units.Length {
	if a != 0 {
		return a
	}
	return b
}

// geometry is an anchored drawing's place, size and look.
//
//nolint:gocyclo // one step a property of the anchor
func (r *reader) geometry(d *office.Node, name string) layout.Frame {
	if isVMLBox(d) {
		return vmlGeometry(d, name)
	}
	lf := layout.Frame{Name: name, Anchor: layout.AnchorParagraph}
	ext := d.Find(WP, "extent")
	lf.W, lf.H = emu(anyAttr(ext, "cx")), emu(anyAttr(ext, "cy"))
	if lf.W == 0 || lf.H == 0 { // no extent: the shape's own size
		if x := d.Find(A, "xfrm").Child(A, "ext"); x != nil {
			lf.W, lf.H = cmpLen(lf.W, emu(anyAttr(x, "cx"))), cmpLen(lf.H, emu(anyAttr(x, "cy")))
		}
	}
	a := d.Child(WP, "anchor")
	if a == nil && office.Lifted(r.props, d.Find(WP, "docPr").Get("", "name")) { // a paragraph frame written so (liftedFrame)
		lf = liftedGeometry(lf, d.Child(WP, "inline"), r.liftAlign)
		lf.Z = office.LiftedZ(r.props, d.Find(WP, "docPr").Get("", "name"))
		return lf
	}
	if a == nil { // an inline text box: in its line
		lf.Anchor = layout.AnchorChar
		return lf
	}
	if ph := a.Child(WP, "positionH"); ph != nil {
		lf.HRel = relIn[ph.Get("", "relativeFrom")]
		if o := ph.Child(WP, "posOffset"); o != nil {
			lf.X = emu(o.InnerText())
		} else if al := ph.Child(WP, "align").InnerText(); al != "" {
			lf.HPos = map[string]string{"left": "left", "inside": "inside", "center": "center", "right": "right", "outside": "outside"}[al]
		}
	}
	if pv := a.Child(WP, "positionV"); pv != nil {
		lf.VRel = relIn[pv.Get("", "relativeFrom")]
		if o := pv.Child(WP, "posOffset"); o != nil {
			lf.Y = emu(o.InnerText())
		} else if al := pv.Child(WP, "align").InnerText(); al != "" {
			lf.VPos = map[string]string{"top": "top", "inside": "top", "center": "middle", "bottom": "bottom", "outside": "bottom"}[al]
		}
	}
	lf.Wrap = layout.WrapThrough // wrapNone: in front of the text or behind it
	for _, k := range a.Elements() {
		switch k.Name.Local {
		case "wrapTopAndBottom":
			lf.Wrap = layout.WrapNone
		case "wrapSquare", "wrapTight", "wrapThrough":
			lf.Wrap = map[string]string{"left": layout.WrapLeft, "right": layout.WrapRight}[k.Get("", "wrapText")]
			if lf.Wrap == "" {
				lf.Wrap = layout.WrapAround
			}
		}
	}
	lf.Z, _ = strconv.Atoi(a.Get("", "relativeHeight"))
	if b := a.Get("", "behindDoc"); b == "1" || b == "true" {
		lf.Z = -max(lf.Z, 1) // behind the text, even at height 0
	}
	var m []string
	nonzero := false
	for _, k := range []string{"distT", "distR", "distB", "distL"} {
		l := emu(a.Get("", k))
		nonzero = nonzero || l != 0
		m = append(m, layout.Cm(l))
	}
	if nonzero {
		lf.Margin = strings.Join(m, " ")
	}
	shapeLook(&lf, d)
	if lf.H == 0 { // no height: it grows with its text (no width: the writers and the renderer take the column's)
		lf.Grow = true
	}
	return lf
}

// liftedGeometry is a paragraph frame written as an inline drawing in a
// paragraph of its own: aligned as the paragraph, its margins the
// drawing's.
func liftedGeometry(lf layout.Frame, in *office.Node, align string) layout.Frame {
	lf.Anchor, lf.Wrap = layout.AnchorParagraph, layout.WrapNone
	if align == "center" || align == "right" {
		lf.HPos = align
	}
	var m []string
	nonzero := false
	for _, k := range []string{"distT", "distR", "distB", "distL"} {
		l := emu(in.Get("", k))
		nonzero = nonzero || l != 0
		m = append(m, layout.Cm(l))
	}
	if nonzero {
		lf.Margin = strings.Join(m, " ")
	}
	return lf
}

// shapeLook is a text box's fill, line, corners and growth.
func shapeLook(lf *layout.Frame, d *office.Node) {
	if sp := d.Find(WPS, "spPr"); sp != nil {
		if g := sp.Child(A, "prstGeom"); g.Get("", "prst") == "roundRect" {
			adj := 16667.0 // Word's: a sixth of the shorter side
			if gd := g.Child(A, "avLst").Child(A, "gd"); gd != nil {
				if v, ok := strings.CutPrefix(gd.Get("", "fmla"), "val "); ok {
					if n, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
						adj = n
					}
				}
			}
			if short := min(lf.W, lf.H); short > 0 {
				lf.Radius = units.Length(math.Round(float64(short)*adj/100000*100) / 100)
			}
		}
		if c := sp.Child(A, "solidFill").Child(A, "srgbClr").Get("", "val"); c != "" {
			lf.Background = "#" + c
		} else if gs := sp.Child(A, "gradFill").Child(A, "gsLst").Child(A, "gs"); gs != nil { // (its first colour: a kept gradient's)
			if c := gs.Child(A, "srgbClr").Get("", "val"); c != "" {
				lf.Background = "#" + c
			}
		}
		if ln := sp.Child(A, "ln"); ln != nil && ln.Child(A, "noFill") == nil {
			w := emu(ln.Get("", "w"))
			if w == 0 {
				w = 0.75
			}
			c := ln.Child(A, "solidFill").Child(A, "srgbClr").Get("", "val")
			if c == "" {
				c = "000000"
			}
			lf.Border = strconv.FormatFloat(math.Round(w.Pt()*100)/100, 'f', -1, 64) + "pt #" + c
		}
	}
	if x := d.Find(WPS, "spPr").Child(A, "xfrm"); x != nil && x.Get("", "rot") != "" { // turned clockwise, in 60000ths of a degree
		if r, err := strconv.Atoi(x.Get("", "rot")); err == nil && r%21600000 != 0 {
			lf.Rotate = layout.Angle(math.Mod(360-float64(r)/60000, 360))
		}
	}
	if bp := d.Find(WPS, "bodyPr"); bp != nil {
		if q := map[string]float64{"vert270": 90, "vert": 270, "eaVert": 270}[bp.Get("", "vert")]; q != 0 && lf.Rotate == 0 {
			lf.Rotate = layout.Angle(q) // text set across: a quarter turn
		}
		lf.Grow = bp.Child(A, "spAutoFit") != nil
		if bp.Get("", "vertOverflow") == "overflow" { // its text past its foot printed
			no := false
			lf.Clip = &no
		}
		lf.Padding = units.Box{3.6, 7.2, 3.6, 7.2} // Word's insets: 0.05in above and below, 0.1in each side
		for i, k := range []string{"tIns", "rIns", "bIns", "lIns"} {
			if v := bp.Get("", k); v != "" {
				lf.Padding[i] = emu(v).Pt()
			}
		}
	}
}

// frameName is a drawing's name, made unique.
func (r *reader) frameName(d *office.Node) string {
	name := layout.FrameName(d.Find(WP, "docPr").Get("", "name"))
	if name == "" || !r.validID(name) {
		r.frameN++
		name = fmt.Sprintf("frame%d", r.frameN)
	}
	for r.used[name] {
		name += "x"
	}
	r.used[name] = true
	return name
}

// liftedDrawing is the inline drawing of a paragraph that holds only it
// (after frames of its own), a paragraph frame written so
// (liftedFrame), else nil.
func (r *reader) liftedDrawing(p *office.Node) *office.Node {
	var d *office.Node
	for _, k := range p.Elements() {
		switch {
		case k.Is(W, "pPr"):
		case k.Is(W, "r") && d == nil:
			for _, c := range k.Elements() {
				fd := frameDrawing(c)
				switch {
				case fd != nil && fd.Child(WP, "inline") != nil && d == nil: // a text box (in its mc:AlternateContent)
					d = c
				case c.Is(W, "rPr"), fd != nil:
				case c.Is(W, "drawing") && d == nil && c.Child(WP, "inline") != nil && drawingKind(c) != "":
					d = c
				default:
					return nil
				}
			}
		default:
			return nil
		}
	}
	if d == nil || !office.Lifted(r.props, d.Find(WP, "docPr").Get("", "name")) {
		return nil
	}
	r.liftAlign = jcIn[p.Path(W, "pPr", "jc").Get(W, "val")]
	return d
}

// frameItem reads a run element that is a frame into its block.
func (r *reader) frameItem(c *office.Node, nth int) (item, bool) {
	d := frameDrawing(c)
	if d == nil && c.Is(W, "drawing") && office.Lifted(r.props, c.Find(WP, "docPr").Get("", "name")) {
		d = c // a paragraph frame written as a character (liftedDrawing)
	}
	name := r.frameName(d)
	lf := r.geometry(d, name)
	if lf.VRel == "page" && !r.inFrame {
		r.pagePlaced++ // its page number is its paragraph's (said: read)
	}
	fe := office.FrameEntry{Name: name, Nth: nth}
	var b *model.Block
	switch drawingKind(d) {
	case "picture":
		in, ok := r.pictureOf(d)
		if !ok {
			delete(r.used, name)
			return item{}, false
		}
		in.Attr = model.Attr{}
		b = &model.Block{Kind: model.Para, Inlines: []model.Inline{in}}
	default:
		els := majors(d.Find(W, "txbxContent"))
		fe.Elements = len(els)
		b = &model.Block{Kind: model.Div, Children: r.frameBody(els, name)}
	}
	b.Attr.ID = name
	b.Attr.Set("frame", name)
	r.layout.AnchoredFrames = append(r.layout.AnchoredFrames, lf)
	r.frameNodes[name] = c
	it := item{kind: "frame", block: b}
	switch {
	case r.inFrame: // a text box in a text box: kept in its paragraph, not patched
		r.unpatched = append(r.unpatched, name)
		it.opaque = []string{"w:drawing in a text box (an edit is not exported)"}
	default: // a DrawingML or VML text box: its text patched in place
		r.idx.Frames = append(r.idx.Frames, fe)
	}
	return it, true
}

// frameBody reads a text box's elements as a body of their own.
func (r *reader) frameBody(els []*office.Node, name string) []*model.Block {
	saved, savedIn, savedPrefix := r.entries, r.inFrame, r.prefix
	r.entries, r.inFrame, r.prefix = nil, true, name+"-"
	items := make([]item, len(els))
	for i, e := range els {
		if e.Is(W, "p") {
			items[i] = r.hostParagraph(e, i)
		} else {
			items[i] = r.element(e)
		}
		items[i].slot, items[i].el = i, e
	}
	blocks := r.group(items)
	r.frameEntries[name] = r.entries
	r.entries, r.inFrame, r.prefix = saved, savedIn, savedPrefix
	return blocks
}

// hostParagraph reads a body paragraph and the frames it anchors.
func (r *reader) hostParagraph(e *office.Node, slot int) item {
	var frames []item
	hosted := hostedFrames(e)
	lifted := r.liftedDrawing(e)
	if lifted != nil && !slices.Contains(hosted, lifted) { // (a text box is hosted as such)
		hosted = append(hosted, lifted)
	}
	if lifted != nil && !r.inFrame {
		if stray := strayPageFrames(lifted); len(stray) > 0 { // 0.9.0's: before it, as they were meant
			i := slices.Index(hosted, lifted)
			hosted = slices.Concat(hosted[:i], stray, hosted[i:])
		}
	}
	for _, c := range hosted {
		if r.hosted[c] {
			continue // read already (strayPageFrames)
		}
		if r.inFrame && drawingKind(frameDrawing(c)) != "text" {
			continue // a picture in a text box's text stays in its line
		}
		if it, ok := r.frameItem(c, len(frames)); ok {
			r.hosted[c] = true
			if !r.inFrame {
				r.idx.Frames[len(r.idx.Frames)-1].Host = slot
			}
			frames = append(frames, it)
		}
	}
	it := r.paragraph(e)
	if lifted != nil && len(frames) == len(hosted) { // only its frames' holder: dropped (kept in a patch)
		it = rawItem(e)
		if !r.opt.Passthrough {
			it.kind = "drop"
		}
	}
	it.frames = frames
	if it.kind == "raw" && len(frames) > 0 {
		it.block.Text = "" // its text is its frames'
	}
	return it
}

// strayPageFrames are the frames placed on the page that a lifted text
// box's first paragraph anchors: 0.9.0 wrote the page frames waiting for
// the body's first paragraph there, in the text of the frame it lifted
// into it; they are read as the holding paragraph's.
func strayPageFrames(lifted *office.Node) []*office.Node {
	d := frameDrawing(lifted)
	if d == nil || drawingKind(d) != "text" {
		return nil
	}
	els := majors(d.Find(W, "txbxContent"))
	if len(els) == 0 || !els[0].Is(W, "p") {
		return nil
	}
	var out []*office.Node
	for _, c := range hostedFrames(els[0]) {
		a := frameDrawing(c).Child(WP, "anchor")
		if a != nil && a.Child(WP, "positionH").Get("", "relativeFrom") == "page" && a.Child(WP, "positionV").Get("", "relativeFrom") == "page" {
			out = append(out, c)
		}
	}
	return out
}

func isFrame(b *model.Block) bool {
	return layout.FrameOf(b) != "" && (b.Kind == model.Div || b.Kind == model.Para)
}

// frameOf is the layout of a frame's block.
func (w *writer) frameOf(b *model.Block) layout.Frame {
	name := layout.FrameOf(b)
	if w.b.Layout != nil {
		if f, ok := w.b.Layout.Anchored(name); ok {
			return f
		}
	}
	return layout.Frame{Name: name, Anchor: layout.AnchorParagraph, W: units.Length(6 * 72 / 2.54), H: 72, Grow: true, Wrap: layout.WrapNone}
}

// freshFrame is a frame's block as a new anchored drawing in a run: a
// text box (wps, Word 2010's shapes) or a picture.
func (w *writer) freshFrame(b *model.Block) string {
	return w.drawFrame(b, w.frameOf(b))
}

// drawFrame is a frame's block as an anchored drawing placed as f.
func (w *writer) drawFrame(b *model.Block, f layout.Frame) string {
	pic := layout.FramePicture(b)
	if f.W <= 0 && pic == nil { // no width given: the column's (a zero-wide box sets a letter a line)
		pw, _, m := office.Page(w.b, w.sheet)
		f.W = units.Length(pw - m[1] - m[3])
	}
	if f.H == 0 {
		f.H, f.Grow = units.Length(72), true
	}
	var g string
	if pic != nil {
		if g = w.pictureGraphic(*pic); g == "" {
			return ""
		}
	} else {
		g = w.textBoxGraphic(b, f)
	}
	id := w.docPr
	w.docPr++
	var s strings.Builder
	s.WriteString(`<w:drawing>`)
	if f.Anchor == layout.AnchorChar {
		fmt.Fprintf(&s, `<wp:inline distT="0" distB="0" distL="0" distR="0"><wp:extent cx="%d" cy="%d"/>`+
			`<wp:docPr id="%d" name="%s"/>%s</wp:inline>`, toEMU(f.W), toEMU(f.H), id, office.Attr(f.Name), g)
	} else {
		s.WriteString(anchorXML(f, id, g))
	}
	s.WriteString(`</w:drawing>`)
	if pic == nil {
		return `<mc:AlternateContent xmlns:mc="` + MC + `" xmlns:wps="` + WPS + `"><mc:Choice Requires="wps">` + s.String() +
			`</mc:Choice></mc:AlternateContent>`
	}
	return s.String()
}

// liftedFrame is a paragraph frame first in the body under a reserve
// (office.Liftable) as an inline drawing in a paragraph of its own,
// aligned as the frame, its margins the drawing's; "" when it cannot be.
func (w *writer) liftedFrame(b *model.Block) string {
	f := w.frameOf(b)
	f.Anchor = layout.AnchorChar
	x := w.drawFrame(b, f)
	if x == "" {
		return ""
	}
	if f.Margin != nil {
		if box, err := units.ParseBox(f.Margin); err == nil {
			x = strings.Replace(x, `<wp:inline distT="0" distB="0" distL="0" distR="0">`, fmt.Sprintf(
				`<wp:inline distT="%d" distB="%d" distL="%d" distR="%d">`, int64(box[0]*emuPerPt), int64(box[2]*emuPerPt),
				int64(box[3]*emuPerPt), int64(box[1]*emuPerPt)), 1)
		}
	}
	w.lifted = append(w.lifted, f.Name)
	if f.Z != 0 { // an inline drawing has no z
		w.liftedZ = append(w.liftedZ, office.Prop{Name: office.LiftedZProp(f.Name), Value: strconv.Itoa(f.Z)})
	}
	a := office.LeadingAttr(w.sheet, "", &model.Block{Kind: model.Para}, true)
	if f.HPos == "center" || f.HPos == "right" {
		a.Set("align", f.HPos)
	}
	// the frames before it in a run of their own
	return "<w:p>" + sortedPPr(directElements(a)) + w.withPending() + "<w:r>" + x + "</w:r></w:p>"
}

func toEMU(l units.Length) int64 { return int64(l.Pt() * emuPerPt) }

// anchorXML is a wp:anchor around a graphic, placed as the frame is.
func anchorXML(f layout.Frame, id int, g string) string {
	pos := func(axis, rel, align string, off units.Length, def string) string {
		from := map[string]string{"page": "page", "margin": "margin"}[rel]
		if from == "" {
			from = def
		}
		if f.Anchor == layout.AnchorPage {
			from = "page"
		}
		if align != "" {
			if align == "middle" {
				align = "center"
			}
			return fmt.Sprintf(`<wp:position%s relativeFrom="%s"><wp:align>%s</wp:align></wp:position%s>`, axis, from, align, axis)
		}
		return fmt.Sprintf(`<wp:position%s relativeFrom="%s"><wp:posOffset>%d</wp:posOffset></wp:position%s>`, axis, from, toEMU(off), axis)
	}
	wrap := map[string]string{layout.WrapNone: `<wp:wrapTopAndBottom/>`, layout.WrapLeft: `<wp:wrapSquare wrapText="left"/>`,
		layout.WrapRight: `<wp:wrapSquare wrapText="right"/>`, layout.WrapAround: `<wp:wrapSquare wrapText="bothSides"/>`}[f.Wrap]
	if wrap == "" {
		wrap = `<wp:wrapNone/>`
	}
	behind := "0"
	if f.Z < 0 { // behind the text, whatever the wrapping: the sign of z kept
		behind = "1"
	}
	d := [4]int64{}
	if f.Margin != nil {
		if box, err := units.ParseBox(f.Margin); err == nil {
			for i := range d {
				d[i] = int64(box[i] * emuPerPt)
			}
		}
	}
	return fmt.Sprintf(`<wp:anchor distT="%d" distB="%d" distL="%d" distR="%d" simplePos="0" relativeHeight="%d" behindDoc="%s" `+
		`locked="0" layoutInCell="1" allowOverlap="1"><wp:simplePos x="0" y="0"/>%s%s<wp:extent cx="%d" cy="%d"/>`+
		`<wp:effectExtent l="0" t="0" r="0" b="0"/>%s<wp:docPr id="%d" name="%s"/><wp:cNvGraphicFramePr/>%s</wp:anchor>`,
		d[0], d[2], d[3], d[1], max(f.Z, -f.Z), behind, pos("H", f.HRel, f.HPos, f.X, "column"), pos("V", f.VRel, f.VPos, f.Y, "paragraph"),
		toEMU(f.W), toEMU(f.H), wrap, id, office.Attr(f.Name), g)
}

// pictureGraphic is the a:graphic of a picture frame's picture.
func (w *writer) pictureGraphic(in model.Inline) string {
	in.Attr = model.Attr{}
	x := w.picture(&in)
	if i, j := strings.Index(x, "<a:graphic>"), strings.Index(x, "</wp:inline>"); i >= 0 && j > i {
		return x[i:j]
	}
	return ""
}

// textBoxGraphic is the a:graphic of a text frame: a wps text box.
func (w *writer) textBoxGraphic(b *model.Block, f layout.Frame) string {
	hold, waiting := w.holdFrames, w.pending
	w.holdFrames, w.pending = false, nil                       // the frames waiting for a paragraph wait for one after the box
	defer func() { w.holdFrames, w.pending = hold, waiting }() // (a lifted frame's text took them in: they read back as its)
	var inner strings.Builder
	for _, c := range layout.FrameBlocks(b) {
		for _, u := range unitsOf(c) {
			inner.WriteString(w.unitXML(u, nil))
		}
	}
	if inner.Len() == 0 {
		inner.WriteString("<w:p/>")
	}
	return wspGraphic(f, `<wps:txbx><w:txbxContent>`+inner.String()+`</w:txbxContent></wps:txbx>`)
}

// drawingFill is a background as DrawingML's fill: a colour's
// a:solidFill, a linear gradient's a:gradFill.
func drawingFill(bg string) string {
	angle, stops, ok := office.Gradient(bg)
	if !ok {
		c := bg
		if !strings.HasPrefix(c, "#") {
			c = office.Solid(bg)
		}
		return `<a:solidFill><a:srgbClr val="` + strings.TrimPrefix(c, "#") + `"/></a:solidFill>`
	}
	var b strings.Builder
	b.WriteString(`<a:gradFill rotWithShape="1"><a:gsLst>`)
	for _, s := range stops {
		fmt.Fprintf(&b, `<a:gs pos="%d"><a:srgbClr val="%s"/></a:gs>`, int(math.Round(s.At*100000)), strings.TrimPrefix(s.Color, "#"))
	}
	fmt.Fprintf(&b, `</a:gsLst><a:lin ang="%d" scaled="0"/></a:gradFill>`, office.DrawingMLAngle(angle))
	return b.String()
}

// wspGraphic is the a:graphic of a wps text box shaped as the frame,
// around its text (txbx: a wps:txbx, or a wps:linkedTxbx going on with
// another box's).
func wspGraphic(f layout.Frame, txbx string) string {
	fill := `<a:noFill/>`
	if f.Background != "" {
		fill = drawingFill(f.Background)
	}
	line := `<a:ln><a:noFill/></a:ln>`
	if f.Border != "" {
		bw, bc := 0.75, "000000"
		for _, x := range strings.Fields(f.Border) {
			if strings.HasPrefix(x, "#") {
				bc = strings.TrimPrefix(x, "#")
			} else if l, err := units.ParseLength(x); err == nil {
				bw = l
			}
		}
		line = fmt.Sprintf(`<a:ln w="%d"><a:solidFill><a:srgbClr val="%s"/></a:solidFill></a:ln>`, int64(bw*emuPerPt), bc)
	}
	fit := `<a:noAutofit/>`
	if f.Grow {
		fit = `<a:spAutoFit/>`
	}
	pad := [4]int64{}
	for i, v := range f.Padding {
		pad[i] = toEMU(units.Length(v))
	}
	geom := `<a:prstGeom prst="rect"><a:avLst/></a:prstGeom>`
	if short := min(f.W, f.H); f.Radius > 0 && short > 0 { // its corners as a share of the shorter side
		geom = fmt.Sprintf(`<a:prstGeom prst="roundRect"><a:avLst><a:gd name="adj" fmla="val %d"/></a:avLst></a:prstGeom>`,
			min(int64(math.Round(float64(f.Radius/short)*100000)), 50000))
	}
	rot, vert := turnAttrs(float64(f.Rotate))
	if f.Clip != nil && !*f.Clip { // its text past its edges printed (LibreOffice cuts it all the same)
		vert += ` vertOverflow="overflow" horzOverflow="overflow"`
	} else {
		vert += ` vertOverflow="clip" horzOverflow="clip"`
	}
	return fmt.Sprintf(`<a:graphic><a:graphicData uri="%s"><wps:wsp><wps:cNvSpPr txBox="1"/><wps:spPr><a:xfrm%s><a:off x="0" y="0"/>`+
		`<a:ext cx="%d" cy="%d"/></a:xfrm>%s%s%s</wps:spPr>%s`+
		`<wps:bodyPr%s wrap="square" lIns="%d" tIns="%d" rIns="%d" bIns="%d">%s</wps:bodyPr></wps:wsp>`+
		`</a:graphicData></a:graphic>`, WPS, rot, toEMU(f.W), toEMU(f.H), geom, fill, line, txbx, vert, pad[3], pad[0], pad[1], pad[2], fit)
}

// turnAttrs say a turned frame: a quarter turn as its text's direction
// (bodyPr vert: vert270 bottom to top, vert top to bottom; the box as it
// is), another angle as the shape's rotation (xfrm rot, clockwise in
// 60000ths of a degree, about its centre).
func turnAttrs(deg float64) (rot, vert string) {
	switch q := math.Mod(math.Mod(deg, 360)+360, 360); q {
	case 0:
		return "", ""
	case 90:
		return "", ` vert="vert270"`
	case 270:
		return "", ` vert="vert"`
	default:
		return fmt.Sprintf(` rot="%d"`, int64(math.Round((360-q)*60000))), ""
	}
}

// withPending puts the frames waiting for a paragraph in a run at its
// start.
func (w *writer) withPending() string {
	if len(w.pending) == 0 {
		return ""
	}
	x := "<w:r>" + strings.Join(w.pending, "") + "</w:r>"
	w.pending = nil
	return x
}

func (w *writer) flushPending() string {
	if len(w.pending) == 0 {
		return ""
	}
	pPr := sortedPPr(directElements(office.LeadingAttr(w.sheet, "", &model.Block{Kind: model.Para}, office.AsChar(w.pending))))
	return "<w:p>" + pPr + w.withPending() + "</w:p>"
}

// frameXML is a frame's block over its original run element: a text
// box's paragraphs patched as the body's are, in the shape and in its
// VML fallback alike.
func (p *patcher) frameXML(b *model.Block, orig *office.Node) string {
	d := frameDrawing(orig)
	tb := d.Find(W, "txbxContent")
	if b.Kind != model.Div || tb == nil {
		return p.freshFrame(b)
	}
	name := layout.FrameOf(b)
	els := majors(tb)
	var fe *office.FrameEntry
	for i := range p.idx.Frames {
		if p.idx.Frames[i].Name == name {
			fe = &p.idx.Frames[i]
		}
	}
	if fe == nil || fe.Elements != len(els) || len(els) == 0 {
		return p.freshFrame(b)
	}
	src := p.r.docData
	cut := office.Body{Prefix: ""}
	prev := els[0].Start
	for _, e := range els {
		cut.Glue = append(cut.Glue, string(src[prev:e.Start]))
		cut.Elems = append(cut.Elems, string(src[e.Start:e.End]))
		prev = e.End
	}
	inner := office.Reassemble(cut, p.idx.Sub(office.FrameBody(name), len(els)), b.Children, unitsOf,
		func(u unit) string { return key(u, p.b) },
		func(u unit, slot int) string {
			if slot < 0 {
				return p.unitXML(u, nil)
			}
			return p.unitXML(u, p.tmplFor(els[slot]))
		})
	x := string(src[orig.Start:orig.End])
	off := orig.Start
	var out strings.Builder
	at := 0
	var boxes []*office.Node
	var find func(n *office.Node)
	find = func(n *office.Node) {
		if n.Is(W, "txbxContent") {
			boxes = append(boxes, n)
			return
		}
		for _, k := range n.Elements() {
			find(k)
		}
	}
	find(orig)
	for _, bx := range boxes {
		kids := bx.Elements()
		if len(kids) == 0 {
			continue
		}
		s, e := kids[0].Start-off, kids[len(kids)-1].End-off
		out.WriteString(x[at:s])
		out.WriteString(inner)
		at = e
	}
	out.WriteString(x[at:])
	return out.String()
}

// hostedFramesXML works the frames standing in paragraphs out before
// the body is put together again (see the ODT patcher's).
func (p *patcher) hostedFramesXML() {
	blocks := map[string]*model.Block{}
	for _, bl := range p.b.Doc.Blocks {
		if isFrame(bl) {
			blocks[layout.FrameOf(bl)] = bl
		}
	}
	byID := p.idx.ByID()
	for _, fe := range p.idx.Frames {
		if fe.Host < 0 || fe.Host >= len(p.cut.Elems) {
			continue
		}
		node := p.r.frameNodes[fe.Name]
		if node == nil {
			continue
		}
		orig := string(p.r.docData[node.Start:node.End])
		x := orig
		bl := blocks[fe.Name]
		switch e := byID[fe.Name]; {
		case bl == nil:
			x = ""
		case e == nil || len(e.Hashes) != 1 || key(unit{b: bl, top: bl, level: -1, id: bl.Attr.ID}, p.b) != e.Hashes[0]:
			x = p.frameXML(bl, node)
		}
		if x != "" {
			p.hostXML[fe.Host] += "<w:r>" + x + "</w:r>"
		} else if _, ok := p.hostXML[fe.Host]; !ok {
			p.hostXML[fe.Host] = ""
		}
		if x != orig {
			p.cut.Elems[fe.Host] = strings.Replace(p.cut.Elems[fe.Host], orig, x, 1)
		}
	}
}

// withHosted puts a host's frames in a run at the start of its paragraph
// written again (once).
func (p *patcher) withHosted(x string, slot int) string {
	h, ok := p.hostXML[slot]
	if !ok || p.hostDone[slot] || !strings.HasPrefix(x, "<w:p>") {
		return x
	}
	p.hostDone[slot] = true
	at := len("<w:p>")
	if strings.HasPrefix(x[at:], "<w:pPr>") {
		if i := strings.Index(x, "</w:pPr>"); i >= 0 {
			at = i + len("</w:pPr>")
		}
	}
	return x[:at] + h + x[at:]
}
