// SPDX-License-Identifier: MIT

package metafile

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"image"
	"image/color"
	"io"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"

	_ "image/jpeg" // pictures an SVG embeds
	_ "image/png"

	"golang.org/x/image/colornames"
)

// SVG is the kind of a Picture read from an SVG file.
const SVG Kind = "svg"

// ErrNotSVG is data that is no SVG file.
var ErrNotSVG = errors.New("metafile: not an SVG file")

// DecodeSVG reads an SVG file into a Picture drawn as vectors: paths,
// rectangles, circles, ellipses, lines, polylines and polygons with
// their fill, stroke, dashes, caps, joins and opacities, groups and
// transforms, the viewBox (and preserveAspectRatio), <use>, clip paths,
// linear and radial gradients (by their first and last stops), pattern
// fills (their tile repeated, clipped to the shape), text
// (its tspans, in the faces its font-family names, found among the
// computer's fonts: SystemFonts), and pictures it embeds as data: URIs.
// What it does not draw (CSS <style> sheets, masks, filters, pattern
// strokes, markers, text on a path, linked pictures…) is named in the Picture's
// Unsupported, so the caller can say so; what it can, it draws. Text
// printed otherwise than asked (a font not found) is said in its Notes.
func DecodeSVG(data []byte) (*Picture, error) { return DecodeSVGFonts(data, SystemFonts) }

// DecodeSVGFonts is DecodeSVG with the text's families found by fonts
// (nil: none is, the text prints in embedded faces of their kinds:
// kindFace): a document's pictures find them as its text does.
func DecodeSVGFonts(data []byte, fonts Fonts) (pic *Picture, err error) {
	defer func() {
		if recovering {
			if r := recover(); r != nil {
				pic, err = nil, ErrFormat
			}
		}
	}()
	root, err := parseSVGTree(data)
	if err != nil {
		return nil, err
	}
	if root == nil || root.name != "svg" {
		return nil, ErrNotSVG
	}
	s := &svgPlayer{pic: &Picture{Kind: SVG}, ids: map[string]*svgNode{}, said: map[string]bool{}, fonts: fonts,
		faces: map[faceKey]fontSpec{}}
	s.index(root)
	vb, hasVB := viewBox(root.attr["viewBox"])
	w, wok := svgLength(root.attr["width"], 0, 16)
	h, hok := svgLength(root.attr["height"], 0, 16)
	if strings.HasSuffix(strings.TrimSpace(root.attr["width"]), "%") {
		wok = false
	}
	if strings.HasSuffix(strings.TrimSpace(root.attr["height"]), "%") {
		hok = false
	}
	switch {
	case wok && hok:
	case hasVB && wok:
		h = w * vb[3] / vb[2]
	case hasVB && hok:
		w = h * vb[2] / vb[3]
	case hasVB:
		w, h = vb[2], vb[3]
	default:
		w, h = 300, 150 // a browser's default size
	}
	// px are CSS pixels: 0.75 points
	s.pic.W, s.pic.H = w*0.75, h*0.75
	m := scaleM(0.75, 0.75)
	if hasVB && vb[2] > 0 && vb[3] > 0 {
		m = m.mul(viewBoxM(vb, w, h, root.attr["preserveAspectRatio"]))
	}
	s.group(root, m, defaultSVGStyle(), nil)
	if !(s.pic.W > 0 && s.pic.H > 0) {
		return nil, ErrFormat
	}
	return s.pic, nil
}

// IsSVG tells an SVG file by its start.
func IsSVG(data []byte) bool {
	head := data[:min(len(data), 1024)]
	head = bytes.TrimLeft(head, "\xef\xbb\xbf \t\r\n")
	return bytes.HasPrefix(head, []byte("<svg")) ||
		(bytes.HasPrefix(head, []byte("<?xml")) || bytes.HasPrefix(head, []byte("<!--")) ||
			bytes.HasPrefix(head, []byte("<!DOCTYPE"))) && bytes.Contains(data[:min(len(data), 4096)], []byte("<svg"))
}

// svgNode is an element of an SVG file: its local name, attributes
// (by local name: xlink:href is "href"), children and text; seq is its
// content in order, the runs of text between its children as nodes with
// no name (a <text>'s tspans among its words).
type svgNode struct {
	name     string
	attr     map[string]string
	children []*svgNode
	text     string
	seq      []*svgNode
}

func parseSVGTree(data []byte) (*svgNode, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	dec.AutoClose = xml.HTMLAutoClose
	dec.Entity = xml.HTMLEntity
	var stack []*svgNode
	var root *svgNode
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			if root != nil {
				break // a damaged file: what it has before the damage
			}
			return nil, ErrNotSVG
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &svgNode{name: t.Name.Local, attr: map[string]string{}}
			for _, a := range t.Attr {
				if a.Name.Space == "xmlns" || a.Name.Local == "xmlns" {
					continue
				}
				if _, ok := n.attr[a.Name.Local]; !ok || a.Name.Space == "" {
					n.attr[a.Name.Local] = a.Value
				}
			}
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.children = append(p.children, n)
				p.seq = append(p.seq, n)
			} else if root == nil {
				root = n
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.text += string(t)
				if k := len(p.seq); k > 0 && p.seq[k-1].name == "" {
					p.seq[k-1].text += string(t)
				} else {
					p.seq = append(p.seq, &svgNode{text: string(t)})
				}
			}
		}
	}
	return root, nil
}

// mat is an affine transform: x' = a x + c y + e, y' = b x + d y + f.
type mat [6]float64

var identity = mat{1, 0, 0, 1, 0, 0}

func scaleM(sx, sy float64) mat     { return mat{sx, 0, 0, sy, 0, 0} }
func translateM(tx, ty float64) mat { return mat{1, 0, 0, 1, tx, ty} }

// mul is m then n applied first: (m × n)(p) = m(n(p)).
func (m mat) mul(n mat) mat {
	return mat{
		m[0]*n[0] + m[2]*n[1], m[1]*n[0] + m[3]*n[1],
		m[0]*n[2] + m[2]*n[3], m[1]*n[2] + m[3]*n[3],
		m[0]*n[4] + m[2]*n[5] + m[4], m[1]*n[4] + m[3]*n[5] + m[5],
	}
}

func (m mat) apply(p pt) pt { return pt{m[0]*p.X + m[2]*p.Y + m[4], m[1]*p.X + m[3]*p.Y + m[5]} }

// scale is the factor lengths grow by (the root of the determinant).
func (m mat) scale() float64 { return math.Sqrt(math.Abs(m[0]*m[3] - m[1]*m[2])) }

// inv is m's inverse, and whether it has one.
func (m mat) inv() (mat, bool) {
	det := m[0]*m[3] - m[1]*m[2]
	if det == 0 || !finite(det) {
		return identity, false
	}
	return mat{m[3] / det, -m[1] / det, -m[2] / det, m[0] / det,
		(m[2]*m[5] - m[3]*m[4]) / det, (m[1]*m[4] - m[0]*m[5]) / det}, true
}

// viewBox reads "minx miny w h".
func viewBox(s string) ([4]float64, bool) {
	f := numbers(s)
	if len(f) != 4 || f[2] <= 0 || f[3] <= 0 {
		return [4]float64{}, false
	}
	return [4]float64{f[0], f[1], f[2], f[3]}, true
}

// viewBoxM maps the viewBox into a w × h viewport, by
// preserveAspectRatio (default xMidYMid meet).
func viewBoxM(vb [4]float64, w, h float64, par string) mat {
	sx, sy := w/vb[2], h/vb[3]
	fs := strings.Fields(par)
	align, slice := "xMidYMid", false
	if len(fs) > 0 {
		align = fs[0]
	}
	if len(fs) > 1 && fs[1] == "slice" {
		slice = true
	}
	if align == "none" {
		return scaleM(sx, sy).mul(translateM(-vb[0], -vb[1]))
	}
	s := math.Min(sx, sy)
	if slice {
		s = math.Max(sx, sy)
	}
	tx, ty := 0.0, 0.0
	switch {
	case strings.Contains(align, "xMid"):
		tx = (w - vb[2]*s) / 2
	case strings.Contains(align, "xMax"):
		tx = w - vb[2]*s
	}
	switch {
	case strings.Contains(align, "YMid"):
		ty = (h - vb[3]*s) / 2
	case strings.Contains(align, "YMax"):
		ty = h - vb[3]*s
	}
	return translateM(tx, ty).mul(scaleM(s, s)).mul(translateM(-vb[0], -vb[1]))
}

// numbers are the numbers in s (separated by spaces or commas, or by a
// sign or a second point: "1-2", "0.5.5").
func numbers(s string) []float64 {
	var out []float64
	i := 0
	for i < len(s) {
		for i < len(s) && (s[i] == ' ' || s[i] == ',' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
			i++
		}
		if i >= len(s) {
			break
		}
		j := numberEnd(s, i)
		if j == i {
			i++
			continue
		}
		f, err := strconv.ParseFloat(s[i:j], 64)
		if err == nil {
			out = append(out, f)
		}
		i = j
	}
	return out
}

// numberEnd is where the number starting at i ends.
func numberEnd(s string, i int) int {
	j := i
	if j < len(s) && (s[j] == '+' || s[j] == '-') {
		j++
	}
	dot, digits := false, false
	for j < len(s) {
		c := s[j]
		switch {
		case c >= '0' && c <= '9':
			digits = true
		case c == '.' && !dot:
			dot = true
		case (c == 'e' || c == 'E') && digits && j+1 < len(s) && (s[j+1] >= '0' && s[j+1] <= '9' || s[j+1] == '-' || s[j+1] == '+'):
			j += 2
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
			return j
		default:
			return j
		}
		j++
	}
	return j
}

// svgLength reads a length in user units (px): units, % of ref, em of
// the font size.
func svgLength(s string, ref, fontSize float64) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	units := map[string]float64{"px": 1, "pt": 4.0 / 3, "pc": 16, "mm": 96 / 25.4, "cm": 96 / 2.54, "in": 96,
		"em": fontSize, "ex": fontSize / 2, "%": ref / 100}
	k := 1.0
	for u, f := range units {
		if strings.HasSuffix(s, u) {
			s, k = strings.TrimSpace(strings.TrimSuffix(s, u)), f
			break
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return f * k, true
}

// svgStyle is what an element inherits from its group, and its own.
type svgStyle struct {
	fill, stroke     paint
	fillOp, strokeOp float64
	opacity          float64 // the product of the groups' opacities (not inherited in SVG, multiplied here)
	width            float64
	evenOdd          bool
	cap, join        int
	dashes           []float64
	color            color.RGBA // currentColor
	font             string     // the font-family list
	fontSize         float64
	weight           int // 100–900
	italic           bool
	anchor           string
	spacing          float64 // letter-spacing, in user units
	strokeFirst      bool    // paint-order: the stroke under the fill (a halo)
	hidden           bool
}

// paint is a fill or stroke: none, a colour, a gradient or a pattern (by id).
type paint struct {
	none bool
	c    color.RGBA
	ref  string // url(#id)
	cur  bool   // currentColor
}

func defaultSVGStyle() svgStyle {
	return svgStyle{fill: paint{c: color.RGBA{0, 0, 0, 255}}, stroke: paint{none: true}, fillOp: 1, strokeOp: 1, opacity: 1,
		width: 1, color: color.RGBA{0, 0, 0, 255}, fontSize: 16, weight: 400}
}

type svgPlayer struct {
	pic   *Picture
	ids   map[string]*svgNode
	said  map[string]bool
	use   int // <use> depth, against loops
	pat   int // pattern depth, against a pattern filling itself
	fonts Fonts
	faces map[faceKey]fontSpec
}

// unsupported names what is not drawn, once.
func (s *svgPlayer) unsupported(what string) {
	if s.said[what] {
		return
	}
	s.said[what] = true
	s.pic.Unsupported = append(s.pic.Unsupported, what)
}

func (s *svgPlayer) index(n *svgNode) {
	if id := n.attr["id"]; id != "" {
		if _, ok := s.ids[id]; !ok {
			s.ids[id] = n
		}
	}
	for _, c := range n.children {
		s.index(c)
	}
}

// props are an element's presentation attributes and style="…"
// declarations (the latter win).
func props(n *svgNode) map[string]string {
	out := map[string]string{}
	for _, k := range []string{"fill", "stroke", "stroke-width", "fill-opacity", "stroke-opacity", "opacity",
		"fill-rule", "stroke-linecap", "stroke-linejoin", "stroke-dasharray", "color", "font-family", "font-size",
		"font-weight", "font-style", "text-anchor", "display", "visibility", "clip-path", "mask", "filter",
		"marker-start", "marker-mid", "marker-end", "stop-color", "stop-opacity", "font", "letter-spacing",
		"paint-order"} {
		if v, ok := n.attr[k]; ok {
			out[k] = strings.TrimSpace(v)
		}
	}
	for _, decl := range strings.Split(n.attr["style"], ";") {
		k, v, ok := strings.Cut(decl, ":")
		if ok {
			out[strings.TrimSpace(strings.ToLower(k))] = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v), "!important"))
		}
	}
	return out
}

// styled is st with an element's properties over it.
func (s *svgPlayer) styled(st svgStyle, n *svgNode) svgStyle {
	p := props(n)
	if v, ok := p["color"]; ok {
		if c, ok := parseColor(v, st.color); ok {
			st.color = c
		}
	}
	if v, ok := p["fill"]; ok {
		st.fill = s.parsePaint(v, st.fill, st.color)
	}
	if v, ok := p["stroke"]; ok {
		st.stroke = s.parsePaint(v, st.stroke, st.color)
	}
	num := func(k string, dst *float64) {
		if v, ok := p[k]; ok {
			if f, ok := svgLength(v, 1, st.fontSize); ok {
				*dst = f
			}
		}
	}
	num("fill-opacity", &st.fillOp)
	num("stroke-opacity", &st.strokeOp)
	if v, ok := p["opacity"]; ok {
		if f, ok := svgLength(v, 1, st.fontSize); ok {
			st.opacity *= math.Max(0, math.Min(1, f))
		}
	}
	if v, ok := p["font"]; ok {
		fontShorthand(v, p)
	}
	if v, ok := p["font-size"]; ok {
		if f, ok := svgLength(v, st.fontSize, st.fontSize); ok {
			st.fontSize = f
		}
	}
	num("stroke-width", &st.width)
	st = strokeStyled(st, p)
	st = textStyled(st, p)
	if p["display"] == "none" || p["visibility"] == "hidden" || p["visibility"] == "collapse" {
		st.hidden = true
	} else if p["visibility"] == "visible" {
		st.hidden = false
	}
	for _, k := range []string{"mask", "filter", "marker-start", "marker-mid", "marker-end"} {
		if v, ok := p[k]; ok && v != "none" && v != "" {
			s.unsupported(k)
		}
	}
	return st
}

// strokeStyled is st with an element's fill rule and stroke's shape.
func strokeStyled(st svgStyle, p map[string]string) svgStyle {
	if v, ok := p["fill-rule"]; ok {
		st.evenOdd = v == "evenodd"
	}
	if v, ok := p["stroke-linecap"]; ok {
		st.cap = map[string]int{"butt": 0, "round": 1, "square": 2}[v]
	}
	if v, ok := p["stroke-linejoin"]; ok {
		st.join = map[string]int{"miter": 0, "round": 1, "bevel": 2, "miter-clip": 0, "arcs": 1}[v]
	}
	if v, ok := p["stroke-dasharray"]; ok {
		st.dashes = nil
		if v != "none" {
			ds := numbers(v)
			if len(ds)%2 == 1 {
				ds = append(ds, ds...)
			}
			st.dashes = ds
		}
	}
	return st
}

// textStyled is st with an element's font, text anchor, letter spacing
// and paint order.
func textStyled(st svgStyle, p map[string]string) svgStyle {
	if v, ok := p["font-family"]; ok && v != "inherit" {
		st.font = v
	}
	if v, ok := p["font-weight"]; ok {
		st.weight = fontWeight(v, st.weight)
	}
	if v, ok := p["font-style"]; ok && v != "inherit" {
		st.italic = v == "italic" || strings.HasPrefix(v, "oblique")
	}
	if v, ok := p["text-anchor"]; ok && v != "inherit" {
		st.anchor = v
	}
	if v, ok := p["letter-spacing"]; ok {
		if v == "normal" {
			st.spacing = 0
		} else if f, ok := svgLength(v, st.fontSize, st.fontSize); ok {
			st.spacing = f
		}
	}
	if v, ok := p["paint-order"]; ok {
		fill, stroke := strings.Index(v, "fill"), strings.Index(v, "stroke")
		st.strokeFirst = stroke >= 0 && (fill < 0 || stroke < fill)
	}
	return st
}

// fontWeight is a font-weight value over the inherited weight w.
func fontWeight(v string, w int) int {
	switch v {
	case "normal":
		return 400
	case "bold":
		return 700
	case "bolder": // CSS's relative weights
		switch {
		case w < 350:
			return 400
		case w < 550:
			return 700
		}
		return 900
	case "lighter":
		switch {
		case w < 550:
			return 100
		case w < 750:
			return 400
		}
		return 700
	}
	if n, err := strconv.Atoi(v); err == nil && n >= 1 && n <= 1000 {
		return n
	}
	return w
}

// fontShorthand spreads a font value ("italic bold 12px Jost, sans-serif")
// over the properties it sets, those given on their own winning.
func fontShorthand(v string, p map[string]string) {
	fields := strings.Fields(v)
	for i, f := range fields {
		if f == "" || f[0] < '0' || f[0] > '9' && f[0] != '.' { // style and weight words before the size
			switch f {
			case "italic", "oblique":
				setIfUnset(p, "font-style", f)
			case "bold", "bolder", "lighter":
				setIfUnset(p, "font-weight", f)
			}
			continue
		}
		if _, err := strconv.Atoi(f); err == nil && len(f) == 3 { // a numeric weight
			setIfUnset(p, "font-weight", f)
			continue
		}
		size, _, _ := strings.Cut(f, "/") // the size, a line height after it
		setIfUnset(p, "font-size", size)
		if fam := strings.Join(fields[i+1:], " "); fam != "" {
			setIfUnset(p, "font-family", fam)
		}
		return
	}
}

func setIfUnset(p map[string]string, k, v string) {
	if _, ok := p[k]; !ok {
		p[k] = v
	}
}

func (s *svgPlayer) parsePaint(v string, inherit paint, cur color.RGBA) paint {
	v = strings.TrimSpace(v)
	switch {
	case v == "none" || v == "transparent":
		return paint{none: true}
	case v == "inherit":
		return inherit
	case v == "currentColor" || v == "currentcolor":
		return paint{c: cur, cur: true}
	case strings.HasPrefix(v, "url("):
		end := strings.Index(v, ")")
		if end < 0 {
			return paint{none: true}
		}
		id := strings.Trim(strings.TrimSpace(v[4:end]), `"'`)
		id = strings.TrimPrefix(id, "#")
		fallback := strings.TrimSpace(v[end+1:])
		if g := s.ids[id]; g != nil && (g.name == "linearGradient" || g.name == "radialGradient" || g.name == "pattern") {
			return paint{ref: id}
		}
		if g := s.ids[id]; g != nil {
			s.unsupported(g.name + " (as a fill)")
		}
		if fallback != "" {
			return s.parsePaint(fallback, inherit, cur)
		}
		return paint{none: true}
	}
	if c, ok := parseColor(v, cur); ok {
		return paint{c: c}
	}
	return inherit
}

// parseColor reads #rgb, #rrggbb, rgb(…), rgba(…), a colour name.
func parseColor(v string, cur color.RGBA) (color.RGBA, bool) {
	v = strings.TrimSpace(strings.ToLower(v))
	if v == "currentcolor" {
		return cur, true
	}
	if strings.HasPrefix(v, "#") {
		h := v[1:]
		if len(h) == 3 || len(h) == 4 {
			h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
		}
		if len(h) == 8 {
			h = h[:6]
		}
		if len(h) != 6 {
			return color.RGBA{}, false
		}
		n, err := strconv.ParseUint(h, 16, 32)
		if err != nil {
			return color.RGBA{}, false
		}
		return color.RGBA{uint8(n >> 16), uint8(n >> 8), uint8(n), 255}, true
	}
	if strings.HasPrefix(v, "rgb") {
		open, end := strings.Index(v, "("), strings.LastIndex(v, ")")
		if open < 0 || end < open {
			return color.RGBA{}, false
		}
		parts := strings.FieldsFunc(v[open+1:end], func(r rune) bool { return r == ',' || r == ' ' || r == '/' })
		if len(parts) < 3 {
			return color.RGBA{}, false
		}
		var c [3]uint8
		for i := range 3 {
			f, ok := svgLength(parts[i], 255, 0)
			if !ok {
				return color.RGBA{}, false
			}
			c[i] = uint8(math.Max(0, math.Min(255, math.Round(f))))
		}
		return color.RGBA{c[0], c[1], c[2], 255}, true
	}
	if c, ok := colornames.Map[v]; ok {
		return c, true
	}
	return color.RGBA{}, false
}

// transformOf reads a transform attribute.
func transformOf(s string) mat {
	m := identity
	for s = strings.TrimSpace(s); s != ""; s = strings.TrimSpace(s) {
		open := strings.Index(s, "(")
		end := strings.Index(s, ")")
		if open < 0 || end < open {
			break
		}
		name := strings.TrimSpace(strings.Trim(s[:open], ", "))
		a := numbers(s[open+1 : end])
		s = s[end+1:]
		arg := func(i int, def float64) float64 {
			if i < len(a) {
				return a[i]
			}
			return def
		}
		var t mat
		switch name {
		case "matrix":
			if len(a) != 6 {
				continue
			}
			t = mat{a[0], a[1], a[2], a[3], a[4], a[5]}
		case "translate":
			t = translateM(arg(0, 0), arg(1, 0))
		case "scale":
			t = scaleM(arg(0, 1), arg(1, arg(0, 1)))
		case "rotate":
			sn, cs := math.Sincos(arg(0, 0) * math.Pi / 180)
			cx, cy := arg(1, 0), arg(2, 0)
			t = translateM(cx, cy).mul(mat{cs, sn, -sn, cs, 0, 0}).mul(translateM(-cx, -cy))
		case "skewX":
			t = mat{1, 0, math.Tan(arg(0, 0) * math.Pi / 180), 1, 0, 0}
		case "skewY":
			t = mat{1, math.Tan(arg(0, 0) * math.Pi / 180), 0, 1, 0, 0}
		default:
			continue
		}
		m = m.mul(t)
	}
	return m
}

// group draws n's children (n an svg, g, symbol, a, switch…).
func (s *svgPlayer) group(n *svgNode, m mat, st svgStyle, clip *clip) {
	for _, c := range n.children {
		s.element(c, m, st, clip)
	}
}

// skipped are never drawn themselves.
var (
	svgSkipped = map[string]bool{"defs": true, "title": true, "desc": true, "metadata": true, "linearGradient": true,
		"radialGradient": true, "pattern": true, "clipPath": true, "symbol": true, "stop": true, "namedview": true, "script": true}
)

//nolint:gocyclo,funlen // one case an element
func (s *svgPlayer) element(n *svgNode, m mat, st svgStyle, clip *clip) {
	if svgSkipped[n.name] || props(n)["display"] == "none" {
		return
	}
	st = s.styled(st, n)
	if st.hidden && n.name != "g" {
		return
	}
	if t, ok := n.attr["transform"]; ok {
		m = m.mul(transformOf(t))
	}
	if cp := props(n)["clip-path"]; cp != "" && cp != "none" {
		clip = s.clipOf(cp, m, clip)
	}
	f := func(k string) float64 {
		v, _ := svgLength(n.attr[k], 0, st.fontSize)
		return v
	}
	switch n.name {
	case "g", "a", "switch":
		s.group(n, m, st, clip)
	case "svg": // nested: its own viewport
		x, y := f("x"), f("y")
		m = m.mul(translateM(x, y))
		if vb, ok := viewBox(n.attr["viewBox"]); ok {
			w, wok := svgLength(n.attr["width"], vb[2], st.fontSize)
			h, hok := svgLength(n.attr["height"], vb[3], st.fontSize)
			if !wok {
				w = vb[2]
			}
			if !hok {
				h = vb[3]
			}
			m = m.mul(viewBoxM(vb, w, h, n.attr["preserveAspectRatio"]))
		}
		s.group(n, m, st, clip)
	case "use":
		href := strings.TrimPrefix(n.attr["href"], "#")
		ref := s.ids[href]
		if ref == nil || s.use > 8 {
			if !strings.HasPrefix(n.attr["href"], "#") {
				s.unsupported("use of another file")
			}
			return
		}
		s.use++
		um := m.mul(translateM(f("x"), f("y")))
		if ref.name == "symbol" {
			if vb, ok := viewBox(ref.attr["viewBox"]); ok {
				w, wok := svgLength(n.attr["width"], 0, st.fontSize)
				h, hok := svgLength(n.attr["height"], 0, st.fontSize)
				if !wok {
					w = vb[2]
				}
				if !hok {
					h = vb[3]
				}
				um = um.mul(viewBoxM(vb, w, h, ref.attr["preserveAspectRatio"]))
			}
			s.group(ref, um, s.styled(st, ref), clip)
		} else {
			s.element(ref, um, st, clip)
		}
		s.use--
	case "path":
		s.shape(parsePathData(n.attr["d"]), m, st, clip)
	case "rect":
		x, y, w, h := f("x"), f("y"), f("width"), f("height")
		if w <= 0 || h <= 0 {
			return
		}
		rx, rxok := svgLength(n.attr["rx"], 0, st.fontSize)
		ry, ryok := svgLength(n.attr["ry"], 0, st.fontSize)
		if !rxok {
			rx = ry
		}
		if !ryok {
			ry = rx
		}
		var p path
		if rx > 0 && ry > 0 {
			p = roundRectPath(func(a pt) pt { return a }, pt{x, y}, pt{x + w, y + h}, 2*rx, 2*ry)
		} else {
			p = rectPath(pt{x, y}, pt{x + w, y + h})
		}
		s.shape(p, m, st, clip)
	case "circle":
		r := f("r")
		if r <= 0 {
			return
		}
		cx, cy := f("cx"), f("cy")
		s.shape(ellipsePath(func(a pt) pt { return a }, pt{cx - r, cy - r}, pt{cx + r, cy + r}), m, st, clip)
	case "ellipse":
		rx, ry := f("rx"), f("ry")
		if rx <= 0 || ry <= 0 {
			return
		}
		cx, cy := f("cx"), f("cy")
		s.shape(ellipsePath(func(a pt) pt { return a }, pt{cx - rx, cy - ry}, pt{cx + rx, cy + ry}), m, st, clip)
	case "line":
		var p path
		p.moveTo(pt{f("x1"), f("y1")})
		p.lineTo(pt{f("x2"), f("y2")})
		st.fill = paint{none: true}
		s.shape(p, m, st, clip)
	case "polyline", "polygon":
		ns := numbers(n.attr["points"])
		var pts []pt
		for i := 0; i+1 < len(ns); i += 2 {
			pts = append(pts, pt{ns[i], ns[i+1]})
		}
		if len(pts) < 2 {
			return
		}
		s.shape(poly(pts, n.name == "polygon"), m, st, clip)
	case "text":
		s.text(n, m, st, clip)
	case "image":
		s.image(n, m, st, clip)
	case "style":
		if strings.TrimSpace(n.text) != "" {
			s.unsupported("style (a CSS sheet: its rules are not applied)")
		}
	default:
		if n.name != "" && !strings.Contains(n.name, ":") {
			s.unsupported(n.name)
		}
	}
}

// clipOf is the clip a clip-path="url(#id)" adds.
func (s *svgPlayer) clipOf(v string, m mat, c *clip) *clip {
	id := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(v), "url("), ")")
	id = strings.TrimPrefix(strings.Trim(id, `"'`), "#")
	cp := s.ids[id]
	if cp == nil || cp.name != "clipPath" {
		s.unsupported("clip-path " + v)
		return c
	}
	if cp.attr["clipPathUnits"] == "objectBoundingBox" {
		s.unsupported("clipPath in objectBoundingBox units")
		return c
	}
	if t, ok := cp.attr["transform"]; ok {
		m = m.mul(transformOf(t))
	}
	var all path
	evenOdd := false
	for _, k := range cp.children {
		p, km, rule := s.clipShape(k, m)
		all = append(all, transformed(p, km.apply)...)
		evenOdd = evenOdd || rule
	}
	if len(all) == 0 {
		return c
	}
	return c.with(all, evenOdd)
}

// clipShape is a clipPath child's outline (in its units), the transform
// to points, and its clip rule.
func (s *svgPlayer) clipShape(n *svgNode, m mat) (path, mat, bool) {
	rule := props(n)["clip-rule"] == "evenodd" || n.attr["clip-rule"] == "evenodd"
	sub := &svgPlayer{pic: &Picture{}, ids: s.ids, said: s.said, use: s.use}
	st := defaultSVGStyle()
	st.stroke = paint{none: true}
	sub.element(n, identity, st, nil)
	var p path
	for _, o := range sub.pic.ops {
		if o.Kind == opFill {
			p = append(p, o.Path...)
		}
	}
	return p, m, rule
}

// shape fills and strokes an outline given in user units.
func (s *svgPlayer) shape(p path, m mat, st svgStyle, clip *clip) {
	if len(p) == 0 {
		return
	}
	pts := transformed(p, m.apply)
	if !st.fill.none {
		if st.fill.ref != "" && s.ids[st.fill.ref] != nil && s.ids[st.fill.ref].name == "pattern" {
			s.pattern(p, pts, m, st, clip)
		} else if st.fill.ref != "" {
			s.gradient(p, pts, m, st, clip)
		} else {
			c := st.fill.c
			if st.fill.cur {
				c = st.color
			}
			s.pic.add(op{Kind: opFill, Path: pts, EvenOdd: st.evenOdd, Fill: alpha(c, st.fillOp*st.opacity), Clip: clip})
		}
	}
	if !st.stroke.none && st.width > 0 {
		c := st.stroke.c
		if st.stroke.cur {
			c = st.color
		}
		if st.stroke.ref != "" && s.ids[st.stroke.ref] != nil && s.ids[st.stroke.ref].name == "pattern" {
			c = s.patternColor(st.stroke.ref)
			s.unsupported("pattern stroke (drawn in its first colour)")
		} else if st.stroke.ref != "" {
			c = s.gradientMean(st.stroke.ref)
			s.unsupported("gradient stroke (drawn in its mean colour)")
		}
		k := m.scale()
		ds := make([]float64, len(st.dashes))
		for i, d := range st.dashes {
			ds[i] = d * k
		}
		s.pic.add(op{Kind: opStroke, Path: pts, Clip: clip,
			Pen: pen{Color: alpha(c, st.strokeOp*st.opacity), Width: st.width * k, Dashes: ds, Cap: st.cap, Join: st.join}})
	}
}

func alpha(c color.RGBA, a float64) color.RGBA {
	a = math.Max(0, math.Min(1, a))
	c.A = uint8(math.Round(float64(c.A) * a))
	return c
}

// stops are a gradient's stops (its own, else those of the gradient it
// links to), as offset and colour.
func (s *svgPlayer) stops(g *svgNode) []struct {
	off float64
	c   color.RGBA
} {
	var out []struct {
		off float64
		c   color.RGBA
	}
	for seen := 0; g != nil && seen < 8; seen++ {
		for _, k := range g.children {
			if k.name != "stop" {
				continue
			}
			p := props(k)
			c, ok := parseColor(p["stop-color"], color.RGBA{0, 0, 0, 255})
			if !ok {
				c = color.RGBA{0, 0, 0, 255}
			}
			if v, ok := p["stop-opacity"]; ok {
				if f, ok := svgLength(v, 1, 0); ok {
					c = alpha(c, f)
				}
			}
			off, _ := svgLength(k.attr["offset"], 1, 0)
			out = append(out, struct {
				off float64
				c   color.RGBA
			}{off, c})
		}
		if len(out) > 0 {
			break
		}
		g = s.ids[strings.TrimPrefix(g.attr["href"], "#")]
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].off < out[j].off })
	return out
}

// gradAttr is a gradient's attribute, its own or the one it links to.
func (s *svgPlayer) gradAttr(g *svgNode, k string) (string, bool) {
	for seen := 0; g != nil && seen < 8; seen++ {
		if v, ok := g.attr[k]; ok {
			return v, true
		}
		g = s.ids[strings.TrimPrefix(g.attr["href"], "#")]
	}
	return "", false
}

func (s *svgPlayer) gradientMean(id string) color.RGBA {
	st := s.stops(s.ids[id])
	if len(st) == 0 {
		return color.RGBA{0, 0, 0, 255}
	}
	var r, g, b, a float64
	for _, x := range st {
		r, g, b, a = r+float64(x.c.R), g+float64(x.c.G), b+float64(x.c.B), a+float64(x.c.A)
	}
	n := float64(len(st))
	return color.RGBA{uint8(r / n), uint8(g / n), uint8(b / n), uint8(a / n)}
}

// gradient fills p (pts in points) by the gradient st.fill names: from
// its first stop to its last.
func (s *svgPlayer) gradient(p, pts path, m mat, st svgStyle, clip *clip) {
	g := s.ids[st.fill.ref]
	stops := s.stops(g)
	switch len(stops) {
	case 0:
		return
	case 1:
		s.pic.add(op{Kind: opFill, Path: pts, EvenOdd: st.evenOdd, Fill: alpha(stops[0].c, st.fillOp*st.opacity), Clip: clip})
		return
	case 2:
	default:
		s.unsupported(g.name + " with more than two stops (drawn from its first to its last)")
	}
	from, to := alpha(stops[0].c, st.fillOp*st.opacity), alpha(stops[len(stops)-1].c, st.fillOp*st.opacity)
	// the gradient's space: the shape's box (objectBoundingBox) or the
	// user's, with its own transform
	gm := m
	attr := func(k, def string, ref float64) float64 {
		v, ok := s.gradAttr(g, k)
		if !ok {
			v = def
		}
		f, _ := svgLength(v, ref, st.fontSize)
		return f
	}
	units, _ := s.gradAttr(g, "gradientUnits")
	bbox := units != "userSpaceOnUse"
	ref := 1.0
	if bbox {
		lo, hi, ok := p.bounds()
		if !ok || hi.X == lo.X || hi.Y == lo.Y {
			return
		}
		gm = gm.mul(mat{hi.X - lo.X, 0, 0, hi.Y - lo.Y, lo.X, lo.Y})
	} else {
		ref = 100 // a percentage of the viewport, roughly
	}
	if t, ok := s.gradAttr(g, "gradientTransform"); ok {
		gm = gm.mul(transformOf(t))
	}
	if sp, _ := s.gradAttr(g, "spreadMethod"); sp == "reflect" || sp == "repeat" {
		s.unsupported("gradient spreadMethod " + sp + " (drawn as pad)")
	}
	pct := func(k, def string) float64 {
		if bbox {
			v, ok := s.gradAttr(g, k)
			if !ok {
				v = def
			}
			if strings.HasSuffix(strings.TrimSpace(v), "%") {
				f, _ := svgLength(v, 1, 0)
				return f
			}
			f, _ := strconv.ParseFloat(strings.TrimSpace(v), 64)
			return f
		}
		return attr(k, def, ref)
	}
	var gr gradientOp
	if g.name == "radialGradient" {
		cx, cy, r := pct("cx", "50%"), pct("cy", "50%"), pct("r", "50%")
		c := gm.apply(pt{cx, cy})
		ex, ey := gm.apply(pt{cx + r, cy}), gm.apply(pt{cx, cy + r})
		rx, ry := ex.dist(c), ey.dist(c)
		if rx <= 0 {
			return
		}
		// radial: To at the centre, From at the radius
		gr = gradientOp{Kind: gradRadial, From: to, To: from, P0: c, R: rx, Ry: ry / rx, Steps: 64}
	} else {
		p0 := gm.apply(pt{pct("x1", "0%"), pct("y1", "0%")})
		p1 := gm.apply(pt{pct("x2", "100%"), pct("y2", "0%")})
		// the stops' offsets narrow the run from first to last
		d := p1.sub(p0)
		gr = gradientOp{Kind: gradLinear, From: from, To: to, P0: p0.add(d.mul(stops[0].off)),
			P1: p0.add(d.mul(stops[len(stops)-1].off)), Steps: 64}
	}
	s.pic.add(op{Kind: opGradient, Path: pts, EvenOdd: st.evenOdd, Grad: &gr, Clip: clip})
}

// patternAttr is a pattern's attribute, its own or the one it links
// to (gradAttr's walk, for patterns).
func (s *svgPlayer) patternAttr(g *svgNode, k string) (string, bool) {
	return s.gradAttr(g, k)
}

// patternChildren are a pattern's children, its own or those of the
// pattern it links to.
func (s *svgPlayer) patternChildren(g *svgNode) []*svgNode {
	for seen := 0; g != nil && seen < 8; seen++ {
		if len(g.children) > 0 {
			return g.children
		}
		g = s.ids[strings.TrimPrefix(g.attr["href"], "#")]
	}
	return nil
}

// patternColor is a pattern's first drawn colour (for a stroke or
// text, where the tile itself is not drawn).
func (s *svgPlayer) patternColor(id string) color.RGBA {
	for _, k := range s.patternChildren(s.ids[id]) {
		if v, ok := props(k)["fill"]; ok {
			if c, ok := parseColor(v, color.RGBA{0, 0, 0, 255}); ok {
				return c
			}
		}
	}
	return color.RGBA{0, 0, 0, 255}
}

// pattern fills p (pts in points) with the tile st.fill names: the
// pattern's children drawn again at every tile position covering the
// shape, clipped to it. The tile's x, y, width and height are in the
// shape's bounding box (objectBoundingBox, the default) or in user
// units (userSpaceOnUse); patternTransform turns the whole tiling;
// a viewBox maps the children into the tile, else
// patternContentUnits says whether their coordinates are user units
// (the default) or fractions of the bounding box.
//
//nolint:gocyclo,funlen // one unit case after another
func (s *svgPlayer) pattern(p, pts path, m mat, st svgStyle, clipIn *clip) {
	g := s.ids[st.fill.ref]
	lo, hi, ok := p.bounds()
	if !ok || s.pat > 4 {
		s.unsupported("pattern (nested too deep)")
		return
	}
	bw, bh := hi.X-lo.X, hi.Y-lo.Y
	units, _ := s.patternAttr(g, "patternUnits")
	// base maps the pattern's space to user units: the bounding box
	// for objectBoundingBox, the user space itself otherwise.
	base := identity
	if units != "userSpaceOnUse" {
		if bw <= 0 || bh <= 0 {
			return
		}
		base = translateM(lo.X, lo.Y).mul(scaleM(bw, bh))
	}
	// a tile length: a percentage of its dimension, a fraction of the
	// box in bounding-box units, else user units.
	length := func(k string, dim float64) float64 {
		v, has := s.patternAttr(g, k)
		if !has {
			return 0
		}
		v = strings.TrimSpace(v)
		if strings.HasSuffix(v, "%") {
			f, _ := svgLength(v, 1, st.fontSize)
			if units == "userSpaceOnUse" {
				return f * dim
			}
			return f
		}
		f, _ := svgLength(v, dim, st.fontSize)
		return f
	}
	x, y := length("x", bw), length("y", bh)
	w, h := length("width", bw), length("height", bh)
	if w <= 0 || h <= 0 {
		return // a tile of no size paints nothing
	}
	tile := identity
	if t, has := s.patternAttr(g, "patternTransform"); has {
		tile = transformOf(t)
	}
	// content maps the children's coordinates into one tile.
	// Their origin is the tile's corner, never the shape's: the
	// bounding box scales bounding-box content, it does not move it.
	var content mat
	if vb, hasVB := viewBox(mustAttr(s, g, "viewBox")); hasVB {
		par, _ := s.patternAttr(g, "preserveAspectRatio")
		if units == "userSpaceOnUse" {
			content = viewBoxM(vb, w, h, par)
		} else {
			// the viewBox fills the tile's size in user units, so its
			// aspect is the tile's as drawn, not as a fraction
			content = scaleM(1/bw, 1/bh).mul(viewBoxM(vb, w*bw, h*bh, par))
		}
	} else if cu, _ := s.patternAttr(g, "patternContentUnits"); cu == "objectBoundingBox" {
		if units == "userSpaceOnUse" {
			content = scaleM(bw, bh)
		} else {
			content = identity
		}
	} else if units == "userSpaceOnUse" {
		content = identity
	} else {
		// user-unit children in a bounding-box tile
		content = scaleM(1/bw, 1/bh)
	}
	// the tiles covering the shape: its box in pattern space
	toPattern, ok := base.mul(tile).inv()
	if !ok {
		s.unsupported("pattern (a transform with no inverse)")
		return
	}
	plo, phi := pt{math.Inf(1), math.Inf(1)}, pt{math.Inf(-1), math.Inf(-1)}
	for _, c := range []pt{lo, {hi.X, lo.Y}, hi, {lo.X, hi.Y}} {
		q := toPattern.apply(c)
		plo.X, plo.Y = math.Min(plo.X, q.X), math.Min(plo.Y, q.Y)
		phi.X, phi.Y = math.Max(phi.X, q.X), math.Max(phi.Y, q.Y)
	}
	i0, i1 := int(math.Floor((plo.X-x)/w)), int(math.Floor((phi.X-x)/w))
	j0, j1 := int(math.Floor((plo.Y-y)/h)), int(math.Floor((phi.Y-y)/h))
	// the tiles that meet the shape's box as printed: a turned tiling's
	// box in pattern space holds many that print nothing (its corners)
	slo, shi, _ := pts.bounds()
	place := func(i, j int) mat {
		return m.mul(base).mul(tile).mul(translateM(x+float64(i)*w, y+float64(j)*h))
	}
	var tiles []mat
	tooFine := float64(i1-i0+1)*float64(j1-j0+1) > 50*maxPatternTiles // (the candidates: a thin turned shape culls most)
	for j := j0; j <= j1 && !tooFine; j++ {
		for i := i0; i <= i1; i++ {
			at := place(i, j)
			tlo, thi, _ := transformed(rectPath(pt{}, pt{w, h}), at.apply).bounds()
			if thi.X < slo.X || tlo.X > shi.X || thi.Y < slo.Y || tlo.Y > shi.Y {
				continue
			}
			if tiles = append(tiles, at); len(tiles) > maxPatternTiles {
				tooFine = true
				break
			}
		}
	}
	if tooFine {
		s.unsupported("pattern (its tile too fine to draw: the shape prints in its first colour)")
		s.pic.add(op{Kind: opFill, Path: pts, EvenOdd: st.evenOdd,
			Fill: alpha(s.patternColor(st.fill.ref), st.fillOp*st.opacity), Clip: clipIn})
		return
	}
	// the tile drawn once, in pattern space; each placing maps it
	// (mapOp) and clips it to the shape
	sub := &svgPlayer{pic: &Picture{}, ids: s.ids, said: s.said, use: s.use, pat: s.pat + 1,
		fonts: s.fonts, faces: s.faces}
	baseStyle := s.styled(defaultSVGStyle(), g)
	for _, k := range s.patternChildren(g) {
		sub.element(k, content, baseStyle, nil)
	}
	// what the tile could not draw is the picture's to say (said is
	// shared, so the outer player would never say it again)
	s.pic.Unsupported = append(s.pic.Unsupported, sub.pic.Unsupported...)
	s.pic.Notes = append(s.pic.Notes, sub.pic.Notes...)
	if len(sub.pic.ops) == 0 {
		return
	}
	shapeClip := clipIn.with(pts, st.evenOdd)
	a := st.fillOp * st.opacity
	// Drawn op by op over all the tiles (the tiles do not overlap, so
	// each tile's own order holds). A fill that stays inside its tile
	// needs no tile clip: its copies are one compound path under the
	// shape's clip, and the next op of its colour joins them when both
	// are opaque — a few paths, not one per tile, and no seams where
	// clipped tiles meet.
	inside := func(o op) bool {
		if o.Kind != opFill || o.Clip != nil {
			return false
		}
		olo, ohi, ok := o.Path.bounds()
		const e = 1e-9
		return ok && olo.X >= -e && olo.Y >= -e && ohi.X <= w+e && ohi.Y <= h+e
	}
	var joined *op
	flush := func() {
		if joined != nil {
			s.pic.add(fade(*joined, a))
			joined = nil
		}
	}
	for _, o := range sub.pic.ops {
		if !inside(o) {
			flush()
			for _, at := range tiles {
				tileClip := shapeClip.with(transformed(rectPath(pt{}, pt{w, h}), at.apply), false)
				placed := mapOp(o, at.apply, at.scale(), map[*clip]*clip{})
				placed.Clip = joinClips(tileClip, placed.Clip)
				s.pic.add(fade(placed, a))
			}
			continue
		}
		if joined != nil && (joined.Fill != o.Fill || joined.EvenOdd != o.EvenOdd || o.Fill.A != 255) {
			flush()
		}
		if joined == nil {
			joined = &op{Kind: opFill, Fill: o.Fill, EvenOdd: o.EvenOdd, Clip: shapeClip}
		}
		for _, at := range tiles {
			joined.Path = append(joined.Path, transformed(o.Path, at.apply)...)
		}
		if o.Fill.A != 255 {
			flush()
		}
	}
	flush()
}

// maxPatternTiles is how many tiles a pattern fill draws at most; a
// finer one prints the shape in its first colour.
const maxPatternTiles = 20000

func mustAttr(s *svgPlayer, g *svgNode, k string) string {
	v, _ := s.patternAttr(g, k)
	return v
}

// image draws an <image> the SVG embeds (a data: URI of a PNG or JPEG);
// one it links to is not fetched.
func (s *svgPlayer) image(n *svgNode, m mat, st svgStyle, clip *clip) {
	href := n.attr["href"]
	if !strings.HasPrefix(href, "data:") {
		s.unsupported("image linked to another file")
		return
	}
	data, err := dataURL(href)
	if err != nil {
		s.unsupported("image (unreadable)")
		return
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		s.unsupported("image (not a PNG or JPEG)")
		return
	}
	f := func(k string) float64 { v, _ := svgLength(n.attr[k], 0, st.fontSize); return v }
	x, y, w, h := f("x"), f("y"), f("width"), f("height")
	b := img.Bounds()
	if w <= 0 {
		w = float64(b.Dx())
	}
	if h <= 0 {
		h = float64(b.Dy())
	}
	at := m.apply(pt{x, y})
	s.pic.add(op{Kind: opImage, Clip: clip, Image: &imageOp{Img: img, At: at,
		X: m.apply(pt{x + w, y}).sub(at), Y: m.apply(pt{x, y + h}).sub(at)}})
}

func dataURL(s string) ([]byte, error) {
	head, body, ok := strings.Cut(s, ",")
	if !ok {
		return nil, ErrFormat
	}
	if strings.HasSuffix(head, ";base64") {
		return base64.StdEncoding.DecodeString(strings.Join(strings.Fields(body), ""))
	}
	u, err := url.PathUnescape(body)
	return []byte(u), err
}

// parsePathData reads a path's d attribute.
//
//nolint:gocyclo,funlen // one case a command
func parsePathData(d string) path {
	var p path
	var cur, start, ctrl pt
	var last byte
	i := 0
	args := func(n int) ([]float64, bool) {
		out := make([]float64, 0, n)
		for len(out) < n {
			for i < len(d) && (d[i] == ' ' || d[i] == ',' || d[i] == '\t' || d[i] == '\n' || d[i] == '\r') {
				i++
			}
			if i >= len(d) {
				return nil, false
			}
			j := numberEnd(d, i)
			if j == i {
				return nil, false
			}
			f, err := strconv.ParseFloat(d[i:j], 64)
			if err != nil {
				return nil, false
			}
			out = append(out, f)
			i = j
		}
		return out, true
	}
	// flag reads an arc's flag: a lone 0 or 1, possibly not separated
	flag := func() (bool, bool) {
		for i < len(d) && (d[i] == ' ' || d[i] == ',' || d[i] == '\t' || d[i] == '\n' || d[i] == '\r') {
			i++
		}
		if i >= len(d) || d[i] != '0' && d[i] != '1' {
			return false, false
		}
		i++
		return d[i-1] == '1', true
	}
	cmd := byte(0)
	for {
		for i < len(d) && (d[i] == ' ' || d[i] == ',' || d[i] == '\t' || d[i] == '\n' || d[i] == '\r') {
			i++
		}
		if i >= len(d) {
			break
		}
		if c := d[i]; c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' {
			if c == 'e' || c == 'E' {
				break
			}
			cmd = c
			i++
		} else if cmd == 0 {
			break
		}
		rel := cmd >= 'a'
		at := func(x, y float64) pt {
			if rel {
				return pt{cur.X + x, cur.Y + y}
			}
			return pt{x, y}
		}
		switch cmd | 0x20 {
		case 'm':
			a, ok := args(2)
			if !ok {
				return p
			}
			cur = at(a[0], a[1])
			start = cur
			p.moveTo(cur)
			if rel {
				cmd = 'l'
			} else {
				cmd = 'L'
			}
			last = 'm'
			ctrl = cur
			continue
		case 'l':
			a, ok := args(2)
			if !ok {
				return p
			}
			cur = at(a[0], a[1])
			p.lineTo(cur)
		case 'h':
			a, ok := args(1)
			if !ok {
				return p
			}
			if rel {
				cur.X += a[0]
			} else {
				cur.X = a[0]
			}
			p.lineTo(cur)
		case 'v':
			a, ok := args(1)
			if !ok {
				return p
			}
			if rel {
				cur.Y += a[0]
			} else {
				cur.Y = a[0]
			}
			p.lineTo(cur)
		case 'c':
			a, ok := args(6)
			if !ok {
				return p
			}
			c1, c2, e := at(a[0], a[1]), at(a[2], a[3]), at(a[4], a[5])
			p.cubicTo(c1, c2, e)
			ctrl, cur = c2, e
			last = 'c'
			continue
		case 's':
			a, ok := args(4)
			if !ok {
				return p
			}
			c1 := cur
			if last == 'c' {
				c1 = cur.add(cur.sub(ctrl))
			}
			c2, e := at(a[0], a[1]), at(a[2], a[3])
			p.cubicTo(c1, c2, e)
			ctrl, cur = c2, e
			last = 'c'
			continue
		case 'q':
			a, ok := args(4)
			if !ok {
				return p
			}
			q, e := at(a[0], a[1]), at(a[2], a[3])
			p.cubicTo(cur.add(q.sub(cur).mul(2.0/3)), e.add(q.sub(e).mul(2.0/3)), e)
			ctrl, cur = q, e
			last = 'q'
			continue
		case 't':
			a, ok := args(2)
			if !ok {
				return p
			}
			q := cur
			if last == 'q' {
				q = cur.add(cur.sub(ctrl))
			}
			e := at(a[0], a[1])
			p.cubicTo(cur.add(q.sub(cur).mul(2.0/3)), e.add(q.sub(e).mul(2.0/3)), e)
			ctrl, cur = q, e
			last = 'q'
			continue
		case 'a':
			a, ok := args(3)
			if !ok {
				return p
			}
			large, ok1 := flag()
			sweep, ok2 := flag()
			e, ok3 := args(2)
			if !ok1 || !ok2 || !ok3 {
				return p
			}
			end := at(e[0], e[1])
			arcTo(&p, cur, end, a[0], a[1], a[2], large, sweep)
			cur = end
		case 'z':
			p.close()
			cur = start
			p.moveTo(cur) // a drawing after z starts at the subpath's start
		default:
			return p
		}
		last = 0
		ctrl = cur
	}
	// a trailing move draws nothing
	for len(p) > 0 && p[len(p)-1].K == segMove {
		p = p[:len(p)-1]
	}
	return p
}

// arcTo adds SVG's elliptical arc from a to b (radii rx, ry, the x axis
// turned phi degrees) as cubics.
func arcTo(p *path, a, b pt, rx, ry, phi float64, large, sweep bool) {
	if a == b {
		return
	}
	rx, ry = math.Abs(rx), math.Abs(ry)
	if rx == 0 || ry == 0 {
		p.lineTo(b)
		return
	}
	sn, cs := math.Sincos(phi * math.Pi / 180)
	dx, dy := (a.X-b.X)/2, (a.Y-b.Y)/2
	x1 := cs*dx + sn*dy
	y1 := -sn*dx + cs*dy
	if l := x1*x1/(rx*rx) + y1*y1/(ry*ry); l > 1 {
		rx, ry = rx*math.Sqrt(l), ry*math.Sqrt(l)
	}
	num := rx*rx*ry*ry - rx*rx*y1*y1 - ry*ry*x1*x1
	den := rx*rx*y1*y1 + ry*ry*x1*x1
	co := 0.0
	if den > 0 {
		co = math.Sqrt(math.Max(0, num/den))
	}
	if large == sweep {
		co = -co
	}
	cx1, cy1 := co*rx*y1/ry, -co*ry*x1/rx
	cx := cs*cx1 - sn*cy1 + (a.X+b.X)/2
	cy := sn*cx1 + cs*cy1 + (a.Y+b.Y)/2
	ang := func(ux, uy, vx, vy float64) float64 {
		return math.Atan2(ux*vy-uy*vx, ux*vx+uy*vy)
	}
	t1 := ang(1, 0, (x1-cx1)/rx, (y1-cy1)/ry)
	dt := ang((x1-cx1)/rx, (y1-cy1)/ry, (-x1-cx1)/rx, (-y1-cy1)/ry)
	if !sweep && dt > 0 {
		dt -= 2 * math.Pi
	} else if sweep && dt < 0 {
		dt += 2 * math.Pi
	}
	tf := func(q pt) pt { return pt{cx + cs*q.X - sn*q.Y, cy + sn*q.X + cs*q.Y} }
	n := len(*p)
	ellipseArc(p, tf, pt{}, rx, ry, t1, dt, false)
	// ellipseArc lines to the arc's start: it is a already
	if len(*p) > n && (*p)[n].K == segLine {
		*p = append((*p)[:n], (*p)[n+1:]...)
	}
}
