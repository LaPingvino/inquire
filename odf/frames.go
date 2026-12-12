package odf

import (
	"fmt"
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/units"
)

// Anchored frames (docs/DESIGN.md §5): a draw:frame anchored to the page
// or to a paragraph, holding a text box or a picture, becomes a block of
// its own named by frame=name, its place and size in layout.toml's
// [[frames]]. A frame on the page stands in the body as an element of
// its own; one anchored to a paragraph stands inside that paragraph (its
// host), and its block comes right before the host's. A text frame's
// blocks are a div; a picture frame is a paragraph holding the picture.

// frameKind is what a draw:frame holds that maps: "text" (one
// draw:text-box), "picture" (one draw:image), else "".
func frameKind(f *office.Node) string {
	if f.Is(Draw, "custom-shape") {
		if isShapeFrame(f) {
			return "text"
		}
		return ""
	}
	if !f.Is(Draw, "frame") {
		return ""
	}
	els := f.Elements()
	var kinds []string
	for _, e := range els {
		switch {
		case e.Is(Draw, "text-box"):
			kinds = append(kinds, "text")
		case e.Is(Draw, "image"):
			kinds = append(kinds, "picture")
		case e.Is(SVG, "title"), e.Is(SVG, "desc"), e.Is(Draw, "contour-polygon"), e.Is(Draw, "contour-path"):
		default:
			return ""
		}
	}
	if len(kinds) != 1 {
		return ""
	}
	return kinds[0]
}

// hostedFrames are the frames a paragraph anchors that become blocks of
// their own: text and picture frames anchored to the paragraph or to a
// character, and text frames set as a character (a picture set as a
// character stays in the line). They are the paragraph's own (or in its
// spans and links), in document order.
func hostedFrames(p *office.Node) []*office.Node {
	var out []*office.Node
	var walk func(n *office.Node)
	walk = func(n *office.Node) {
		for _, k := range n.Elements() {
			switch {
			case k.Is(Draw, "frame"), k.Is(Draw, "custom-shape"):
				kind, anchor := frameKind(k), k.Get(Text, "anchor-type")
				if kind == "text" || kind == "picture" && anchor != "as-char" && anchor != "" {
					out = append(out, k)
				}
			case k.Is(Text, "span"), k.Is(Text, "a"):
				walk(k)
			}
		}
	}
	walk(p)
	return out
}

// graphic is a graphic style's property: the automatic style's, else
// its parents'.
func (r *reader) graphic(name, space, local string) string {
	for range 8 {
		s := r.auto("graphic/" + name)
		if s == nil {
			s = r.named["graphic/"+name]
		}
		if s == nil {
			return ""
		}
		if v := s.Child(Style, "graphic-properties").Get(space, local); v != "" {
			return v
		}
		name = s.Get(Style, "parent-style-name")
	}
	return ""
}

// graphicImage is a graphic style's background picture (its
// style:background-image's href, the style's or its parents').
func (r *reader) graphicImage(name string) string {
	for range 8 {
		s := r.auto("graphic/" + name)
		if s == nil {
			s = r.named["graphic/"+name]
		}
		if s == nil {
			return ""
		}
		if bi := s.Child(Style, "graphic-properties").Child(Style, "background-image"); bi != nil && bi.Get(XLink, "href") != "" {
			return bi.Get(XLink, "href")
		}
		name = s.Get(Style, "parent-style-name")
	}
	return ""
}

var wrapIn = map[string]string{"none": layout.WrapNone, "left": layout.WrapLeft, "right": layout.WrapRight,
	"parallel": layout.WrapAround, "dynamic": layout.WrapAround, "biggest": layout.WrapAround, "run-through": layout.WrapThrough}

// frameName is a frame's name, made unique.
func (r *reader) frameName(f *office.Node) string {
	name := layout.FrameName(f.Get(Draw, "name"))
	if name == "" || !validID(name) {
		r.frameN++
		name = fmt.Sprintf("frame%d", r.frameN)
	}
	for r.used[name] {
		name += "x"
	}
	r.used[name] = true
	return name
}

// geometry is a frame's place, size and look as layout.toml has it.
func (r *reader) geometry(f *office.Node, name string) layout.Frame {
	st := f.Get(Draw, "style-name")
	g := func(space, local string) string { return r.graphic(st, space, local) }
	lf := layout.Frame{Name: name}
	switch f.Get(Text, "anchor-type") {
	case "page":
		lf.Anchor, lf.Page = layout.AnchorPage, max(atoi(f.Get(Text, "anchor-page-number")), 1)
	case "as-char":
		lf.Anchor = layout.AnchorChar
		if office.Lifted(r.props, f.Get(Draw, "name")) { // a paragraph frame written so (liftedFrame)
			lf.Anchor = layout.AnchorParagraph
		}
	default:
		lf.Anchor = layout.AnchorParagraph
	}
	lenOf := func(s string) units.Length {
		if l := readLen(s); l != nil {
			return *l
		}
		return 0
	}
	lf.X, lf.Y, lf.W, lf.H = lenOf(f.Get(SVG, "x")), lenOf(f.Get(SVG, "y")), lenOf(f.Get(SVG, "width")), lenOf(f.Get(SVG, "height"))
	if deg, ox, oy, ok := turnOf(f.Get(Draw, "transform")); ok && deg != 0 { // turned: the box it covers
		lf.Rotate = layout.Angle(deg)
		lf.X, lf.Y, lf.W, lf.H = office.TurnedBox(ox, oy, lf.W, lf.H, deg)
	}
	if f.Is(Draw, "custom-shape") { // a shape holding text: its corners, fill and line
		lf.Radius = shapeRadius(f, lf.W, lf.H)
		lf.Grow = g(Draw, "auto-grow-height") == "true"
		shapeLook(&lf, g)
	}
	if tb := f.Child(Draw, "text-box"); tb != nil { // text set across: a quarter turn (tb-rl's CJK too, its glyphs then turned)
		lf.Rotate = layout.Angle(map[string]float64{"bt-lr": 90, "tb-rl": 270, "tb": 270}[g(Style, "writing-mode")])
	}
	if tb := f.Child(Draw, "text-box"); tb != nil && lf.H == 0 {
		lf.H, lf.Grow = lenOf(tb.Get(FO, "min-height")), true
	}
	if lf.W == 0 { // no width: as wide as its text, at least its least width
		lf.W = lenOf(f.Get(FO, "min-width"))
		if lf.W == 0 {
			lf.W = lenOf(f.Child(Draw, "text-box").Get(FO, "min-width"))
		}
		lf.FitWidth = f.Child(Draw, "text-box") != nil
	}
	if hp := g(Style, "horizontal-pos"); hp != "" && hp != "from-left" && hp != "from-inside" {
		lf.HPos = map[string]string{"left": "left", "inside": "inside", "center": "center", "right": "right", "outside": "outside"}[hp]
	}
	if vp := g(Style, "vertical-pos"); vp != "" && vp != "from-top" {
		lf.VPos = map[string]string{"top": "top", "middle": "middle", "center": "middle", "bottom": "bottom", "below": "bottom"}[vp]
	}
	if lf.Anchor == layout.AnchorParagraph {
		rel := map[string]string{"page": "page", "page-content": "margin"}
		lf.HRel, lf.VRel = rel[g(Style, "horizontal-rel")], rel[g(Style, "vertical-rel")]
	}
	lf.Wrap = wrapIn[g(Style, "wrap")]
	if lf.Wrap == "" {
		lf.Wrap = layout.WrapNone
		if lf.Anchor == layout.AnchorPage {
			lf.Wrap = layout.WrapAround
		}
	}
	if lf.Anchor == layout.AnchorChar {
		lf.Wrap = ""
	}
	lf.Z = atoi(f.Get(Draw, "z-index"))
	if r := lenOf(f.Get(Draw, "corner-radius")); r > 0 {
		lf.Radius = r
	}
	if g(Style, "run-through") == "background" {
		lf.Z = -lf.Z - 1 // behind the text
	}
	if z, ok := zOf(r.props, f.Get(Draw, "name"), f.Get(Draw, "z-index")); ok { // InQuire's, written as its rank
		lf.Z = z
	}
	if r.props[ClipProp(f.Get(Draw, "name"))] == "false" { // InQuire's frame whose text runs past it (ODF cannot say it)
		no := false
		lf.Clip = &no
	}
	look(&lf, g, lenOf)
	if href := r.graphicImage(st); href != "" && f.Child(Draw, "image") == nil { // a picture behind its text
		lf.Image, _ = r.asset(href)
	}
	if f.Is(Draw, "custom-shape") {
		shapeLook(&lf, g)
	}
	return lf
}

// look is a frame's fill, border, padding and margins from its style.
func look(lf *layout.Frame, g func(space, local string) string, lenOf func(string) units.Length) {
	if bg := g(FO, "background-color"); strings.HasPrefix(bg, "#") {
		lf.Background = bg
	}
	if b := g(FO, "border"); b != "" && b != "none" {
		lf.Border = borderIn(b)
	}
	lf.Padding = paddingIn(g, lenOf)
	var m []string
	any := false
	for _, side := range []string{"top", "right", "bottom", "left"} {
		l := lenOf(g(FO, "margin-"+side))
		any = any || l != 0
		m = append(m, layout.Cm(l))
	}
	if any {
		lf.Margin = strings.Join(m, " ")
	}
}

// paddingIn is fo:padding with its sides' own (fo:padding-top, …) over
// it.
func paddingIn(g func(space, local string) string, lenOf func(string) units.Length) units.Box {
	p := units.Even(lenOf(g(FO, "padding")).Pt())
	for i, side := range []string{"top", "right", "bottom", "left"} {
		if v := g(FO, "padding-"+side); v != "" {
			p[i] = lenOf(v).Pt()
		}
	}
	return p
}

// paddingOut is a padding as fo:padding, or its four sides when they
// differ.
func paddingOut(p units.Box) string {
	if p.Uniform() {
		l := units.Length(p[0])
		return ` fo:padding="` + ptLen(&l) + `"`
	}
	var s strings.Builder
	for i, side := range []string{"top", "right", "bottom", "left"} {
		l := units.Length(p[i])
		s.WriteString(` fo:padding-` + side + `="` + ptLen(&l) + `"`)
	}
	return s.String()
}

// borderIn is an ODF border ("0.035cm solid #469fbe") as layout.toml
// writes it ("0.035cm #469fbe").
func borderIn(s string) string {
	var out []string
	for _, f := range strings.Fields(s) {
		if strings.HasPrefix(f, "#") || readLen(f) != nil {
			out = append(out, f)
		}
	}
	return strings.Join(out, " ")
}

// frameItem reads a frame that maps into its block; slot is the body
// element it is (-1: it stands in a paragraph, its host), nth its place
// among its host's frames.
func (r *reader) frameItem(f *office.Node, slot, host, nth int) (item, bool) {
	kind := frameKind(f)
	if kind == "" {
		return item{}, false
	}
	name := r.frameName(f)
	lf := r.geometry(f, name)
	fe := office.FrameEntry{Name: name, Host: host, Nth: nth}
	var b *model.Block
	switch kind {
	case "picture":
		in, ok := r.pictureOf(f)
		if !ok {
			delete(r.used, name)
			return item{}, false
		}
		in.Attr = model.Attr{} // the frame has its size
		b = &model.Block{Kind: model.Para, Inlines: []model.Inline{in}}
	case "text":
		els := frameEls(f)
		fe.Elements = len(els)
		b = &model.Block{Kind: model.Div, Children: r.frameBody(els, name)}
	}
	b.Attr.ID = name
	b.Attr.Set("frame", name)
	r.layout.AnchoredFrames = append(r.layout.AnchoredFrames, lf)
	r.frameNodes[name] = f
	it := item{kind: "frame", block: b, slot: slot}
	switch {
	case r.inFrame: // a frame in a frame: kept in its paragraph, not patched
		r.unpatched = append(r.unpatched, name)
		it.opaque = []string{"draw:frame in a frame (an edit is not exported)"}
	case !r.region: // a header's frames go with it
		r.idx.Frames = append(r.idx.Frames, fe)
	}
	return it, true
}

// frameEls are a text frame's elements: its text box's, or a shape's
// text's.
func frameEls(f *office.Node) []*office.Node {
	if f.Is(Draw, "custom-shape") {
		return shapeText(f)
	}
	return majors(f.Child(Draw, "text-box"))
}

// frameBody reads a text frame's elements as a body of their own: their
// entries kept apart for the index (body "frame/<name>").
func (r *reader) frameBody(els []*office.Node, name string) []*model.Block {
	saved, savedIn, savedPrefix := r.entries, r.inFrame, r.prefix
	r.entries, r.inFrame, r.prefix = nil, true, name+"-"
	items := make([]item, len(els))
	for i, e := range els {
		items[i] = r.element(e)
		items[i].slot, items[i].el = i, e
	}
	blocks := r.group(items)
	r.frameEntries[name] = r.entries
	r.entries, r.inFrame, r.prefix = saved, savedIn, savedPrefix
	if !r.opt.Passthrough && len(blocks) == 0 {
		blocks = []*model.Block{}
	}
	return blocks
}

// isFrame reports whether a block is an anchored frame's: one unit,
// written over its draw:frame.
func isFrame(b *model.Block) bool {
	return layout.FrameOf(b) != "" && (b.Kind == model.Div || b.Kind == model.Para)
}
