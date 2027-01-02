// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package typeset

import (
	"fmt"
	"math"
	"strings"

	"github.com/LaPingvino/inquire/canvas"
)

// Box is a frame drawn round a block's lines in the text's flow (a
// paragraph's, a group's: a div's, a callout): one fill behind them all
// and the gaps between them, its borders, Padding inside them, its
// corners rounded by Radius. It moves with the text and breaks with it:
// at a page's or column's end the box is cut, its sides and fill going
// on in the next with its padding, the cut edges drawn without border or
// rounding (CSS's box-decoration-break: slice, the padding cloned).
// Badge is drawn over one of its corners, on its first part (a top
// corner) or its last (a bottom one).
type Box struct {
	Fill *canvas.Ink
	// Lines are its borders: top, right, bottom, left (W 0: none). A
	// border alike on all four sides is drawn round its corners; one on
	// some sides only (an accent bar) is drawn square.
	Lines   [4]GridLine
	Padding [4]float64 // top, right, bottom, left
	Radius  float64
	Badge   *Badge
}

// Badge is a mark drawn over a box's corner, its centre on the corner:
// Text (a glyph, a word) or Image, in a circle Size across filled with
// Fill (nil: no circle), the text in Color.
type Badge struct {
	Text  []Span
	Image *Image
	Size  float64 // across, in points (0: twice the text's size)
	Fill  *canvas.Ink
	Color *canvas.Ink
	// Corner is "top-left" (""), "top-right", "bottom-left" or
	// "bottom-right"
	Corner string
}

// inset is the room between the box's edges and its lines: top, right,
// bottom, left (its border and its padding).
func (b *Box) inset(side int) float64 { return b.Lines[side].W + b.Padding[side] }

// even reports whether the box's border is alike on all four sides.
func (b *Box) even() bool {
	l := b.Lines[0]
	return l.W > 0 && b.Lines[1] == l && b.Lines[2] == l && b.Lines[3] == l
}

// size is the badge's width across (twice its text's size by default).
func (g *Badge) size() float64 {
	if g.Size > 0 {
		return g.Size
	}
	return 2 * textSize
}

// bottom reports whether the badge goes on a bottom corner.
func (g *Badge) bottom() bool { return g.Corner == "bottom-left" || g.Corner == "bottom-right" }

// boxRun is a box being laid out: its lines are drawn where emit puts
// them, and the part of the box on each page or column (boxPart) is
// drawn under them once that part's last line is known (canvas.Under).
type boxRun struct {
	box *Box
	// rel and w are its outer left edge from the text's left (where it
	// starts) and its width; x0 its left in the coordinates of lines
	// collected (laidIn), drawn later shifted
	rel, w, x0 float64
	cut        float64 // what it takes off the text's right edge (inR)
	collected  bool    // laid out to be drawn later (a cell's, a frame's)
	part       *boxPart
	started    bool
	// cont: the next line starts a part on a new page or column, its
	// top at contTop (the padding cloned under it)
	cont    bool
	contTop float64
}

// boxPart is the part of a box on one page or column.
type boxPart struct {
	under              *canvas.Under
	d                  canvas.Drawer // the page itself (no shift)
	page               int
	x, top, bottom, lo float64 // lo: the most its bottom may reach (the page's foot)
	first              bool
}

// underer is the drawer a box is drawn under its lines with (the page
// itself), its shift (what a shifted drawer adds to x), and whether it
// can.
func underer(d canvas.Drawer) (canvas.Underer, canvas.Drawer, float64, bool) {
	dx := 0.0
	for {
		switch x := d.(type) {
		case shifted:
			d, dx = x.Drawer, dx+x.dx
		case canvas.Underer:
			return x, d, dx, true
		default:
			return nil, nil, 0, false
		}
	}
}

// boxOf is the box a look draws round its block: its Box, else one
// filled with its Background; nil: none.
func boxOf(l *Look) *Box {
	switch {
	case l == nil:
		return nil
	case l.Box != nil:
		return l.Box
	case l.Background != nil:
		return &Box{Fill: l.Background}
	}
	return nil
}

// boxGroup lays out a group drawn in a box (a div's, a callout): its
// space before and after outside the box, its indents too; its blocks
// inside, the first's space before and the last's after left out (the
// box's padding is the room there).
func (p *pdfWriter) boxGroup(b *Block, bx *Box, left float64, quoted, first bool) {
	look := b.Look
	p.gapTop(look, textSize*0.6, first)
	kids := b.Children
	if len(kids) > 0 && kids[0].Look != nil && kids[0].Look.SpaceBefore != nil {
		first := kids[0].Look
		was := first.SpaceBefore
		none := 0.0
		first.SpaceBefore = &none
		defer func() { first.SpaceBefore = was }()
	}
	if n := len(kids); n > 0 && kids[n-1].Look != nil && kids[n-1].Look.SpaceAfter != nil {
		last := kids[n-1].Look
		was := last.SpaceAfter
		none := 0.0
		last.SpaceAfter = &none
		defer func() { last.SpaceAfter = was }()
	}
	indent := left - p.left
	p.keepAhead(b, indent, quoted)
	left = p.left + indent // (keeping it may have gone on a column or page: see block's moved)
	p.tailKeep = 0         // (a group's own lines are its children's)
	l, r, _ := indents(look, left, p.right)
	firstH := textSize * leading
	if len(kids) > 0 && kids[0].Kind == Para {
		st := p.looked(style{size: textSize, italic: quoted}, kids[0].Look)
		firstH = st.lineHeight() * float64(min(orphansOf(kids[0].Look), 2))
	}
	run, l, _ := p.openBox(bx, l, r, firstH)
	inner := l + bx.inset(3) - p.left
	p.eachBlock(kids, func(i int, c *Block) { p.block(c, inner, quoted, i == 0) })
	p.closeBox(run)
}

// emitPad emits a box's top or bottom border/padding strip: tagged as
// neither text nor a line for keep-with-next / widow-orphan counting.
func (p *pdfWriter) emitPad(h float64, draw func(float64)) {
	was := p.tag.SetStruct(nil)
	p.emit(h, nil, draw)
	p.tag.SetStruct(was)
	if p.collect != nil && len(*p.collect) > 0 {
		(*p.collect)[len(*p.collect)-1].pad = true
	}
}

// openBox starts a box from left to right (its outer edges, in the text's
// coordinates): its top border and padding laid out as a line kept with
// first more (its first line or lines), its right inset taken off the
// text's width (inR) while its blocks are laid out. It returns the run
// and the box's outer left and right edges in the frame it now sits in
// (p.keep may have advanced to the next column or page). The run is
// closed by closeBox.
func (p *pdfWriter) openBox(b *Box, left, right, first float64) (*boxRun, float64, float64) {
	relL, relR := left-p.left, p.right-right
	top := b.inset(0)
	p.keep(top + first)
	left, right = p.left+relL, p.right-relR
	p.origin = p.left
	r := &boxRun{box: b, rel: relL, w: right - left, x0: left, collected: p.collect != nil}
	p.boxStack = append(p.boxStack, r)
	r.cut = max(p.right-(right-b.inset(1)), 0)
	p.inR += r.cut
	p.right -= r.cut
	if top > 0 || b.Badge != nil {
		p.emitPad(top, func(float64) {})
	}
	return r, left, right
}

// closeBox ends the box run r: its bottom padding and border (at a page's
// foot, as much of them as there is room for), its last part drawn.
func (p *pdfWriter) closeBox(r *boxRun) {
	bottom := r.box.inset(2)
	flowing := p.collect == nil && !p.fixed
	if flowing && !p.atTop && p.y+bottom > p.limit() {
		bottom = max(p.limit()-p.y, 0) // the padding cut at the page's foot, not a sliver on the next
	}
	end := func(float64) { r.close(p, true) }
	if bottom > 0 || !flowing {
		p.emitPad(bottom, end)
	} else if !p.measuring {
		r.close(p, true)
	}
	p.boxStack = p.boxStack[:len(p.boxStack)-1]
	p.inR -= r.cut
	p.right += r.cut
}

// asideBoxes sets the boxes being laid out aside while something else is
// (a note, a margin note, a page's furniture, a frame's blocks), and is
// what puts them back.
func (p *pdfWriter) asideBoxes() func() {
	stack, inR := p.boxStack, p.inR
	p.boxStack, p.inR = nil, 0
	return func() { p.boxStack, p.inR = stack, inR }
}

// contBoxes, at the top of a page or column, starts the parts of the
// boxes the text is in that began before it: their padding cloned under
// the frame's top, the line pushed down by it.
func (p *pdfWriter) contBoxes() {
	for _, r := range p.boxStack {
		if !r.started || r.collected {
			continue
		}
		r.cont, r.contTop = true, p.y
		p.y += r.box.Padding[0]
	}
}

// line tells the run a line h high is drawn at y: a part is started for
// it (its place on the page kept to draw it under), or the part it is
// in reaches down to it; a line on another page or column, or up from
// the part's last, closes the part and starts another.
func (r *boxRun) line(p *pdfWriter, y, h float64) {
	if p.measuring {
		return
	}
	u, d, dx, ok := underer(p.d)
	if !ok {
		return
	}
	x := p.left + r.rel // (in the column the text has got to)
	if r.collected {
		x = r.x0 + dx
	}
	page := d.PageNo()
	if f := r.part; f != nil && (f.page != page || y < f.bottom-0.01 || math.Abs(x-f.x) > 0.01) {
		r.close(p, false)
	}
	if r.part == nil {
		top := y
		if r.cont {
			top, r.cont = r.contTop, false
		}
		lo := math.Inf(1)
		if !r.collected && p.collect == nil {
			lo = p.limit()
		}
		r.part = &boxPart{under: u.Here(), d: d, page: page, x: x, top: top, bottom: y + h, lo: lo, first: !r.started}
		if !r.started && r.box.Badge != nil && !r.box.Badge.bottom() {
			r.badge(p, d, x, top, 0)
		}
		r.started = true
	}
	r.part.bottom = max(r.part.bottom, y+h)
}

// close draws the run's part under its lines; last: the box ends in it.
func (r *boxRun) close(p *pdfWriter, last bool) {
	f := r.part
	if f == nil {
		return
	}
	r.part = nil
	u, ok := f.d.(canvas.Underer)
	if !ok || f.under == nil {
		return
	}
	bottom := f.bottom
	if !last && f.lo > bottom { // a part cut at the page's foot: its padding under its last line
		bottom = min(bottom+r.box.Padding[2], f.lo)
	}
	u.DrawUnder(f.under, func() { r.paint(f.d, f.x, f.top, r.w, bottom-f.top, !f.first, !last) })
	if last && r.box.Badge != nil && r.box.Badge.bottom() {
		r.badge(p, f.d, f.x, f.top, bottom-f.top)
	}
}

// paint draws a part of a box x, y, w, h on d: its fill, then its
// borders; an edge cut (openTop, openBottom: the box goes on over or
// under it) has neither border nor rounded corners.
func (r *boxRun) paint(d canvas.Drawer, x, y, w, h float64, openTop, openBottom bool) {
	b := r.box
	rad := min(b.Radius, w/2)
	// a rounded box cut: drawn whole past the cut, clipped to the part
	ext, ey := 0.0, y
	if rad > 0 && (openTop || openBottom) {
		ext = rad + b.Lines[0].W + 1
		if openTop {
			ey -= ext
		}
		if openTop && openBottom {
			ext *= 2
		}
	}
	clipped := false
	if ext > 0 {
		if c, dx, ok := clipper(d); ok {
			c.Clip(x+dx, y, w, h)
			clipped = true
		}
	}
	if b.Fill != nil {
		d.SetFillInk(*b.Fill)
		canvas.RoundedRect(d, x, ey, w, h+ext, rad, "F")
	}
	if b.even() {
		l := b.Lines[0]
		if !clipped && (openTop || openBottom) { // the sides alone, square
			r.bars(d, x, y, w, h, openTop, openBottom)
		} else {
			d.SetDrawInk(l.Color)
			d.SetLineWidth(l.W)
			canvas.RoundedRect(d, x+l.W/2, ey+l.W/2, w-l.W, h+ext-l.W, max(rad-l.W/2, 0), "D")
		}
	} else {
		r.bars(d, x, y, w, h, openTop, openBottom)
	}
	if clipped {
		if c, _, ok := clipper(d); ok {
			c.EndClip()
		}
	}
}

// bars draws a box part's borders each as a bar on its side's inside,
// square, none on an edge cut.
func (r *boxRun) bars(d canvas.Drawer, x, y, w, h float64, openTop, openBottom bool) {
	ls := r.box.Lines
	sides := [4][4]float64{
		{x, y, w, ls[0].W},
		{x + w - ls[1].W, y, ls[1].W, h},
		{x, y + h - ls[2].W, w, ls[2].W},
		{x, y, ls[3].W, h},
	}
	for i, l := range ls {
		if l.W <= 0 || i == 0 && openTop || i == 2 && openBottom {
			continue
		}
		d.SetFillInk(l.Color)
		d.Rect(sides[i][0], sides[i][1], sides[i][2], sides[i][3], "F")
	}
}

// badge draws the box's badge on d over its corner (the box x, y, w and
// h tall: a top corner's needs no height).
func (r *boxRun) badge(p *pdfWriter, d canvas.Drawer, x, y, h float64) {
	g := r.box.Badge
	s := g.size()
	cx, cy := x, y
	switch g.Corner {
	case "top-right":
		cx = x + r.w
	case "bottom-left":
		cy = y + h
	case "bottom-right":
		cx, cy = x+r.w, y+h
	}
	was := p.d
	p.d = d
	defer func() { p.d = was }()
	tagWas := p.tag.SetStruct(nil) // an ornament: not read
	defer p.tag.SetStruct(tagWas)
	if g.Fill != nil {
		d.SetFillInk(*g.Fill)
		d.RoundRect(cx-s/2, cy-s/2, s, s, s/2, "F")
	}
	if g.Image != nil {
		if pc := p.pic(g.Image); pc.err == nil {
			iw, ih := s, s
			if g.Fill != nil { // inside its circle
				iw, ih = s*0.7, s*0.7
			}
			if pc.w > 0 && pc.h > 0 { // its proportions kept
				if pc.w > pc.h {
					ih = iw * float64(pc.h) / float64(pc.w)
				} else {
					iw = ih * float64(pc.w) / float64(pc.h)
				}
			}
			p.drawPic(pc, cx-iw/2, cy-ih/2, iw, ih)
		}
	}
	if len(g.Text) > 0 {
		st := style{size: s * 0.55, bold: true}
		if g.Color != nil {
			st.color = *g.Color
		}
		ps := p.pieces(g.Text, p.resolved(st))
		for k := range ps {
			ps[k].w = p.width(ps[k])
		}
		lines := p.lines(ps, math.Inf(1))
		if len(lines) > 0 {
			line := lines[0]
			lh := st.size * 1.2
			p.drawLine(line, cx-lineWidth(line)/2, cy-lh/2+st.size*0.05, lh)
		}
		p.badgeLacks(d, g.Text)
	}
}

// badgeLacks says, once a badge text, the characters of a badge no font
// has (box_property: glyph_missing alone does not say it is the badge's):
// each prints as a box in its circle.
func (p *pdfWriter) badgeLacks(d canvas.Drawer, text []Span) {
	l, ok := d.(interface{ Lacks(string) []rune })
	if !ok {
		return
	}
	var all strings.Builder
	for _, s := range text {
		all.WriteString(s.Text)
	}
	t := all.String()
	if p.badgeSaid[t] {
		return
	}
	lacks := l.Lacks(t)
	if len(lacks) == 0 {
		return
	}
	if p.badgeSaid == nil {
		p.badgeSaid = map[string]bool{}
	}
	p.badgeSaid[t] = true
	p.doc.warn("box_property", fmt.Sprintf("badge = \"%s\": no font has %s, neither the text's nor any on this computer: "+
		"its circle shows a box; write a character a font has, or give a picture (badge-image)", t, named(lacks)))
}
