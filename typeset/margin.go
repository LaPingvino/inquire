// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package typeset

// Margin notes (docs/DESIGN.md §5): a block's note printed in the
// page's margin beside its first line, its first baseline on the
// block's, outside (a recto's right, a verso's left), inside, left or
// right; a note that would overlap the one before it on that side of
// the page goes down under it.

// marginSide reports whether a note on side goes on the page's right:
// outside and inside follow the page's side (the PDF's odd pages are
// rectos).
func (p *pdfWriter) marginSide(side string) bool {
	recto := p.d.PageNo()%2 == 1
	switch side {
	case "left":
		return false
	case "right":
		return true
	case "inside":
		return !recto
	}
	return recto
}

// marginNote draws block b's margin note with its first baseline at
// base, on page's side the note asks.
func (p *pdfWriter) marginNote(b *Block, base float64) {
	n := b.MarginNote
	mn := p.doc.MarginNotes
	side := b.MarginSide
	if side == "" {
		side = mn.Side
	}
	onRight := p.marginSide(side)
	gap := mn.Gap
	if gap <= 0 {
		gap = 9
	}
	a := p.textArea()
	l, r := a.X, a.X+a.W
	margin := l
	if onRight {
		margin = p.pageW - r
	}
	w := mn.Width
	if w <= 0 {
		w = margin - 2*gap
	}
	w = max(w, 12)
	x := l - gap - w
	if onRight {
		x = r + gap
	}
	look := Look{}
	if n.Look != nil {
		look = *n.Look
	}
	if look.Align == AlignDefault { // toward the text
		look.Align = AlignRight
		if onRight {
			look.Align = AlignLeft
		}
	}
	note := *n
	note.Look = &look
	st := p.looked(style{size: textSize}, &look)
	top := base - st.lineHeight()/2 - 0.3*st.size // its first line's top, its baseline on base
	k := 0
	if onRight {
		k = 1
	}
	if p.noteFoot[k].page == p.d.PageNo() && top < p.noteFoot[k].y {
		top = p.noteFoot[k].y
	}
	saved := [5]float64{p.left, p.right, p.top, p.bottom, p.y}
	atTop, fixed, fresh, d, base0 := p.atTop, p.fixed, p.pageFresh, p.d, p.baseline
	for { // drawn where the page is, not shifted with a line moved to another frame
		s, ok := p.d.(shifted)
		if !ok {
			break
		}
		p.d = s.Drawer
	}
	boxes := p.boxes
	defer p.asideBoxes()()
	p.fixed, p.baseline, p.boxes = true, 0, nil // (the note's own boxes, not its paragraph's)
	p.setFrame(Frame{X: x, Y: top, W: w, H: p.pageH - top})
	p.blocks([]*Block{&note}, 0, false)
	p.noteFoot[k] = notesFoot{page: p.d.PageNo(), y: p.y + 2}
	p.left, p.right, p.top, p.bottom, p.y = saved[0], saved[1], saved[2], saved[3], saved[4]
	p.atTop, p.fixed, p.pageFresh, p.d, p.baseline, p.boxes = atTop, fixed, fresh, d, base0, boxes
}

// notesFoot is where the last margin note on a side of a page ends.
type notesFoot struct {
	page int
	y    float64
}

// noteWith has the next first line laid out draw b's margin note, if it
// has one (not in a note, a fixed frame, nor while measuring).
func (p *pdfWriter) noteWith(b *Block) {
	if b.MarginNote != nil && p.collect == nil && !p.fixed {
		p.margin = b
	}
}
