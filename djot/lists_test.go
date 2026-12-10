package djot

import (
	"testing"

	"github.com/LaPingvino/inquire/model"
)

// Djot's ordered list marks: letters, roman numerals, enclosed numbers;
// ambiguous marks settled by the next ones (docs/DESIGN.md §3.1).
func TestListNumbering(t *testing.T) {
	for _, c := range []struct {
		src, number, marker string
		start, items      int
	}{
		{"a. one\nb. two\n", "a", ".", 1, 2},
		{"A) one\nB) two\n", "A", ")", 1, 2},
		{"i. one\nii. two\n", "i", ".", 1, 2},
		{"IV. one\nV. two\n", "I", ".", 4, 2},
		{"(1) one\n(2) two\n", "", "()", 1, 2},
		{"(c) one\n", "i", "()", 100, 1}, // a roman letter alone: roman, as Djot reads it
		{"i. one\nj. two\n", "a", ".", 9, 2},      // j settles it: letters
		{"v) one\nvi) two\n", "i", ")", 5, 2},
		{"{number=a}\nc. one\nd. two\n", "a", ".", 3, 2},
	} {
		d := Parse(c.src)
		if len(d.Blocks) != 1 {
			t.Fatalf("%q: %d blocks", c.src, len(d.Blocks))
		}
		l := d.Blocks[0]
		if l.Kind != model.List || !l.Ordered || l.Number != c.number || l.Marker != c.marker || l.Start != c.start || len(l.Children) != c.items {
			t.Errorf("%q: got ordered=%v number=%q marker=%q start=%d items=%d", c.src, l.Ordered, l.Number, l.Marker, l.Start, len(l.Children))
		}
		if l.Attr.Has("number") {
			t.Errorf("%q: number= kept as an attribute", c.src)
		}
		if got := Write(d.Blocks); got != c.src {
			t.Errorf("%q: written back as %q", c.src, got)
		}
	}
	// a style change starts a new list
	if d := Parse("i) one\ni. two\n+ three\n* four\n"); len(d.Blocks) != 4 {
		t.Errorf("style changes: %d lists, want 4", len(d.Blocks))
	}
}

// A paragraph that starts like a lettered or roman mark stays a paragraph
// through a write and a read; in a paragraph's later line such a mark
// does not start a list.
func TestListMarkLikeParagraph(t *testing.T) {
	for _, s := range []string{"A. Lincoln was president.", "I. Overview", "(a) is a clause", "iv) four", "c. 1900"} {
		p := &model.Block{Kind: model.Para, Inlines: []model.Inline{model.T(s)}}
		out := Write([]*model.Block{p})
		d := Parse(out)
		if len(d.Blocks) != 1 || d.Blocks[0].Kind != model.Para || model.PlainText(d.Blocks[0].Inlines) != s {
			t.Errorf("%q written %q read back as %v", s, out, d.Blocks[0].Kind)
		}
	}
	d := Parse("Designed by\nI. M. Pei.\n")
	if len(d.Blocks) != 1 || d.Blocks[0].Kind != model.Para {
		t.Errorf("a roman-looking line in a paragraph started a block")
	}
}

// Two lists of the same kind next to each other are told apart in the
// text (a blank line alone continues a Djot list).
func TestAdjacentListsStayApart(t *testing.T) {
	mk := func(start int, number string, texts ...string) *model.Block {
		l := &model.Block{Kind: model.List, Ordered: true, Start: start, Number: number, Marker: "."}
		for _, x := range texts {
			l.Children = append(l.Children, &model.Block{Kind: model.Item, Children: []*model.Block{{Kind: model.Para, Inlines: []model.Inline{model.T(x)}}}})
		}
		return l
	}
	bullets := func() *model.Block {
		l := mk(0, "", "x")
		l.Ordered, l.Marker = false, "-"
		return l
	}
	for _, pair := range [][2]*model.Block{
		{mk(1, "", "one", "two"), mk(4, "", "four", "five")},
		{mk(1, "a", "a", "b"), mk(3, "a", "c")},
		{bullets(), bullets()},
	} {
		out := Write(pair[:])
		d := Parse(out)
		if len(d.Blocks) != 2 {
			t.Errorf("%q read back as %d blocks", out, len(d.Blocks))
			continue
		}
		if d.Blocks[1].Start != pair[1].Start || d.Blocks[1].Number != pair[1].Number {
			t.Errorf("%q: second list start %d number %q", out, d.Blocks[1].Start, d.Blocks[1].Number)
		}
		if again := Write(d.Blocks); again != out {
			t.Errorf("not stable: %q then %q", out, again)
		}
	}
	// and Djot's rule stands: a blank line between items continues the list
	if d := Parse("1. a\n2. b\n\n4. c\n"); len(d.Blocks) != 1 || !d.Blocks[0].Loose {
		t.Errorf("blank line between items: %d blocks", len(d.Blocks))
	}
}
