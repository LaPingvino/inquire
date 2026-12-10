// SPDX-License-Identifier: MIT

package metafile

import (
	"image"
	"image/color"
	"math"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

// StarView metafiles (SVM, "VCLMTF"): LibreOffice's own, the pictures
// of ODF documents' charts and formulas (ObjectReplacements) and the
// previews of its pictures. Each action carries its type, version and
// length, so an action not known is stepped over. The layout of the
// actions follows LibreOffice's SVM reader (vcl's SvmReader and
// TypeSerializer), read for the layout only.

// svm action types.
const (
	svmPixel            = 100
	svmPoint            = 101
	svmLine             = 102
	svmRect             = 103
	svmRoundRect        = 104
	svmEllipse          = 105
	svmArc              = 106
	svmPie              = 107
	svmChord            = 108
	svmPolyLine         = 109
	svmPolygon          = 110
	svmPolyPolygon      = 111
	svmText             = 112
	svmTextArray        = 113
	svmStretchText      = 114
	svmTextRect         = 115
	svmBmp              = 116
	svmBmpScale         = 117
	svmBmpScalePart     = 118
	svmBmpEx            = 119
	svmBmpExScale       = 120
	svmBmpExScalePart   = 121
	svmMask             = 122
	svmMaskScale        = 123
	svmMaskScalePart    = 124
	svmGradient         = 125
	svmHatch            = 126
	svmClipRegion       = 128
	svmISectRectClip    = 129
	svmISectRegionClip  = 130
	svmMoveClipRegion   = 131
	svmLineColor        = 132
	svmFillColor        = 133
	svmTextColor        = 134
	svmTextFillColor    = 135
	svmTextAlign        = 136
	svmMapMode          = 137
	svmFontAction       = 138
	svmPush             = 139
	svmPop              = 140
	svmRasterOp         = 141
	svmTransparent      = 142
	svmEPS              = 143
	svmTextLineColor    = 145
	svmTextLine         = 146
	svmFloatTransparent = 147
	svmGradientEx       = 148
	svmLayoutMode       = 149
	svmTextLanguage     = 150
	svmOverlineColor    = 151
	svmComment          = 512
)

// push flags: what a Push saves.
const (
	pushLineColor = 1 << iota
	pushFillColor
	pushFont
	pushTextColor
	pushMapMode
	pushClip
	pushRasterOp
	pushTextFillColor
	pushTextAlign
)

// svmMap is a map mode: x in points is (x + Origin) × Scale × unit.
type svmMap struct {
	unit     float64 // points a unit
	ox, oy   float64
	sx, sy   float64
	relative bool
}

// svmUnits are the map units' sizes in points.
var svmUnits = []float64{72 / 2540.0, 72 / 254.0, 72 / 25.4, 72 / 2.54, 72 / 1000.0, 72 / 100.0, 72 / 10.0, 72,
	1, 1 / 20.0, 0.75, 0.75, 0.75}

// svmState is what the actions set.
type svmState struct {
	mm         svmMap
	line, fill color.RGBA
	lineOn     bool
	fillOn     bool
	text       color.RGBA
	textFill   color.RGBA
	textFillOn bool
	align      int // 0 top, 1 baseline, 2 bottom
	font       svmFont
	clip       *clip
	rop        int
	flags      int // what a Push saved (in the stack)
}

type svmFont struct {
	spec      fontSpec
	h, w      float64 // in logical units
	angle     float64 // radians
	underline bool
	strike    bool
	charset   uint16
}

// svmPlayer plays SVM actions into a picture.
type svmPlayer struct {
	pic   *Picture
	st    svmState
	stack []svmState
	depth int
}

func decodeSVM(data []byte) (*Picture, error) {
	pic := &Picture{Kind: SVM}
	p := &svmPlayer{pic: pic}
	w, h, ok := p.play(data)
	if !ok {
		return nil, ErrFormat
	}
	pic.W, pic.H = w, h
	return pic, nil
}

// play plays a metafile; its size in points.
func (p *svmPlayer) play(data []byte) (w, h float64, ok bool) {
	r := &reader{b: data}
	if string(r.take(6)) != "VCLMTF" {
		return 0, 0, false
	}
	r.u16()
	hlen := int(r.u32())
	start := r.off
	r.u32() // compression
	mm := readSVMMap(r)
	pw, ph := float64(r.i32()), float64(r.i32())
	n := r.u32()
	if r.bad || mm.unit == 0 {
		return 0, 0, false
	}
	r.off = start + hlen
	saved, savedStack := p.st, p.stack
	p.st = svmState{mm: mm, line: rgb(0, 0, 0), lineOn: true, fill: rgb(255, 255, 255), fillOn: true,
		text: rgb(0, 0, 0), font: svmFont{spec: fontSpec{Family: "Liberation Sans", Weight: 400}, h: 12 / mm.unit}}
	p.stack = nil
	for i := uint32(0); i < n && r.left() >= 8; i++ {
		typ := int(r.u16())
		r.u16()
		l := int(r.u32())
		body := r.take(l)
		if body == nil {
			break
		}
		p.action(typ, &reader{b: body})
	}
	w, h = pw*mm.unit*math.Abs(mm.sx), ph*mm.unit*math.Abs(mm.sy)
	p.st, p.stack = saved, savedStack
	return w, h, true
}

// readSVMMap reads a MapMode.
func readSVMMap(r *reader) svmMap {
	r.u16()
	l := int(r.u32())
	start := r.off
	unit := int(r.u16())
	ox, oy := float64(r.i32()), float64(r.i32())
	frac := func() float64 {
		n, d := float64(r.i32()), float64(r.i32())
		if d == 0 {
			return 1
		}
		return n / d
	}
	sx, sy := frac(), frac()
	r.off = start + l
	m := svmMap{ox: ox, oy: oy, sx: sx, sy: sy}
	switch {
	case unit < len(svmUnits):
		m.unit = svmUnits[unit]
	case unit == 13:
		m.unit, m.relative = 1, true
	default:
		m.unit = svmUnits[0]
	}
	return m
}

// pt maps a logical point.
func (m svmMap) pt(x, y float64) pt {
	return pt{(x + m.ox) * m.sx * m.unit, (y + m.oy) * m.sy * m.unit}
}

// len maps a logical length (x's scale).
func (m svmMap) len(v float64) float64 {
	a, b := m.pt(0, 0), m.pt(v, 0)
	return a.dist(b)
}

func (m svmMap) lenY(v float64) float64 {
	a, b := m.pt(0, 0), m.pt(0, v)
	return a.dist(b)
}

func (p *svmPlayer) tf() transform { return func(a pt) pt { return p.st.mm.pt(a.X, a.Y) } }

// svmHandlers play the actions by type.
var svmHandlers map[int]func(p *svmPlayer, r *reader)

func init() {
	svmHandlers = map[int]func(p *svmPlayer, r *reader){
		svmLineColor: func(p *svmPlayer, r *reader) { p.st.line, p.st.lineOn = readSVMColor(r), r.u8() != 0 },
		svmFillColor: func(p *svmPlayer, r *reader) { p.st.fill, p.st.fillOn = readSVMColor(r), r.u8() != 0 },
		svmTextColor: func(p *svmPlayer, r *reader) { p.st.text = readSVMColor(r) },
		svmTextFillColor: func(p *svmPlayer, r *reader) {
			p.st.textFill, p.st.textFillOn = readSVMColor(r), r.u8() != 0
		},
		svmTextAlign:  func(p *svmPlayer, r *reader) { p.st.align = int(r.u16()) },
		svmMapMode:    (*svmPlayer).mapMode,
		svmFontAction: (*svmPlayer).fontAction,
		svmPush: func(p *svmPlayer, r *reader) {
			s := p.st
			s.flags = int(r.u16())
			if len(p.stack) < 1024 {
				p.stack = append(p.stack, s)
			}
		},
		svmPop:       (*svmPlayer).pop,
		svmRasterOp:  func(p *svmPlayer, r *reader) { p.st.rop = int(r.u16()) },
		svmPixel:     (*svmPlayer).pixel,
		svmPoint:     (*svmPlayer).pixel,
		svmLine:      (*svmPlayer).line,
		svmRect:      func(p *svmPlayer, r *reader) { p.shape(transformed(rectPath(readSVMRect(r)), p.tf())) },
		svmRoundRect: (*svmPlayer).roundRect,
		svmEllipse:   func(p *svmPlayer, r *reader) { a, b := readSVMRect(r); p.shape(ellipsePath(p.tf(), a, b)) },
		svmArc:       func(p *svmPlayer, r *reader) { p.arc(r, arcOpen) },
		svmPie:       func(p *svmPlayer, r *reader) { p.arc(r, arcPie) },
		svmChord:     func(p *svmPlayer, r *reader) { p.arc(r, arcChord) },
		svmPolyLine:  (*svmPlayer).polyLine,
		svmPolygon:   (*svmPlayer).polygon,
		svmPolyPolygon: func(p *svmPlayer, r *reader) {
			p.shape(transformed(readSVMPolyPolygon(r, true), p.tf()))
		},
		svmText:           (*svmPlayer).textAction,
		svmTextArray:      (*svmPlayer).textArray,
		svmStretchText:    (*svmPlayer).stretchText,
		svmTextRect:       (*svmPlayer).textRect,
		svmBmp:            func(p *svmPlayer, r *reader) { p.bitmap(r, false, 0) },
		svmBmpScale:       func(p *svmPlayer, r *reader) { p.bitmap(r, false, 1) },
		svmBmpScalePart:   func(p *svmPlayer, r *reader) { p.bitmap(r, false, 2) },
		svmBmpEx:          func(p *svmPlayer, r *reader) { p.bitmap(r, true, 0) },
		svmBmpExScale:     func(p *svmPlayer, r *reader) { p.bitmap(r, true, 1) },
		svmBmpExScalePart: func(p *svmPlayer, r *reader) { p.bitmap(r, true, 2) },
		svmMask:           func(p *svmPlayer, r *reader) { p.mask(r, 0) },
		svmMaskScale:      func(p *svmPlayer, r *reader) { p.mask(r, 1) },
		svmMaskScalePart:  func(p *svmPlayer, r *reader) { p.mask(r, 2) },
		svmGradient: func(p *svmPlayer, r *reader) {
			a, b := readSVMRect(r)
			p.gradient(rectPath(a, b), r)
		},
		svmGradientEx: func(p *svmPlayer, r *reader) {
			pp := readSVMPolyPolygon(r, true)
			p.gradient(pp, r)
		},
		svmHatch:            (*svmPlayer).hatch,
		svmClipRegion:       (*svmPlayer).clipRegion,
		svmISectRectClip:    func(p *svmPlayer, r *reader) { a, b := readSVMRect(r); p.intersect(rectPath(a, b), false) },
		svmISectRegionClip:  func(p *svmPlayer, r *reader) { p.intersectRegion(r) },
		svmTransparent:      (*svmPlayer).transparent,
		svmFloatTransparent: (*svmPlayer).floatTransparent,
		svmEPS:              (*svmPlayer).eps,
		svmTextLine:         (*svmPlayer).textLine,
		svmComment:          func(*svmPlayer, *reader) {},
		svmTextLineColor:    func(*svmPlayer, *reader) {},
		svmOverlineColor:    func(*svmPlayer, *reader) {},
		svmLayoutMode:       func(*svmPlayer, *reader) {},
		svmTextLanguage:     func(*svmPlayer, *reader) {},
	}
}

func (p *svmPlayer) action(typ int, r *reader) {
	h := svmHandlers[typ]
	if h == nil {
		p.pic.skip(typ)
		return
	}
	h(p, r)
}

// readSVMColor reads a colour as actions keep it: 0xTTRRGGBB, TT the
// transparency.
func readSVMColor(r *reader) color.RGBA {
	v := r.u32()
	return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255 - uint8(v>>24)}
}

// svmNamedColors are the colours an old-style colour names.
var svmNamedColors = []color.RGBA{rgb(0, 0, 0), rgb(0, 0, 0x80), rgb(0, 0x80, 0), rgb(0, 0x80, 0x80),
	rgb(0x80, 0, 0), rgb(0x80, 0, 0x80), rgb(0x80, 0x80, 0), rgb(0x80, 0x80, 0x80), rgb(0xC0, 0xC0, 0xC0),
	rgb(0, 0, 0xFF), rgb(0, 0xFF, 0), rgb(0, 0xFF, 0xFF), rgb(0xFF, 0, 0), rgb(0xFF, 0, 0xFF), rgb(0xFF, 0xFF, 0),
	rgb(0xFF, 0xFF, 0xFF)}

// readSVMOldColor reads a colour as gradients and hatches keep it: a
// name, or (user) three 16-bit channels.
func readSVMOldColor(r *reader) color.RGBA {
	name := r.u16()
	if name&0x8000 != 0 {
		return rgb(uint8(r.u16()>>8), uint8(r.u16()>>8), uint8(r.u16()>>8))
	}
	if int(name) < len(svmNamedColors) {
		return svmNamedColors[name]
	}
	return rgb(0, 0, 0)
}

func readSVMPoint(r *reader) pt { return pt{float64(r.i32()), float64(r.i32())} }

// readSVMRect reads a rectangle's corners (its right and bottom
// inclusive, as VCL's; an empty one: zero size).
func readSVMRect(r *reader) (pt, pt) {
	l, t, rr, b := float64(r.i32()), float64(r.i32()), float64(r.i32()), float64(r.i32())
	if rr == -32767 { // RECT_EMPTY
		rr = l - 1
	}
	if b == -32767 {
		b = t - 1
	}
	return pt{l, t}, pt{rr + 1, b + 1}
}

// readSVMPolygonPoints reads a polygon's points.
func readSVMPolygonPoints(r *reader) []pt {
	n := r.count(uint32(r.u16()), 8)
	pts := make([]pt, n)
	for i := range pts {
		pts[i] = readSVMPoint(r)
	}
	return pts
}

// svmPolygonPath is a polygon whose points have flags (2: a control
// point of a cubic) as a path.
func svmPolygonPath(pts []pt, flags []byte, closed bool) path {
	if len(pts) == 0 {
		return nil
	}
	var p path
	p.moveTo(pts[0])
	for i := 1; i < len(pts); i++ {
		if flags != nil && i+2 < len(pts)+1 && i < len(flags) && flags[i] == 2 && i+2 < len(pts) && flags[i+1] == 2 {
			p.cubicTo(pts[i], pts[i+1], pts[i+2])
			i += 2
			continue
		}
		p.lineTo(pts[i])
	}
	if closed {
		p.close()
	}
	return p
}

// readSVMFlagged reads a polygon with its flags (tools::Polygon::Read).
func readSVMFlagged(r *reader) ([]pt, []byte) {
	pts := readSVMPolygonPoints(r)
	var flags []byte
	if r.u8() != 0 {
		flags = r.take(len(pts))
	}
	return pts, flags
}

// readSVMPolyPolygon reads a PolyPolygon (and its curves after it, in
// an action of version 2 or more: complex polygons replacing simple
// ones).
func readSVMPolyPolygon(r *reader, curves bool) path {
	n := r.count(uint32(r.u16()), 2)
	polys := make([][]pt, n)
	flags := make([][]byte, n)
	for i := range polys {
		polys[i] = readSVMPolygonPoints(r)
	}
	if curves && r.left() >= 2 {
		m := r.count(uint32(r.u16()), 3)
		for range m {
			i := int(r.u16())
			pts, fl := readSVMFlagged(r)
			if i < n {
				polys[i], flags[i] = pts, fl
			}
		}
	}
	var out path
	for i, pl := range polys {
		out = append(out, svmPolygonPath(pl, flags[i], true)...)
	}
	return out
}

// lineInfo is a line's look: its style (0 none, 1 solid, 2 dashed), width
// and dashes (logical units), join and cap.
type lineInfo struct {
	style                int
	width                float64
	dashes, dots         int
	dashLen, dotLen, gap float64
	join, cap            int
}

func readSVMLineInfo(r *reader) lineInfo {
	ver := r.u16()
	l := int(r.u32())
	start := r.off
	li := lineInfo{style: int(r.u16()), width: float64(r.i32()), join: 1}
	if ver >= 2 {
		li.dashes, li.dashLen = int(r.u16()), float64(r.i32())
		li.dots, li.dotLen = int(r.u16()), float64(r.i32())
		li.gap = float64(r.i32())
	}
	if ver >= 3 {
		// LineJoin: none, middle, bevel, miter, round
		switch r.u16() {
		case 2:
			li.join = 2
		case 3:
			li.join = 0
		default:
			li.join = 1
		}
	}
	if ver >= 4 {
		li.cap = int(r.u16()) // butt, round, square
	}
	r.off = start + l
	return li
}

// pen is the line colour with a line's look.
func (p *svmPlayer) pen(li *lineInfo) (pen, bool) {
	if !p.st.lineOn || p.st.line.A == 0 {
		return pen{}, false
	}
	pn := pen{Color: p.st.line, Join: 1}
	if li != nil {
		if li.style == 0 {
			return pen{}, false
		}
		pn.Width = p.st.mm.len(li.width)
		pn.Join, pn.Cap = li.join, li.cap
		if li.style == 2 {
			for range min(li.dashes, 16) {
				pn.Dashes = append(pn.Dashes, p.st.mm.len(li.dashLen), p.st.mm.len(li.gap))
			}
			for range min(li.dots, 16) {
				pn.Dashes = append(pn.Dashes, p.st.mm.len(li.dotLen), p.st.mm.len(li.gap))
			}
			if !positive(pn.Dashes) {
				pn.Dashes = nil
			}
		}
	}
	return pn, true
}

// positive: the dashes have length.
func positive(d []float64) bool {
	s := 0.0
	for _, v := range d {
		if v < 0 {
			return false
		}
		s += v
	}
	return s > 0
}

// shape fills and strokes a closed path in the fill and line colours.
func (p *svmPlayer) shape(pp path) {
	if p.st.fillOn && p.st.fill.A > 0 {
		p.pic.add(op{Kind: opFill, Path: pp, EvenOdd: true, Fill: p.st.fill, Clip: p.st.clip})
	}
	if pn, ok := p.pen(nil); ok {
		p.pic.add(op{Kind: opStroke, Path: pp, Pen: pn, Clip: p.st.clip})
	}
}

func (p *svmPlayer) stroke(pp path, li *lineInfo) {
	if pn, ok := p.pen(li); ok {
		p.pic.add(op{Kind: opStroke, Path: pp, Pen: pn, Clip: p.st.clip})
	}
}

// pixel draws a Pixel (in its colour) or a Point (in the line colour)
// as a dot a logical unit wide, at least a quarter point.
func (p *svmPlayer) pixel(r *reader) {
	at := readSVMPoint(r)
	c := p.st.line
	if r.left() >= 4 {
		c = readSVMColor(r)
	} else if !p.st.lineOn {
		return
	}
	o := p.st.mm.pt(at.X, at.Y)
	d := math.Max(p.st.mm.len(1), 0.25)
	p.pic.add(op{Kind: opFill, Path: rectPath(o, o.add(pt{d, d})), Fill: c, Clip: p.st.clip})
}

func (p *svmPlayer) line(r *reader) {
	a, b := readSVMPoint(r), readSVMPoint(r)
	var li *lineInfo
	if r.left() > 0 {
		l := readSVMLineInfo(r)
		li = &l
	}
	p.stroke(transformed(poly([]pt{a, b}, false), p.tf()), li)
}

func (p *svmPlayer) roundRect(r *reader) {
	a, b := readSVMRect(r)
	rw, rh := float64(r.u32()), float64(r.u32())
	p.shape(roundRectPath(p.tf(), a, b, rw*2, rh*2))
}

func (p *svmPlayer) arc(r *reader, kind int) {
	a, b := readSVMRect(r)
	s, e := readSVMPoint(r), readSVMPoint(r)
	pp := arcPath(p.tf(), a, b, s, e, kind, true)
	if kind == arcOpen {
		p.stroke(pp, nil)
		return
	}
	p.shape(pp)
}

func (p *svmPlayer) polyLine(r *reader) {
	pts := readSVMPolygonPoints(r)
	var flags []byte
	var li *lineInfo
	if r.left() > 0 {
		l := readSVMLineInfo(r)
		li = &l
	}
	if r.left() > 0 && r.u8() != 0 {
		pts, flags = readSVMFlagged(r)
	}
	p.stroke(transformed(svmPolygonPath(pts, flags, false), p.tf()), li)
}

func (p *svmPlayer) polygon(r *reader) {
	pts := readSVMPolygonPoints(r)
	var flags []byte
	if r.left() > 0 && r.u8() != 0 {
		pts, flags = readSVMFlagged(r)
	}
	p.shape(transformed(svmPolygonPath(pts, flags, true), p.tf()))
}

func (p *svmPlayer) mapMode(r *reader) {
	m := readSVMMap(r)
	if m.relative {
		cur := p.st.mm
		cur.ox = cur.ox + m.ox/cur.sx*m.unit
		cur.oy = cur.oy + m.oy/cur.sy*m.unit
		cur.sx *= m.sx
		cur.sy *= m.sy
		p.st.mm = cur
		return
	}
	p.st.mm = m
}

func (p *svmPlayer) pop(*reader) {
	n := len(p.stack)
	if n == 0 {
		return
	}
	s := p.stack[n-1]
	p.stack = p.stack[:n-1]
	f := s.flags
	if f&pushLineColor != 0 {
		p.st.line, p.st.lineOn = s.line, s.lineOn
	}
	if f&pushFillColor != 0 {
		p.st.fill, p.st.fillOn = s.fill, s.fillOn
	}
	if f&pushFont != 0 {
		p.st.font = s.font
	}
	if f&pushTextColor != 0 {
		p.st.text = s.text
	}
	if f&pushMapMode != 0 {
		p.st.mm = s.mm
	}
	if f&pushClip != 0 {
		p.st.clip = s.clip
	}
	if f&pushRasterOp != 0 {
		p.st.rop = s.rop
	}
	if f&pushTextFillColor != 0 {
		p.st.textFill, p.st.textFillOn = s.textFill, s.textFillOn
	}
	if f&pushTextAlign != 0 {
		p.st.align = s.align
	}
}

// readString reads a string of bytes in a charset (u16 length), or of
// UTF-16 (u32 length) for the Unicode charset.
func readSVMByteString(r *reader, charset uint16) string {
	if charset == 0xFFFF {
		return r.utf16s(r.count(r.u32(), 2))
	}
	b := r.take(int(r.u16()))
	return decodeCharset(b, charset)
}

// decodeCharset decodes bytes in a LibreOffice text encoding (UTF-8 if
// they are, else code page 1252).
func decodeCharset(b []byte, charset uint16) string {
	if charset == 76 || utf8.Valid(b) {
		return string(b)
	}
	s, err := charmap.Windows1252.NewDecoder().Bytes(b)
	if err != nil {
		return string(b)
	}
	return string(s)
}

func (p *svmPlayer) fontAction(r *reader) {
	r.u16()
	l := int(r.u32())
	start := r.off
	name := readSVMByteString(r, 0)
	readSVMByteString(r, 0) // style name
	w, h := float64(r.i32()), float64(r.i32())
	charset := r.u16()
	r.u16() // family
	r.u16() // pitch
	weight := int(r.u16())
	underline := r.u16()
	strike := r.u16()
	italic := r.u16()
	r.u16() // language
	r.u16() // width
	orient := float64(r.i16())
	r.off = start + l
	if strings.Contains(name, ";") {
		name = strings.TrimSpace(strings.Split(name, ";")[0])
	}
	f := svmFont{h: math.Abs(h), w: math.Abs(w), charset: charset, angle: orient / 10 * math.Pi / 180,
		underline: underline != 0 && underline != 4, strike: strike != 0 && strike != 4}
	// weights: thin 1 … normal 5 … bold 8 … black 10
	f.spec = fontSpec{Family: name, Weight: []int{400, 100, 200, 300, 350, 400, 500, 600, 700, 800, 900}[min(int(weight), 10)],
		Italic: italic != 0}
	p.st.font = f
}

// svmCharset is the charset byte strings are in.
func (p *svmPlayer) svmCharset() uint16 { return p.st.font.charset }

// text places a string at a logical point by the text align.
func (p *svmPlayer) text(at pt, s string, adv []float64, width float64) {
	f := p.st.font
	s, adv = cleanText(s, adv, f.spec.Family)
	if s == "" {
		return
	}
	size := p.st.mm.lenY(f.h)
	if size <= 0 {
		return
	}
	o := p.st.mm.pt(at.X, at.Y)
	sn, cs := math.Sincos(f.angle)
	up := pt{-sn, -cs}
	switch p.st.align {
	case 0: // top: the baseline an ascent lower
		o = o.sub(up.mul(size * 0.905))
	case 2:
		o = o.add(up.mul(size * 0.212))
	}
	t := &textRun{Origin: o, Angle: f.angle, Size: size, Text: s, Font: f.spec, Color: p.st.text,
		Advances: adv, Width: width, Underline: f.underline, Strike: f.strike}
	if f.w > 0 && width == 0 && adv == nil {
		// a width given to the font: its characters narrowed or widened
		nat := textWidth(f.spec, s, size)
		if nat > 0 {
			t.Width = nat * f.w / (f.h * 0.5)
		}
	}
	p.pic.add(op{Kind: opText, Text: t, Clip: p.st.clip})
}

// readSVMText reads a text action's string: the byte string, its index
// and length, then (version 2) the same in UTF-16.
func (p *svmPlayer) readSVMText(r *reader, after func()) string {
	s := readSVMByteString(r, p.svmCharset())
	idx, n := int(r.u16()), int(r.u16())
	if after != nil {
		after()
	}
	if r.left() >= 2 {
		if u := r.utf16s(int(r.u16())); u != "" || !r.bad {
			s = u
		}
	}
	return substr(s, idx, n)
}

// substr is n characters (UTF-16 units, as VCL counts) of s from idx.
func substr(s string, idx, n int) string {
	u := []rune(s)
	if idx > len(u) {
		return ""
	}
	end := len(u)
	if n >= 0 && idx+n < end {
		end = idx + n
	}
	return string(u[idx:end])
}

func (p *svmPlayer) textAction(r *reader) {
	at := readSVMPoint(r)
	p.text(at, p.readSVMText(r, nil), nil, 0)
}

func (p *svmPlayer) textArray(r *reader) {
	at := readSVMPoint(r)
	var dx []int32
	s := p.readSVMText(r, func() {
		n := r.count(r.u32(), 4)
		dx = make([]int32, n)
		for i := range dx {
			dx[i] = r.i32()
		}
	})
	var adv []float64
	if len(dx) > 0 {
		prev := 0.0
		for _, d := range dx {
			adv = append(adv, p.st.mm.len(float64(d)-prev)*sign(float64(d)-prev))
			prev = float64(d)
		}
	}
	p.text(at, s, adv, 0)
}

func sign(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

func (p *svmPlayer) stretchText(r *reader) {
	at := readSVMPoint(r)
	s := readSVMByteString(r, p.svmCharset())
	w := float64(r.u32())
	idx, n := int(r.u16()), int(r.u16())
	if r.left() >= 2 {
		s = r.utf16s(int(r.u16()))
	}
	p.text(at, substr(s, idx, n), nil, p.st.mm.len(w))
}

func (p *svmPlayer) textRect(r *reader) {
	a, b := readSVMRect(r)
	s := readSVMByteString(r, p.svmCharset())
	style := r.u16()
	if r.left() >= 2 {
		s = r.utf16s(int(r.u16()))
	}
	saved := p.st.align
	p.st.align = 0
	lines := strings.Split(s, "\n")
	lh := p.st.font.h * 1.15
	for i, ln := range lines {
		x := a.X
		w := textWidth(p.st.font.spec, ln, p.st.mm.lenY(p.st.font.h)) / math.Max(p.st.mm.len(1), 1e-9)
		switch {
		case style&2 != 0:
			x = (a.X+b.X)/2 - w/2
		case style&4 != 0:
			x = b.X - w
		}
		p.text(pt{x, a.Y + float64(i)*lh}, ln, nil, 0)
	}
	p.st.align = saved
}

func (p *svmPlayer) textLine(r *reader) {
	at := readSVMPoint(r)
	w := float64(r.i32())
	strike := r.u32()
	under := r.u32()
	f := p.st.font
	pn := pen{Color: p.st.text, Width: p.st.mm.lenY(f.h) * 0.06}
	draw := func(dy float64) {
		pp := transformed(poly([]pt{{at.X, at.Y + dy}, {at.X + w, at.Y + dy}}, false), p.tf())
		p.pic.add(op{Kind: opStroke, Path: pp, Pen: pn, Clip: p.st.clip})
	}
	if under != 0 && under != 4 {
		draw(f.h * 0.12)
	}
	if strike != 0 && strike != 4 {
		draw(-f.h * 0.28)
	}
}

// cleanText leaves out control characters (and their advances) and maps
// a symbol font's characters to Unicode.
func cleanText(s string, adv []float64, family string) (string, []float64) {
	var b strings.Builder
	var out []float64
	i := 0
	for _, r := range s {
		a := 0.0
		if adv != nil && i < len(adv) {
			a = adv[i]
		}
		i++
		if r < 0x20 || r == 0x7F {
			if len(out) > 0 {
				out[len(out)-1] += a
			}
			continue
		}
		b.WriteRune(symbolRune(family, r))
		out = append(out, a)
	}
	if adv == nil {
		out = nil
	}
	return b.String(), out
}

// bitmap draws a Bmp/BmpEx action: at a point (its size at 96 dpi), in
// a size, or a part of it in a size (part 0, 1, 2).
func (p *svmPlayer) bitmap(r *reader, ex bool, part int) {
	img := readSVMBitmap(r, ex)
	if img == nil {
		return
	}
	at := readSVMPoint(r)
	b := img.Bounds()
	var size pt
	switch part {
	case 0:
		o := p.st.mm.pt(at.X, at.Y)
		p.pic.add(op{Kind: opImage, Clip: p.st.clip, Image: &imageOp{Img: img, At: o,
			X: pt{float64(b.Dx()) * 0.75, 0}, Y: pt{0, float64(b.Dy()) * 0.75}}})
		return
	default:
		size = readSVMPoint(r)
	}
	if part == 2 {
		so, ss := readSVMPoint(r), readSVMPoint(r)
		img = subImage(img, image.Rect(int(so.X), int(so.Y), int(so.X+ss.X), int(so.Y+ss.Y)))
		if img == nil {
			return
		}
	}
	p.placeImage(img, at, size)
}

// placeImage draws img in the logical rectangle at, size.
func (p *svmPlayer) placeImage(img image.Image, at, size pt) {
	o := p.st.mm.pt(at.X, at.Y)
	x := p.st.mm.pt(at.X+size.X, at.Y).sub(o)
	y := p.st.mm.pt(at.X, at.Y+size.Y).sub(o)
	p.pic.add(op{Kind: opImage, Clip: p.st.clip, Image: &imageOp{Img: img, At: o, X: x, Y: y}})
}

// subImage is the part r of img (nil if none).
func subImage(img image.Image, r image.Rectangle) image.Image {
	b := img.Bounds()
	r = r.Add(b.Min).Intersect(b)
	if r.Empty() {
		return nil
	}
	if s, ok := img.(interface {
		SubImage(image.Rectangle) image.Image
	}); ok {
		return s.SubImage(r)
	}
	return nil
}

// readSVMBitmap reads a Bitmap (a BMP file) or a BitmapEx (a bitmap and
// its mask or alpha).
func readSVMBitmap(r *reader, ex bool) image.Image {
	start := r.off
	img := decodeBMPAt(r)
	if img == nil {
		r.off = start
		return nil
	}
	if !ex {
		return img
	}
	if r.left() < 9 || r.u32() != 0x25091962 || r.u32() != 0xACB20201 {
		return img
	}
	switch r.u8() {
	case 2: // a mask bitmap (white: transparent) or alpha (in newer files)
		m := decodeBMPAt(r)
		if m != nil {
			return applyMask(img, m)
		}
	case 1: // a transparent colour
		c := readSVMColor(r)
		return keyColor(img, c)
	}
	return img
}

// decodeBMPAt reads a BMP file at the reader, stepping over it.
func decodeBMPAt(r *reader) image.Image {
	b := r.b[r.off:]
	if len(b) >= 8 && string(b[:4]) == "\x89PNG" {
		img := decodeBMP(b)
		r.off = len(r.b) // a PNG's end is not known here
		return img
	}
	if len(b) < 14 || b[0] != 'B' || b[1] != 'M' {
		return nil
	}
	size := int(uint32(b[2]) | uint32(b[3])<<8 | uint32(b[4])<<16 | uint32(b[5])<<24)
	d, ok := readDIBInfo(b[14:])
	if !ok {
		return nil
	}
	if size < 14+d.headerLen || size > len(b) {
		// the file size is not always set: the pixels' size
		size = 14 + d.headerLen + d.imageSize
		if d.imageSize == 0 || d.compression == 0 {
			size = 14 + d.headerLen + d.stride()*d.h
		}
		if d.compression&0xFF000000 == 0x01000000 && len(b) >= 14+d.headerLen+4 {
			cb := b[14+d.headerLen:]
			size = 14 + d.headerLen + 12 + int(uint32(cb[0])|uint32(cb[1])<<8|uint32(cb[2])<<16|uint32(cb[3])<<24)
		}
		size = min(size, len(b))
	}
	img := decodeBMP(b[:size])
	r.off += size
	return img
}

// applyMask makes img transparent where the mask is white (a 1-bit
// mask) or by its darkness (an alpha bitmap: 0 opaque).
func applyMask(img, mask image.Image) image.Image {
	b := img.Bounds()
	mb := mask.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := range b.Dy() {
		for x := range b.Dx() {
			c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			if x < mb.Dx() && y < mb.Dy() {
				g := color.GrayModel.Convert(mask.At(mb.Min.X+x, mb.Min.Y+y)).(color.Gray)
				c.A = uint8(uint16(c.A) * uint16(255-g.Y) / 255)
			}
			out.SetNRGBA(x, y, c)
		}
	}
	return out
}

// keyColor makes img's pixels of colour c transparent.
func keyColor(img image.Image, c color.RGBA) image.Image {
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := range b.Dy() {
		for x := range b.Dx() {
			v := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			if v.R == c.R && v.G == c.G && v.B == c.B {
				v.A = 0
			}
			out.SetNRGBA(x, y, v)
		}
	}
	return out
}

// mask draws a Mask action: the bitmap's black pixels in a colour.
func (p *svmPlayer) mask(r *reader, part int) {
	m := decodeBMPAt(r)
	if m == nil {
		return
	}
	at := readSVMPoint(r)
	size := pt{float64(m.Bounds().Dx()) / 0.75 / p.st.mm.len(1), float64(m.Bounds().Dy()) / 0.75 / p.st.mm.len(1)}
	if part >= 1 {
		size = readSVMPoint(r)
	}
	if part == 2 {
		so, ss := readSVMPoint(r), readSVMPoint(r)
		if s := subImage(m, image.Rect(int(so.X), int(so.Y), int(so.X+ss.X), int(so.Y+ss.Y))); s != nil {
			m = s
		}
	}
	c := readSVMColor(r)
	b := m.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := range b.Dy() {
		for x := range b.Dx() {
			g := color.GrayModel.Convert(m.At(b.Min.X+x, b.Min.Y+y)).(color.Gray)
			if g.Y < 128 {
				out.SetNRGBA(x, y, color.NRGBA{c.R, c.G, c.B, 255})
			}
		}
	}
	p.placeImage(out, at, size)
}

// gradient fills a path (logical units) by a Gradient.
func (p *svmPlayer) gradient(pp path, r *reader) {
	r.u16()
	l := int(r.u32())
	start := r.off
	style := int(r.u16())
	from, to := readSVMOldColor(r), readSVMOldColor(r)
	angle := float64(r.u16()) / 10 * math.Pi / 180
	border := float64(r.u16()) / 100
	ofx, ofy := float64(r.u16())/100, float64(r.u16())/100
	ia, ib := float64(r.u16())/100, float64(r.u16())/100
	steps := int(r.u16())
	r.off = start + l
	if r.bad {
		return
	}
	dim := func(c color.RGBA, k float64) color.RGBA {
		return color.RGBA{uint8(float64(c.R) * k), uint8(float64(c.G) * k), uint8(float64(c.B) * k), c.A}
	}
	from, to = dim(from, ia), dim(to, ib)
	lo, hi, ok := pp.bounds()
	if !ok {
		return
	}
	g := svmGradientGeometry(style, lo, hi, angle, border, ofx, ofy)
	g.From, g.To, g.Steps = from, to, steps
	tf := p.tf()
	g.P0, g.P1 = tf(g.P0), tf(g.P1)
	if g.Kind == gradRadial {
		g.R, g.Ry = p.st.mm.len(g.R), g.Ry*p.st.mm.lenY(1)/math.Max(p.st.mm.len(1), 1e-12)
	}
	p.pic.add(op{Kind: opGradient, Path: transformed(pp, tf), Grad: &g, Clip: p.st.clip})
}

// svmGradientGeometry places a gradient of a style in the box lo–hi
// (logical units): linear and axial along the angle (0: top to
// bottom, counter-clockwise), radial (and elliptical, square,
// rectangular: as ellipses) about its centre at ofx, ofy of the box.
func svmGradientGeometry(style int, lo, hi pt, angle, border, ofx, ofy float64) gradientOp {
	c := lerp(lo, hi, 0.5)
	w, h := hi.X-lo.X, hi.Y-lo.Y
	sn, cs := math.Sincos(angle)
	d := pt{sn, cs}
	half := math.Abs(w/2*sn) + math.Abs(h/2*cs)
	switch style {
	case 0: // linear
		p0 := c.sub(d.mul(half))
		p1 := c.add(d.mul(half))
		return gradientOp{Kind: gradLinear, P0: lerp(p0, p1, border), P1: p1}
	case 1: // axial
		return gradientOp{Kind: gradAxial, P0: c, P1: c.add(d.mul(half * (1 - border)))}
	}
	cen := pt{lo.X + w*ofx, lo.Y + h*ofy}
	rad := math.Hypot(w, h) / 2
	ry := 1.0
	if style == 3 || style == 5 {
		rad = w / 2 * math.Sqrt2
		if w != 0 {
			ry = h / w
		}
	}
	return gradientOp{Kind: gradRadial, P0: cen, R: rad * (1 - border), Ry: ry}
}

// hatch draws a Hatch: lines across a polypolygon.
func (p *svmPlayer) hatch(r *reader) {
	pp := readSVMPolyPolygon(r, false)
	r.u16()
	l := int(r.u32())
	start := r.off
	style := int(r.u16())
	c := readSVMOldColor(r)
	dist := float64(r.i32())
	angle := float64(r.u16()) / 10 * math.Pi / 180
	r.off = start + l
	if r.bad {
		return
	}
	hatchLines(p.pic, transformed(pp, p.tf()), c, p.st.mm.len(dist), angle, style, p.st.clip)
}

// hatchLines draws hatch lines dist apart (points) across a path, at an
// angle (counter-clockwise from horizontal), style 0 single, 1 double
// (crossed), 2 triple.
func hatchLines(pic *Picture, pp path, c color.RGBA, dist, angle float64, style int, cl *clip) {
	lo, hi, ok := pp.bounds()
	if !ok {
		return
	}
	diag := lo.dist(hi)
	dist = math.Max(dist, diag/200)
	if dist <= 0 {
		return
	}
	in := cl.with(pp, true)
	cen := lerp(lo, hi, 0.5)
	n := 1 + min(style, 2)
	for k := range n {
		a := angle + float64(k)*math.Pi/4*float64(map[bool]int{true: 2, false: 1}[n == 2])
		sn, cs := math.Sincos(a)
		d, nrm := pt{cs, -sn}, pt{sn, cs}
		var lines path
		for t := -diag / 2; t <= diag/2; t += dist {
			o := cen.add(nrm.mul(t))
			lines.moveTo(o.sub(d.mul(diag / 2)))
			lines.lineTo(o.add(d.mul(diag / 2)))
		}
		pic.add(op{Kind: opStroke, Path: lines, Pen: pen{Color: c}, Clip: in})
	}
}

// clipRegion sets the clip to a Region (or none).
func (p *svmPlayer) clipRegion(r *reader) {
	reg, ok := p.readRegion(r)
	on := r.u8() != 0
	switch {
	case !on || !ok:
		p.st.clip = nil
	case reg == nil:
		p.st.clip = nil
	default:
		p.st.clip = (*clip)(nil).with(reg, false)
	}
}

func (p *svmPlayer) intersect(pp path, evenOdd bool) {
	p.st.clip = p.st.clip.with(transformed(pp, p.tf()), evenOdd)
}

func (p *svmPlayer) intersectRegion(r *reader) {
	reg, ok := p.readRegion(r)
	if ok && reg != nil {
		p.st.clip = p.st.clip.with(reg, false)
	}
}

// readRegion reads a Region as a path in points: nil and true for the
// null region (no clip), an empty path for the empty one.
func (p *svmPlayer) readRegion(r *reader) (path, bool) {
	ver := r.u16()
	l := int(r.u32())
	start := r.off
	end := start + l
	if end > len(r.b) || l < 4 {
		r.bad = true
		return nil, false
	}
	r.u16()
	typ := r.u16()
	defer func() { r.off = end }()
	switch typ {
	case 0:
		return nil, true
	case 1:
		return path{}, true
	}
	// bands: a header (top, bottom) then separations (left, right)
	var out path
	var top, bottom float64
	tf := p.tf()
	for r.off+2 <= end {
		kind := r.u16()
		if kind == 2 {
			break
		}
		a, b := float64(r.i32()), float64(r.i32())
		if kind == 0 {
			top, bottom = a, b
			continue
		}
		out = append(out, transformed(rectPath(pt{a, top}, pt{b + 1, bottom + 1}), tf)...)
	}
	if ver >= 2 && r.off < end && r.u8() != 0 {
		pp := readSVMPolyPolygon(&reader{b: r.b[r.off:end]}, true)
		return transformed(pp, tf), true
	}
	return out, true
}

// transparent fills a polypolygon in the fill and line colours at a
// transparency (percent).
func (p *svmPlayer) transparent(r *reader) {
	pp := transformed(readSVMPolyPolygon(r, false), p.tf())
	t := float64(r.u16())
	a := uint8(math.Max(0, math.Min(100, 100-t)) * 255 / 100)
	if p.st.fillOn {
		c := p.st.fill
		c.A = uint8(uint16(c.A) * uint16(a) / 255)
		p.pic.add(op{Kind: opFill, Path: pp, EvenOdd: true, Fill: c, Clip: p.st.clip})
	}
	if pn, ok := p.pen(nil); ok {
		pn.Color.A = uint8(uint16(pn.Color.A) * uint16(a) / 255)
		p.pic.add(op{Kind: opStroke, Path: pp, Pen: pn, Clip: p.st.clip})
	}
}

// floatTransparent plays a nested metafile in a rectangle, at the mean
// opacity of its transparency gradient.
func (p *svmPlayer) floatTransparent(r *reader) {
	start := r.off
	nested := r.b[start:]
	size, ok := svmSize(nested)
	if !ok {
		return
	}
	r.off = start + size
	at, sz := readSVMPoint(r), readSVMPoint(r)
	alpha := 1.0
	if r.left() > 6 {
		r.u16()
		l := int(r.u32())
		gs := r.off
		r.u16()
		a, b := readSVMOldColor(r), readSVMOldColor(r)
		r.off = gs + l
		// the gradient's lightness is the transparency
		alpha = 1 - (float64(a.R)+float64(b.R))/2/255
	}
	p.nested(nested[:size], at, sz, alpha)
}

// eps draws an EPS action by the metafile it carries as its picture.
func (p *svmPlayer) eps(r *reader) {
	r.u16()
	l := int(r.u32())
	gl := r.off
	r.off = gl + l
	at, sz := readSVMPoint(r), readSVMPoint(r)
	if r.off < len(r.b) {
		nested := r.b[r.off:]
		if s, ok := svmSize(nested); ok {
			p.nested(nested[:s], at, sz, 1)
		}
	}
}

// svmSize is the length of the metafile at the start of b.
func svmSize(b []byte) (int, bool) {
	r := &reader{b: b}
	if string(r.take(6)) != "VCLMTF" {
		return 0, false
	}
	r.u16()
	hlen := int(r.u32())
	start := r.off
	r.u32()
	readSVMMap(r)
	r.i32()
	r.i32()
	n := r.u32()
	r.off = start + hlen
	for i := uint32(0); i < n && r.left() >= 8; i++ {
		r.u16()
		r.u16()
		r.take(int(r.u32()))
	}
	return r.off, !r.bad
}

// nested plays a metafile into the logical rectangle at, size.
func (p *svmPlayer) nested(data []byte, at, size pt, alpha float64) {
	if p.depth > 8 {
		return
	}
	sub := &Picture{}
	q := &svmPlayer{pic: sub, depth: p.depth + 1}
	w, h, ok := q.play(data)
	if !ok || w <= 0 || h <= 0 {
		return
	}
	o := p.st.mm.pt(at.X, at.Y)
	ax := p.st.mm.pt(at.X+size.X, at.Y).sub(o).mul(1 / w)
	ay := p.st.mm.pt(at.X, at.Y+size.Y).sub(o).mul(1 / h)
	place := func(a pt) pt { return o.add(ax.mul(a.X)).add(ay.mul(a.Y)) }
	clips := map[*clip]*clip{}
	joined := map[*clip]*clip{}
	for _, o := range sub.ops {
		o = mapOp(o, place, math.Sqrt(math.Abs(ax.X*ay.Y-ax.Y*ay.X)), clips)
		if alpha < 1 {
			o = fade(o, alpha)
		}
		if p.st.clip != nil {
			j, ok := joined[o.Clip]
			if !ok {
				j = joinClips(p.st.clip, o.Clip)
				joined[o.Clip] = j
			}
			o.Clip = j
		}
		p.pic.add(o)
	}
}
