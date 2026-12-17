package sexpr

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/model"
)

func tx(s string) []model.Inline { return []model.Inline{{Kind: model.Text, Text: s}} }

func spanTable(spans [][]model.CellSpan) *model.Block {
	return &model.Block{Kind: model.Table, Header: true, Rows: [][][]model.Inline{
		{tx("a"), tx("b"), tx("c")},
		{tx("wide"), {}, tx("d")},
		{tx("e"), {}, tx("f")},
	}, Spans: spans}
}

// Spans are part of a table's .inqs form (:cols/:rows on the origin
// cell), round-trip whole, and leave a span-free table's form
// byte-identical to what it was.
func TestSpansRoundTrip(t *testing.T) {
	b := spanTable([][]model.CellSpan{{}, {{Cols: 2, Rows: 2}}})
	s := WriteDoc([]*model.Block{b})
	if !strings.Contains(s, ":cols 2") || !strings.Contains(s, ":rows 2") {
		t.Fatalf("spans not in the form:\n%s", s)
	}
	back, err := ReadDoc(s)
	if err != nil {
		t.Fatal(err)
	}
	if len(back) != 1 || !back[0].HasSpans() {
		t.Fatalf("spans lost: %+v", back)
	}
	if got := back[0].CellSpanAt(1, 0); got != (model.CellSpan{Cols: 2, Rows: 2}) {
		t.Errorf("span back = %v", got)
	}
	if !back[0].Covered(2, 1) {
		t.Error("covered cell not covered after the round trip")
	}
	plain := WriteDoc([]*model.Block{spanTable(nil)})
	if strings.Contains(plain, ":cols") || strings.Contains(plain, ":rows") {
		t.Errorf("a span-free table grew span fields:\n%s", plain)
	}
}
