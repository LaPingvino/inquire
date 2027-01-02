package render

import (
	"strings"

	"github.com/LaPingvino/inquire/canvas"

	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/typeset"
	"github.com/LaPingvino/inquire/units"
)

// TableStyle is the table style a table prints in: its own class when
// that is a table style, else "Table" (the default's), "" with neither.
func TableStyle(sheet *style.Sheet, b *model.Block) string {
	if s := b.Attr.Style(); s != "" && sheet.Has(style.Table, s) {
		return s
	}
	if sheet.Has(style.Table, "Table") {
		return "Table"
	}
	return ""
}

// tableLook is a simple table's look: its cells' text in the paragraph
// style the table stands in (Body) with its table style's text over it
// (font, size, colour, weight…), its style's padding, border and header
// weight, its columns' widths (columns=) and alignments.
func (r *renderer) tableLook(b *model.Block, def string) *typeset.TableLook {
	if def == "" {
		def = "Body"
	}
	text := resolveLine(r.b.Styles, def)
	var ts style.Props
	name := TableStyle(r.b.Styles, b)
	if name != "" {
		ts = r.b.Styles.Resolve(style.Table, name)
	}
	cell := style.Over(text, textOnly(ts))
	// the header row bold unless its table style says otherwise
	// (style.Props.HeaderIsBold: header-bold = false, or a weight of its
	// cells' own), as DOCX and ODT write it
	tl := &typeset.TableLook{Cell: LookOf(cell), HeaderPlain: name != "" && !ts.HeaderIsBold()}
	if ts.Padding != nil {
		box := ts.Padding.Box()
		tl.Padding = (*[4]float64)(&box)
	}
	if ts.Background != nil { // every cell's fill, the header row's too
		tl.CellFill = rgb(*ts.Background)
		tl.Fill = tl.CellFill
	}
	if ts.HeaderBackground != nil { // the header row's own tiles, over the cells'
		tl.Fill = rgb(*ts.HeaderBackground)
	}
	if ink := ts.HeaderInk(); ink != "" { // header text reads on its tiles
		tl.HeaderInk = rgb(ink)
	}
	if b.HasCellBackgrounds() { // a cell's own background, over its row's
		for _, row := range b.CellBackgrounds {
			var fills []*canvas.Ink
			for _, bg := range row {
				fills = append(fills, rgb(bg))
			}
			tl.CellFills = append(tl.CellFills, fills)
		}
	}
	if ts.Border != nil {
		if strings.TrimSpace(*ts.Border) == "none" {
			tl.Border = -1
		} else {
			w, c := border(*ts.Border)
			tl.Border, tl.Rule = w, &c
		}
	}
	tl.Cols = ColWidths(b.Attr.Get("columns"))
	for _, a := range b.Align {
		tl.Align = append(tl.Align, map[string]typeset.Align{"left": typeset.AlignLeft, "center": typeset.AlignCenter,
			"right": typeset.AlignRight}[a])
	}
	return tl
}

// textOnly are a table style's properties that are its cells' text's.
func textOnly(p style.Props) style.Props { return style.TableText(p) }

// ColWidths reads a table's columns= (units.Columns) for the
// typesetter.
func ColWidths(v string) []typeset.ColWidth {
	var out []typeset.ColWidth
	for _, c := range units.Columns(v) {
		out = append(out, typeset.ColWidth{Pt: c.Pt, Pct: c.Pct, Share: c.Share})
	}
	return out
}

// tableKeeps adds a table's keeps to its look: keep-together (its rows
// on one page when they fit on one) and keep-with-next, its own
// attributes' over its table style's.
func (r *renderer) tableKeeps(b *model.Block, l *typeset.Look) *typeset.Look {
	var p style.Props
	if name := TableStyle(r.b.Styles, b); name != "" {
		ts := r.b.Styles.Resolve(style.Table, name)
		p.KeepTogether, p.KeepWithNext = ts.KeepTogether, ts.KeepWithNext
	}
	if d, ok := style.Direct(b.Attr, false); ok {
		p = style.Over(p, d)
	}
	l.KeepTogether = p.KeepTogether != nil && *p.KeepTogether
	l.KeepWithNext = p.KeepWithNext != nil && *p.KeepWithNext
	return l
}
