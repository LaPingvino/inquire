package odf

import (
	"cmp"
	"fmt"
	"math"
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/units"
)

// frameOf is the layout of a frame's block (a paragraph-anchored frame
// of 6cm when layout.toml has none).
func (w *writer) frameOf(b *model.Block) layout.Frame {
	name := layout.FrameOf(b)
	if f, ok := w.running[name]; ok {
		return f
	}
	if w.b.Layout != nil {
		if f, ok := w.b.Layout.Anchored(name); ok {
			return f
		}
	}
	return layout.Frame{Name: name, Anchor: layout.AnchorParagraph, W: units.Length(6 * 72 / 2.54), Grow: true, Wrap: layout.WrapNone}
}

// zIndex is a frame's draw:z-index: a negative z (behind the text, its
// style's run-through background) counts up from 0 again.
func zIndex(z int) int {
	if z < 0 {
		return -z - 1
	}
	return z
}

var wrapOut = map[string]string{layout.WrapNone: "none", layout.WrapLeft: "left", layout.WrapRight: "right",
	layout.WrapAround: "biggest", layout.WrapThrough: "run-through"}

// graphicStyle is the automatic graphic style a fresh frame is drawn in.
func (w *writer) graphicStyle(f layout.Frame, picture bool) string {
	var a strings.Builder
	a.WriteString(placeAttrs(f))
	if m := verticalMode(float64(f.Rotate)); m != "" && !picture { // a quarter turn: its text set across, the frame as it is
		a.WriteString(` style:writing-mode="` + m + `"`)
	}
	switch {
	case f.Background != "":
		a.WriteString(` fo:background-color="` + office.Attr(f.Background) + `"`)
	case !picture && f.Image == "":
		// without it LibreOffice paints a text frame white over what is
		// under it (a picture frame, a frame's text)
		a.WriteString(` style:background-transparency="100%"`)
	}
	if f.Border != "" {
		a.WriteString(` fo:border="` + office.Attr(borderSpec(f.Border)) + `"`)
	} else {
		a.WriteString(` fo:border="none"`)
	}
	a.WriteString(paddingOut(f.Padding) + marginAttrs(f))
	if !picture && (f.Clip == nil || *f.Clip) {
		a.WriteString(` style:overflow-behavior="clip"`) // (its text past its foot cut, as the PDF cuts it)
	}
	parent := "Frame"
	if picture {
		parent = "Graphics"
	}
	props := `<style:graphic-properties` + a.String() + `/>`
	if bg := w.backgroundImage(f.Image); bg != "" && !picture { // a picture behind its text
		props = `<style:graphic-properties` + a.String() + `>` + bg + `</style:graphic-properties>`
	}
	return w.autoStyle("graphic", ` style:parent-style-name="`+parent+`"`, props)
}

// ClipProp is the custom property keeping a frame's clip = false: ODF's
// frames cut their text at their edges (style:overflow-behavior has
// clip and auto-create-new-frame only), LibreOffice's too.
func ClipProp(name string) string { return office.PropPrefix + "clip:" + name }

// clipProps are the custom properties keeping the anchored frames' clip
// = false.
func clipProps(l *layout.Layout) []office.Prop {
	var out []office.Prop
	if l == nil {
		return nil
	}
	for _, f := range l.AnchoredFrames {
		if f.Clip != nil && !*f.Clip {
			out = append(out, office.Prop{Name: ClipProp(f.Name), Value: "false"})
		}
	}
	return out
}

// marginAttrs are a frame's margins as fo:margin-*.
func marginAttrs(f layout.Frame) string {
	if f.Margin == nil {
		return ""
	}
	box, err := units.ParseBox(f.Margin)
	if err != nil {
		return ""
	}
	var a strings.Builder
	for i, side := range []string{"top", "right", "bottom", "left"} {
		l := units.Length(box[i])
		a.WriteString(` fo:margin-` + side + `="` + ptLen(&l) + `"`)
	}
	return a.String()
}

// placeAttrs are a frame's wrapping, stacking and alignment as a graphic
// style's properties.
func placeAttrs(f layout.Frame) string {
	var a strings.Builder
	if v := wrapOut[f.Wrap]; v != "" {
		a.WriteString(` style:wrap="` + v + `"`)
	}
	if f.Z < 0 { // behind the text (its rank among the others its z-index: stackRanks)
		a.WriteString(` style:run-through="background"`)
	} else { // said: LibreOffice puts a shape that does not say so behind the text
		a.WriteString(` style:run-through="foreground"`)
	}
	rel := "paragraph"
	if f.Anchor == layout.AnchorPage {
		rel = "page"
	}
	if f.Anchor != layout.AnchorChar {
		hp := map[string]string{"left": "left", "center": "center", "right": "right", "inside": "inside", "outside": "outside"}[f.HPos]
		if hp == "" {
			hp = "from-left"
		}
		vp := map[string]string{"top": "top", "middle": "middle", "bottom": "bottom"}[f.VPos]
		if vp == "" {
			vp = "from-top"
		}
		hrel, vrel := rel, rel
		if rel == "paragraph" { // measured from the page or its margins instead
			hrel = cmp.Or(map[string]string{"page": "page", "margin": "page-content"}[f.HRel], rel)
			vrel = cmp.Or(map[string]string{"page": "page", "margin": "page-content"}[f.VRel], rel)
		}
		fmt.Fprintf(&a, ` style:horizontal-pos="%s" style:horizontal-rel="%s" style:vertical-pos="%s" style:vertical-rel="%s"`,
			hp, hrel, vp, vrel)
		if hp == "inside" || hp == "outside" { // the page's side counts: mirrored on even pages
			a.WriteString(` style:mirror="horizontal-on-even"`)
		}
	} else if f.Y != 0 {
		a.WriteString(` style:vertical-pos="from-top" style:vertical-rel="baseline"`) // raised (lowered) by its y
	}
	return a.String()
}

// frameSize is a new draw:frame's size attributes: its width (the
// column's when none is given; a least one when it fits its text), its
// height unless it grows, its corners' radius (which LibreOffice's text
// frames do not draw, but keep).
func (w *writer) frameSize(f layout.Frame, picture bool) string {
	l := func(v units.Length) string { return ptLen(&v) }
	if f.W <= 0 { // no width given: the column's
		pw, _, m := office.Page(w.b, w.sheet)
		f.W = units.Length(pw - m[1] - m[3])
	}
	var s strings.Builder
	if f.FitWidth && !picture {
		s.WriteString(` fo:min-width="` + l(f.W) + `"`) // as wide as its text
	} else {
		s.WriteString(` svg:width="` + l(f.W) + `"`)
	}
	if !f.Grow && f.H > 0 {
		s.WriteString(` svg:height="` + l(f.H) + `"`)
	}
	if f.Radius > 0 && picture { // (a text frame with corners is a shape)
		s.WriteString(` draw:corner-radius="` + l(f.Radius) + `"`)
	}
	return s.String()
}

// verticalMode is the writing mode a text frame turned a quarter has:
// bt-lr (90°: bottom to top, LibreOffice's), tb-rl (270°: top to
// bottom); "" for other angles.
func verticalMode(deg float64) string {
	switch math.Mod(math.Mod(deg, 360)+360, 360) {
	case 90:
		return "bt-lr"
	case 270:
		return "tb-rl"
	}
	return ""
}

// freshFrame is a frame's block as a new draw:frame.
func (w *writer) freshFrame(b *model.Block) string {
	f := w.frameOf(b)
	pic := layout.FramePicture(b)
	picture := pic != nil
	if !picture && (f.Radius > 0 || f.Rotate != 0 && verticalMode(float64(f.Rotate)) == "") {
		return w.freshShape(b, f) // rounded, or turned but by a quarter: a shape holding the text (a text frame does not turn)
	}
	var s strings.Builder
	fmt.Fprintf(&s, `<draw:frame draw:style-name="%s"`, w.graphicStyle(f, picture))
	s.WriteString(placeOf(f))
	l := func(v units.Length) string { return ptLen(&v) }
	s.WriteString(w.frameSize(f, picture))
	s.WriteString(zAttr(&f.Z) + ">")
	if picture {
		img, in := "", *pic
		x := w.picture(&in)
		if i, j := strings.Index(x, "<draw:image"), strings.Index(x, "</draw:frame>"); i >= 0 && j > i {
			img = x[i:j]
		}
		s.WriteString(img + "</draw:frame>")
		return s.String()
	}
	s.WriteString("<draw:text-box")
	if f.Grow && f.H > 0 {
		s.WriteString(` fo:min-height="` + l(f.H) + `"`)
	}
	s.WriteString(">")
	s.WriteString(w.frameText(b, false) + "</draw:text-box></draw:frame>")
	return s.String()
}

// placeOf is a fresh frame's name, anchor and place: the attributes of
// its draw:frame (or shape) after its style.
func placeOf(f layout.Frame) string {
	var s strings.Builder
	anchor := map[string]string{layout.AnchorPage: "page", layout.AnchorChar: "as-char"}[f.Anchor]
	if anchor == "" {
		anchor = "paragraph"
	}
	fmt.Fprintf(&s, ` draw:name="%s" text:anchor-type="%s"`, office.Attr(f.Name), anchor)
	if anchor == "page" {
		fmt.Fprintf(&s, ` text:anchor-page-number="%d"`, max(f.Page, 1))
	}
	l := func(v units.Length) string { return ptLen(&v) }
	if f.HPos == "" {
		s.WriteString(` svg:x="` + l(f.X) + `"`)
	}
	if f.VPos == "" {
		s.WriteString(` svg:y="` + l(f.Y) + `"`)
	}
	return s.String()
}

// frameText is a text frame's blocks as its text box's elements (a
// paragraph at least); endPara: ending with a paragraph (a shape's text
// cannot end with a table in LibreOffice).
func (w *writer) frameText(b *model.Block, endPara bool) string {
	els, n := w.frameEls(b)
	last := ""
	if len(els) > 0 {
		last = els[len(els)-1]
	}
	x := strings.Join(els, "")
	if n == 0 || endPara && !strings.HasPrefix(last, "<text:p") && !strings.HasPrefix(last, "<text:h") {
		x += "<text:p/>" // a text box holds a paragraph at least
	}
	return x
}

// frameEls are a text frame's blocks as elements (those written as
// nothing left out), and how many units the blocks are.
func (w *writer) frameEls(b *model.Block) ([]string, int) {
	var els []string
	n := 0
	hold, waiting := w.holdFrames, w.pending
	w.holdFrames, w.pending = false, nil                       // a frame in a frame stands in a paragraph of its own;
	defer func() { w.holdFrames, w.pending = hold, waiting }() // those waiting wait for one after it
	for _, c := range layout.FrameBlocks(b) {
		for _, u := range unitsOf(c) {
			if x := w.unitXML(u, nil); x != "" {
				els = append(els, x)
			}
			n++
		}
	}
	return els, n
}

// shapeEl reports whether an element may stand in a shape's text as
// such: a paragraph, heading or list.
func shapeEl(x string) bool {
	return strings.HasPrefix(x, "<text:p") || strings.HasPrefix(x, "<text:h") || strings.HasPrefix(x, "<text:list")
}

// frameUnit is a frame's block where the body has it: a frame on the
// page as an element of its own; another, in a fresh document, waits for
// the paragraph after it (pending), or stands in an empty one.
func (w *writer) frameUnit(b *model.Block) string {
	x := w.freshFrame(b)
	if w.frameOf(b).Anchor == layout.AnchorPage {
		return x
	}
	if w.holdFrames {
		w.pending = append(w.pending, x)
		return ""
	}
	return `<text:p text:style-name="` + office.Attr(w.hostStyle([]string{x})) + `">` + x + `</text:p>`
}

// hostStyle is the style of a paragraph of its own holding frames: Normal,
// its line at least the leading's when one stands in it as a character
// (an exact line would clip it).
func (w *writer) hostStyle(frames []string) string {
	w.useStyle("paragraph", "Normal")
	return w.paraStyleName("Normal", office.LeadingAttr(w.sheet, "Normal", &model.Block{Kind: model.Para}, office.AsChar(frames)))
}

// withPending puts the frames waiting for a paragraph at its start.
func (w *writer) withPending(open string) string {
	if len(w.pending) == 0 {
		return open
	}
	x := strings.Join(w.pending, "")
	w.pending = nil
	return open + x
}

// flushPending writes the frames still waiting, each in a paragraph of
// its own (no paragraph came after them).
func (w *writer) flushPending() string {
	if len(w.pending) == 0 {
		return ""
	}
	x := `<text:p text:style-name="` + office.Attr(w.hostStyle(w.pending)) + `">` + strings.Join(w.pending, "") + `</text:p>`
	w.pending = nil
	return x
}

// picFrames are the picture frames in a paragraph that stay in its
// text (not frames of their own).
func picFrames(p *office.Node) []*office.Node {
	var out []*office.Node
	var walk func(n *office.Node)
	walk = func(n *office.Node) {
		for _, k := range n.Elements() {
			switch {
			case k.Is(Draw, "frame"):
				if frameKind(k) == "picture" {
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

// frameXML is a frame's block over its original draw:frame: the start
// tags kept and the text box's elements patched as the body's are; a
// frame that is no longer the kind it was is written fresh.
func (p *patcher) frameXML(b *model.Block, orig *office.Node) string {
	if b.Kind != model.Div || frameKind(orig) != "text" {
		return p.freshFrame(b)
	}
	name := layout.FrameOf(b)
	els := frameEls(orig)
	var fe *office.FrameEntry
	for i := range p.idx.Frames {
		if p.idx.Frames[i].Name == name {
			fe = &p.idx.Frames[i]
		}
	}
	if fe == nil || fe.Elements != len(els) {
		return p.freshFrame(b)
	}
	src := p.r.content
	cut := office.Body{Prefix: string(src[orig.Start:els[0].Start])}
	if len(els) == 0 {
		return p.freshFrame(b)
	}
	prev := els[0].Start
	for _, e := range els {
		cut.Glue = append(cut.Glue, string(src[prev:e.Start]))
		cut.Elems = append(cut.Elems, string(src[e.Start:e.End]))
		prev = e.End
	}
	cut.Suffix = string(src[prev:orig.End])
	return office.Reassemble(cut, p.idx.Sub(office.FrameBody(name), len(els)), b.Children, unitsOf,
		func(u unit) string { return key(u, p.b, p.notes) },
		func(u unit, slot int) string {
			if slot < 0 {
				return p.unitXML(u, nil)
			}
			return p.unitXML(u, p.tmplFor(els[slot]))
		})
}

// hostedFramesXML works out, before the body is put together again, the
// frames that stand inside paragraphs: a frame whose block changed is
// written again in its host element (deleted, it goes), and each host's
// frames as they now are wait for the host, in case its paragraph is
// written again (hostXML).
func (p *patcher) hostedFramesXML(cut *office.Body, b []*model.Block) {
	blocks := map[string]*model.Block{}
	for _, bl := range b {
		if isFrame(bl) {
			blocks[layout.FrameOf(bl)] = bl
		}
	}
	byID := p.idx.ByID()
	for _, fe := range p.idx.Frames {
		if fe.Host < 0 || fe.Host >= len(cut.Elems) {
			continue
		}
		node := p.r.frameNodes[fe.Name]
		if node == nil {
			continue
		}
		orig := string(p.r.content[node.Start:node.End])
		x := orig
		bl := blocks[fe.Name]
		switch e := byID[fe.Name]; {
		case bl == nil:
			x = ""
		case e == nil || len(e.Hashes) != 1 || key(unit{b: bl, top: bl, id: bl.Attr.ID}, p.b, p.notes) != e.Hashes[0]:
			x = p.frameXML(bl, node)
		}
		p.hostXML[fe.Host] += x
		if x != orig {
			cut.Elems[fe.Host] = strings.Replace(cut.Elems[fe.Host], orig, x, 1)
		}
	}
}

// withHosted puts a host's frames at the start of its paragraph written
// again (once).
func (p *patcher) withHosted(x string, slot int) string {
	h, ok := p.hostXML[slot]
	if !ok || p.hostDone[slot] {
		return x
	}
	p.hostDone[slot] = true
	if h == "" {
		return x
	}
	i := strings.IndexByte(x, '>')
	if i < 0 || !strings.HasPrefix(x, "<text:p") && !strings.HasPrefix(x, "<text:h") {
		return x
	}
	if x[i-1] == '/' { // an empty paragraph: opened
		tag := "text:p"
		if strings.HasPrefix(x, "<text:h") {
			tag = "text:h"
		}
		return x[:i-1] + ">" + h + "</" + tag + ">" + x[i+1:]
	}
	return x[:i+1] + h + x[i+1:]
}
