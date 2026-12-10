package render

import (
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/prose"
	"github.com/LaPingvino/inquire/units"
)

// grid is a grid table's div (table=grid) as a prose table whose cells
// hold blocks: its columns' widths, its rows' cells with their spans and
// looks.
func (r *renderer) grid(b *model.Block, def string) *prose.Block {
	g := &prose.Grid{}
	for _, c := range strings.Fields(b.Attr.Get("columns")) {
		l, _ := units.ParseLength(c)
		g.Cols = append(g.Cols, l)
	}
	g.Header, _ = strconv.Atoi(b.Attr.Get("header-rows"))
	for _, row := range b.Children {
		var rh prose.RowHeight
		if l, err := units.ParseLength(row.Attr.Get("height")); err == nil {
			rh = prose.RowHeight{H: l, Exact: true}
		} else if l, err := units.ParseLength(row.Attr.Get("min-height")); err == nil {
			rh = prose.RowHeight{H: l}
		}
		g.Heights = append(g.Heights, rh)
		var cells []prose.GridCell
		for _, c := range row.Children {
			cells = append(cells, r.gridCell(c, def))
		}
		g.Rows = append(g.Rows, cells)
	}
	return &prose.Block{Kind: prose.CellTable, Grid: g, Look: r.blockLook(b)}
}

func (r *renderer) gridCell(c *model.Block, def string) prose.GridCell {
	gc := prose.GridCell{Blocks: r.blocks(c.Children, def), Fill: rgb(c.Attr.Get("background")), VAlign: c.Attr.Get("valign")}
	gc.Span, _ = strconv.Atoi(c.Attr.Get("colspan"))
	gc.Rows, _ = strconv.Atoi(c.Attr.Get("rowspan"))
	all := c.Attr.Get("border")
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
