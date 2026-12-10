package ooxml

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/units"
)

// A table whose cells do not map to a pipe table's (several paragraphs
// in a cell, merged cells) is a grid, as ODT's are (odf/grid.go): nested
// divs for the table, its rows and its cells, one unit for the
// passthrough.

func isGrid(b *model.Block) bool {
	return b.Kind == model.Div && b.Attr.Get("table") == "grid"
}

// placed is a row's cell with the grid column it starts in and the
// columns it spans.
type placed struct {
	col, span int
	tc        *office.Node
	// more are the cells a w:hMerge continues it into that hold
	// something: their blocks follow its own
	more []*office.Node
}

// rowCells are a row's cells with their columns, out of a grid of cols
// columns (0: not known). The cells a horizontal merge covers are not
// cells: a legacy w:hMerge's continuing cells widen the cell that starts
// it, and an empty cell that would push the row past the grid after a
// spanned cell is the covered cell some writers leave (Word and
// LibreOffice lay the row out without it).
func rowCells(tr *office.Node, cols int) []placed {
	var out []placed
	for _, tc := range tr.Children(W, "tc") {
		pr := tc.Child(W, "tcPr")
		span := max(atoiW(pr.Child(W, "gridSpan").Get(W, "val")), 1)
		if hm := pr.Child(W, "hMerge"); hm != nil && hm.Get(W, "val") != "restart" && len(out) > 0 {
			last := &out[len(out)-1]
			if last.tc.Path(W, "tcPr", "gridSpan") == nil { // (a gridSpan has its columns already)
				last.span += span
			}
			if !blankCell(tc) { // (Word shows the first cell's only; its text is kept with it)
				last.more = append(last.more, tc)
			}
			continue
		}
		out = append(out, placed{tc: tc, span: span})
	}
	width := 0
	for _, pc := range out {
		width += pc.span
	}
	for i := 1; cols > 0 && width > cols && i < len(out); i++ {
		if out[i-1].span > 1 && blankCell(out[i].tc) {
			width -= out[i].span
			out = append(out[:i], out[i+1:]...)
			i--
		}
	}
	col := 0
	for i := range out {
		out[i].col = col
		col += out[i].span
	}
	return out
}

// blankCell reports whether a cell holds nothing: no text, no picture
// or object.
func blankCell(tc *office.Node) bool {
	if strings.TrimSpace(tc.InnerText()) != "" {
		return false
	}
	for _, k := range []string{"drawing", "pict", "object", "tbl"} {
		if tc.Find(W, k) != nil {
			return false
		}
	}
	return true
}

func atoiW(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// twipsCm is a length in twips as centimetres, to the hundredth twips
// are about ("" if it is none).
func twipsCm(s string) string {
	pt, ok := twipsPt(s)
	if !ok {
		return ""
	}
	return strconv.FormatFloat(math.Round(pt/72*2.54*100)/100, 'f', -1, 64) + "cm"
}

// gridTable reads a table as a grid (ok false: a table without rows). A
// table nested in a cell is read as the body's are, a grid in the cell's
// div.
func (r *reader) gridTable(e *office.Node) (item, bool) {
	trs := e.Children(W, "tr")
	if len(trs) == 0 {
		return item{}, false
	}
	tb := &model.Block{Kind: model.Div}
	// its style by name (Word's Table Grid too, when the file defines it:
	// its borders are the grid's)
	if s := office.StyleName(e.Path(W, "tblPr", "tblStyle").Get(W, "val")); s != "" && s != "Table" &&
		(s != "TableGrid" || r.styles[s] != nil && r.styles[s].typ == "table") {
		tb.Attr.Classes = []string{s}
	}
	tb.Attr.Set("table", "grid")
	var cols []string
	for _, g := range e.Path(W, "tblGrid").Children(W, "gridCol") {
		if c := twipsCm(g.Get(W, "w")); c != "" {
			cols = append(cols, c)
		}
	}
	if len(cols) > 0 {
		tb.Attr.Set("columns", strings.Join(cols, " "))
	}
	head := 0
	for head < len(trs) && trs[head].Path(W, "trPr", "tblHeader") != nil {
		head++
	}
	if head > 0 {
		tb.Attr.Set("header-rows", strconv.Itoa(head))
	}
	cells := make([][]placed, len(trs))
	for i, tr := range trs {
		cells[i] = rowCells(tr, len(e.Path(W, "tblGrid").Children(W, "gridCol")))
	}
	it := item{kind: "grid", block: tb}
	saved, savedPrefix := r.entries, r.prefix
	defer func() { r.entries, r.prefix = saved, savedPrefix }()
	for ri, tr := range trs {
		row := &model.Block{Kind: model.Div}
		row.Attr.Set("table", "row")
		rowHeight(tr, &row.Attr)
		for _, pc := range cells[ri] {
			vm := pc.tc.Path(W, "tcPr", "vMerge")
			if vm != nil && vm.Get(W, "val") != "restart" {
				continue // covered by the cell over it
			}
			rows := 1
			if vm != nil {
				rows += merged(cells, ri, pc.col)
			}
			cell, opaque, ok := r.gridCell(pc, rows)
			if !ok {
				return item{}, false
			}
			it.opaque = append(it.opaque, opaque...)
			row.Children = append(row.Children, cell)
		}
		tb.Children = append(tb.Children, row)
	}
	return it, true
}

// rowHeight sets a row's height (exact) or least height.
func rowHeight(tr *office.Node, a *model.Attr) {
	h := tr.Path(W, "trPr", "trHeight")
	if c := twipsCm(h.Get(W, "val")); c != "" {
		key := "min-height"
		if h.Get(W, "hRule") == "exact" {
			key = "height"
		}
		a.Set(key, c)
	}
}

// merged is how many rows under row ri continue the merged cell in
// column col.
func merged(cells [][]placed, ri, col int) int {
	n := 0
	for _, row := range cells[ri+1:] {
		found := false
		for _, pc := range row {
			if pc.col == col {
				vm := pc.tc.Path(W, "tcPr", "vMerge")
				found = vm != nil && vm.Get(W, "val") != "restart"
			}
		}
		if !found {
			break
		}
		n++
	}
	return n
}

// tcSides are a cell's sides in w:tcBorders' and w:tcMar's order: the
// element and the attribute's side, and the side's place in a padding
// box (top, right, bottom, left).
var tcSides = []struct {
	el, side string
	box      int
}{{"top", "top", 0}, {"left", "left", 3}, {"bottom", "bottom", 2}, {"right", "right", 1}}

// gridCell reads a cell (rows: the rows it is merged over): its spans,
// look and blocks.
func (r *reader) gridCell(pc placed, rows int) (*model.Block, []string, bool) {
	tc, span := pc.tc, pc.span
	cell := &model.Block{Kind: model.Div}
	cell.Attr.Set("table", "cell")
	pr := tc.Child(W, "tcPr")
	if span > 1 {
		cell.Attr.Set("colspan", strconv.Itoa(span))
	}
	if rows > 1 {
		cell.Attr.Set("rowspan", strconv.Itoa(rows))
	}
	cellLook(pr, &cell.Attr)
	var items []item
	var els []*office.Node
	for _, c := range append([]*office.Node{tc}, pc.more...) {
		els = append(els, c.Elements()...)
	}
	for i, k := range els {
		switch {
		case k.Is(W, "tcPr"), k.Name.Space == W && minor[k.Name.Local]:
			continue
		}
		it := r.element(k) // a paragraph, a table nested in the cell (a grid in its div), or what else the body has
		it.slot, it.el = i, k
		items = append(items, it)
	}
	r.entries = nil
	cell.Children = r.group(items)
	var opaque []string
	for i, en := range r.entries {
		if en.made && i < len(cell.Children) {
			delete(r.used, cell.Children[i].Attr.ID)
			cell.Children[i].Attr.ID = ""
		}
		opaque = append(opaque, en.opaque...)
	}
	if len(cell.Children) == 1 && cell.Children[0].Kind == model.Raw && cell.Children[0].Attr.Get("text") == "" {
		cell.Children = nil // an empty cell
	}
	return cell, opaque, true
}

// cellLook sets a cell's look from its w:tcPr: shading, borders,
// margins, vertical alignment.
func cellLook(pr *office.Node, a *model.Attr) {
	if c := getShd(pr); c != nil {
		a.Set("background", *c)
	}
	alt := map[string]string{"left": "start", "right": "end"}
	for _, s := range tcSides {
		b := pr.Path(W, "tcBorders", s.el)
		if b == nil {
			b = pr.Path(W, "tcBorders", alt[s.el])
		}
		if b == nil {
			continue
		}
		if v := b.Get(W, "val"); v == "nil" || v == "none" {
			a.Set("border-"+s.side, "none")
			continue
		}
		color := "#000000"
		if c := b.Get(W, "color"); c != "" && c != "auto" {
			color = "#" + strings.ToLower(c)
		}
		a.Set("border-"+s.side, strconv.FormatFloat(float64(max(atoiW(b.Get(W, "sz")), 2))/8, 'f', -1, 64)+"pt "+color)
	}
	for _, s := range tcSides {
		m := pr.Path(W, "tcMar", s.el)
		if m == nil {
			m = pr.Path(W, "tcMar", alt[s.el])
		}
		if c := twipsCm(m.Get(W, "w")); c != "" {
			a.Set("padding-"+s.side, c)
		}
	}
	switch pr.Child(W, "vAlign").Get(W, "val") {
	case "center":
		a.Set("valign", "middle")
	case "bottom":
		a.Set("valign", "bottom")
	}
}

// tcPr is a cell's properties: its width (its columns'), span, merge,
// borders, shading, margins, vertical alignment.
func tcPr(cell *model.Block, cols []int, col, span int) string {
	var s strings.Builder
	s.WriteString("<w:tcPr>")
	width := 0
	for k := col; k < min(col+span, len(cols)); k++ {
		width += cols[k]
	}
	if width > 0 {
		fmt.Fprintf(&s, `<w:tcW w:w="%d" w:type="dxa"/>`, width)
	}
	s.WriteString(spanXML(span))
	if atoiW(cell.Attr.Get("rowspan")) > 1 {
		s.WriteString(`<w:vMerge w:val="restart"/>`)
	}
	s.WriteString(tcBorders(cell))
	if bg := cell.Attr.Get("background"); bg != "" {
		s.WriteString(shd(&bg))
	}
	s.WriteString(tcMar(cell))
	switch cell.Attr.Get("valign") {
	case "middle":
		s.WriteString(`<w:vAlign w:val="center"/>`)
	case "bottom":
		s.WriteString(`<w:vAlign w:val="bottom"/>`)
	}
	s.WriteString("</w:tcPr>")
	return s.String()
}

// tcBorders is a cell's w:tcBorders ("" for none).
func tcBorders(cell *model.Block) string {
	var b strings.Builder
	for _, side := range tcSides {
		v := cell.Attr.Get("border-" + side.side)
		if v == "" {
			v = cell.Attr.Get("border")
		}
		switch v {
		case "":
		case "none":
			b.WriteString(`<w:` + side.el + ` w:val="nil"/>`)
		default:
			sz, color := borderSpec(v)
			fmt.Fprintf(&b, `<w:%s w:val="single" w:sz="%d" w:space="0" w:color="%s"/>`, side.el, sz, color)
		}
	}
	if b.Len() == 0 {
		return ""
	}
	return "<w:tcBorders>" + b.String() + "</w:tcBorders>"
}

// tcMar is a cell's padding as w:tcMar ("" for none).
func tcMar(cell *model.Block) string {
	var b strings.Builder
	box, _ := units.ParseBox(cell.Attr.Get("padding"))
	for _, side := range tcSides {
		v := int(math.Round(box[side.box] * 20))
		if t := tw(cell.Attr.Get("padding-" + side.side)); t > 0 {
			v = t
		}
		if v > 0 {
			fmt.Fprintf(&b, `<w:%s w:w="%d" w:type="dxa"/>`, side.el, v)
		}
	}
	if b.Len() == 0 {
		return ""
	}
	return "<w:tcMar>" + b.String() + "</w:tcMar>"
}

// tw is a length attribute in twips (0 for none).
func tw(s string) int {
	l, err := units.ParseLength(s)
	if err != nil {
		return 0
	}
	return int(math.Round(l * 20))
}

// gridXML writes a grid as a w:tbl: its columns, rows (their heights)
// and cells (spans, merges, looks), the cells' blocks as the body's.
func (w *writer) gridXML(b *model.Block) string {
	var s strings.Builder
	var cols []int
	total := 0
	for _, c := range strings.Fields(b.Attr.Get("columns")) {
		cols = append(cols, tw(c))
		total += tw(c)
	}
	s.WriteString("<w:tbl><w:tblPr>")
	if st := b.Attr.Style(); st != "" {
		w.useStyle("table", st)
		s.WriteString(`<w:tblStyle w:val="` + office.Attr(st) + `"/>`)
	}
	if total > 0 {
		fmt.Fprintf(&s, `<w:tblW w:w="%d" w:type="dxa"/><w:tblLayout w:type="fixed"/>`, total)
	} else {
		s.WriteString(`<w:tblW w:w="5000" w:type="pct"/>`)
	}
	s.WriteString(`<w:tblCellMar><w:left w:w="0" w:type="dxa"/><w:right w:w="0" w:type="dxa"/></w:tblCellMar></w:tblPr><w:tblGrid>`)
	for _, c := range cols {
		fmt.Fprintf(&s, `<w:gridCol w:w="%d"/>`, c)
	}
	s.WriteString("</w:tblGrid>")
	head := atoiW(b.Attr.Get("header-rows"))
	under := map[int][2]int{} // columns a merged cell over covers: rows left, span
	for ri, row := range b.Children {
		s.WriteString("<w:tr>" + trPr(row, ri < head))
		col := 0
		cover := func() {
			for {
				m, ok := under[col]
				if !ok || m[0] == 0 {
					return
				}
				fmt.Fprintf(&s, `<w:tc><w:tcPr>%s<w:vMerge/></w:tcPr><w:p/></w:tc>`, spanXML(m[1]))
				under[col] = [2]int{m[0] - 1, m[1]}
				col += m[1]
			}
		}
		for _, cell := range row.Children {
			cover()
			span := max(atoiW(cell.Attr.Get("colspan")), 1)
			w.gridCellXML(&s, cell, cols, col, span)
			if rs := atoiW(cell.Attr.Get("rowspan")); rs > 1 {
				under[col] = [2]int{rs - 1, span}
			}
			col += span
		}
		cover()
		s.WriteString("</w:tr>")
	}
	s.WriteString("</w:tbl>")
	return s.String()
}

func spanXML(n int) string {
	if n <= 1 {
		return ""
	}
	return fmt.Sprintf(`<w:gridSpan w:val="%d"/>`, n)
}

// trPr is a row's properties: a header's, its height.
func trPr(row *model.Block, header bool) string {
	var s strings.Builder
	if header {
		s.WriteString("<w:tblHeader/>")
	}
	if h := tw(row.Attr.Get("height")); h > 0 {
		fmt.Fprintf(&s, `<w:trHeight w:val="%d" w:hRule="exact"/>`, h)
	} else if h := tw(row.Attr.Get("min-height")); h > 0 {
		fmt.Fprintf(&s, `<w:trHeight w:val="%d" w:hRule="atLeast"/>`, h)
	}
	if s.Len() == 0 {
		return ""
	}
	return "<w:trPr>" + s.String() + "</w:trPr>"
}

func (w *writer) gridCellXML(s *strings.Builder, cell *model.Block, cols []int, col, span int) {
	s.WriteString("<w:tc>" + tcPr(cell, cols, col, span))
	last := ""
	waiting := w.pending
	w.pending = nil // frames waiting for a paragraph wait for one after the table
	defer func() { w.pending = waiting }()
	for _, c := range cell.Children {
		for _, u := range unitsOf(c) {
			x := w.unitXML(u, nil)
			s.WriteString(x)
			if x != "" {
				last = x
			}
		}
	}
	if !strings.HasSuffix(last, "</w:p>") && !strings.HasSuffix(last, "<w:p/>") {
		s.WriteString("<w:p/>") // a cell ends with a paragraph
	}
	s.WriteString("</w:tc>")
}
