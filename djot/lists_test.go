package djot

import (
	"fmt"
	"testing"

	"github.com/LaPingvino/inquire/model"
)

// Djot's ordered list marks: letters, roman numerals, enclosed numbers;
// ambiguous marks settled by the next ones (docs/DESIGN.md §3.1).
func TestListNumbering(t *testing.T) {
	for _, c := range []struct {
		src, number, marker string
		start, items        int
	}{
		{"a. one\nb. two\n", "a", ".", 1, 2},
		{"A) one\nB) two\n", "A", ")", 1, 2},
		{"i. one\nii. two\n", "i", ".", 1, 2},
		{"IV. one\nV. two\n", "I", ".", 4, 2},
		{"(1) one\n(2) two\n", "", "()", 1, 2},
		{"(c) one\n", "i", "()", 100, 1},     // a roman letter alone: roman, as Djot reads it
		{"i. one\nj. two\n", "a", ".", 9, 2}, // j settles it: letters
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
	// a blank line between items that go on continues the list (loose);
	// one whose number does not go on starts another (the marker rule)
	if d := Parse("1. a\n2. b\n\n3. c\n"); len(d.Blocks) != 1 || !d.Blocks[0].Loose {
		t.Errorf("blank line between items: %d blocks", len(d.Blocks))
	}
	if d := Parse("1. a\n2. b\n\n4. c\n"); len(d.Blocks) != 2 || d.Blocks[1].Start != 4 {
		t.Errorf("4. after 1. 2.: %d blocks", len(d.Blocks))
	}
}

// A sublist that does not start at its first number still nests under
// its item's text (a Word list continued at "e)").
func TestSublistFromLaterNumber(t *testing.T) {
	src := "1. top\n   e) sub\n   f) sub\n2. top\n   5. sub\n"
	d := Parse(src)
	if len(d.Blocks) != 1 || len(d.Blocks[0].Children) != 2 {
		t.Fatalf("%q: %d blocks", src, len(d.Blocks))
	}
	sub := d.Blocks[0].Children[0].Children
	if len(sub) != 2 || sub[1].Kind != model.List || sub[1].Start != 5 || sub[1].Number != model.LowerAlpha {
		t.Errorf("c) under 1. did not nest: %+v", sub)
	}
	if got := Write(d.Blocks); got != src {
		t.Errorf("written back as %q", got)
	}
	// and an item's wrapped line that looks like a mark stays text
	p := &model.Block{Kind: model.Para, Inlines: []model.Inline{model.T("top"), {Kind: model.SoftBreak}, model.T("3. not a list")}}
	l := &model.Block{Kind: model.List, Marker: "-", Children: []*model.Block{{Kind: model.Item, Children: []*model.Block{p}}}}
	out := Write([]*model.Block{l})
	back := Parse(out)
	if got := back.Blocks[0].Children[0].Children; len(got) != 1 || got[0].Kind != model.Para {
		t.Errorf("%q read back as %d blocks in the item", out, len(got))
	}
}

// A lettered sublist whose marks all read as roman numerals says it is
// lettered, and reads back so.
func TestAmbiguousSublist(t *testing.T) {
	sub := &model.Block{Kind: model.List, Ordered: true, Number: model.LowerAlpha, Start: 3, Marker: ")"}
	for _, x := range []string{"c", "d"} {
		sub.Children = append(sub.Children, &model.Block{Kind: model.Item, Children: []*model.Block{{Kind: model.Para, Inlines: []model.Inline{model.T(x)}}}})
	}
	top := &model.Block{Kind: model.List, Ordered: true, Marker: ".", Start: 1, Children: []*model.Block{{Kind: model.Item, Children: []*model.Block{
		{Kind: model.Para, Inlines: []model.Inline{model.T("top")}}, sub}}}}
	out := Write([]*model.Block{top})
	back := Parse(out).Blocks[0].Children[0].Children
	if len(back) != 2 || back[1].Number != model.LowerAlpha || back[1].Start != 3 || back[1].Attr.Has("number") {
		t.Fatalf("%q read back wrong", out)
	}
	if again := Write(Parse(out).Blocks); again != out {
		t.Errorf("not stable: %q then %q", out, again)
	}
}

// The marker rule (docs/DESIGN.md §3.1): at one level, a mark that does
// not go on from the last starts a list of its own, so every list reads
// the numbers it is written with; a blank line alone does not.
func TestMarkerRule(t *testing.T) {
	type want struct {
		number string
		start  int
		items  int
	}
	for _, c := range []struct {
		src   string
		lists []want
	}{
		{"1. one\n2. two\n\n4. four\n5. five\n", []want{{"", 1, 2}, {"", 4, 2}}},
		{"a. alpha\nb. beta\n\ni. roman\nii. roman\n", []want{{"a", 1, 2}, {"i", 1, 2}}},
		{"1. one\n\n2. two\n\n3. three\n", []want{{"", 1, 3}}},
		{"1. one\n2. two\n\n3. three\n", []want{{"", 1, 3}}},
		{"1. one\n\n1. two\n\n1. three\n", []want{{"", 1, 3}}},
		{"1. one\n3. three\n", []want{{"", 1, 1}, {"", 3, 1}}},
		{"1. one\n2. two\n\n{% a new list %}\n3. three\n", []want{{"", 1, 2}, {"", 3, 1}}},
		{"1. one\n\n   5. sub\n   6. sub\n2. two\n", []want{{"", 1, 2}}},
		{"h. one\ni. two\n", []want{{"a", 8, 2}}},
		{"iv. one\nv. two\n", []want{{"i", 4, 2}}},
		{"3) one\n4) two\n\n3) again\n", []want{{"", 3, 2}, {"", 3, 1}}},
	} {
		d := Parse(c.src)
		var got []want
		for _, b := range d.Blocks {
			if b.Kind == model.List {
				got = append(got, want{b.Number, b.Start, len(b.Children)})
			}
		}
		if fmt.Sprint(got) != fmt.Sprint(c.lists) {
			t.Errorf("%q: lists %v, want %v", c.src, got, c.lists)
			continue
		}
		// written, it reads back as the same lists
		back := Parse(Write(d.Blocks))
		var again []want
		for _, b := range back.Blocks {
			if b.Kind == model.List {
				again = append(again, want{b.Number, b.Start, len(b.Children)})
			}
		}
		if fmt.Sprint(again) != fmt.Sprint(c.lists) {
			t.Errorf("%q written as %q: lists %v", c.src, Write(d.Blocks), again)
		}
	}
}
