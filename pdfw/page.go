// SPDX-License-Identifier: MIT

package pdfw

import (
	"bytes"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Page is a page of a Document: its size in points and its content,
// drawn by its methods in order. Coordinates are from the page's top
// left corner, y down.
type Page struct {
	W, H float64

	doc   *Document
	index int
	obj   int
	// contentObj is the content stream's object (flushed, or numbered
	// by Write); flushed: it is written and dropped (FlushPage)
	contentObj int
	flushed    bool
	shadeObjs  []int // the shadings' objects, numbered by Write
	content    bytes.Buffer
	fonts      map[string]int // resource names used: font
	xobjs      map[string]bool
	gs         map[string]bool
	shades     []string // the shadings' dictionaries, named Sh1, Sh2, … on the page
	annots     []*Annot
	// tagged content: the structure elements of the page's marked
	// content, by MCID
	mcids  []*StructElem
	marked []bool // open marked content: whether each is a structure element's
	// the text state as set in the content (it outlasts BT … ET), and
	// those saved by Save
	ts    textState
	saved []textState
	// run is a text run not yet written (ShowGlyphs, ShowStd): the next
	// word on its baseline in its font joins it, any other operator
	// writes it out first (FlushText)
	run    *pendingText
	inText bool // writing run out: op does not flush it again
}

// textState is the text state parameters TextOptions set.
type textState struct {
	hscale, charSpacing, wordSpacing, rise float64
	render                                 int
	fontRes                                string  // the Tf last set, and its size: text
	fontSize                               float64 // state outlasts BT … ET
	leading                                float64 // the TL last set
}

// Index is the page's place in the document, from 0.
func (p *Page) Index() int { return p.index }

// Doc is the page's document.
func (p *Page) Doc() *Document { return p.doc }

// Flushed reports whether the page's content stream is written and
// dropped (Document.FlushPage): the page is finished.
func (p *Page) Flushed() bool { return p.flushed }

// check is the finished page's guard: drawing on a flushed page is a
// programming error, said at once rather than drawn into a buffer
// nothing writes.
func (p *Page) check() {
	if p.flushed {
		panic("pdfw: drawing on a flushed page")
	}
}

// op writes an operator: a pending text run first, so that it is drawn
// before it (a colour, a path, marked content, q and Q alike).
func (p *Page) op(format string, args ...any) {
	p.check()
	if !p.inText {
		p.FlushText()
	}
	fmt.Fprintf(&p.content, format, args...)
	p.content.WriteByte('\n')
}

// y is a top-down y as the PDF's, from the page's bottom.
func (p *Page) y(y float64) float64 { return p.H - y }

// Raw writes s into the page's content as it is.
func (p *Page) Raw(s string) {
	p.check()
	p.FlushText()
	p.content.WriteString(s)
	p.content.WriteByte('\n')
}

// Content is the page's content stream so far.
func (p *Page) Content() []byte {
	p.FlushText()
	return p.content.Bytes()
}

// Save and Restore push and pop the graphics state (q, Q).
func (p *Page) Save() {
	p.op("q")
	p.saved = append(p.saved, p.ts)
}

func (p *Page) Restore() {
	p.op("Q")
	if n := len(p.saved); n > 0 {
		p.ts = p.saved[n-1]
		p.saved = p.saved[:n-1]
	}
}

// SetFillRGB sets the fill colour (text is filled), 0–255 a channel.
func (p *Page) SetFillRGB(r, g, b uint8) { p.op("%s rg", rgb(r, g, b)) }

// SetStrokeRGB sets the stroke colour.
func (p *Page) SetStrokeRGB(r, g, b uint8) { p.op("%s RG", rgb(r, g, b)) }

// SetFillCMYK and SetStrokeCMYK set a device CMYK colour, 0–1 an ink.
func (p *Page) SetFillCMYK(c, m, y, k float64) { p.op("%s k", cmyk(c, m, y, k)) }
func (p *Page) SetStrokeCMYK(c, m, y, k float64) {
	p.op("%s K", cmyk(c, m, y, k))
}

func cmyk(c, m, y, k float64) string {
	return fmt.Sprintf("%.4g %.4g %.4g %.4g", c, m, y, k)
}

// AxialShading paints the clip (a path made the clip, within Save and
// Restore) with a linear gradient from (x0, y0) to (x1, y1) (top left
// origin, y down): stops at offsets (0–1, rising) of colours in space
// ("DeviceRGB": 3 channels each, 0–1; "DeviceCMYK": 4), extended past
// both ends.
func (p *Page) AxialShading(space string, x0, y0, x1, y1 float64, offsets []float64, colors [][]float64) {
	p.check()
	if len(offsets) < 2 || len(offsets) != len(colors) {
		return
	}
	arr := func(c []float64) string {
		s := make([]string, len(c))
		for i, v := range c {
			s[i] = num(v)
		}
		return "[" + strings.Join(s, " ") + "]"
	}
	fn := func(a, b []float64) string {
		return "<< /FunctionType 2 /Domain [0 1] /C0 " + arr(a) + " /C1 " + arr(b) + " /N 1 >>"
	}
	// the line runs from the first stop to the last (the function's 0 to 1)
	a, b := offsets[0], offsets[len(offsets)-1]
	if b <= a {
		b = a + 1e-6
	}
	f := fn(colors[0], colors[1])
	if len(colors) > 2 { // a stitching function: one piece between each two stops
		var fs, bounds, encode []string
		for i := 0; i+1 < len(colors); i++ {
			fs = append(fs, fn(colors[i], colors[i+1]))
			encode = append(encode, "0 1")
			if i > 0 {
				bounds = append(bounds, num((offsets[i]-a)/(b-a)))
			}
		}
		f = "<< /FunctionType 3 /Domain [0 1] /Functions [" + strings.Join(fs, " ") + "] /Bounds [" +
			strings.Join(bounds, " ") + "] /Encode [" + strings.Join(encode, " ") + "] >>"
	}
	sx, sy := x0+(x1-x0)*a, y0+(y1-y0)*a
	ex, ey := x0+(x1-x0)*b, y0+(y1-y0)*b
	p.shades = append(p.shades, fmt.Sprintf("<< /ShadingType 2 /ColorSpace /%s /Coords [%s %s %s %s] /Function %s /Extend [true true] >>",
		space, num(sx), num(p.y(sy)), num(ex), num(p.y(ey)), f))
	p.op("/Sh%d sh", len(p.shades))
}

// SetFillGray and SetStrokeGray set a grey, 0 black to 1 white.
func (p *Page) SetFillGray(g float64)   { p.op("%.3f g", g) }
func (p *Page) SetStrokeGray(g float64) { p.op("%.3f G", g) }

func rgb(r, g, b uint8) string {
	return fmt.Sprintf("%.3f %.3f %.3f", float64(r)/255, float64(g)/255, float64(b)/255)
}

// SetLineWidth sets the stroke's width.
func (p *Page) SetLineWidth(w float64) { p.op("%s w", pos(w)) }

// SetLineCap and SetLineJoin set how lines end and meet (0, 1, 2).
func (p *Page) SetLineCap(c int)  { p.op("%d J", c) }
func (p *Page) SetLineJoin(j int) { p.op("%d j", j) }

// SetDash sets a dash pattern (nil: solid).
func (p *Page) SetDash(pattern []float64, phase float64) {
	s := make([]string, len(pattern))
	for i, v := range pattern {
		s[i] = num(v)
	}
	p.op("[%s] %s d", strings.Join(s, " "), num(phase))
}

// SetAlpha sets the opacity of what is filled and stroked, and the blend
// mode ("" or "Normal", "Multiply", …).
func (p *Page) SetAlpha(fill, stroke float64, blend string) {
	p.check()
	if blend == "" {
		blend = "Normal"
	}
	n := p.doc.gstate(gstateKey{fill, stroke, blend})
	if p.gs == nil {
		p.gs = map[string]bool{}
	}
	p.gs[n] = true
	p.op("/%s gs", n)
}

// Paint is how a path is painted.
type Paint int

const (
	Stroke Paint = 1 << iota
	Fill
	EvenOdd // with Fill: the even-odd rule
)

func (k Paint) op() string {
	switch {
	case k&Fill != 0 && k&Stroke != 0 && k&EvenOdd != 0:
		return "B*"
	case k&Fill != 0 && k&Stroke != 0:
		return "B"
	case k&Fill != 0 && k&EvenOdd != 0:
		return "f*"
	case k&Fill != 0:
		return "f"
	case k&Stroke != 0:
		return "S"
	}
	return "n"
}

// Rect draws a rectangle, its top left corner at x, y.
func (p *Page) Rect(x, y, w, h float64, paint Paint) {
	p.op("%s %s %s %s re %s", pos(x), pos(p.y(y)), pos(w), pos(-h), paint.op())
}

// Line strokes a line.
func (p *Page) Line(x1, y1, x2, y2 float64) {
	p.op("%s %s m %s %s l S", pos(x1), pos(p.y(y1)), pos(x2), pos(p.y(y2)))
}

// MoveTo, LineTo, CurveTo and ClosePath build a path, painted by
// PaintPath or made the clip by Clip.
func (p *Page) MoveTo(x, y float64) { p.op("%s %s m", pos(x), pos(p.y(y))) }
func (p *Page) LineTo(x, y float64) { p.op("%s %s l", pos(x), pos(p.y(y))) }
func (p *Page) CurveTo(x1, y1, x2, y2, x3, y3 float64) {
	p.op("%s %s %s %s %s %s c", pos(x1), pos(p.y(y1)), pos(x2), pos(p.y(y2)), pos(x3), pos(p.y(y3)))
}
func (p *Page) ClosePath()            { p.op("h") }
func (p *Page) PaintPath(paint Paint) { p.op("%s", paint.op()) }

// Clip makes the path the clip (within Save and Restore), even-odd if
// asked.
func (p *Page) Clip(evenOdd bool) {
	if evenOdd {
		p.op("W* n")
	} else {
		p.op("W n")
	}
}

// ClipRect clips to a rectangle.
func (p *Page) ClipRect(x, y, w, h float64) {
	p.op("%s %s %s %s re W n", pos(x), pos(p.y(y)), pos(w), pos(-h))
}

// ClipRoundRect clips to a rectangle with its corners rounded to r
// (at most half the shorter side), each a quarter circle drawn as a
// Bézier curve: a picture in a rounded frame keeps its corners inside
// the frame's.
func (p *Page) ClipRoundRect(x, y, w, h, r float64) {
	r = min(r, w/2, h/2)
	if r <= 0 {
		p.ClipRect(x, y, w, h)
		return
	}
	c := r * 0.5523 // a quarter circle's control points
	p.MoveTo(x+r, y)
	p.LineTo(x+w-r, y)
	p.CurveTo(x+w-r+c, y, x+w, y+r-c, x+w, y+r)
	p.LineTo(x+w, y+h-r)
	p.CurveTo(x+w, y+h-r+c, x+w-r+c, y+h, x+w-r, y+h)
	p.LineTo(x+r, y+h)
	p.CurveTo(x+r-c, y+h, x, y+h-r+c, x, y+h-r)
	p.LineTo(x, y+r)
	p.CurveTo(x, y+r-c, x+r-c, y, x+r, y)
	p.ClosePath()
	p.Clip(false)
}

// Transform concatenates a matrix to the transformation (in the PDF's
// own coordinates: from the page's bottom left, y up).
func (p *Page) Transform(a, b, c, d, e, f float64) {
	p.op("%s %s %s %s %s %s cm", num(a), num(b), num(c), num(d), num(e), num(f))
}

// DrawImage draws a picture in the rectangle x, y, w, h (top left corner
// and size).
func (p *Page) DrawImage(im *Image, x, y, w, h float64) {
	p.check()
	if p.xobjs == nil {
		p.xobjs = map[string]bool{}
	}
	p.xobjs[im.res] = true
	p.op("q %s 0 0 %s %s %s cm /%s Do Q", pos(w), pos(h), pos(x), pos(p.y(y+h)), im.res)
}

// TextOptions are how a run of text is shown.
type TextOptions struct {
	// HScale is the horizontal scaling, in percent (0 is 100).
	HScale float64
	// Render is the text rendering mode: 0 fill, 1 stroke, 3 invisible.
	Render int
	// CharSpacing and WordSpacing (Tc, Tw) in points; WordSpacing only
	// applies to a standard font's spaces.
	CharSpacing, WordSpacing float64
	// Rise lifts the text (Ts), in points.
	Rise float64
}

func (p *Page) beginText(res string, size float64, x, y float64, o TextOptions, leading float64) {
	// Tf and TL are set in every text object, though text state
	// outlasts BT … ET: Splice moves content earlier in the stream
	// (under what was written before it), and a text object that
	// relied on an earlier Tf would land before the font was set.
	p.op("BT /%s %s Tf %s %s Td", res, pos(size), pos(x), pos(p.y(y)))
	if leading != 0 {
		p.op("%s TL", pos(leading))
	}
	if o.HScale == 0 {
		o.HScale = 100
	}
	if p.ts.hscale == 0 {
		p.ts.hscale = 100
	}
	if o.HScale != p.ts.hscale {
		p.op("%s Tz", num(o.HScale))
	}
	if o.Render != p.ts.render {
		p.op("%d Tr", o.Render)
	}
	if o.CharSpacing != p.ts.charSpacing {
		p.op("%s Tc", num(o.CharSpacing))
	}
	if o.WordSpacing != p.ts.wordSpacing {
		p.op("%s Tw", num(o.WordSpacing))
	}
	if o.Rise != p.ts.rise {
		p.op("%s Ts", num(o.Rise))
	}
	lead := p.ts.leading
	if leading != 0 {
		lead = leading
	}
	p.ts = textState{hscale: o.HScale, charSpacing: o.CharSpacing, wordSpacing: o.WordSpacing,
		rise: o.Rise, render: o.Render, fontRes: res, fontSize: size, leading: lead}
}

// Glyph is a glyph placed: its ID in its font, its advance and offsets
// in thousandths of the font size (Advance 0 for a mark; XOff, YOff
// move the glyph without moving what follows), and the text it stands
// for (its cluster's, on the cluster's first glyph; "" on the rest).
type Glyph struct {
	ID         uint16
	Advance    float64
	XOff, YOff float64
	Text       string
}

// Glyphs is a font's glyphs for text as its cmap maps the characters,
// one a character, each with its natural advance (no shaping: a
// shaper's glyphs are given to ShowGlyphs as they are). Characters the
// font lacks are glyph 0.
func (f *Font) Glyphs(text string) []Glyph {
	out := make([]Glyph, 0, len(text))
	for _, r := range text {
		gid, _ := f.file.GlyphIndex(r)
		out = append(out, Glyph{ID: gid, Advance: f.file.Width(gid), Text: string(r)})
	}
	return out
}

// pendingText is a text run being gathered: ShowGlyphs and ShowStd
// calls on one baseline in one font at one size with one TextOptions
// merge into one BT … TJ ET (a line's words, as a typesetter shows
// them a word at a time), the gap from where the pen had got to to
// where the next call puts it a TJ adjustment. The glyphs are encoded
// as they are shown (a font's codes in first-use order); only the
// writing out waits, for the next call that does not join the run or
// any other operator (op, Raw, Content, Len, Splice, the page written).
type pendingText struct {
	res       string
	font      *Font    // the font shown, or std
	std       *StdFont //
	size      float64
	x, y      float64 // the current line's origin (the baseline)
	sx, sy    float64 // the first line's origin, where BT puts it
	adjErr    float64 // glyph adjustments held back as too small to write, thousandths
	o         TextOptions
	body      bytes.Buffer // the TJ array being built, "[" first
	segStart  int          // where the current line's segment begins in body
	segClean  bool         // the segment is one string, no adjustments: Tj, not TJ
	segStrs   int          // strings in the segment: a second one is TJ's array, not Tj
	leading   float64      // the line spacing T* moves by, once a line sets it
	inStr     bool         // a glyph string is open in body
	rise      float64      // the rise as body last set it
	pen       float64      // where the pen is, in points from the page's left
	sizeEff   float64      // size as written (pos), and the spacings as written (num):
	hscale    float64      // what a reader advances the pen by, so a gap
	tc, tw    float64      // adjustment places the next word where its Td would
	mergeable bool         // size and scaling a gap can be reckoned in
}

// maxPendingText bounds a gathered run: past it the next call starts a
// new text object, so a page of one baseline is not held twice over.
const maxPendingText = 1 << 15

// written is a number as the content writes it, read back: the value a
// reader uses, pos's hundredths and num's thousandths.
func written(s string) float64 {
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

func normOptions(o TextOptions) TextOptions {
	if o.HScale == 0 {
		o.HScale = 100
	}
	return o
}

// startText begins a pending run at x, y; the caller has flushed any
// run before it.
func (p *Page) startText(res string, font *Font, std *StdFont, size, x, y float64, o TextOptions) *pendingText {
	r := &pendingText{res: res, font: font, std: std, size: size, x: x, y: y, sx: x, sy: y, o: o,
		rise: o.Rise, pen: written(pos(x)), sizeEff: written(pos(size)),
		hscale: written(num(o.HScale)) / 100, tc: written(num(o.CharSpacing)),
		tw: written(num(o.WordSpacing))}
	r.mergeable = r.sizeEff > 0 && r.hscale > 0 &&
		!math.IsInf(r.sizeEff, 0) && !math.IsInf(r.hscale, 0)
	r.body.WriteByte('[')
	r.segClean = true
	p.run = r
	return r
}

// joins reports whether a call in font (or std) at size with options o
// joins the pending run (another baseline of the same paragraph joins
// too: a Td inside the text object, not a new BT … ET a line).
func (p *Page) joins(font *Font, std *StdFont, size, y float64, o TextOptions) bool {
	r := p.run
	return r != nil && r.mergeable && r.font == font && r.std == std &&
		r.size == size && r.o == o && r.body.Len() < maxPendingText
}

// gap moves the pending run's pen to x, a TJ adjustment in its array:
// a reader subtracts the adjustment, in thousandths of the size and
// scaled by the horizontal scaling, from where the pen had got to
// (its advances and spacings counted in pen), landing on x as written
// (pos) — where a Td of its own would have put it, to the
// adjustment's thousandths of a thousandth of the size.
func (r *pendingText) gap(x float64) {
	target := written(pos(x))
	// A gap the pen has already covered to within a fiftieth of a
	// point is the typesetter's rounding, not positioning: writing it
	// would break the glyph string for an adjustment no eye or reader
	// can see (a word's own space glyph is already in the string).
	// The pen is taken to be at the target either way, so the error
	// stays bounded by the threshold, never accumulating.
	if math.Abs(target-r.pen) >= 0.02 {
		adj := math.Round(-(target - r.pen) * 1000 / (r.sizeEff * r.hscale))
		if adj != 0 {
			r.segClean = false
			r.closeStr()
			r.body.WriteString(strconv.FormatFloat(adj, 'f', 0, 64))
			r.body.WriteByte(' ')
		}
	}
	r.pen = target
}

// endSeg ends the current line's segment: Tj where it is one string
// with no adjustments (the common line), TJ where positioning rides
// in the array.
func (r *pendingText) endSeg() {
	r.closeStr()
	if r.segClean {
		buf := r.body.Bytes()
		copy(buf[r.segStart:], buf[r.segStart+1:])
		r.body.Truncate(len(buf) - 1)
		r.body.WriteString(" Tj")
	} else {
		r.body.WriteString("] TJ")
	}
}

// newSeg begins a segment after an operator inside the text object.
func (r *pendingText) newSeg() {
	r.body.WriteString("\n[")
	r.segStart = r.body.Len() - 1
	r.segClean = true
	r.segStrs = 0
}

// openStr counts a string beginning in the segment: the second
// string makes it an array's (TJ), however clean the joins were —
// several strings before one Tj is no operator a reader can parse
// (adjacent ShowStd letters, a small-caps word a letter at a time).
func (r *pendingText) openStr() {
	r.segStrs++
	if r.segStrs > 1 {
		r.segClean = false
	}
}

// line moves the pending run to a new baseline x, y inside the same
// text object: T* where the move is the leading straight down, a Td
// from the previous line's start otherwise.
func (r *pendingText) line(x, y float64) {
	r.endSeg()
	dx, dy := written(pos(x-r.x)), written(pos(r.y-y))
	switch {
	case dx == 0 && dy < 0 && (r.leading == 0 || dy == -r.leading):
		r.leading = -dy
		r.body.WriteString("\nT*")
	default:
		r.body.WriteString("\n" + pos(dx) + " " + pos(dy) + " Td")
	}
	r.newSeg()
	r.x, r.y = x, y
	r.pen = written(pos(x))
	r.adjErr = 0
}

func (r *pendingText) closeStr() {
	if r.inStr {
		r.body.WriteByte(')')
		r.inStr = false
	}
}

// glyphByte writes one byte of a glyph code in the open literal
// string: the code's two bytes as they are, not four hex digits —
// half the bytes before compression, and the stream compresses
// smaller for it. The bytes a literal string cannot hold raw are
// escaped (a raw CR or LF would read back as LF alone).
func (r *pendingText) glyphByte(c byte) {
	switch c {
	case '(', ')', '\\':
		r.body.WriteByte('\\')
		r.body.WriteByte(c)
	case '\r':
		r.body.WriteString(`\r`)
	case '\n':
		r.body.WriteString(`\n`)
	default:
		r.body.WriteByte(c)
	}
}

// FlushText writes out a pending text run (ShowGlyphs, ShowStd), if
// one is gathered. Every other operator does it first; a caller that
// is about to splice the content or end the page need not.
func (p *Page) FlushText() {
	r := p.run
	if r == nil {
		return
	}
	p.run = nil
	p.inText = true
	p.beginText(r.res, r.size, r.sx, r.sy, r.o, r.leading)
	p.inText = false
	r.endSeg()
	r.body.WriteString(" ET\n")
	p.content.Write(r.body.Bytes())
	p.ts.rise = r.rise
}

// ShowGlyphs shows glyphs of f at size points, the first's origin at x,
// y (the baseline). A glyph whose advance differs from its natural one
// moves what follows by the difference.
func (p *Page) ShowGlyphs(f *Font, size, x, y float64, glyphs []Glyph, o TextOptions) {
	p.check()
	if len(glyphs) == 0 {
		return
	}
	o = normOptions(o)
	res := p.useFont(f)
	var r *pendingText
	if p.joins(f, nil, size, y, o) {
		r = p.run
		if y != r.y {
			r.line(x, y)
		}
		if r.rise != o.Rise { // a mark's rise does not carry to the next word
			r.endSeg()
			r.body.WriteString("\n" + num(o.Rise) + " Ts")
			r.newSeg()
			r.rise = o.Rise
		}
		r.gap(x)
	} else {
		p.FlushText()
		r = p.startText(res, f, nil, size, x, y, o)
	}
	b := &r.body
	adjust := func(v float64) { // a move back by v thousandths (TJ's sense)
		// Held back until it is worth writing: adjustments are
		// integers of a thousandth of the size (a hundredth of a
		// point at text sizes), and a smaller one rides along in
		// adjErr until the sum crosses that, so glyphs stay in one
		// string and the position error stays under the threshold.
		r.adjErr += v
		if math.Abs(r.adjErr) < 2 {
			return
		}
		emit := math.Round(r.adjErr)
		r.adjErr -= emit
		r.segClean = false
		r.closeStr()
		b.WriteString(strconv.FormatFloat(emit, 'f', 0, 64))
		b.WriteByte(' ')
	}
	for _, g := range glyphs {
		code := f.codeFor(g.ID, g.Text)
		nat := f.file.Width(g.ID)
		if g.YOff != 0 || r.rise != o.Rise {
			want := o.Rise + g.YOff*size/1000
			if want != r.rise {
				r.endSeg()
				b.WriteString("\n" + num(want) + " Ts")
				r.newSeg()
				r.rise = want
			}
		}
		adjust(-g.XOff)
		if !r.inStr {
			r.openStr()
			b.WriteByte('(')
			r.inStr = true
		}
		r.glyphByte(byte(code >> 8))
		r.glyphByte(byte(code))
		adjust(nat - g.Advance + g.XOff)
		// the pen: the glyph's advance and the char spacing, scaled
		r.pen += (g.Advance/1000*r.sizeEff + r.tc) * r.hscale
	}
	if !r.mergeable {
		p.FlushText()
	}
}

// ShowStd shows text in a standard font: s in WinAnsi (code page 1252)
// bytes, at size points from x, y (the baseline).
func (p *Page) ShowStd(f *StdFont, size, x, y float64, s string, o TextOptions) {
	p.check()
	if s == "" {
		return
	}
	o = normOptions(o)
	res := p.useStd(f)
	var r *pendingText
	if p.joins(nil, f, size, y, o) {
		r = p.run
		if y != r.y {
			r.line(x, y)
		}
		r.gap(x)
	} else {
		p.FlushText()
		r = p.startText(res, nil, f, size, x, y, o)
	}
	r.openStr()
	r.body.WriteString(literal(s))
	for i := 0; i < len(s); i++ {
		adv := float64(f.widths[s[i]])/1000*r.sizeEff + r.tc
		if s[i] == ' ' { // word spacing: a standard font's spaces only
			adv += r.tw
		}
		r.pen += adv * r.hscale
	}
	if !r.mergeable {
		p.FlushText()
	}
}

func (p *Page) useFont(f *Font) string {
	if p.fonts == nil {
		p.fonts = map[string]int{}
	}
	p.fonts[f.res] = 1
	return f.res
}

func (p *Page) useStd(f *StdFont) string {
	if p.fonts == nil {
		p.fonts = map[string]int{}
	}
	p.fonts[f.res] = 2
	return f.res
}

// BeginMarked opens marked content tagged tag with properties props (a
// dictionary as written, "<< … >>"; "" none): BMC or BDC. EndMarked
// closes it.
func (p *Page) BeginMarked(tag, props string) {
	if props == "" {
		p.op("%s BMC", name(tag))
	} else {
		p.op("%s %s BDC", name(tag), props)
	}
	p.marked = append(p.marked, false)
}

// EndMarked closes the marked content opened last.
func (p *Page) EndMarked() {
	if len(p.marked) == 0 {
		return
	}
	p.marked = p.marked[:len(p.marked)-1]
	p.op("EMC")
}

// BeginSpan opens a span whose text is actual, as a reader reads it in
// place of the glyphs inside ("" for glyphs that are not read).
func (p *Page) BeginSpan(actual string) {
	p.BeginMarked("Span", "<< /ActualText "+textString(actual)+" >>")
}

// BeginArtifact opens content that is not the document's (a page
// number, a running header, a rule): typ is Pagination, Layout or Page
// ("" none), subtype Header, Footer or Watermark ("").
func (p *Page) BeginArtifact(typ, subtype string) {
	props := ""
	if typ != "" {
		props = "<< /Type /" + typ
		if subtype != "" {
			props += " /Subtype /" + subtype
		}
		props += " >>"
	}
	p.BeginMarked("Artifact", props)
}

// BeginContent opens the content of the structure element e on this
// page (its tag, with the next marked-content ID): what is drawn until
// EndMarked is e's, in reading order.
func (p *Page) BeginContent(e *StructElem) {
	p.check()
	mcid := len(p.mcids)
	p.mcids = append(p.mcids, e)
	e.kids = append(e.kids, structKid{page: p, mcid: mcid})
	p.op("%s<</MCID %s>>BDC", name(e.Type), strconv.Itoa(mcid))
	p.marked = append(p.marked, true)
}

// MarkedDepth is how many marked contents are open.
func (p *Page) MarkedDepth() int { return len(p.marked) }

// Annot is a link on a page.
type Annot struct {
	X, Y, W, H float64
	URI        string
	Dest       *Dest
	// Contents is the link's description (what a screen reader says of
	// it, beside its text).
	Contents string
	elem     *StructElem
	obj      int
	parent   int // StructParent
}

// Dest is a place in the document: a page and a y down it.
type Dest struct {
	Page *Page
	Y    float64
}

// LinkURI puts a link to uri over a rectangle.
func (p *Page) LinkURI(x, y, w, h float64, uri string) *Annot {
	p.check()
	a := &Annot{X: x, Y: y, W: w, H: h, URI: uri}
	p.annots = append(p.annots, a)
	return a
}

// LinkDest puts a link to a place in the document over a rectangle (the
// place may be set later, until the document is written).
func (p *Page) LinkDest(x, y, w, h float64, dest *Dest) *Annot {
	p.check()
	a := &Annot{X: x, Y: y, W: w, H: h, Dest: dest}
	p.annots = append(p.annots, a)
	return a
}

// destArray is a destination as the PDF writes it; "" if its page is
// not written.
func (w *writer) destArray(d *Dest) string {
	if d == nil || d.Page == nil || d.Page.obj == 0 || w.d.removed[d.Page] {
		return ""
	}
	return fmt.Sprintf("[%s /XYZ 0 %s null]", ref(d.Page.obj), num(d.Page.H-d.Y))
}

// annotAction is a link annotation's action or destination as the
// PDF writes it, and whether it is written at all (a destination on a
// page taken out, or never set, is not).
func (w *writer) annotAction(a *Annot) (string, bool) {
	switch {
	case a.URI != "":
		return "/A << /S /URI /URI " + literal(a.URI) + " >>", true
	case a.Dest != nil:
		if d := w.destArray(a.Dest); d != "" {
			return "/Dest " + d, true
		}
	}
	return "", false
}

// page writes the page's shadings, annotations and dictionary: its
// content stream is written already (flushed, or just before the
// dictionaries), and everything it names is numbered (writer.number).
//
//nolint:gocyclo,funlen // the page dictionary, one optional entry a case
func (w *writer) page(p *Page, parent int, gs map[string]int) {
	var res strings.Builder
	res.WriteString("<< /ProcSet [/PDF /Text /ImageB /ImageC /ImageI]")
	if len(p.fonts) > 0 {
		res.WriteString(" /Font <<")
		for _, n := range sortedKeys(p.fonts) {
			fmt.Fprintf(&res, " /%s %s", n, ref(w.d.fontObj(n)))
		}
		res.WriteString(" >>")
	}
	if len(p.xobjs) > 0 {
		res.WriteString(" /XObject <<")
		for _, n := range sortedKeys(p.xobjs) {
			fmt.Fprintf(&res, " /%s %s", n, ref(w.d.imageObj(n)))
		}
		res.WriteString(" >>")
	}
	if len(p.gs) > 0 {
		res.WriteString(" /ExtGState <<")
		for _, n := range sortedKeys(p.gs) {
			fmt.Fprintf(&res, " /%s %s", n, ref(gs[n]))
		}
		res.WriteString(" >>")
	}
	if len(p.shades) > 0 {
		res.WriteString(" /Shading <<")
		for i, sh := range p.shades {
			w.obj(p.shadeObjs[i], sh)
			fmt.Fprintf(&res, " /Sh%d %s", i+1, ref(p.shadeObjs[i]))
		}
		res.WriteString(" >>")
	}
	res.WriteString(" >>")
	var annots []string
	for _, a := range p.annots {
		if a.obj == 0 {
			continue // not written (writer.number)
		}
		action, _ := w.annotAction(a)
		extra := ""
		if a.Contents != "" {
			extra += " /Contents " + textString(a.Contents)
		}
		if a.elem != nil && w.d.structs != nil {
			extra += " /StructParent " + strconv.Itoa(a.parent)
		}
		w.obj(a.obj, fmt.Sprintf("<< /Type /Annot /Subtype /Link /Rect [%s %s %s %s] /Border [0 0 0] %s%s >>",
			num(a.X), num(p.H-a.Y-a.H), num(a.X+a.W), num(p.H-a.Y), action, extra))
		annots = append(annots, ref(a.obj))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "<< /Type /Page /Parent %s /MediaBox [0 0 %s %s] /Resources %s /Contents %s",
		ref(parent), num(p.W), num(p.H), res.String(), ref(p.contentObj))
	if len(annots) > 0 {
		fmt.Fprintf(&b, " /Annots [%s]", strings.Join(annots, " "))
	}
	if w.d.structs != nil {
		fmt.Fprintf(&b, " /StructParents %d /Tabs /S", w.d.structs.pageParent(p))
	}
	b.WriteString(" >>")
	w.obj(p.obj, b.String())
}

func (d *Document) fontObj(res string) int {
	for _, f := range d.fonts {
		if f.res == res {
			return f.obj
		}
	}
	for _, f := range d.stdFonts {
		if f.res == res {
			return f.obj
		}
	}
	return 0
}

func (d *Document) imageObj(res string) int {
	for _, im := range d.images {
		if im.res == res {
			return im.obj
		}
	}
	return 0
}

// Len is how much of the page's content is written: a place in it that
// Splice can move what is written after it to.
func (p *Page) Len() int {
	p.FlushText()
	return p.content.Len()
}

// Splice moves the content written from from on (to its end) to at, an
// earlier place (Len), so that it is drawn before what was written
// between them: under it. at must be between two operators, outside a
// text object and marked content.
func (p *Page) Splice(at, from int) {
	p.check()
	p.FlushText()
	b := p.content.Bytes()
	if at < 0 || from <= at || from > len(b) {
		return
	}
	moved := append([]byte(nil), b[from:]...)
	copy(b[at+len(moved):], b[at:from])
	copy(b[at:], moved)
}
