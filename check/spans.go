package check

import (
	"fmt"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

// spanProblems are a table's span troubles: a span running past the
// table's edge, two spans covering the same cell, a covered cell
// holding text of its own (which no format can show: the origin's
// text stands for the whole span).
func spanProblems(b *bundle.Bundle) []Problem {
	var ps []Problem
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
		if bl.Kind != model.Table || !bl.HasSpans() {
			return true
		}
		at := ""
		if id := bl.ID(); id != "" {
			at = "#" + id
		}
		rows := len(bl.Rows)
		cover := map[[2]int][2]int{} // a covered cell → the origin covering it
		for r, row := range bl.Rows {
			for c := range row {
				s := bl.CellSpanAt(r, c)
				if s.Cols <= 1 && s.Rows <= 1 {
					continue
				}
				if r+s.Rows > rows || c+s.Cols > len(row) {
					ps = append(ps, Problem{Severity: Warning, Code: "span_overrun", Address: at,
						Message: fmt.Sprintf("table cell row %d, column %d spans %d×%d, past the table's %d rows and %d columns",
							r+1, c+1, s.Cols, s.Rows, rows, len(row))})
				}
				if o, ok := cover[[2]int{r, c}]; ok { // this span starts in another's
					ps = append(ps, Problem{Severity: Warning, Code: "span_overlap", Address: at,
						Message: fmt.Sprintf("table cell row %d, column %d starts a span inside the span of row %d, column %d",
							r+1, c+1, o[0]+1, o[1]+1)})
				}
				for dr := 0; dr < s.Rows && r+dr < rows; dr++ {
					for dc := 0; dc < s.Cols && c+dc < len(bl.Rows[r+dr]); dc++ {
						if dr == 0 && dc == 0 {
							continue
						}
						pos := [2]int{r + dr, c + dc}
						if o, ok := cover[pos]; ok {
							ps = append(ps, Problem{Severity: Warning, Code: "span_overlap", Address: at,
								Message: fmt.Sprintf("table cell row %d, column %d is covered by the spans of both row %d, column %d and row %d, column %d",
									pos[0]+1, pos[1]+1, o[0]+1, o[1]+1, r+1, c+1)})
						}
						cover[pos] = [2]int{r, c}
					}
				}
			}
		}
		for pos := range cover {
			if len(bl.Rows[pos[0]][pos[1]]) > 0 && model.PlainText(bl.Rows[pos[0]][pos[1]]) != "" {
				ps = append(ps, Problem{Severity: Warning, Code: "span_covered_text", Address: at,
					Message: fmt.Sprintf("table cell row %d, column %d is covered by a span and holds text (%q): only the span's first cell shows",
						pos[0]+1, pos[1]+1, model.PlainText(bl.Rows[pos[0]][pos[1]]))})
			}
		}
		return true
	})
	return ps
}
