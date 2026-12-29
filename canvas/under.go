package canvas

import "slices"

// Under is a place in a page's drawing (Doc.Here) that Doc.DrawUnder
// draws at later: under what was drawn after it. A box's background is
// drawn so, once its lines are laid out and its height known.
type Under struct {
	page          int // the page, from 1
	content, mark int // how much of its content and its marks were drawn
	done          bool
}

// Underer is a drawer that draws at a place drawn past (Doc).
type Underer interface {
	Here() *Under
	DrawUnder(u *Under, draw func())
}

// Here is the place drawn up to on the current page (nil: none, or
// within marked content, where nothing can go under).
func (d *Doc) Here() *Under {
	p := d.cur()
	if d.err != nil || p == nil || d.tags != nil && d.tags.rawDepth > 0 {
		return nil // within a raw span: nothing can go under
	}
	d.closeMarked() // the place is outside marked content; what follows reopens it
	if p.MarkedDepth() > 0 {
		return nil
	}
	u := &Under{page: d.page, content: p.Len()}
	if d.record {
		u.mark = len(d.recorded(d.page).Marks)
	}
	d.unders = append(d.unders, u)
	return u
}

// DrawUnder draws at u what draw draws (on u's page, in its graphics
// state of its own: q … Q, an artifact), under what was drawn after u;
// the places after it on the page move on by as much. u is spent.
func (d *Doc) DrawUnder(u *Under, draw func()) {
	if u == nil || u.done || d.err != nil {
		return
	}
	u.done = true
	defer func() { d.unders = slices.DeleteFunc(d.unders, func(v *Under) bool { return v == u }) }()
	if u.page < 1 || u.page > len(d.pdf.Pages()) {
		return
	}
	d.closeMarked() // what is spliced under must not cross marked content
	page, fill, stroke, lw := d.page, d.fill, d.draw, d.lineWidth
	d.page = u.page
	p := d.cur()
	var state contentState
	if s := d.contentStates[p]; s != nil {
		state = *s
	}
	from, marks := p.Len(), 0
	if d.record {
		marks = len(d.recorded(d.page).Marks)
	}
	p.Save()
	unknown := Ink{CMYK: true, C: -1} // (no colour is: each is set inside)
	d.contentStates[p] = &contentState{fill: unknown, stroke: unknown, lw: -1, set: true}
	raw := 0
	if d.tags != nil {
		raw = d.tags.rawDepth
	}
	draw()
	d.closeMarked() // the drawing under is whole in itself, spliced as it is
	if t := d.tags; t != nil {
		for t.rawDepth > raw {
			p.Raw("EMC")
			t.rawDepth--
			t.rawDebt++
		}
	}
	p.Restore()
	d.contentStates[p] = &state
	n := p.Len() - from
	p.Splice(u.content, from)
	m := 0
	if d.record {
		rp := d.recorded(d.page)
		m = len(rp.Marks) - marks
		drawn := slices.Clone(rp.Marks[marks:])
		rp.Marks = slices.Insert(rp.Marks[:marks], u.mark, drawn...)
	}
	for _, v := range d.unders { // the places at or after it moved on
		if v != u && v.page == u.page && v.content >= u.content {
			v.content += n
			v.mark += m
		}
	}
	d.page, d.fill, d.draw, d.lineWidth = page, fill, stroke, lw
}

// Forget spends u without drawing (a box drawn nowhere).
func (d *Doc) Forget(u *Under) {
	if u == nil {
		return
	}
	u.done = true
	d.unders = slices.DeleteFunc(d.unders, func(v *Under) bool { return v == u })
}
