// SPDX-License-Identifier: MIT

package metafile

import (
	"image/color"
	"math"
	"strings"
	"unicode/utf8"
)

// An SVG's <text>: its characters and its tspans' (nested, each in its
// own fill, stroke, font, size, weight, slant and letter spacing), in
// the order the file has them, its white space collapsed as a browser
// does (kept with xml:space="preserve"). A text chunk starts at the
// text's x and y and at each tspan that sets either; dx and dy shift
// the characters after them; each chunk is anchored as its first
// character's text-anchor says, by its width in the faces it prints in.
// A stroke is drawn as the glyphs' outline, under the fill when
// paint-order puts the stroke first (a map label's halo: all a text's
// halos before its fills, so no halo covers a neighbour's letters),
// over it otherwise.

// textBit is a run of a text's characters in one style, and where it
// goes: an absolute x or y (a new chunk), a shift dx, dy before it.
type textBit struct {
	text         string
	st           svgStyle
	hasX, hasY   bool
	x, y, dx, dy float64
}

// textPos is an element's position attributes, waiting for its first
// character.
type textPos struct {
	hasX, hasY   bool
	x, y, dx, dy float64
	set          bool
}

// placedBit is a bit laid out: its face, the start of its baseline in
// user units, its width.
type placedBit struct {
	bit  textBit
	face fontSpec
	x, y float64
	w    float64
}

// text draws a <text>.
func (s *svgPlayer) text(n *svgNode, m mat, st svgStyle, clip *clip) {
	var bits []textBit
	pos := s.positions(n)
	s.textBits(n, st, &pos, &bits)
	bits = collapseSpace(bits, n.attr["space"] == "preserve")
	var halos, rest []op
	for _, p := range s.place(bits) {
		if p.bit.text == "" || p.bit.st.hidden {
			continue
		}
		fill, stroke := s.bitOps(p, m, clip)
		if p.bit.st.strokeFirst {
			halos = append(halos, stroke...)
			rest = append(rest, fill...)
		} else {
			rest = append(rest, fill...)
			rest = append(rest, stroke...)
		}
	}
	for _, o := range append(halos, rest...) {
		s.pic.add(o)
	}
}

// place lays the bits out in chunks, each anchored by its width.
func (s *svgPlayer) place(bits []textBit) []placedBit {
	var out []placedBit
	cx, cy := 0.0, 0.0
	chunk := 0 // the index in out where the chunk began
	startX := 0.0
	anchor := func() {
		if chunk >= len(out) {
			return
		}
		shift := 0.0
		switch out[chunk].bit.st.anchor {
		case "middle":
			shift = (cx - startX) / 2
		case "end":
			shift = cx - startX
		}
		for i := chunk; i < len(out); i++ {
			out[i].x -= shift
		}
	}
	for i, b := range bits {
		starts := b.hasX || b.hasY
		if starts && i > 0 {
			anchor()
			chunk = len(out)
		}
		if b.hasX {
			cx = b.x
		}
		if b.hasY {
			cy = b.y
		}
		cx, cy = cx+b.dx, cy+b.dy
		if i == 0 || starts {
			startX = cx
		}
		face := s.face(b.st.font, b.st.weight, b.st.italic)
		w := 0.0
		if b.text != "" {
			w = textWidth(face, b.text, b.st.fontSize) + b.st.spacing*float64(utf8.RuneCountInString(b.text))
		}
		out = append(out, placedBit{b, face, cx, cy, w})
		cx += w
	}
	anchor()
	return out
}

// paintColor is a paint's colour (a gradient's mean, a pattern's
// first colour: text is not tiled).
func (s *svgPlayer) paintColor(pt paint, st svgStyle) color.RGBA {
	switch {
	case pt.ref != "" && s.ids[pt.ref] != nil && s.ids[pt.ref].name == "pattern":
		s.unsupported("pattern (as a text fill: drawn in its first colour)")
		return s.patternColor(pt.ref)
	case pt.ref != "":
		return s.gradientMean(pt.ref)
	case pt.cur:
		return st.color
	}
	return pt.c
}

// bitOps are a placed bit's fill (its text) and stroke (its glyphs'
// outline), in the picture's points.
func (s *svgPlayer) bitOps(p placedBit, m mat, clip *clip) (fill, stroke []op) {
	b, k := p.bit, m.scale()
	o := m.apply(pt{p.x, p.y})
	d := m.apply(pt{p.x + 1, p.y}).sub(o)
	t := &textRun{Origin: o, Angle: math.Atan2(-d.Y, d.X), Size: b.st.fontSize * k, Text: b.text, Font: p.face,
		Width: p.w * k, Spacing: b.st.spacing * k}
	if !b.st.fill.none {
		tf := *t
		tf.Color = alpha(s.paintColor(b.st.fill, b.st), b.st.fillOp*b.st.opacity)
		fill = []op{{Kind: opText, Clip: clip, Text: &tf}}
	}
	if !b.st.stroke.none && b.st.width > 0 {
		ds := make([]float64, len(b.st.dashes))
		for i, v := range b.st.dashes {
			ds[i] = v * k
		}
		if g := glyphPath(t); len(g) > 0 {
			stroke = []op{{Kind: opStroke, Path: g, Clip: clip, Pen: pen{Color: alpha(s.paintColor(b.st.stroke, b.st),
				b.st.strokeOp*b.st.opacity), Width: b.st.width * k, Dashes: ds, Cap: b.st.cap, Join: b.st.join}}}
		}
	}
	return fill, stroke
}

// positions are an element's x, y, dx and dy (the first of each list:
// a position for each character is drawn from the first), and rotate
// said as not drawn.
func (s *svgPlayer) positions(n *svgNode) textPos {
	var p textPos
	first := func(k string) (float64, bool) {
		v, ok := n.attr[k]
		if !ok {
			return 0, false
		}
		ns := numbers(v)
		if len(ns) == 0 {
			return 0, false
		}
		if len(ns) > 1 {
			s.unsupported("a position for each character (" + k + "=\"" + v + "\": drawn from the first)")
		}
		return ns[0], true
	}
	p.x, p.hasX = first("x")
	p.y, p.hasY = first("y")
	p.dx, _ = first("dx")
	p.dy, _ = first("dy")
	p.set = p.hasX || p.hasY || p.dx != 0 || p.dy != 0
	if v := strings.TrimSpace(n.attr["rotate"]); v != "" && v != "0" {
		s.unsupported("rotate on text")
	}
	return p
}

// textBits are a text element's runs of characters in order, its own
// and its tspans', each in its style; pos is the position waiting for
// the next character.
func (s *svgPlayer) textBits(n *svgNode, st svgStyle, pos *textPos, bits *[]textBit) {
	for _, c := range n.seq {
		if c.name == "" {
			if c.text == "" {
				continue
			}
			b := textBit{text: c.text, st: st}
			if pos.set {
				b.hasX, b.hasY, b.x, b.y, b.dx, b.dy = pos.hasX, pos.hasY, pos.x, pos.y, pos.dx, pos.dy
				*pos = textPos{}
			}
			*bits = append(*bits, b)
			continue
		}
		switch c.name {
		case "textPath", "tref":
			s.unsupported(c.name)
			continue
		case "title", "desc", "metadata":
			continue
		}
		if props(c)["display"] == "none" {
			continue
		}
		cst := s.styled(st, c)
		if p := s.positions(c); p.set {
			*pos = p
		}
		s.textBits(c, cst, pos, bits)
	}
}

// collapseSpace is the bits' white space as a browser shows it: line
// breaks and tabs as spaces, each run of spaces one, none at a chunk's
// start or end; with preserve, every space kept.
func collapseSpace(bits []textBit, preserve bool) []textBit {
	space := true // at a chunk's start: leading space is dropped
	for i := range bits {
		b := &bits[i]
		if b.hasX || b.hasY {
			if i > 0 && !preserve {
				trimEnd(bits[:i])
			}
			space = true
		}
		var o strings.Builder
		for _, r := range b.text {
			switch r {
			case '\n', '\r', '\t':
				r = ' '
			}
			if r == ' ' && !preserve {
				if space {
					continue
				}
				space = true
			} else {
				space = false
			}
			o.WriteRune(r)
		}
		b.text = o.String()
	}
	if !preserve {
		trimEnd(bits)
	}
	return bits
}

// trimEnd drops the spaces at the end of a chunk's bits.
func trimEnd(bits []textBit) {
	for i := len(bits) - 1; i >= 0; i-- {
		bits[i].text = strings.TrimRight(bits[i].text, " ")
		if bits[i].text != "" || bits[i].hasX || bits[i].hasY {
			return
		}
	}
}
