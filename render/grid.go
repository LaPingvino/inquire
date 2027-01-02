package render

import (
	"slices"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/typeset"
	"github.com/LaPingvino/inquire/units"
)

// grid is a grid table's div (table=grid) as a typeset table whose cells
// hold blocks: its columns' widths, its rows' cells with their spans and
// looks.
func (r *renderer) grid(b *model.Block, def string) *typeset.Block {
	g := &typeset.Grid{}
	for _, c := range strings.Fields(b.Attr.Get("columns")) {
		l, _ := units.ParseLength(c)
		g.Cols = append(g.Cols, l)
	}
	g.Header, _ = strconv.Atoi(b.Attr.Get("header-rows"))
	// the table style's border (Word's Table Grid) is every cell's that
	// has none of its own
	ruled := ""
	var ts style.Props // (its background and padding: every cell's that has none of its own)
	if st := b.Attr.Style(); st != "" && r.b.Styles.Has(style.Table, st) {
		ts = r.b.Styles.Resolve(style.Table, st)
		if ts.Border != nil {
			ruled = *ts.Border
		}
	}
	for ri, row := range b.Children {
		var rh typeset.RowHeight
		if l, err := units.ParseLength(row.Attr.Get("height")); err == nil {
			rh = typeset.RowHeight{H: l, Exact: true}
		} else if l, err := units.ParseLength(row.Attr.Get("min-height")); err == nil {
			rh = typeset.RowHeight{H: l}
		}
		g.Heights = append(g.Heights, rh)
		var cells []typeset.GridCell
		for _, c := range row.Children {
			gc := r.gridCell(c, def, ruled)
			if gc.Fill == nil && ri < g.Header && ts.HeaderBackground != nil {
				gc.Fill = rgb(*ts.HeaderBackground)
			}
			if gc.Fill == nil && ts.Background != nil {
				gc.Fill = rgb(*ts.Background)
			}
			if ts.Padding != nil && !slices.ContainsFunc(c.Attr.KV, func(kv model.KV) bool { return strings.HasPrefix(kv.Key, "padding") }) {
				gc.Padding = ts.Padding.Box()
			}
			if id := b.ID(); id != "" { // its box, as a simple table's cells' (Box)
				gc.Box = id + "/r" + strconv.Itoa(len(g.Rows)+1) + "c" + strconv.Itoa(len(cells)+1)
			}
			cells = append(cells, gc)
		}
		g.Rows = append(g.Rows, cells)
	}
	return &typeset.Block{Kind: typeset.CellTable, Grid: g, Look: r.tableKeeps(b, r.blockLook(b))}
}

func (r *renderer) gridCell(c *model.Block, def, ruled string) typeset.GridCell {
	gc := typeset.GridCell{Blocks: r.blocks(c.Children, def), Fill: rgb(c.Attr.Get("background")), VAlign: c.Attr.Get("valign")}
	gc.Span, _ = strconv.Atoi(c.Attr.Get("colspan"))
	gc.Rows, _ = strconv.Atoi(c.Attr.Get("rowspan"))
	all := c.Attr.Get("border")
	if all == "" && !slices.ContainsFunc(c.Attr.KV, func(kv model.KV) bool { return strings.HasPrefix(kv.Key, "border-") }) {
		all = ruled
	}
	for i, side := range []string{"top", "right", "bottom", "left"} {
		v := c.Attr.Get("border-" + side)
		if v == "" {
			v = all
		}
		if v != "" && v != "none" {
			gc.Lines[i].W, gc.Lines[i].Color = border(v)
		}
	}
	if box, err := units.ParseBox(c.Attr.Get("padding")); err == nil {
		gc.Padding = box
	}
	for i, side := range []string{"top", "right", "bottom", "left"} {
		if l, err := units.ParseLength(c.Attr.Get("padding-" + side)); err == nil {
			gc.Padding[i] = l
		}
	}
	return gc
}
