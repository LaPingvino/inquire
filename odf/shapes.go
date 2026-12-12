package odf

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/units"
)

// Rounded frames (docs/DESIGN.md §5.0, radius): an ODF text frame
// (draw:frame) has no rounded corners LibreOffice draws, so a text frame
// with a radius is written as a custom shape holding its text, a
// rectangle whose corners are quarter circles of the radius
// (draw:type "inquire-round-rectangle"; LibreOffice keeps the text
// editable, tables included). Read back, a custom shape holding text is
// a text frame again, its corners' radius from the shape's.

// roundType names the rounded rectangle InQuire writes.
const roundType = "inquire-round-rectangle"

// hundredths is a length in hundredths of a millimetre (the view box's
// unit).
func hundredths(l units.Length) int64 { return int64(math.Round(l.Pt() / 72 * 2540)) }

// roundGeometry is a rounded rectangle w × h with corners of radius r
// as draw:enhanced-geometry: its view box the shape's size, so the
// corners stay round however it is stretched.
func roundGeometry(w, h, r units.Length) string {
	vw, vh := max(hundredths(w), 1), max(hundredths(h), 1)
	rr := min(hundredths(r), vw/2, vh/2)
	eq := func(n, f string) string {
		return `<draw:equation draw:name="` + n + `" draw:formula="` + f + `"/>`
	}
	return fmt.Sprintf(`<draw:enhanced-geometry svg:viewBox="0 0 %d %d" draw:type="%s" draw:modifiers="%d" `+
		`draw:text-areas="left top right bottom" `+
		`draw:enhanced-path="M ?f0 0 L ?f1 0 X ?f3 ?f0 L ?f3 ?f2 Y ?f1 ?f4 L ?f0 ?f4 X 0 ?f2 L 0 ?f0 Y ?f0 0 Z N">`,
		vw, vh, roundType, rr) +
		eq("f0", "$0 ") + eq("f1", "right-$0 ") + eq("f2", "bottom-$0 ") + eq("f3", "right") + eq("f4", "bottom") +
		`</draw:enhanced-geometry>`
}

// shapeStyle is the automatic graphic style a rounded frame's shape is
// drawn in: its fill and line, its text's distances from its edges.
func (w *writer) shapeStyle(f layout.Frame) string {
	var a strings.Builder
	a.WriteString(placeAttrs(f))
	if f.Background != "" {
		if fl := w.fill(f.Background); strings.Contains(fl, `draw:fill="gradient"`) {
			a.WriteString(strings.Replace(fl, ` fo:background-color=`, ` draw:fill-color=`, 1))
		} else {
			a.WriteString(` draw:fill="solid" draw:fill-color="` + office.Solid(f.Background) + `"`)
		}
	} else {
		a.WriteString(` draw:fill="none"`)
	}
	if f.Border != "" {
		width, color := "0.5pt", "#000000"
		for _, x := range strings.Fields(f.Border) {
			if strings.HasPrefix(x, "#") {
				color = x
			} else if l := readLen(x); l != nil {
				width = ptLen(l)
			}
		}
		a.WriteString(` draw:stroke="solid" svg:stroke-width="` + width + `" svg:stroke-color="` + office.Attr(color) + `"`)
	} else {
		a.WriteString(` draw:stroke="none"`)
	}
	a.WriteString(` draw:textarea-vertical-align="top" draw:auto-grow-height="` + strconv.FormatBool(f.Grow) + `" fo:wrap-option="wrap"`)
	if f.Grow && f.H > 0 {
		h := f.H
		a.WriteString(` fo:min-height="` + ptLen(&h) + `"`)
	}
	p := f.Padding
	for i, side := range []string{"top", "right", "bottom", "left"} { // a shape's text distances: each side's own
		l := units.Length(p[i])
		a.WriteString(` fo:padding-` + side + `="` + ptLen(&l) + `"`)
	}
	a.WriteString(marginAttrs(f))
	return w.autoStyle("graphic", ` style:parent-style-name="Frame"`, `<style:graphic-properties`+a.String()+`/>`)
}

// freshShape is a rounded text frame's block as a new custom shape.
func (w *writer) freshShape(b *model.Block, f layout.Frame) string {
	if f.W <= 0 { // no width given: the column's
		pw, _, m := office.Page(w.b, w.sheet)
		f.W = units.Length(pw - m[1] - m[3])
	}
	if f.H <= 0 {
		f.H, f.Grow = units.Length(72/2.54), true
	}
	var s strings.Builder
	place := placeOf(f)
	if f.Rotate != 0 { // turned: the unturned box placed by draw:transform (rotate, then translate), its text across
		g := f
		g.HPos, g.VPos, g.X, g.Y = "", "", 0, 0
		place = placeOf(g)
		place = place[:strings.Index(place, ` svg:x=`)]
		ox, oy := office.TurnOrigin(f.X, f.Y, f.W, f.H, float64(f.Rotate))
		f.W, f.H = office.Inner(f.W, f.H, float64(f.Rotate))
		place += fmt.Sprintf(` draw:transform="rotate (%s) translate (%s %s)"`,
			strconv.FormatFloat(float64(f.Rotate)*math.Pi/180, 'f', 10, 64), ptLen(&ox), ptLen(&oy))
	}
	s.WriteString(`<draw:custom-shape draw:style-name="` + w.shapeStyle(f) + `"` + place)
	s.WriteString(` svg:width="` + ptLen(&f.W) + `" svg:height="` + ptLen(&f.H) + `"`)
	s.WriteString(zAttr(&f.Z) + ">")
	els, _ := w.frameEls(b)
	boxes := 0
	for i, x := range els {
		if !shapeEl(x) { // a table (a section…): a shape's text holds paragraphs and lists only, so a box in a paragraph holds it
			boxes++
			els[i] = w.shapeBox(f, x, boxes)
		}
	}
	text := strings.Join(els, "")
	if len(els) == 0 || strings.HasSuffix(text, "</text:list>") {
		text += "<text:p/>" // (LibreOffice's shape text ends with a paragraph)
	}
	s.WriteString(text)
	s.WriteString(roundGeometry(f.W, f.H, f.Radius) + `</draw:custom-shape>`)
	return s.String()
}

// shapeBoxSuffix ends the name of the text box a shape's text stands in
// when it holds more than paragraphs and lists (shapeBox).
const shapeBoxSuffix = " text"

// shapeBox is an element of a rounded frame's text that is no
// paragraph or list (a table) as a shape's text may hold it: a
// transparent text box as a character in a paragraph of its own, as wide
// as the shape inside its padding, growing with it, named the frame's
// name and " text" (the n-th: " text n" after the first). Each such
// element has a box of its own, the paragraphs around them standing in
// the shape's text as they are: LibreOffice 24.2 was seen to draw no
// table that came after a paragraph in one box holding all the text.
func (w *writer) shapeBox(f layout.Frame, text string, n int) string {
	inner := units.Length(max(f.W.Pt()-f.Padding[1]-f.Padding[3], 1))
	name := f.Name + shapeBoxSuffix
	if n > 1 {
		name += " " + strconv.Itoa(n)
	}
	st := w.autoStyle("graphic", ` style:parent-style-name="Frame"`, `<style:graphic-properties style:wrap="none" `+
		`style:vertical-pos="top" style:vertical-rel="baseline" style:background-transparency="100%" fo:border="none" fo:padding="0pt"/>`)
	w.useStyle("paragraph", "Normal")
	// its paragraph as tall as the box
	para := w.autoStyle("paragraph", ` style:parent-style-name="`+office.Attr(w.xname("paragraph", "Normal"))+`"`,
		`<style:paragraph-properties fo:line-height="100%" fo:margin-top="0pt" fo:margin-bottom="0pt" fo:text-indent="0pt"/>`)
	return `<text:p text:style-name="` + office.Attr(para) + `"><draw:frame draw:style-name="` + st +
		`" draw:name="` + office.Attr(name) + `" text:anchor-type="as-char" svg:width="` + ptLen(&inner) +
		`"` + zAttr(nil) + `><draw:text-box fo:min-height="0pt">` + text + `</draw:text-box></draw:frame></text:p>`
}

// isShapeFrame reports whether a custom shape is a text frame: a
// rectangle, square or rounded, holding text.
func isShapeFrame(n *office.Node) bool {
	if !n.Is(Draw, "custom-shape") {
		return false
	}
	switch n.Child(Draw, "enhanced-geometry").Get(Draw, "type") {
	case roundType, "round-rectangle", "ooxml-roundRect", "rectangle", "ooxml-rect":
	default:
		return false
	}
	return len(shapeText(n)) > 0
}

// shapeText are a shape's text's elements: its paragraphs, lists and
// tables (its geometry and title aside), but for a last empty paragraph
// after a table (LibreOffice's text needs one there).
func shapeText(n *office.Node) []*office.Node {
	var out []*office.Node
	for _, e := range n.Elements() {
		if e.Name.Space == Draw || e.Name.Space == SVG {
			continue
		}
		out = append(out, e)
	}
	var flat []*office.Node
	for _, e := range out { // a box of its own in a paragraph of its own (shapeBox; 0.9.0: one holding all the text): the box's
		if tb := shapeBoxText(e, n.Get(Draw, "name")); tb != nil {
			flat = append(flat, majors(tb)...)
			continue
		}
		flat = append(flat, e)
	}
	out = flat
	if k := len(out); k > 1 && out[k-1].Is(Text, "p") && len(out[k-1].Kids) == 0 && !out[k-2].Is(Text, "p") && !out[k-2].Is(Text, "h") {
		out = out[:k-1]
	}
	return out
}

// shapeBoxText is the text box of a paragraph that holds only the box a
// shape named name has some of its text in (shapeBox), else nil.
func shapeBoxText(p *office.Node, name string) *office.Node {
	if !p.Is(Text, "p") {
		return nil
	}
	k := p.Elements()
	if len(k) != 1 || !k[0].Is(Draw, "frame") {
		return nil
	}
	box := k[0].Get(Draw, "name")
	if rest, ok := strings.CutPrefix(box, name+shapeBoxSuffix); !ok || rest != "" && (rest[0] != ' ' || atoi(rest[1:]) < 2) {
		return nil
	}
	return k[0].Child(Draw, "text-box")
}

// shapeRadius is the radius of a custom shape's corners.
func shapeRadius(n *office.Node, w, h units.Length) units.Length {
	g := n.Child(Draw, "enhanced-geometry")
	mod, err := strconv.ParseFloat(strings.Fields(g.Get(Draw, "modifiers") + " 0")[0], 64)
	if err != nil || mod <= 0 {
		return 0
	}
	short := min(w, h)
	var r float64
	switch g.Get(Draw, "type") {
	case roundType: // in the view box's units
		vb := strings.Fields(g.Get(SVG, "viewBox"))
		if len(vb) == 4 {
			if vw, err := strconv.ParseFloat(vb[2], 64); err == nil && vw > 0 {
				r = mod * w.Pt() / vw
			}
		}
	case "ooxml-roundRect": // a share of the shorter side, in 100000ths
		r = mod * short.Pt() / 100000
	case "round-rectangle": // in 21600ths of the shorter side
		r = mod * short.Pt() / 21600
	}
	return units.Length(math.Round(r*100) / 100)
}

// shapeLook is a shape's fill and line as a frame's background and
// border.
func shapeLook(lf *layout.Frame, g func(space, local string) string) {
	if g(Draw, "fill") == "solid" {
		if c := g(Draw, "fill-color"); strings.HasPrefix(c, "#") {
			lf.Background = c
		}
	}
	if s := g(Draw, "stroke"); s != "" && s != "none" {
		width := g(SVG, "stroke-width")
		if width == "" {
			width = "0.5pt"
		}
		color := g(SVG, "stroke-color")
		if color == "" {
			color = "#000000"
		}
		lf.Border = borderIn(width + " " + color)
	}
}

// turnOf reads a draw:transform that turns and moves ("rotate (r)
// translate (x y)"): the angle in degrees counter-clockwise (rounded to
// a hundredth), where the unturned box's corner lands.
func turnOf(t string) (deg float64, x, y units.Length, ok bool) {
	t = strings.ReplaceAll(strings.ReplaceAll(t, "(", " ( "), ")", " ) ")
	f := strings.Fields(t)
	for i := 0; i+2 < len(f); i++ {
		switch {
		case f[i] == "rotate" && f[i+1] == "(":
			r, err := strconv.ParseFloat(f[i+2], 64)
			if err != nil {
				return 0, 0, 0, false
			}
			deg = math.Round(r*180/math.Pi*100) / 100
			deg = math.Mod(math.Mod(deg, 360)+360, 360)
			ok = true
		case f[i] == "translate" && f[i+1] == "(" && i+3 < len(f):
			if l := readLen(f[i+2]); l != nil {
				x = *l
			}
			if l := readLen(f[i+3]); l != nil {
				y = *l
			}
		}
	}
	return deg, x, y, ok
}
