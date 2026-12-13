package canvas

import (
	"encoding/binary"
	"math"
	"slices"
	"strings"
	"unicode/utf16"

	ot "github.com/go-text/typesetting/font/opentype"
)

// TrueType glyphs made from outlines: a variable font's instance
// (varfont.go) and a Type 1 font (type1.go) become a static TrueType
// font, the kind every part of the PDF writer reads (its subsetting, its
// shaping, its glyph codes); and a fallback glyph is grafted into a font
// so (fallback.go). Cubic curves (CFF2's, Type 1's) are made quadratic
// to within a fraction of a unit (quadratics), a quadratic outline (a
// gvar font's) is kept as it is.

// gpt is a TrueType contour point, in font units, y up.
type gpt struct {
	x, y float64
	on   bool
}

// quadratics are segments' contours as TrueType has them: each cubic
// split until one quadratic is within tol units of it.
func quadratics(segs []ot.Segment, tol float64) [][]gpt {
	var contours [][]gpt
	var cur []gpt
	var last gpt
	flush := func() {
		if len(cur) > 1 && cur[len(cur)-1].on && cur[0].on &&
			math.Round(cur[len(cur)-1].x) == math.Round(cur[0].x) && math.Round(cur[len(cur)-1].y) == math.Round(cur[0].y) {
			cur = cur[:len(cur)-1] // closed by returning to its start
		}
		if len(cur) > 1 {
			contours = append(contours, cur)
		}
		cur = nil
	}
	at := func(p ot.SegmentPoint) gpt { return gpt{float64(p.X), float64(p.Y), true} }
	for _, s := range segs {
		switch s.Op {
		case ot.SegmentOpMoveTo:
			flush()
			last = at(s.Args[0])
			cur = append(cur, last)
		case ot.SegmentOpLineTo:
			last = at(s.Args[0])
			cur = append(cur, last)
		case ot.SegmentOpQuadTo:
			c := at(s.Args[0])
			c.on = false
			last = at(s.Args[1])
			cur = append(cur, c, last)
		case ot.SegmentOpCubeTo:
			p3 := at(s.Args[2])
			cur = cubicQuads(cur, last, at(s.Args[0]), at(s.Args[1]), p3, tol, 0)
			last = p3
		}
	}
	flush()
	return contours
}

// cubicQuads appends to cur the quadratics (control, end) of the cubic
// p0 p1 p2 p3: one whose control is where the cubic's would meet, if it
// is within tol of the cubic, else those of its two halves.
func cubicQuads(cur []gpt, p0, p1, p2, p3 gpt, tol float64, depth int) []gpt {
	// the distance of a cubic from its quadratic is at most
	// √3/36 · |p3 − 3p2 + 3p1 − p0|
	dx, dy := p3.x-3*p2.x+3*p1.x-p0.x, p3.y-3*p2.y+3*p1.y-p0.y
	if depth >= 8 || math.Sqrt(3)/36*math.Hypot(dx, dy) <= tol {
		c := gpt{(3*(p1.x+p2.x) - p0.x - p3.x) / 4, (3*(p1.y+p2.y) - p0.y - p3.y) / 4, false}
		return append(cur, c, gpt{p3.x, p3.y, true})
	}
	mid := func(a, b gpt) gpt { return gpt{(a.x + b.x) / 2, (a.y + b.y) / 2, true} }
	p01, p12, p23 := mid(p0, p1), mid(p1, p2), mid(p2, p3)
	p012, p123 := mid(p01, p12), mid(p12, p23)
	m := mid(p012, p123)
	cur = cubicQuads(cur, p0, p01, p012, m, tol, depth+1)
	return cubicQuads(cur, m, p123, p23, p3, tol, depth+1)
}

// glyphBox is a glyph's bounds and size in points and contours.
type glyphBox struct {
	xMin, yMin, xMax, yMax int16
	points, contours       uint16
}

// simpleGlyph is contours as a TrueType simple glyph (no instructions),
// each point rounded to a unit; nil if there are none.
func simpleGlyph(contours [][]gpt) ([]byte, glyphBox) {
	if len(contours) == 0 {
		return nil, glyphBox{}
	}
	var box glyphBox
	first := true
	var ends []uint16
	var flags, xs, ys []byte
	px, py := 0, 0
	count := 0
	for _, c := range contours {
		for _, p := range c {
			x, y := int(math.Round(p.x)), int(math.Round(p.y))
			x, y = max(-32768, min(32767, x)), max(-32768, min(32767, y))
			if first {
				box.xMin, box.xMax, box.yMin, box.yMax = int16(x), int16(x), int16(y), int16(y)
				first = false
			}
			box.xMin, box.xMax = min(box.xMin, int16(x)), max(box.xMax, int16(x))
			box.yMin, box.yMax = min(box.yMin, int16(y)), max(box.yMax, int16(y))
			var fl byte
			if p.on {
				fl = 1
			}
			flags = append(flags, fl)
			xs = binary.BigEndian.AppendUint16(xs, uint16(int16(x-px)))
			ys = binary.BigEndian.AppendUint16(ys, uint16(int16(y-py)))
			px, py = x, y
			count++
		}
		ends = append(ends, uint16(count-1))
	}
	box.points, box.contours = uint16(count), uint16(len(contours))
	out := binary.BigEndian.AppendUint16(nil, uint16(len(contours)))
	for _, v := range []int16{box.xMin, box.yMin, box.xMax, box.yMax} {
		out = binary.BigEndian.AppendUint16(out, uint16(v))
	}
	for _, e := range ends {
		out = binary.BigEndian.AppendUint16(out, e)
	}
	out = binary.BigEndian.AppendUint16(out, 0) // no instructions
	out = append(out, flags...)
	out = append(out, xs...)
	out = append(out, ys...)
	return out, box
}

// outlineGlyph is a glyph to build: its outline (font units, y up) and
// advance.
type outlineGlyph struct {
	segs []ot.Segment
	adv  float64
}

// builtGlyphs are glyphs' TrueType tables: glyf, loca (long offsets),
// hmtx (a metric each), and what head, hhea and maxp say of them.
type builtGlyphs struct {
	glyf, loca, hmtx          []byte
	box                       glyphBox // all glyphs' bounds; points and contours the most of one
	advMax                    uint16
	minLSB, minRSB, maxExtent int16
	n                         int
}

// buildGlyphs makes glyphs' tables, their cubics within tol units.
func buildGlyphs(glyphs []outlineGlyph, tol float64) builtGlyphs {
	be := binary.BigEndian
	var b builtGlyphs
	b.n = len(glyphs)
	b.loca = make([]byte, 0, 4*(len(glyphs)+1))
	b.hmtx = make([]byte, 0, 4*len(glyphs))
	first := true
	for _, g := range glyphs {
		b.loca = be.AppendUint32(b.loca, uint32(len(b.glyf)))
		data, box := simpleGlyph(quadratics(g.segs, tol))
		adv := uint16(max(0, min(65535, math.Round(g.adv))))
		b.advMax = max(b.advMax, adv)
		lsb := int16(0)
		if data != nil {
			b.glyf = append(b.glyf, data...)
			for len(b.glyf)%4 != 0 {
				b.glyf = append(b.glyf, 0)
			}
			lsb = box.xMin
			rsb := int16(int(adv) - int(box.xMax))
			if first {
				b.box = box
				b.minLSB, b.minRSB, b.maxExtent = lsb, rsb, box.xMax
				first = false
			}
			b.box.xMin, b.box.yMin = min(b.box.xMin, box.xMin), min(b.box.yMin, box.yMin)
			b.box.xMax, b.box.yMax = max(b.box.xMax, box.xMax), max(b.box.yMax, box.yMax)
			b.box.points, b.box.contours = max(b.box.points, box.points), max(b.box.contours, box.contours)
			b.minLSB, b.minRSB, b.maxExtent = min(b.minLSB, lsb), min(b.minRSB, rsb), max(b.maxExtent, box.xMax)
		}
		b.hmtx = be.AppendUint16(b.hmtx, adv)
		b.hmtx = be.AppendUint16(b.hmtx, uint16(lsb))
	}
	b.loca = be.AppendUint32(b.loca, uint32(len(b.glyf)))
	return b
}

// maxp is a version 1.0 maxp table for the glyphs (no instructions).
func (b builtGlyphs) maxp() []byte {
	be := binary.BigEndian
	t := make([]byte, 32)
	be.PutUint32(t, 0x00010000)
	be.PutUint16(t[4:], uint16(b.n))
	be.PutUint16(t[6:], b.box.points)
	be.PutUint16(t[8:], b.box.contours)
	be.PutUint16(t[14:], 2) // maxZones
	return t
}

// head is a head table (base's, else made: upem given) with the glyphs'
// bounds, long loca offsets and a style's bits (macStyle).
func (b builtGlyphs) head(base []byte, upem int, bold, italic bool) []byte {
	be := binary.BigEndian
	t := make([]byte, 54)
	if len(base) >= 54 {
		copy(t, base)
	} else {
		be.PutUint32(t, 0x00010000)
		be.PutUint32(t[12:], 0x5F0F3CF5) // magicNumber
		be.PutUint16(t[16:], 0x000B)     // flags: baseline and left sidebearing at 0, integer ppem
		be.PutUint16(t[18:], uint16(upem))
		be.PutUint16(t[46:], 8) // lowestRecPPEM
		be.PutUint16(t[48:], 2) // fontDirectionHint
	}
	be.PutUint16(t[36:], uint16(b.box.xMin))
	be.PutUint16(t[38:], uint16(b.box.yMin))
	be.PutUint16(t[40:], uint16(b.box.xMax))
	be.PutUint16(t[42:], uint16(b.box.yMax))
	var mac uint16
	if bold {
		mac |= 1
	}
	if italic {
		mac |= 2
	}
	be.PutUint16(t[44:], mac)
	be.PutUint16(t[50:], 1) // long loca offsets
	be.PutUint16(t[52:], 0) // glyphDataFormat
	return t
}

// hhea is an hhea table (base's, else made) with the glyphs' metrics, a
// metric each, and the line's ascent, descent and gap.
func (b builtGlyphs) hhea(base []byte, ascent, descent, gap int) []byte {
	be := binary.BigEndian
	t := make([]byte, 36)
	if len(base) >= 36 {
		copy(t, base)
	} else {
		be.PutUint32(t, 0x00010000)
		be.PutUint16(t[18:], 1) // caretSlopeRise
	}
	be.PutUint16(t[4:], uint16(int16(ascent)))
	be.PutUint16(t[6:], uint16(int16(descent)))
	be.PutUint16(t[8:], uint16(int16(gap)))
	be.PutUint16(t[10:], b.advMax)
	be.PutUint16(t[12:], uint16(b.minLSB))
	be.PutUint16(t[14:], uint16(b.minRSB))
	be.PutUint16(t[16:], uint16(b.maxExtent))
	be.PutUint16(t[32:], 0) // metricDataFormat
	be.PutUint16(t[34:], uint16(b.n))
	return t
}

// nameTable is a name table of names (by ID), in Windows's Unicode
// encoding, US English.
func nameTable(names map[int]string) []byte {
	be := binary.BigEndian
	ids := make([]int, 0, len(names))
	for id := range names {
		if names[id] != "" {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	var store []byte
	t := make([]byte, 6, 6+12*len(ids))
	be.PutUint16(t[2:], uint16(len(ids)))
	be.PutUint16(t[4:], uint16(6+12*len(ids)))
	for _, id := range ids {
		var s []byte
		for _, u := range utf16.Encode([]rune(names[id])) {
			s = be.AppendUint16(s, u)
		}
		rec := make([]byte, 12)
		be.PutUint16(rec, 3)
		be.PutUint16(rec[2:], 1)
		be.PutUint16(rec[4:], 0x409)
		be.PutUint16(rec[6:], uint16(id))
		be.PutUint16(rec[8:], uint16(len(s)))
		be.PutUint16(rec[10:], uint16(len(store)))
		t = append(t, rec...)
		store = append(store, s...)
	}
	return append(t, store...)
}

// postTable is a version 3 post table (no glyph names): an italic
// angle, the underline's place and thickness, fixed pitch or not.
func postTable(italicAngle float64, underlinePos, underlineThick int, fixedPitch bool) []byte {
	be := binary.BigEndian
	t := make([]byte, 32)
	be.PutUint32(t, 0x00030000)
	be.PutUint32(t[4:], uint32(int32(math.Round(italicAngle*65536))))
	be.PutUint16(t[8:], uint16(int16(underlinePos)))
	be.PutUint16(t[10:], uint16(int16(underlineThick)))
	if fixedPitch {
		be.PutUint32(t[12:], 1)
	}
	return t
}

// psName is a PostScript name: no spaces, of the characters it allows.
func psName(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if r > 32 && r < 127 && !strings.ContainsRune("[](){}<>/%", r) {
			out = append(out, r)
		}
	}
	if len(out) > 63 {
		out = out[:63]
	}
	return string(out)
}
