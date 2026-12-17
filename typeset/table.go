// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package typeset

import (
	"fmt"
	"github.com/LaPingvino/inquire/canvas"
	"slices"
	"strings"

	"github.com/LaPingvino/inquire/pdfw"
)

// A simple table (Table): its cells' text in its look's (TableLook: its
// table style's) over the body text's, its columns as the document asks
// them (else as wide as their text needs, shared out when that is more
// than the text's width), a cell's text wrapped in its column (a word
// wider than it broken, and told: TraceOverflow), a row whole on a page,
// the header row kept with the first row under it and drawn again at
// the top of each page the table goes on to.

// tableDefaults are a table's look where its TableLook does not say.
var tableDefaults = TableLook{Border: 0.5, Rule: &tableRule, Fill: &tableFill}

// tableRule and tableFill are a table's rules and header row's colours
// when its style gives none.
var tableRule, tableFill = canvas.RGBInk(160, 160, 160), canvas.RGBInk(235, 235, 235)

// tableLook is a table's look, its defaults filled in.
func tableLook(b *Block) TableLook {
	tl := tableDefaults
	if b.TableLook == nil {
		return tl
	}
	own := *b.TableLook
	if own.Rule == nil {
		own.Rule = tl.Rule
	}
	if own.Fill == nil {
		own.Fill = tl.Fill
	}
	if own.Border == 0 {
		own.Border = tl.Border
	}
	return own
}

// padding is a table look's cells' padding (4 points each side by default).
func (tl TableLook) padding() [4]float64 {
	if tl.Padding != nil {
		return *tl.Padding
	}
	return [4]float64{4, 4, 4, 4}
}

// columnWidths are a table's columns' widths in avail: those the
// document gives (points, a share of the text's width) as given, the
// rest as wide as their text needs (with the padding beside it), shared
// out when that is more than what is left, and the columns given a
// weight (Share) what is left after them. Columns asked wider than the
// text all together are set narrower in proportion, and said (over).
func (p *pdfWriter) columnWidths(b *Block, cols int, avail float64, base style, pad [4]float64,
	tl TableLook) (widths []float64, over float64) {
	natural, least := p.naturalColumns(b, cols, base, pad, tl)
	widths = make([]float64, cols)
	fixed, weights := 0.0, 0.0
	var auto []int
	for c := range cols {
		var cw ColWidth
		if c < len(tl.Cols) {
			cw = tl.Cols[c]
		}
		switch {
		case cw.Pt > 0:
			widths[c] = cw.Pt
			fixed += cw.Pt
		case cw.Pct > 0:
			widths[c] = cw.Pct * avail
			fixed += widths[c]
		case cw.Share > 0:
			weights += cw.Share
		default:
			auto = append(auto, c)
		}
	}
	if fixed > avail+fits { // asked wider than the text: narrower, in proportion
		over = fixed
		for c := range widths {
			widths[c] *= avail / fixed
		}
		fixed = avail
	}
	rest := max(avail-fixed, 0)
	budget := rest // the columns as wide as their text: at most their share when weighted ones want room too
	if weights > 0 && len(auto) > 0 {
		budget = rest * float64(len(auto)) / (float64(len(auto)) + weights)
	}
	shareOut(widths, natural, least, auto, budget)
	if weights > 0 {
		left := rest
		for _, c := range auto {
			left -= widths[c]
		}
		for c := range cols {
			if c < len(tl.Cols) && tl.Cols[c].Pt <= 0 && tl.Cols[c].Pct <= 0 && tl.Cols[c].Share > 0 {
				widths[c] = max(left, 0) * tl.Cols[c].Share / weights
			}
		}
	}
	return widths, over
}

// naturalColumns are a table's columns' natural widths (their text on
// one line) and least (their widest word), with the padding beside it.
func (p *pdfWriter) naturalColumns(b *Block, cols int, base style, pad [4]float64, tl TableLook) (natural, least []float64) {
	natural, least = make([]float64, cols), make([]float64, cols)
	for ri, r := range b.Rows {
		for c, cell := range r {
			if b.CoveredAt(ri, c) {
				continue // a covered cell holds nothing
			}
			st := base
			st.bold = st.bold || ri == 0 && !b.Headless && !tl.HeaderPlain
			w, word := 0.0, 0.0
			sp := b.SpanAt(ri, c)
			for _, pc := range p.pieces(cell, st) {
				w += pc.w
				if pc.space || pc.brk || pc.tab {
					word = 0
					continue
				}
				word += pc.w
				if sp.Cols <= 1 { // a spanned cell's words wrap over its whole span
					least[c] = max(least[c], word+pad[1]+pad[3])
				}
			}
			if sp.Cols > 1 {
				// a spanned cell's text must fit over its columns
				// together: what they lack is shared over them
				need, have := w+pad[1]+pad[3], 0.0
				for k := c; k < min(c+sp.Cols, cols); k++ {
					have += natural[k]
				}
				if need > have {
					add := (need - have) / float64(sp.Cols)
					for k := c; k < min(c+sp.Cols, cols); k++ {
						natural[k] += add
					}
				}
				continue
			}
			natural[c] = max(natural[c], w+pad[1]+pad[3])
		}
	}
	return natural, least
}

// shareOut sets the columns cs as wide as their natural widths, shared
// out in avail when that is more: each at least its widest word (least)
// while those fit, the room over them shared in proportion to what each
// would want more.
func shareOut(widths, natural, least []float64, cs []int, avail float64) {
	total, floor := 0.0, 0.0
	for _, c := range cs {
		total += natural[c]
		floor += min(least[c], natural[c])
	}
	if total <= avail {
		for _, c := range cs {
			widths[c] = natural[c]
		}
		return
	}
	if floor > avail { // not even the words fit: in proportion to them
		for _, c := range cs {
			widths[c] = min(least[c], natural[c]) / floor * avail
		}
		return
	}
	want := total - floor // what the columns would want over their words
	for _, c := range cs {
		lo := min(least[c], natural[c])
		widths[c] = lo + (natural[c]-lo)/want*(avail-floor)
	}
}

// tableRow is a table's row laid out.
type tableRow struct {
	cells  [][][]piece
	rtl    []bool
	h      float64
	notes  []*note
	head   bool
	broken []string // the words of its cells broken to fit their column, by cell ("" none)
}

// table prints a table.
//
//nolint:gocyclo,funlen // one walk over the rows, each printed whole on a page
func (p *pdfWriter) table(b *Block, left float64) {
	cols := 0
	for _, r := range b.Rows {
		cols = max(cols, len(r))
	}
	if cols == 0 {
		return
	}
	tl := tableLook(b)
	pad := tl.padding()
	base := p.looked(style{size: textSize}, tl.Cell)
	lh := base.lineHeight()
	widths, over := p.columnWidths(b, cols, p.right-left, base, pad, tl)
	headStyle := base
	headStyle.bold = !tl.HeaderPlain || base.bold
	// a table read right to left (its first row's first letter) runs from
	// the right
	var first []piece
	for _, cell := range b.Rows[0] {
		first = append(first, p.pieces(cell, headStyle)...)
	}
	rtl := rtlPieces(first)
	rows := make([]tableRow, len(b.Rows))
	for ri, r := range b.Rows {
		row := tableRow{head: ri == 0 && !b.Headless, cells: make([][][]piece, cols), rtl: make([]bool, cols),
			broken: make([]string, cols), h: lh}
		st := base
		if row.head {
			st = headStyle
		}
		for c := range cols {
			var spans []Span
			if c < len(r) {
				spans = r[c]
			}
			if b.CoveredAt(ri, c) {
				continue // covered: no lines of its own (row.cells[c] stays nil)
			}
			ps := p.pieces(spans, st)
			inner := widths[c] - pad[1] - pad[3]
			if sp := b.SpanAt(ri, c); sp.Cols > 1 { // set across its columns together
				inner = -pad[1] - pad[3]
				for k := c; k < min(c+sp.Cols, cols); k++ {
					inner += widths[k]
				}
			}
			lines := p.lines(ps, inner)
			row.cells[c], row.rtl[c] = lines, rtlPieces(ps)
			row.broken[c] = brokenWords(lines, inner)
			ch := 0.0
			for _, line := range lines {
				ch += lineHeight(line, lh) // a picture's line as tall as the picture
			}
			row.h = max(row.h, ch)
			for _, line := range lines {
				for _, n := range refs(line) {
					if !slices.Contains(row.notes, n) {
						row.notes = append(row.notes, n)
					}
				}
			}
		}
		row.h += pad[0] + pad[2]
		rows[ri] = row
	}
	flowing := p.collect == nil && !p.fixed
	if over > 0 && flowing && !p.measuring {
		p.tellCell(-1, -1, fmt.Sprintf("its columns are asked %.0fpt wide together, the text is %.0fpt: set narrower in proportion",
			over, p.right-left), left, p.y, p.right-left, 0)
	}
	box := ""
	if len(b.Boxes) > 0 {
		box = b.Boxes[len(b.Boxes)-1]
	}
	emitRow := func(ri int, repeat bool) {
		row := rows[ri]
		h := row.h
		// the row's cells, in the structure: a header row's TH (for their
		// column), the rest TD; a header row drawn again is an artifact
		var cellEls []*pdfw.StructElem
		if !repeat {
			closeRow := p.open("TR")
			cellEls = make([]*pdfw.StructElem, cols)
			for c := range cellEls {
				if b.CoveredAt(ri, c) {
					continue // a span's covered cell is no element of its own
				}
				if row.head {
					cellEls[c] = p.tag.OpenStruct("TH")
					if cellEls[c] != nil {
						cellEls[c].Attrs = "<< /O /Table /Scope /Column >>"
					}
				} else {
					cellEls[c] = p.tag.OpenStruct("TD")
				}
				p.tag.CloseStruct()
			}
			closeRow()
		}
		p.traceHere(Trace{Kind: TraceRow, Row: ri, Rows: len(rows), Header: row.head, Repeat: repeat})
		notes := row.notes
		if repeat {
			notes = nil
		}
		p.emit(h, notes, func(top float64) {
			if repeat {
				art := p.tag.Artifacts(true)
				defer p.tag.Artifacts(art)
			}
			x := left
			if rtl { // its first column on the right, from the right edge (mirrored)
				x = p.left + p.right - left
			}
			if tl.Border > 0 {
				p.d.SetDrawInk(*tl.Rule)
				p.d.SetLineWidth(tl.Border)
			}
			for c := 0; c < cols; {
				sp := b.SpanAt(ri, c)
				cw := widths[c] // the cell's width: its columns' together
				if !b.CoveredAt(ri, c) && sp.Cols > 1 {
					cw = 0
					for k := c; k < min(c+sp.Cols, cols); k++ {
						cw += widths[k]
					}
				}
				if rtl {
					x -= cw
				}
				if b.CoveredAt(ri, c) { // nothing drawn: the origin's cell covers it
					if !rtl {
						x += cw
					}
					c++
					continue
				}
				switch {
				case row.head && tl.Border > 0:
					p.d.SetFillInk(*tl.Fill)
					p.d.Rect(x, top, cw, h, "FD")
				case row.head:
					p.d.SetFillInk(*tl.Fill)
					p.d.Rect(x, top, cw, h, "F")
				case tl.CellFill != nil && tl.Border > 0:
					p.d.SetFillInk(*tl.CellFill)
					p.d.Rect(x, top, cw, h, "FD")
				case tl.CellFill != nil:
					p.d.SetFillInk(*tl.CellFill)
					p.d.Rect(x, top, cw, h, "F")
				case tl.Border > 0:
					p.d.Rect(x, top, cw, h, "D")
				}
				y := top + pad[0]
				var was *pdfw.StructElem
				if cellEls != nil {
					was = p.tag.SetStruct(cellEls[c])
				}
				inner := cw - pad[1] - pad[3]
				var a Align
				if c < len(tl.Align) {
					a = tl.Align[c]
				}
				cellLines := row.cells[c]
				if a == AlignJustify { // on a copy: a repeated header is drawn again
					cellLines = make([][]piece, len(row.cells[c]))
					for i, line := range row.cells[c] {
						cellLines[i] = slices.Clone(line)
					}
					justify(cellLines, func(int) float64 { return inner })
				}
				for _, line := range cellLines {
					at := x + pad[3]
					lw := lineWidth(line)
					switch {
					case a == AlignCenter:
						at += (inner - lw) / 2
					case a == AlignRight || a == AlignDefault && row.rtl[c]: // set from the right
						at += inner - lw
					}
					tall := lineHeight(line, lh)
					p.drawLine(line, at, y+tall-lh, lh)
					y += tall
				}
				if cellEls != nil {
					p.tag.SetStruct(was)
				}
				if box != "" && !repeat {
					p.placed([]string{fmt.Sprintf("%s/r%dc%d", box, ri+1, c+1)}, x, top, cw, h)
				}
				if row.broken[c] != "" && !repeat {
					p.tellCell(ri, c, row.broken[c], x, top, cw, h)
				}
				if !rtl {
					x += cw
				}
				c += max(sp.Cols, 1)
			}
		})
	}
	heads := 0
	for heads < len(rows) && rows[heads].head {
		heads++
	}
	headH := 0.0
	for _, r := range rows[:heads] {
		headH += r.h
	}
	for ri := range rows {
		if flowing && heads > 0 && ri == 0 && len(rows) > heads { // the header with the first row under it
			p.keep(headH + rows[heads].h)
		}
		room := p.frameRoom()
		if flowing && heads > 0 && ri >= heads && !p.atTop && p.y+rows[ri].h > p.limit()+0.01 {
			p.advance(false) // on the next page, its header again first (if the row fits under it)
			if headH+rows[ri].h <= room+0.01 {
				for hi := range heads {
					emitRow(hi, true)
				}
			}
		}
		if flowing && rows[ri].h > room+0.01 && !p.measuring {
			p.tellCell(ri, -2, fmt.Sprintf("row %d is %.0fpt tall, a page holds %.0fpt: a row does not break, so it runs past the page's foot",
				ri+1, rows[ri].h, room), left, p.y, p.right-left, rows[ri].h)
		}
		emitRow(ri, false)
	}
}

// brokenWords are the words of a cell's lines broken to fit its width,
// and a picture wider than it ("" none), for a message.
func brokenWords(lines [][]piece, width float64) string {
	var out []string
	word := ""
	for _, line := range lines {
		if len(line) == 0 {
			continue
		}
		if word != "" { // the word goes on in this line
			word += line[0].text
			if len(line) == 1 && line[0].broken {
				continue
			}
			out = append(out, fmt.Sprintf("%q", word))
			word = ""
		}
		if last := line[len(line)-1]; last.broken {
			word = last.text
		}
		for _, pc := range line {
			if pc.pic != nil && pc.w > width+fits {
				out = append(out, fmt.Sprintf("a picture %.0fpt wide", pc.w))
			}
		}
	}
	if word != "" {
		out = append(out, fmt.Sprintf("%q", word))
	}
	return strings.Join(out, ", ")
}
