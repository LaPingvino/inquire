package odf

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
)

// A table whose cells hold more than a line of text each (several
// paragraphs, pictures, merged cells, a look of their own) is a grid:
// nested divs, the table's (table=grid, its columns' widths), its rows'
// (table=row) and its cells' (table=cell, their spans and look), the
// cells' blocks read as a body's. The table is one unit: written over
// as a whole when anything in it changed.

// isGrid reports whether a block is a grid table's.
func isGrid(b *model.Block) bool {
	return b.Kind == model.Div && b.Attr.Get("table") == "grid"
}

// madeName is a name the writer gives a grid that has none (Grid1…):
// it is not read back as the grid's own.
var madeName = regexp.MustCompile(`^Grid[0-9]+$`)

// cellLooks are a cell's look as its table-cell-properties have it:
// the attributes and the ODF properties they come from.
var cellLooks = []struct{ key, prop string }{
	{"background", "background-color"},
	{"border", "border"}, {"border-top", "border-top"}, {"border-right", "border-right"},
	{"border-bottom", "border-bottom"}, {"border-left", "border-left"},
	{"padding", "padding"}, {"padding-top", "padding-top"}, {"padding-right", "padding-right"},
	{"padding-bottom", "padding-bottom"}, {"padding-left", "padding-left"},
}

// gridTable reads a table as a grid (ok false: it has what a grid does
// not keep, repeated cells). A table nested in a cell is read as the
// body's are, a grid in the cell's div.
func (r *reader) gridTable(e *office.Node) (item, bool) {
	rows, _, ok := rowsOf(e)
	if !ok {
		return item{}, false
	}
	tb := &model.Block{Kind: model.Div}
	if s := e.Get(Table, "style-name"); s != "" && s != "Table" && r.named["table/"+s] != nil {
		tb.Attr.Classes = []string{office.StyleName(s)}
	}
	tb.Attr.Set("table", "grid")
	if n := e.Get(Table, "name"); n != "" && !madeName.MatchString(n) {
		tb.Attr.Set("name", n)
	}
	if cols := r.columnWidths(e); cols != "" {
		tb.Attr.Set("columns", cols)
	}
	if n := len(e.Child(Table, "table-header-rows").Children(Table, "table-row")); n > 0 {
		tb.Attr.Set("header-rows", strconv.Itoa(n))
	}
	it := item{kind: "grid", block: tb}
	saved, savedIn, savedPrefix := r.entries, r.inFrame, r.prefix
	defer func() { r.entries, r.inFrame, r.prefix = saved, savedIn, savedPrefix }()
	r.inFrame = true // its pictures stay in their lines
	for _, tr := range rows {
		row := &model.Block{Kind: model.Div}
		row.Attr.Set("table", "row")
		if st := r.auto("table-row/" + tr.Get(Table, "style-name")); st != nil {
			rp := st.Child(Style, "table-row-properties")
			if l := readLen(rp.Get(Style, "row-height")); l != nil {
				row.Attr.Set("height", cmLen(l.Pt()))
			} else if l := readLen(rp.Get(Style, "min-row-height")); l != nil {
				row.Attr.Set("min-height", cmLen(l.Pt()))
			}
		}
		for _, tc := range tr.Elements() {
			switch {
			case tc.Is(Table, "covered-table-cell"):
				continue
			case !tc.Is(Table, "table-cell") || tc.Has(Table, "number-columns-repeated"):
				return item{}, false
			}
			cell, opaque, ok := r.gridCell(tc)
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

// gridCell reads a cell: its spans, its look, its blocks (without the
// ids the import would make for them: the table is one unit).
func (r *reader) gridCell(tc *office.Node) (*model.Block, []string, bool) {
	cell := &model.Block{Kind: model.Div}
	cell.Attr.Set("table", "cell")
	if n := atoi(tc.Get(Table, "number-columns-spanned")); n > 1 {
		cell.Attr.Set("colspan", strconv.Itoa(n))
	}
	if n := atoi(tc.Get(Table, "number-rows-spanned")); n > 1 {
		cell.Attr.Set("rowspan", strconv.Itoa(n))
	}
	if st := r.auto("table-cell/" + tc.Get(Table, "style-name")); st != nil {
		cp := st.Child(Style, "table-cell-properties")
		for _, l := range cellLooks {
			v := cp.Get(FO, l.prop)
			switch {
			case v == "" || v == "transparent":
			case strings.HasPrefix(l.key, "border"):
				if v != "none" {
					cell.Attr.Set(l.key, borderIn(v))
				} else if l.key != "border" {
					cell.Attr.Set(l.key, "none")
				}
			default:
				cell.Attr.Set(l.key, v)
			}
		}
		if v := cp.Get(Style, "vertical-align"); v == "middle" || v == "bottom" {
			cell.Attr.Set("valign", v)
		}
	}
	var opaque []string
	els := tc.Elements()
	items := make([]item, len(els))
	for i, el := range els {
		items[i] = r.element(el) // a table nested in the cell is a grid in its div
		items[i].slot, items[i].el = i, el
	}
	r.entries = nil
	cell.Children = r.group(items)
	for i, en := range r.entries {
		if en.made && i < len(cell.Children) {
			delete(r.used, cell.Children[i].Attr.ID)
			cell.Children[i].Attr.ID = ""
		}
		opaque = append(opaque, en.opaque...)
	}
	return cell, opaque, true
}

// columnWidths are a table's columns' widths ("2cm 4.5cm"; "" when one
// has none).
func (r *reader) columnWidths(e *office.Node) string {
	var ws []string
	var cols []*office.Node
	for _, k := range e.Elements() {
		switch {
		case k.Is(Table, "table-column"):
			cols = append(cols, k)
		case k.Is(Table, "table-columns"), k.Is(Table, "table-header-columns"):
			cols = append(cols, k.Children(Table, "table-column")...)
		}
	}
	for _, c := range cols {
		st := r.auto("table-column/" + c.Get(Table, "style-name"))
		l := readLen(st.Child(Style, "table-column-properties").Get(Style, "column-width"))
		if l == nil {
			return ""
		}
		for range max(atoi(c.Get(Table, "number-columns-repeated")), 1) {
			ws = append(ws, cmLen(l.Pt()))
		}
	}
	return strings.Join(ws, " ")
}

// gridXML writes a grid table: its columns, rows and cells with
// automatic styles for their widths and looks, the cells' blocks as the
// body's.
func (w *writer) gridXML(b *model.Block) string {
	var s strings.Builder
	name := b.Attr.Get("name")
	if name == "" {
		w.grids++
		name = fmt.Sprintf("Grid%d", w.grids)
	}
	ts := ""
	if st := b.Attr.Style(); st != "" {
		w.useStyle(style.Table, st)
		ts = ` table:style-name="` + office.Attr(st) + `"`
	}
	fmt.Fprintf(&s, `<table:table table:name="%s"%s>`, office.Attr(name), ts)
	cols := strings.Fields(b.Attr.Get("columns"))
	n := 0
	for _, row := range b.Children {
		c := 0
		for _, cell := range row.Children {
			c += max(atoi(cell.Attr.Get("colspan")), 1)
		}
		n = max(n, c)
	}
	for i := range n {
		inner := ""
		if i < len(cols) {
			if l := readLen(cols[i]); l != nil {
				inner = `<style:table-column-properties style:column-width="` + ptLen(l) + `"/>`
			}
		}
		if inner == "" {
			s.WriteString(`<table:table-column/>`)
			continue
		}
		fmt.Fprintf(&s, `<table:table-column table:style-name="%s"/>`, w.autoStyle("table-column", "", inner))
	}
	head := atoi(b.Attr.Get("header-rows"))
	for ri, row := range b.Children {
		if ri == 0 && head > 0 {
			s.WriteString("<table:table-header-rows>")
		}
		s.WriteString("<table:table-row" + w.rowStyle(row) + ">")
		for _, cell := range row.Children {
			s.WriteString(w.gridCellXML(cell, ruledBy(w.sheet, b)))
		}
		s.WriteString("</table:table-row>")
		if ri == min(head, len(b.Children))-1 {
			s.WriteString("</table:table-header-rows>")
		}
	}
	s.WriteString("</table:table>")
	return s.String()
}

// ruledBy is the border a grid's table style gives its cells ("" for
// none): ODF has no table style that rules cells, so the writer puts it
// on every cell without a border of its own (read back, those cells have
// it as theirs).
func ruledBy(sheet *style.Sheet, tb *model.Block) string {
	if st := tb.Attr.Style(); st != "" && sheet != nil && sheet.Has(style.Table, st) {
		if p := sheet.Resolve(style.Table, st); p.Border != nil {
			return *p.Border
		}
	}
	return ""
}

// sidesSet reports whether a cell has a border of its own on a side.
func sidesSet(cell *model.Block) bool {
	for _, kv := range cell.Attr.KV {
		if strings.HasPrefix(kv.Key, "border-") {
			return true
		}
	}
	return false
}

func (w *writer) gridCellXML(cell *model.Block, ruled string) string {
	var s, props strings.Builder
	if ruled != "" && cell.Attr.Get("border") == "" && !sidesSet(cell) {
		props.WriteString(` fo:border="` + office.Attr(cellBorder(ruled)) + `"`)
	}
	for _, l := range cellLooks {
		v := cell.Attr.Get(l.key)
		switch {
		case v == "":
		case strings.HasPrefix(l.key, "border") && v != "none":
			props.WriteString(` fo:` + l.prop + `="` + office.Attr(cellBorder(v)) + `"`)
		default:
			props.WriteString(` fo:` + l.prop + `="` + office.Attr(v) + `"`)
		}
	}
	if v := cell.Attr.Get("valign"); v != "" {
		props.WriteString(` style:vertical-align="` + office.Attr(v) + `"`)
	}
	s.WriteString("<table:table-cell")
	if props.Len() > 0 {
		s.WriteString(` table:style-name="` + w.autoStyle("table-cell", "", `<style:table-cell-properties`+props.String()+`/>`) + `"`)
	}
	span := max(atoi(cell.Attr.Get("colspan")), 1)
	if span > 1 {
		fmt.Fprintf(&s, ` table:number-columns-spanned="%d"`, span)
	}
	if rs := atoi(cell.Attr.Get("rowspan")); rs > 1 {
		fmt.Fprintf(&s, ` table:number-rows-spanned="%d"`, rs)
	}
	s.WriteString(` office:value-type="string">`)
	k := 0
	for _, c := range cell.Children {
		for _, u := range unitsOf(c) {
			s.WriteString(w.unitXML(u, nil))
			k++
		}
	}
	if k == 0 {
		s.WriteString("<text:p/>")
	}
	s.WriteString("</table:table-cell>")
	s.WriteString(strings.Repeat("<table:covered-table-cell/>", span-1))
	return s.String()
}

// rowStyle is a grid row's table:style-name attribute for its height
// ("" for none).
func (w *writer) rowStyle(row *model.Block) string {
	for _, k := range [][2]string{{"height", "row-height"}, {"min-height", "min-row-height"}} {
		if l := readLen(row.Attr.Get(k[0])); l != nil {
			return ` table:style-name="` + w.autoStyle("table-row", "", `<style:table-row-properties style:`+k[1]+`="`+ptLen(l)+`"/>`) + `"`
		}
	}
	return ""
}

// cellBorder is a border ("0.035cm #469fbe") as ODF has it, its width
// as written ("0.035cm solid #469fbe").
func cellBorder(s string) string {
	width, color := "0.5pt", "#000000"
	for _, f := range strings.Fields(s) {
		if strings.HasPrefix(f, "#") {
			color = f
		} else if readLen(f) != nil {
			width = f
		}
	}
	return width + " solid " + color
}
