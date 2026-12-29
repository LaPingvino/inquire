package check

import (
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

func inBundle(b *model.Block) *bundle.Bundle {
	return &bundle.Bundle{Doc: &model.Doc{Blocks: []*model.Block{b}}}
}

func tx(s string) []model.Inline { return []model.Inline{{Kind: model.Text, Text: s}} }

func codes(ps []Problem) map[string]bool {
	out := map[string]bool{}
	for _, p := range ps {
		out[p.Code] = true
	}
	return out
}

// Span sanity: a span past the table's edge, two spans over one cell,
// and text in a covered cell are each named.
func TestSpanProblems(t *testing.T) {
	grid := [][][]model.Inline{
		{tx("a"), tx("b")},
		{tx("c"), tx("d")},
	}
	over := &model.Block{Kind: model.Table, Rows: grid, Spans: [][]model.CellSpan{{{Cols: 3}}}}
	if !codes(spanProblems(inBundle(over)))["span_overrun"] {
		t.Error("no span_overrun for a span past the edge")
	}
	both := &model.Block{Kind: model.Table, Rows: [][][]model.Inline{
		{tx("a"), tx("b"), tx("c")},
		{tx("d"), tx("e"), tx("f")},
	}, Spans: [][]model.CellSpan{{{Cols: 2}, {Cols: 2}}}}
	if !codes(spanProblems(inBundle(both)))["span_overlap"] {
		t.Error("no span_overlap for two spans over one cell")
	}
	text := &model.Block{Kind: model.Table, Rows: grid, Spans: [][]model.CellSpan{{{Cols: 2}}}}
	if !codes(spanProblems(inBundle(text)))["span_covered_text"] {
		t.Error("no span_covered_text for text in a covered cell")
	}
	ok := &model.Block{Kind: model.Table, Rows: [][][]model.Inline{
		{tx("a"), {}},
		{tx("b"), tx("c")},
	}, Spans: [][]model.CellSpan{{{Cols: 2}}}}
	if ps := spanProblems(inBundle(ok)); len(ps) != 0 {
		t.Errorf("a sound span warned: %v", ps)
	}
}
