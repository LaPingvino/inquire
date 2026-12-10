package render

import (
	"testing"

	"github.com/LaPingvino/inquire/model"
)

// A list's marks in the PDF are as it says: letters, roman numerals, the
// marker, a bullet of its own; plain numbers and bullets are left to the
// typesetter.
func TestListMarks(t *testing.T) {
	items := func(n int) []*model.Block {
		var out []*model.Block
		for range n {
			out = append(out, &model.Block{Kind: model.Item})
		}
		return out
	}
	arrow := &model.Block{Kind: model.List, Marker: "-", Children: items(2)}
	arrow.Attr.Set("bullet", "➢")
	font := &model.Block{Kind: model.List, Marker: "-", Children: items(1)}
	font.Attr.Set("bullet", "")
	font.Attr.Set("bullet-font", "Wingdings")
	for _, c := range []struct {
		l    *model.Block
		want []string
	}{
		{&model.Block{Kind: model.List, Ordered: true, Number: "a", Marker: ")", Start: 3, Children: items(2)}, []string{"c)", "d)"}},
		{&model.Block{Kind: model.List, Ordered: true, Number: "I", Marker: "()", Start: 4, Children: items(2)}, []string{"(IV)", "(V)"}},
		{&model.Block{Kind: model.List, Ordered: true, Marker: ".", Start: 1, Children: items(2)}, nil},
		{arrow, []string{"➢", "➢"}},
		{font, nil}, // the glyph needs its font: the usual bullet
	} {
		got := listMarks(c.l)
		if len(got) != len(c.want) {
			t.Errorf("%+v: %q, want %q", c.l, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%q, want %q", got, c.want)
			}
		}
	}
}
