package djot

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/model"
)

// In .dj a cell a span covers is written as the span's direction: >
// from the left, ^ from above; the origin keeps its text.
func TestSpanMarkers(t *testing.T) {
	src := "| a | b | c |\n|---|---|---|\n| wide | > | d |\n| ^ | ^ | f |\n"
	doc := Parse(src)
	var tb *model.Block
	for _, b := range doc.Blocks {
		if b.Kind == model.Table {
			tb = b
		}
	}
	if tb == nil || !tb.HasSpans() {
		t.Fatalf("no spans read: %+v", doc.Blocks)
	}
	if got := tb.CellSpanAt(1, 0); got != (model.CellSpan{Cols: 2, Rows: 2}) {
		t.Errorf("span = %v, want 2x2", got)
	}
	out := Write(doc.Blocks)
	if !strings.Contains(out, "| wide | > | d |") || !strings.Contains(out, "| ^ | > | f |") {
		t.Errorf("markers not written back:\n%s", out)
	}
	back := Parse(out)
	for _, b := range back.Blocks {
		if b.Kind == model.Table && b.CellSpanAt(1, 0) != (model.CellSpan{Cols: 2, Rows: 2}) {
			t.Errorf("round trip span = %v", b.CellSpanAt(1, 0))
		}
	}
}

// A > in the first column has nothing to its left: it is text (a
// cell that means the sign itself is written \>). A ^ alone spans
// down from the cell above it.
func TestSpanMarkerAlone(t *testing.T) {
	doc := Parse("| a | b |\n|---|---|\n| > | ^ |\n")
	for _, b := range doc.Blocks {
		if b.Kind == model.Table {
			if got := model.PlainText(b.Rows[1][0]); got != ">" {
				t.Errorf("first-column > = %q, want text", got)
			}
			if got := b.CellSpanAt(0, 1); got != (model.CellSpan{Cols: 1, Rows: 2}) {
				t.Errorf("lone ^: span at its origin = %v, want rows 2", got)
			}
			out := Write([]*model.Block{b})
			if !strings.Contains(out, `| \> | ^ |`) {
				t.Errorf("the literal > not escaped on write:\n%s", out)
			}
		}
	}
}
