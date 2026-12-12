// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package typeset

import "github.com/LaPingvino/inquire/pdfw"

// Grid is a table as a word processor has it: columns of set widths,
// cells that hold blocks (paragraphs, pictures) and have a look of their
// own. A row is as tall as its tallest cell.
type Grid struct {
	// Cols are the columns' widths in points (0: a share of what is
	// left); a grid wider than its text area is scaled down to it
	Cols []float64
	// Header is the number of header rows (TH in a tagged PDF)
	Header int
	Rows   [][]GridCell
	// Heights are the rows' heights, by row (none: as tall as their
	// cells)
	Heights []RowHeight
}

// RowHeight is a row's height: H exactly (its cells cut to it), or at
// least H.
type RowHeight struct {
	H     float64
	Exact bool
}

// GridCell is a grid's cell.
type GridCell struct {
	Span int // the columns it spans (0: one)
	// Rows is the rows it is merged over (0: one): the rows under it
	// leave its columns to it (it is drawn in its first)
	Rows   int
	Blocks []*Block
	Fill   *[3]int
	// Lines are its borders: top, right, bottom, left (W 0: none)
	Lines [4]GridLine
	// Padding is between its borders and its blocks: top, right, bottom,
	// left
	Padding [4]float64
	// VAlign is where its blocks stand in a taller row: "" (top),
	// "middle", "bottom"
	VAlign string
	// Box names the cell to a Layout's Placed ("": not told)
	Box string
}

// GridLine is a cell's border on one side.
type GridLine struct {
	W     float64
	Color [3]int
}

// gridWidths are a grid's columns' widths in a text area avail wide.
func gridWidths(g *Grid, avail float64) []float64 {
	n := len(g.Cols)
	for _, r := range g.Rows {
		c := 0
		for _, cell := range r {
			c += max(cell.Span, 1)
		}
		n = max(n, c)
	}
	ws := make([]float64, n)
	set, free := 0.0, 0
	for i := range ws {
		if i < len(g.Cols) && g.Cols[i] > 0 {
			ws[i] = g.Cols[i]
			set += ws[i]
		} else {
			free++
		}
	}
	if free > 0 {
		share := max(avail-set, 0) / float64(free)
		if share < 24 { // too narrow to read: every column a share
			for i := range ws {
				ws[i] = avail / float64(n)
			}
			return ws
		}
		for i := range ws {
			if ws[i] == 0 {
				ws[i] = share
			}
		}
		set = avail
	}
	if set > avail+0.5 {
		for i := range ws {
			ws[i] *= avail / set
		}
	}
	return ws
}

// gridCell is a cell laid out: its lines, their height, its place.
type gridCell struct {
	c     GridCell
	lines []footLine
	h     float64
	x, w  float64
	el    *pdfw.StructElem
}

// grid lays out a grid's rows, each a line of the text (a row goes on to
// the next page or column whole); its header rows are kept with the row
// under them and drawn again at the top of each page it goes on to.
//
//nolint:gocyclo,funlen // the rows laid out, then emitted
func (p *pdfWriter) grid(b *Block, left float64) {
	g := b.Grid
	if g == nil || len(g.Rows) == 0 {
		return
	}
	widths := gridWidths(g, p.right-left)
	under := map[int][2]int{} // columns a merged cell over has: rows left, span
	type laidRow struct {
		cells []gridCell
		h     float64
	}
	var rows []laidRow
	for ri, row := range g.Rows {
		closeRow := p.open("TR")
		var cells []gridCell
		x, col, h := left, 0, 0.0
		skip := func() { // the columns of cells merged over this row
			for m, ok := under[col]; ok && m[0] > 0; m, ok = under[col] {
				under[col] = [2]int{m[0] - 1, m[1]}
				for k := col; k < min(col+m[1], len(widths)); k++ {
					x += widths[k]
				}
				col += m[1]
			}
		}
		for _, c := range row {
			skip()
			n := max(c.Span, 1)
			if c.Rows > 1 {
				under[col] = [2]int{c.Rows - 1, n}
			}
			w := 0.0
			for k := col; k < min(col+n, len(widths)); k++ {
				w += widths[k]
			}
			col += n
			tag := "TD"
			if ri < g.Header {
				tag = "TH"
			}
			el := p.tag.OpenStruct(tag)
			inner := w - c.Padding[1] - c.Padding[3] - c.Lines[1].W - c.Lines[3].W
			lines, ch := p.laidIn(c.Blocks, max(inner, 1))
			p.tag.CloseStruct()
			cells = append(cells, gridCell{c, lines, ch, x, w, el})
			h = max(h, ch+c.Padding[0]+c.Padding[2]+c.Lines[0].W+c.Lines[2].W)
			x += w
		}
		closeRow()
		if ri < len(g.Heights) && g.Heights[ri].H > 0 {
			if g.Heights[ri].Exact {
				h = g.Heights[ri].H
			} else {
				h = max(h, g.Heights[ri].H)
			}
		}
		rows = append(rows, laidRow{cells, h})
	}
	heads := min(g.Header, len(rows))
	flowing := p.collect == nil && !p.fixed
	emitRow := func(ri int, repeat bool) {
		r := rows[ri]
		p.traceHere(Trace{Kind: TraceRow, Row: ri, Rows: len(rows), Header: ri < heads, Repeat: repeat})
		p.emit(r.h, nil, func(top float64) {
			if repeat { // drawn again: an artifact, read once
				art := p.tag.Artifacts(true)
				was := p.tag.SetStruct(nil)
				defer func() { p.tag.SetStruct(was); p.tag.Artifacts(art) }()
			}
			for _, gc := range r.cells {
				if repeat {
					gc.el, gc.c.Box = nil, ""
				}
				p.drawGridCell(gc, top, r.h)
			}
		})
	}
	headH := 0.0
	for _, r := range rows[:heads] {
		headH += r.h
	}
	for ri := range rows {
		if flowing && heads > 0 && ri == 0 && len(rows) > heads { // the header with the first row under it
			p.keep(headH + rows[heads].h)
		}
		if flowing && heads > 0 && ri >= heads && !p.atTop && p.y+rows[ri].h > p.limit()+0.01 {
			p.advance(false) // on the next page, its header again first
			for hi := range heads {
				emitRow(hi, true)
			}
		}
		emitRow(ri, false)
	}
}

// drawGridCell draws a cell laid out in a row h high from top.
func (p *pdfWriter) drawGridCell(gc gridCell, top, h float64) {
	c := gc.c
	if c.Box != "" {
		p.placed([]string{c.Box}, gc.x, top, gc.w, h)
	}
	if c.Fill != nil {
		p.d.SetFillColor(c.Fill[0], c.Fill[1], c.Fill[2])
		p.d.Rect(gc.x, top, gc.w, h, "F")
	}
	room := h - c.Padding[0] - c.Padding[2] - c.Lines[0].W - c.Lines[2].W
	y := top + c.Lines[0].W + c.Padding[0]
	switch c.VAlign {
	case "middle":
		y += max(room-gc.h, 0) / 2
	case "bottom":
		y += max(room-gc.h, 0)
	}
	was := p.tag.SetStruct(gc.el)
	d := p.d
	p.d = shifted{d, gc.x + c.Lines[3].W + c.Padding[3]}
	for i, l := range gc.lines {
		if i > 0 {
			y += l.gap
		}
		l.draw(y)
		y += l.h
	}
	p.d = d
	p.tag.SetStruct(was)
	// the borders: top, right, bottom, left, each on its side's inside
	sides := [4][4]float64{
		{gc.x, top, gc.w, c.Lines[0].W},
		{gc.x + gc.w - c.Lines[1].W, top, c.Lines[1].W, h},
		{gc.x, top + h - c.Lines[2].W, gc.w, c.Lines[2].W},
		{gc.x, top, c.Lines[3].W, h},
	}
	for i, l := range c.Lines {
		if l.W <= 0 {
			continue
		}
		p.d.SetFillColor(l.Color[0], l.Color[1], l.Color[2])
		p.d.Rect(sides[i][0], sides[i][1], sides[i][2], sides[i][3], "F")
	}
}

// cellBlocks are a CellTable's cells' blocks in order: what a writer
// with no such tables writes.
func cellBlocks(b *Block) []*Block {
	var out []*Block
	if b.Grid == nil {
		return nil
	}
	for _, r := range b.Grid.Rows {
		for _, c := range r {
			out = append(out, c.Blocks...)
		}
	}
	return out
}
