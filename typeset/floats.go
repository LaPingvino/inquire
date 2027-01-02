// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package typeset

import (
	"cmp"
	"math"
	"slices"

	"github.com/LaPingvino/inquire/canvas"
)

// Wrap is how the flowing text goes around a float.
type Wrap int

// The wraps.
const (
	WrapNone    Wrap = iota // no text beside it: above and below
	WrapLeft                // text on its left only
	WrapRight               // text on its right only
	WrapAround              // text on its wider side
	WrapThrough             // text runs over it (it is under the text)
)

// Float is a frame placed beside the flowing text (an anchored frame:
// a text frame, a picture): a fill, a border, a picture stretched over
// it and blocks laid out in it, the text wrapping around it.
type Float struct {
	// Frame is where it is: on the page for a page's float (Layout.Floats);
	// for a block's, X from the left of the column the block is in and Y
	// from where the block starts
	Frame
	// HPos and VPos ("left", "center", "right"; "top", "middle",
	// "bottom") align it in the column or on the page instead of X or Y
	HPos, VPos string
	// HRel and VRel, for a block's float: X and Y (and HPos, VPos) are
	// from the page ("page") or its text area ("margin") instead
	HRel, VRel string
	// Inline: set as a character, in a float's text it takes its place
	Inline bool
	// Grow makes H the least height: it grows with its blocks;
	// FitWidth makes W the least width: it widens to its blocks' widest
	// line, set without wrapping
	Grow     bool
	FitWidth bool
	Wrap     Wrap
	// Z orders a page's floats: lower first, under higher
	Z int
	// Gap is the room kept between it and the text around it: top,
	// right, bottom, left
	Gap [4]float64
	// Fill, Border (its width; 0: none) in BorderColor, Padding inside it
	Fill *canvas.Ink
	// Gradient, when set, fills it instead of Fill
	Gradient    *canvas.Gradient
	Border      float64
	BorderColor canvas.Ink
	Padding     [4]float64 // top, right, bottom, left
	// Radius rounds its fill's and border's corners
	Radius float64
	Image  *Image
	Blocks []*Block
	// Box names the float to a Layout's Placed: where it is drawn is told
	// under it ("": not told)
	Box string
	// Again: a copy of a float drawn on an earlier page (a running foot
	// laid out again with the page's number): the page's furniture
	Again bool
	// Repeated: a page's float that is on every page from one on (a
	// header, a page's frame): furniture, not counted in a page's fill
	// (Layout.Filled), on its first page neither
	Repeated bool
	// NoClip prints what runs past its edges (its text's lines past its
	// foot); by default they are clipped to it, as print layout does
	NoClip bool
	// Rotate turns it this many degrees counter-clockwise about its
	// centre (90: its text reads bottom to top, a book's spine): Frame is
	// the box it covers on the page, its text set in that box turned (W
	// and H swapped at a quarter turn; any other angle in the box as it
	// is, turned)
	Rotate float64
}

// exclusion is a float's place on the page that text keeps out of.
type exclusion struct {
	Frame
	wrap Wrap
}

// minBand is the narrowest a band of text beside a float may be.
const minBand = 18

// bands are the page's frames, each cut into the bands the text flows
// in beside its exclusions, top to bottom: a band ends where an
// exclusion starts or stops; a band narrower than minBand is left out.
// base gives each band's frame.
func bands(frames []Frame, ex []exclusion) (out []Frame, base []int) {
	for fi, f := range frames {
		ys := []float64{f.Y, f.Y + f.H}
		var hit []exclusion
		for _, e := range ex {
			if e.wrap == WrapThrough || e.X >= f.X+f.W || e.X+e.W <= f.X || e.Y >= f.Y+f.H || e.Y+e.H <= f.Y {
				continue
			}
			hit = append(hit, e)
			ys = append(ys, max(e.Y, f.Y), min(e.Y+e.H, f.Y+f.H))
		}
		slices.Sort(ys)
		ys = slices.Compact(ys)
		for i := 0; i+1 < len(ys); i++ {
			a, b := ys[i], ys[i+1]
			l, r := span(f, hit, a, b)
			if r-l < minBand || b-a < 0.5 { // (a sliver: lengths rounded apart)
				continue
			}
			if n := len(out); n > 0 && base[n-1] == fi && out[n-1].X == l && out[n-1].W == r-l && out[n-1].Y+out[n-1].H == a {
				out[n-1].H += b - a
				continue
			}
			out = append(out, Frame{X: l, Y: a, W: r - l, H: b - a, Grow: f.Grow})
			base = append(base, fi)
		}
	}
	return out, base
}

// span is what the exclusions leave of a frame's width between heights a
// and b: the side of each a float lets text on.
func span(f Frame, hit []exclusion, a, b float64) (l, r float64) {
	l, r = f.X, f.X+f.W
	for _, e := range hit {
		if e.Y >= b || e.Y+e.H <= a {
			continue
		}
		switch e.wrap {
		case WrapNone:
			r = l
		case WrapLeft:
			r = min(r, e.X)
		case WrapRight:
			l = max(l, e.X+e.W)
		default:
			if e.X-l >= r-(e.X+e.W) {
				r = min(r, e.X)
			} else {
				l = max(l, e.X+e.W)
			}
		}
	}
	return l, r
}

// rebanded cuts the page's frames again around its exclusions and goes
// on where the text is: in the band of its frame it is in, else the next
// band below, else the next frame's.
func (p *pdfWriter) rebanded() {
	if len(p.baseFrames) == 0 {
		return
	}
	cur := 0
	if p.frame < len(p.frameBase) {
		cur = p.frameBase[p.frame]
	}
	fs, base := bands(p.baseFrames, p.excl)
	if len(fs) == 0 { // nothing left for text on this page: a sliver at the foot
		last := p.baseFrames[len(p.baseFrames)-1]
		fs, base = []Frame{{X: last.X, Y: last.Y + last.H, W: last.W, H: 0}}, []int{len(p.baseFrames) - 1}
	}
	p.frames, p.frameBase = fs, base
	at := -1
	for i, f := range fs {
		if base[i] < cur {
			continue
		}
		if base[i] > cur || p.y < f.Y+f.H-0.01 {
			at = i
			break
		}
	}
	if at < 0 {
		at = len(fs) - 1
		p.frame = at
		p.left, p.right, p.top, p.bottom = fs[at].X, fs[at].X+fs[at].W-p.inR, fs[at].Y, fs[at].Y+fs[at].H
		p.y = p.bottom
		return
	}
	f := fs[at]
	p.frame = at
	p.left, p.right, p.top, p.bottom = f.X, f.X+f.W-p.inR, f.Y, f.Y+f.H
	if base[at] != cur || p.y < f.Y {
		p.y, p.atTop = f.Y, true
	}
}

// pageFloats places the page's floats, lowest first, and cuts its frames
// around them.
func (p *pdfWriter) pageFloats(n int) {
	l := p.doc.Layout
	if l.Floats == nil {
		return
	}
	fs := slices.Clone(l.Floats(n))
	slices.SortStableFunc(fs, func(a, b *Float) int { return a.Z - b.Z })
	page := Frame{W: l.W, H: l.H}
	for _, f := range fs {
		x, y := f.X, f.Y
		w, h := p.floatWidth(f), p.floatHeight(f)
		across, along := page, page
		if f.HRel == "margin" {
			across = p.textArea()
		}
		if f.VRel == "margin" {
			along = p.textArea()
		}
		if gx, gy := aligned(f, x, y, w, h, across, along, p.verso()); !p.growTried[f] {
			p.growFloat(f, gx, gy, p.textArea())
			w, h = p.floatWidth(f), p.floatHeight(f)
		}
		x, y = aligned(f, x, y, w, h, across, along, p.verso())
		if p.drawn[f] || f.Again { // again (a header): the page's furniture
			was, art := p.tag.SetStruct(nil), p.tag.Artifacts(true)
			p.drawFloat(f, x, y, w, h)
			p.tag.Artifacts(art)
			p.tag.SetStruct(was)
		} else {
			if p.drawn == nil {
				p.drawn = map[*Float]bool{}
			}
			p.drawn[f] = true
			p.drawFloat(f, x, y, w, h)
		}
		if !f.Repeated {
			p.ink(f, x, y, w, h)
		}
		p.exclude(f, x, y, w, h)
	}
	p.rebanded()
}

// verso reports whether the page being laid out is a left-hand one (an
// even page of the PDF).
func (p *pdfWriter) verso() bool { return p.d.PageNo()%2 == 0 }

// aligned is a float's place: X and Y, or where HPos and VPos put it in
// the area (across) and the column (along, for HPos in a column).
// "inside" and "outside" are the binding's side and the other, which
// swap on a verso: left and right on a recto, right and left on one.
func aligned(f *Float, x, y, w, h float64, across, area Frame, verso bool) (float64, float64) {
	hpos := f.HPos
	switch {
	case hpos == "inside" && !verso, hpos == "outside" && verso:
		hpos = "left"
	case hpos == "inside", hpos == "outside":
		hpos = "right"
	}
	switch hpos {
	case "left":
		x = across.X
	case "center":
		x = across.X + (across.W-w)/2
	case "right":
		x = across.X + across.W - w
	}
	switch f.VPos {
	case "top":
		y = area.Y
	case "middle":
		y = area.Y + (area.H-h)/2
	case "bottom":
		y = area.Y + area.H - h
	}
	return x, y
}

func (p *pdfWriter) exclude(f *Float, x, y, w, h float64) {
	if f.Wrap == WrapThrough {
		return
	}
	p.excl = append(p.excl, exclusion{Frame{X: x - f.Gap[3], Y: y - f.Gap[0], W: w + f.Gap[1] + f.Gap[3], H: h + f.Gap[0] + f.Gap[2]}, f.Wrap})
}

// blockFloat places a block's float where the text has got to: X in the
// column, Y from the block's top (on the next frame, with its block,
// when it is not room for it here); the text then goes on beside or
// under it.
func (p *pdfWriter) blockFloat(f *Float) {
	if p.collect != nil && p.fixed {
		p.innerFloat(f)
		return
	}
	if p.collect != nil || p.fixed {
		return // in a note or a fixed frame: not placed
	}
	w, h := p.floatWidth(f), p.floatHeight(f)
	if p.y+f.Y+h+f.Gap[0]+f.Gap[2] > p.limit()+0.01 && !p.atTop {
		p.advance(false)
	}
	col := p.columnOf()
	top := p.y
	across, along := col, Frame{X: col.X, Y: top, W: col.W, H: p.limit() - top}
	switch f.HRel {
	case "page":
		across = Frame{W: p.doc.Layout.W, H: p.doc.Layout.H}
	case "margin":
		across = p.textArea()
	}
	switch f.VRel {
	case "page":
		along = Frame{W: p.doc.Layout.W, H: p.doc.Layout.H}
	case "margin":
		along = p.textArea()
	}
	x0, y0 := across.X+f.X, top+f.Y
	if f.VRel != "" {
		y0 = along.Y + f.Y
	}
	if !p.growTried[f] { // within the column, from here to its foot
		gx, gy := aligned(f, x0, y0, w, h, across, along, p.verso())
		p.growFloat(f, gx, gy, Frame{X: col.X, Y: top, W: col.W, H: p.limit() - top - f.Gap[2]})
		w, h = p.floatWidth(f), p.floatHeight(f)
	}
	x, y := aligned(f, x0, y0, w, h, across, along, p.verso())
	if f.Wrap == WrapNone && f.VPos == "" && f.Y == 0 { // the gap over it from where its block starts (a Y places its edge)
		y += f.Gap[0]
	}
	p.drawFloat(f, x, y, w, h)
	p.ink(f, x, y, w, h)
	p.exclude(f, x, y, w, h)
	if f.Wrap == WrapNone && f.VRel == "" && y-f.Gap[0]-top < 2*textSize*leading { // no line over it: its block's text goes on under it
		p.y = y + h + f.Gap[2]
	}
	p.rebanded()
}

// innerFloat is a float in a float's blocks. Floats set as characters
// next to each other share a line, left to right, their feet on its
// baseline (one placed by Y from the baseline, the top of it there); the
// line is as high as they reach. One anchored to a paragraph is drawn
// where it says over the text, which does not go round it.
func (p *pdfWriter) innerFloat(f *Float) {
	w, h := p.floatWidth(f), p.floatHeight(f)
	width := p.right - p.left
	if f.Inline {
		lines := *p.collect
		var r *inlineRow
		if n := len(lines); n > 0 && p.lastRow != nil && p.lastRow.line == n-1 {
			r = p.lastRow
		} else {
			r = &inlineRow{line: len(lines)}
			p.lastRow = r
			*p.collect = append(*p.collect, footLine{})
		}
		up, down := h, 0.0 // above and below the baseline
		if f.Y < 0 {
			up, down = -f.Y, max(h+f.Y, 0)
		}
		r.items = append(r.items, inlineItem{f, r.x, up, w, h})
		r.x += w
		r.up, r.down = max(r.up, up), max(r.down, down)
		row := *r
		(*p.collect)[r.line] = footLine{h: r.up + r.down, draw: func(y float64) {
			for _, it := range row.items {
				p.drawFloat(it.f, it.x, y+row.up-it.up, it.w, it.h)
			}
		}}
		return
	}
	x := f.X
	switch f.HPos {
	case "left":
		x = 0
	case "center":
		x = (width - w) / 2
	case "right":
		x = width - w
	}
	*p.collect = append(*p.collect, footLine{draw: func(y float64) { p.drawFloat(f, x, y+f.Y, w, h) }})
}

// inlineRow is a line of floats set as characters in a float's text.
type inlineRow struct {
	line     int // its place among the lines collected
	x        float64
	up, down float64
	items    []inlineItem
}

type inlineItem struct {
	f           *Float
	x, up, w, h float64
}

// textArea is the page's frames together: its text's area.
func (p *pdfWriter) textArea() Frame {
	if len(p.baseFrames) == 0 {
		return Frame{X: p.left, Y: p.top, W: p.right - p.left, H: p.bottom - p.top}
	}
	a := p.baseFrames[0]
	for _, f := range p.baseFrames[1:] {
		r, b := max(a.X+a.W, f.X+f.W), max(a.Y+a.H, f.Y+f.H)
		a.X, a.Y = min(a.X, f.X), min(a.Y, f.Y)
		a.W, a.H = r-a.X, b-a.Y
	}
	return a
}

// columnOf is the frame (before any float cut it) the text is in.
func (p *pdfWriter) columnOf() Frame {
	if p.frame < len(p.frameBase) && p.frameBase[p.frame] < len(p.baseFrames) {
		return p.baseFrames[p.frameBase[p.frame]]
	}
	return Frame{X: p.left, Y: p.top, W: p.right - p.left, H: p.bottom - p.top}
}

// floatWidth is a float's width: W, or its blocks' widest line,
// unwrapped, when it fits its width to them (and that is wider). A
// float with text and no width given (a text box whose file names no
// size) is as wide as its text, at most its column.
func (p *pdfWriter) floatWidth(f *Float) float64 {
	if g, ok := p.grown[f]; ok {
		return g[0]
	}
	auto := f.W <= 0 && len(f.Blocks) > 0
	if !auto && (!f.FitWidth || len(f.Blocks) == 0) {
		return f.W
	}
	if w, ok := p.fitW[f]; ok {
		return w
	}
	_, nat := p.naturalWidth(f.Blocks)
	w := max(f.W, nat+f.Padding[1]+f.Padding[3]+2*f.Border)
	if auto {
		w = min(w, p.columnOf().W)
	}
	if p.fitW == nil {
		p.fitW = map[*Float]float64{}
	}
	p.fitW[f] = w
	return w
}

// naturalWidth is the widest line blocks set unwrapped have.
func (p *pdfWriter) naturalWidth(bs []*Block) (lines int, w float64) {
	for _, b := range bs {
		switch {
		case b.Float != nil && b.Float.Inline:
			w = max(w, p.floatWidth(b.Float))
		case b.Kind == Para || b.Kind == Heading:
			st := p.looked(style{size: textSize}, b.Look)
			if b.Kind == Heading {
				st = p.looked(style{size: headingSizes[min(max(b.Level, 1), 6)], bold: true}, b.Look)
			}
			ps := p.pieces(b.Spans, st)
			lw := 0.0
			for _, pc := range ps {
				if pc.brk {
					w, lw = max(w, lw), 0
					continue
				}
				lw += pc.w
			}
			l, r, first := indents(b.Look, 0, 0)
			w = max(w, lw+l-r+max(first, 0))
		case len(b.Children) > 0:
			_, cw := p.naturalWidth(b.Children)
			w = max(w, cw)
		}
		lines++
	}
	return lines, w
}

// floatHeight is a float's height: H, or what its blocks take when it
// grows.
func (p *pdfWriter) floatHeight(f *Float) float64 {
	if g, ok := p.grown[f]; ok {
		return g[1]
	}
	if (!f.Grow && f.H > 0) || len(f.Blocks) == 0 { // no height given: its text's
		return f.H
	}
	_, used := p.floatLines(f)
	return max(f.H, used+f.Padding[0]+f.Padding[2]+2*f.Border)
}

// floatLines are a float's blocks laid out in its width, once.
func (p *pdfWriter) floatLines(f *Float) ([]footLine, float64) {
	if l, ok := p.floatLaid[f]; ok {
		return l.lines, l.h
	}
	defer func(was float64, from [2]float64) { p.roomH, p.roomFrom = was, from }(p.roomH, p.roomFrom)
	p.roomH, p.roomFrom = 0, p.grownFrom[f]
	if f.H > 0 && !f.Grow { // a drawing laid out for its room takes the frame's height (Image.Make)
		p.roomH = p.floatHeight(f) - f.Padding[0] - f.Padding[2] - 2*f.Border
	}
	lines, h := p.laidIn(f.Blocks, p.floatWidth(f)-f.Padding[1]-f.Padding[3]-2*f.Border)
	if p.floatLaid == nil {
		p.floatLaid = map[*Float]laidLines{}
	}
	p.floatLaid[f] = laidLines{lines, h}
	return lines, h
}

type laidLines struct {
	lines []footLine
	h     float64
}

// laidIn lays blocks out in lines width wide (from x 0), not drawn yet:
// the lines and the height they take.
func (p *pdfWriter) laidIn(bs []*Block, width float64) ([]footLine, float64) {
	var lines []footLine
	var refs []*note
	saved := [4]float64{p.left, p.right, p.top, p.bottom}
	savedCollect, savedRefs, savedGap, savedFixed, savedY := p.collect, p.collected, p.gapNext, p.fixed, p.y
	savedRow := p.lastRow
	defer p.asideBoxes()()
	p.left, p.right, p.lastRow = 0, width, nil
	defer func() { p.lastRow = savedRow }()
	p.collect, p.collected, p.gapNext, p.fixed = &lines, &refs, 0, true
	p.blocks(bs, 0, false)
	tail := 0.0
	if p.doc.Layout.SpaceAtTop {
		tail = p.gapNext // the last block's space after it, in the box (an office document's)
	}
	p.left, p.right, p.top, p.bottom = saved[0], saved[1], saved[2], saved[3]
	p.collect, p.collected, p.gapNext, p.fixed, p.y = savedCollect, savedRefs, savedGap, savedFixed, savedY
	h, reach := 0.0, 0.0
	for i, l := range lines {
		if i > 0 {
			h += l.gap
		}
		reach = max(reach, h+l.reach)
		h += l.h
	}
	return lines, max(h+tail, reach)
}

// drawFloat draws a float at x, y: its fill, picture, blocks, border.
func (p *pdfWriter) drawFloat(f *Float, x, y, w, h float64) {
	if f.Box != "" {
		p.placed([]string{f.Box}, x, y, w, h)
	}
	if t, dx, ok := turner(p.d); ok && math.Mod(f.Rotate, 360) != 0 {
		g := *f
		g.Rotate, g.Box = 0, ""
		iw, ih := w, h
		if q := math.Mod(math.Abs(f.Rotate), 180); q == 90 { // a quarter turn: the text set across the box
			iw, ih = h, w
		}
		g.W, g.H = iw, ih
		cx, cy := x+w/2, y+h/2
		t.Turn(cx+dx, cy, f.Rotate)
		p.drawFloat(&g, cx-iw/2, cy-ih/2, iw, ih)
		t.EndTurn()
		return
	}
	defer func(was float64) { p.baseline = was }(p.baseline)
	p.baseline = 0 // (its lines set their own)
	switch {
	case f.Gradient != nil:
		p.d.FillGradient(x, y, w, h, f.Radius, *f.Gradient)
	case f.Fill != nil:
		p.d.SetFillInk(*f.Fill)
		canvas.RoundedRect(p.d, x, y, w, h, f.Radius, "F")
	}
	if c, dx, ok := clipper(p.d); ok && !f.NoClip && (f.Image != nil || len(f.Blocks) > 0) {
		c.ClipRound(x+dx, y, w, h, f.Radius) // what runs past the frame's edges is not printed (its border is drawn over)
		defer func(d canvas.Drawer) { p.drawBorder(f, x, y, w, h, d) }(p.d)
		defer c.EndClip()
	} else {
		defer p.drawBorder(f, x, y, w, h, p.d)
	}
	if f.Image != nil {
		// a picture frame's picture stands in its mat: inside its
		// border and padding, its fill the mat (a contain letterbox
		// shows it), clipped to the corners inside them. A picture
		// behind a frame's text fills the frame, padding and all.
		ix, iy, iw, ih, inner := x, y, w, h, f.Radius
		if len(f.Blocks) == 0 {
			in := [4]float64{f.Border + f.Padding[0], f.Border + f.Padding[1], f.Border + f.Padding[2], f.Border + f.Padding[3]}
			ix, iy = x+in[3], y+in[0]
			iw, ih = max(w-in[1]-in[3], 0), max(h-in[0]-in[2], 0)
			inner = max(f.Radius-min(in[0], in[1], in[2], in[3]), 0)
		}
		if pc := p.pic(f.Image); pc.err == nil {
			fig := p.tag.OpenStruct("Figure")
			if fig != nil {
				fig.Alt = pc.alt
			}
			p.drawFitted(f.Image, pc, ix, iy, iw, ih, inner) // (a metafile or an SVG as vectors)
			p.tag.CloseStruct()
		} else {
			p.d.SetDrawColor(190, 190, 190)
			p.d.SetLineWidth(0.5)
			p.d.Rect(ix, iy, iw, ih, "D")
		}
	}
	if len(f.Blocks) > 0 {
		lines, _ := p.floatLines(f)
		ly := y + f.Padding[0] + f.Border
		d := p.d
		p.d = shifted{d, x + f.Padding[3] + f.Border}
		for i, l := range lines {
			if i > 0 {
				ly += l.gap
			}
			l.draw(ly)
			ly += l.h
		}
		p.d = d
		if ly > y+h+0.5 && p.doc.Layout.Cut != nil && p.cutTold != p.d.PageNo() {
			p.cutTold = p.d.PageNo()
			p.doc.Layout.Cut(p.cutTold - p.skip)
		}
	}
}

// drawBorder draws a float's border, if it has one, on d.
func (p *pdfWriter) drawBorder(f *Float, x, y, w, h float64, d canvas.Drawer) {
	if f.Border > 0 {
		d.SetDrawInk(f.BorderColor)
		d.SetLineWidth(f.Border)
		canvas.RoundedRect(d, x+f.Border/2, y+f.Border/2, w-f.Border, h-f.Border, max(f.Radius-f.Border/2, 0), "D")
	}
}

// clipper is the drawer's own Clipper, under a float's shift (dx: what
// the shift adds to x).
func clipper(d canvas.Drawer) (c canvas.Clipper, dx float64, ok bool) {
	for {
		switch x := d.(type) {
		case shifted:
			d, dx = x.Drawer, dx+x.dx
		case canvas.Clipper:
			return x, dx, true
		default:
			return nil, 0, false
		}
	}
}

// turner is the drawer's own Turner, under a float's shift (dx: what
// the shift adds to x, the Turner's turning point being the page's).
func turner(d canvas.Drawer) (t canvas.Turner, dx float64, ok bool) {
	for {
		switch x := d.(type) {
		case shifted:
			d, dx = x.Drawer, dx+x.dx
		case canvas.Turner:
			return x, dx, true
		default:
			return nil, 0, false
		}
	}
}

// widthPlan is how much wider (or narrower) than the frame the text is
// in now each line of a paragraph's will be, its lines lh high: going
// down the page's frames and bands, and on through the next pages'
// frames (the layout is asked for them, on the master governing them:
// a paragraph begun in a wide head frame and splitting onto a
// two-column continuation page breaks its later lines for the column
// they land in, not the head frame — broken wide, they overprint both
// columns), as emit will (a band beside a float is narrower; the next
// frame of a chain may be a column under a wide head frame, and lines
// broken for the head frame would overprint it). A frame that grows
// (Frame.Grow) keeps the lines at its width while the frames after it
// have room to give. The next pages' floats are not known to the plan:
// a line landing beside one there is broken for its frame whole.
func (p *pdfWriter) widthPlan(lh float64) func(i int) float64 {
	if p.fixed || p.collect != nil {
		return func(int) float64 { return 0 }
	}
	now := p.right - p.left + p.inR // (inR: a box's right inset, already off the line's width)
	frames, frame, y, atTop := p.frames, p.frame, p.y, p.atTop
	page := p.textPage()
	if atTop {
		y += p.topGap // the space kept over its first line
	}
	grown := 0.0 // how far the frame the text is in has grown, in the plan
	var out []float64
	nextPage := func() bool {
		if l := p.doc.Layout; l == nil || !l.FramesAhead {
			return false
		}
		page++
		frames = nil
		if l := p.doc.Layout; l != nil && l.Frames != nil {
			frames = l.Frames(page, p.restMaster)
		}
		if len(frames) == 0 {
			if l := p.doc.Layout; l != nil {
				frames = []Frame{{X: 72, Y: 72, W: l.W - 144, H: l.H - 144}}
			}
		}
		frame = 0
		if len(frames) == 0 {
			return false
		}
		y, atTop = frames[0].Y, true
		return true
	}
	return func(i int) float64 {
		for len(out) <= i {
			for frame < len(frames) {
				f := frames[frame]
				foot := f.Y + f.H
				if page == p.textPage() && frame == p.frame {
					foot += grown
				}
				short := atTop && foot-f.Y < lh && frame+1 < len(frames)
				if y+lh <= foot+0.01 && !short || atTop && !short {
					break
				}
				if f.Grow && page == p.textPage() && frame == p.frame && len(p.excl) == 0 && len(p.frames) == len(p.baseFrames) {
					give := 0.0
					for _, g := range frames[frame+1:] {
						give += g.H
					}
					if delta := min(y+lh-foot, give-grown); delta > 0 {
						grown += delta
						continue
					}
				}
				frame++
				if frame < len(frames) {
					y, atTop = frames[frame].Y, true
					if page == p.textPage() && frame > p.frame {
						y += grown // the frames below a grown one moved down
					}
				}
			}
			if frame >= len(frames) { // on to the next page's frames
				if !nextPage() {
					out = append(out, 0)
					continue
				}
				continue
			}
			out = append(out, frames[frame].W-now)
			y += lh
			atTop = false
		}
		return out[i]
	}
}

// lineHeight is a line's height: lh, or more for a picture taller than
// the letters (on the line's baseline, the line as high as it).
func lineHeight(line []piece, lh float64) float64 {
	h := lh
	for _, pc := range line {
		if pc.pic != nil && pc.ph > pc.st.size*1.2 {
			h = max(h, pc.ph+lh/2-0.45*pc.st.size)
		}
	}
	return h
}

// textBand is the height the flowing text took in a frame of the page:
// from Y0 to Y1 in its base frame Base.
type textBand struct {
	base   int
	y0, y1 float64
}

// band is the text's band in the frame it is in.
func (p *pdfWriter) band() textBand {
	b := 0
	if p.frame < len(p.frameBase) {
		b = p.frameBase[p.frame]
	}
	if p.atTop {
		return textBand{b, p.top, p.top}
	}
	return textBand{b, p.top, p.y}
}

// ink notes what a page's own float puts on it, for the page's fill: its
// whole box when it is painted (a fill, a border, a picture) or holds
// floats of its own (placed in it, not in its lines), else its text's
// height under its padding.
func (p *pdfWriter) ink(f *Float, x, y, w, h float64) {
	nested := slices.ContainsFunc(f.Blocks, func(b *Block) bool { return b.Float != nil })
	if f.Fill != nil || f.Gradient != nil || f.Border > 0 || f.Image != nil || nested {
		p.inked = append(p.inked, Frame{X: x, Y: y, W: w, H: h})
		return
	}
	if len(f.Blocks) == 0 {
		return
	}
	_, used := p.floatLines(f)
	top := y + f.Padding[0] + f.Border
	p.inked = append(p.inked, Frame{X: x, Y: top, W: w, H: max(min(used, y+h-top), 0)})
}

// covered is the height of the page's frames (before floats cut them)
// the text and the page's own floats' content cover together, summed
// over the frames, and the frames' height (0, 0: no float has content in
// them); and that coverage frame by frame, always, float or none: a
// frame's fill is its content's height over its own.
func (p *pdfWriter) covered() (covered, area float64, frames []FrameFill) {
	bands := append(slices.Clone(p.bands), p.band())
	for i, fr := range p.baseFrames {
		var spans [][2]float64
		for _, k := range p.inked {
			if k.X >= fr.X+fr.W || k.X+k.W <= fr.X {
				continue
			}
			if y0, y1 := max(k.Y, fr.Y), min(k.Y+k.H, fr.Y+fr.H); y1 > y0 {
				spans = append(spans, [2]float64{y0, y1})
			}
		}
		var text [][2]float64
		for _, b := range bands {
			if b.base == i && b.y1 > b.y0 {
				text = append(text, [2]float64{b.y0, b.y1})
			}
		}
		c := union(append(spans, text...))
		frames = append(frames, FrameFill{Covered: c, Area: fr.H})
		covered += c
		area += fr.H
	}
	if len(p.inked) == 0 || covered == 0 {
		return 0, 0, frames
	}
	return covered, area, frames
}

// union is the length the spans cover together.
func union(spans [][2]float64) float64 {
	if len(spans) == 0 {
		return 0
	}
	s := slices.Clone(spans)
	slices.SortFunc(s, func(a, b [2]float64) int { return cmp.Compare(a[0], b[0]) })
	n, cur := 0.0, s[0]
	for _, x := range s[1:] {
		if x[0] > cur[1] {
			n += cur[1] - cur[0]
			cur = x
			continue
		}
		cur[1] = max(cur[1], x[1])
	}
	return n + cur[1] - cur[0]
}
