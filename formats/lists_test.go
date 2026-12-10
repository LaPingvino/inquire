package formats

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

// A list's numbering (letters, roman numerals), its marker and a bullet
// of its own come back from every format that can say them (041-lists).
func TestListNumberingCarried(t *testing.T) {
	src := "1. top\n   e) fifth letter\n   f) sixth letter\n2. second\n\n" +
		"Between.\n\n(iv) roman\n(v) next\n\nAfter.\n\n{bullet=➢}\n- arrow\n"
	type look struct {
		number, marker string
		start          int
	}
	want := []look{{"", ".", 1}, {"a", ")", 5}, {"i", "()", 4}}
	// formats and what they carry: number, marker, the bullet
	for _, c := range []struct {
		name                   string
		marker, bullet, nested bool
	}{
		{"docx", true, true, true},
		{"odt", true, true, true},
		{"html", true, true, true},
		{"epub", true, true, true},
		{"rtf", true, false, true},
		{"doc", true, false, true},
		{"fb2", true, false, true}, // marks written as text, read back as marks
	} {
		b, err := bundle.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		if b.Doc.Blocks[0].Children[0].Children[1].Attr.Has("number") {
			t.Fatal("source misread")
		}
		back := roundTrip(t, c.name, b)
		var lists []*model.Block
		model.Walk(back.Doc.Blocks, func(bl, _ *model.Block) bool {
			if bl.Kind == model.List {
				lists = append(lists, bl)
			}
			return true
		})
		if len(lists) != 4 {
			t.Errorf("%s: %d lists", c.name, len(lists))
			continue
		}
		for i, w := range want {
			l := lists[i]
			if !c.nested && i == 1 {
				continue
			}
			if l.Number != w.number || l.Start != w.start || c.marker && l.Marker != w.marker {
				t.Errorf("%s: list %d: number %q marker %q start %d, want %+v", c.name, i, l.Number, l.Marker, l.Start, w)
			}
		}
		if c.bullet && lists[3].Attr.Get("bullet") != "➢" {
			t.Errorf("%s: bullet %q", c.name, lists[3].Attr.Get("bullet"))
		}
	}
}

// In slides too: PowerPoint's buAutoNum types and buChar, Impress's list
// styles.
func TestSlideListNumbering(t *testing.T) {
	src := "+++\ntitle = \"Deck\"\n[meta]\nkind = \"slides\"\n+++\n# Deck\n\n## One\n\n1. top\n   a) first\n   b) second\n2. next\n\n## Two\n\n(iv) roman\n(v) next\n\n## Three\n\n{bullet=➢}\n- arrow\n- again\n"
	for _, name := range []string{"pptx", "odp"} {
		b, err := bundle.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		back := roundTrip(t, name, b)
		var got []string
		model.Walk(back.Doc.Blocks, func(bl, _ *model.Block) bool {
			if bl.Kind == model.List {
				got = append(got, bl.Number+bl.Marker+bl.Attr.Get("bullet"))
			}
			return true
		})
		want := []string{".", "a)", "i()", "-➢"}
		if strings.Join(got, " ") != strings.Join(want, " ") {
			t.Errorf("%s: lists %q, want %q\n%s", name, got, want, back.Content)
		}
	}
}
