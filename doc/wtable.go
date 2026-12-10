package doc

import (
	"math"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// A table is written as Word 97 has it: each cell's paragraphs, the last
// ended by a cell mark, all in the table; then the row's end mark, whose
// paragraph carries the row's definition (its cells' edges and borders).
// A cell's nested table is written as paragraphs in the cell.

// brc is a border as Word 97 has it (Brc80): width in eighths of a
// point, single line, colour index; zero is none.
type brc [4]byte

// borderOf reads "0.5pt #999999" ("none", "": no border).
func borderOf(s string) brc {
	var b brc
	for _, f := range strings.Fields(s) {
		switch {
		case f == "none" || f == "0":
			return brc{}
		case strings.HasPrefix(f, "#"):
			var g grpprl
			color(&g, f)
			if len(g) > 2 {
				b[2] = g[2]
			}
		default:
			if pt, err := units.ParseLength(f); err == nil {
				b[0] = byte(min(max(math.Round(pt*8), 2), 255))
			}
		}
	}
	if b[0] == 0 && b[2] == 0 {
		return brc{}
	}
	if b[0] == 0 {
		b[0] = 4
	}
	b[1] = 1
	return b
}

// rowDef is the row's end mark's properties: in the table, the row's
// end, its cells (TDefTable: their edges from the margin, their borders),
// the half gap between them, a header row.
func rowDef(edges []int, borders []brc, gap int, header bool) []byte {
	var g grpprl
	g.b(sprmPFInTable, 1)
	g.b(sprmPFTtp, 1)
	g.w(sprmTDxaGapHalf, gap)
	if header {
		g.b(sprmTTableHeader, 1)
	}
	n := len(edges) - 1
	op := []byte{byte(n)}
	for _, e := range edges {
		op = le.AppendUint16(op, uint16(int16(e)))
	}
	for i := 0; i < n; i++ {
		tc := make([]byte, 20)
		b := borders[i]
		for k := 0; k < 4; k++ {
			copy(tc[4+k*4:], b[:])
		}
		op = append(op, tc...)
	}
	g.op(sprmTDefTable)
	g = le.AppendUint16(g, uint16(len(op)+1))
	return append(g, op...)
}

// cells writes a row: each cell's content (written by its function, a
// paragraph at least), then the row's end.
func (w *writer) row(cells []func(), edges []int, borders []brc, gap int, header bool) {
	for _, cell := range cells {
		start := len(w.text)
		cell()
		if len(w.text) == start || w.text[len(w.text)-1] != chPara {
			w.endPara(0, nil, ctx{inCell: true})
		}
		w.text[len(w.text)-1] = chCell
	}
	w.mark(chCell, 0, rowDef(edges, borders, gap, header))
}

// table writes a table of the content model: its cells' text one
// paragraph each, the columns as wide, borders as the table's style has
// them.
func (w *writer) table(bl *model.Block, c ctx) {
	if c.inCell {
		for _, r := range bl.Rows {
			var ins []model.Inline
			for i, cell := range r {
				if i > 0 {
					ins = append(ins, model.T(" "))
				}
				ins = append(ins, cell...)
			}
			w.para(0, nil, ins, c)
		}
		return
	}
	cols := 0
	for _, r := range bl.Rows {
		cols = max(cols, len(r))
	}
	if cols == 0 {
		return
	}
	tstyle := bl.Attr.Style()
	if tstyle == "" {
		tstyle = "Table"
	}
	tp := w.sheet.Resolve(style.Table, tstyle)
	border := brc{}
	if tp.Border != nil {
		border = borderOf(*tp.Border)
	}
	edges := []int{-108}
	borders := make([]brc, cols)
	for i := 1; i <= cols; i++ {
		edges = append(edges, -108+w.textW*i/cols)
		borders[i-1] = border
	}
	in := ctx{inCell: true}
	for ri, r := range bl.Rows {
		var cells []func()
		head := ri == 0 && bl.Header
		for ci := 0; ci < cols; ci++ {
			var g grpprl
			if ci < len(bl.Align) {
				if jc, ok := jcOf[bl.Align[ci]]; ok && jc != 0 {
					g.b(sprmPJc80, jc)
				}
			}
			var ins []model.Inline
			if ci < len(r) {
				ins = r[ci]
			}
			if head && tp.HeaderBold != nil && *tp.HeaderBold {
				ins = []model.Inline{{Kind: model.Strong, Children: ins}}
			}
			cells = append(cells, func() { w.para(0, g, ins, in) })
		}
		w.row(cells, edges, borders, 108, head)
	}
}

// grid writes a grid table (a div of rows of cells, table=grid, row and
// cell): its columns' widths from columns="…", its cells' blocks, their
// borders from border=, the gap from padding=.
func (w *writer) grid(bl *model.Block, c ctx) {
	if c.inCell {
		for _, r := range bl.Children {
			for _, cell := range r.Children {
				w.blocks(cell.Children, c)
			}
		}
		return
	}
	cols := 0
	for _, r := range bl.Children {
		n := 0
		for _, cell := range r.Children {
			n += max(atoi(cell.Attr.Get("colspan")), 1)
		}
		cols = max(cols, n)
	}
	if cols == 0 {
		return
	}
	widths := make([]int, cols)
	given := strings.Fields(bl.Attr.Get("columns"))
	for i := range widths {
		widths[i] = w.textW / cols
		if i < len(given) {
			if f, err := units.ParseLength(given[i]); err == nil && f > 0 {
				widths[i] = tw(f)
			}
		}
	}
	gap := 108
	if v := bl.Attr.Get("padding"); v != "" {
		if f, err := units.ParseLength(v); err == nil {
			gap = tw(f)
		}
	}
	tborder := ""
	if st := bl.Attr.Style(); st != "" {
		if p := w.sheet.Resolve(style.Table, st); p.Border != nil {
			tborder = *p.Border
		}
	}
	headers := atoi(bl.Attr.Get("header-rows"))
	in := ctx{inCell: true}
	for ri, r := range bl.Children {
		edges := []int{-gap}
		var borders []brc
		var cells []func()
		col := 0
		for _, cell := range r.Children {
			span := max(atoi(cell.Attr.Get("colspan")), 1)
			wd := 0
			for k := col; k < min(col+span, cols); k++ {
				wd += widths[k]
			}
			col += span
			edges = append(edges, edges[len(edges)-1]+wd)
			b := cell.Attr.Get("border")
			if b == "" {
				b = tborder
			}
			borders = append(borders, borderOf(b))
			cells = append(cells, func() { w.blocks(cell.Children, in) })
		}
		if len(cells) == 0 {
			continue
		}
		w.row(cells, edges, borders, gap, ri < headers)
	}
}

func atoi(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}
