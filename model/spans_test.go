package model

import "testing"

// A table's spans: the origin carries them, the cells under them are
// covered, and a table without spans reports none.
func TestCellSpans(t *testing.T) {
	b := &Block{Kind: Table, Rows: [][][]Inline{
		{{{Kind: Text, Text: "a"}}, {{Kind: Text, Text: "b"}}, {{Kind: Text, Text: "c"}}},
		{{{Kind: Text, Text: "wide"}}, {}, {{Kind: Text, Text: "d"}}},
		{{{Kind: Text, Text: "e"}}, {}, {{Kind: Text, Text: "f"}}},
	}, Spans: [][]CellSpan{
		{},
		{{Cols: 2, Rows: 2}},
	}}
	if !b.HasSpans() {
		t.Fatal("no spans seen")
	}
	if got := b.CellSpanAt(1, 0); got != (CellSpan{Cols: 2, Rows: 2}) {
		t.Errorf("span at origin = %v", got)
	}
	if got := b.CellSpanAt(0, 0); got != (CellSpan{Cols: 1, Rows: 1}) {
		t.Errorf("plain cell span = %v, want 1x1", got)
	}
	for _, rc := range [][2]int{{1, 1}, {2, 0}, {2, 1}} {
		if !b.Covered(rc[0], rc[1]) {
			t.Errorf("%v not covered", rc)
		}
		if or, oc := b.Origin(rc[0], rc[1]); or != 1 || oc != 0 {
			t.Errorf("origin of %v = %d,%d", rc, or, oc)
		}
	}
	for _, rc := range [][2]int{{0, 0}, {1, 0}, {1, 2}, {2, 2}} {
		if b.Covered(rc[0], rc[1]) {
			t.Errorf("%v covered, want not", rc)
		}
	}
	plain := &Block{Kind: Table, Rows: b.Rows}
	if plain.HasSpans() || plain.Covered(1, 1) {
		t.Error("a span-free table reports spans")
	}
	cp := CloneBlocks([]*Block{b})[0]
	cp.Spans[1][0].Cols = 9
	if b.Spans[1][0].Cols != 2 {
		t.Error("CloneBlocks shares the spans")
	}
}
