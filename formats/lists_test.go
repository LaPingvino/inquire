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

// A named list goes on with its numbering across what stands between,
// and the continuation comes back from every format that can say it:
// Word's shared numbering (DOCX, DOC, RTF), ODF's text:continue-list,
// HTML's start with the name beside it (docs/DESIGN.md §3.9).
func TestNamedListCarried(t *testing.T) {
	src := "{list=steps}\n1. Mix.\n2. Stir.\n\nBetween.\n\n{list=steps}\n3. Bake.\n4. Cool.\n\nAfter.\n\n1. Other.\n"
	for _, c := range []struct {
		name     string
		keepName bool // the name itself, not only that the lists are one
	}{{"docx", true}, {"odt", true}, {"rtf", true}, {"doc", false}, {"html", true}, {"epub", true}} {
		b, err := bundle.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		back := roundTrip(t, c.name, b)
		var lists []*model.Block
		for _, bl := range back.Doc.Blocks {
			if bl.Kind == model.List {
				lists = append(lists, bl)
			}
		}
		if len(lists) != 3 {
			t.Errorf("%s: %d lists\n%s", c.name, len(lists), back.Content)
			continue
		}
		a, z, o := lists[0], lists[1], lists[2]
		if z.Start != 3 || o.Start != 1 {
			t.Errorf("%s: starts %d, %d, %d\n%s", c.name, a.Start, z.Start, o.Start, back.Content)
		}
		if n := model.ListName(a); n == "" || model.ListName(z) != n || model.ListName(o) != "" {
			t.Errorf("%s: names %q %q %q", c.name, n, model.ListName(z), model.ListName(o))
		}
		if c.keepName && model.ListName(a) != "steps" {
			t.Errorf("%s: name %q", c.name, model.ListName(a))
		}
		if n := back.Numbers(); n.Continues[z] != a {
			t.Errorf("%s: the second list does not go on from the first", c.name)
		}
	}
}

// countersSrc numbers its headings by a counter (outline numbering), its
// captions by figure and its appendix by appendix (docs/DESIGN.md §3.9).
const countersSrc = `+++
[styles.numbering.chapters]
format = ["%1.", "%1.%2"]
headings = true
+++
# Intro

## Scope

{numbering=figure}
A cat.

# Method

{numbering=figure}
A dog.

{numbering=appendix}
# Data
`

// labels are a bundle's numbered blocks' labels with their text.
func labels(b *bundle.Bundle) []string {
	n := b.Numbers()
	var out []string
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
		if l, ok := n.Labels[bl]; ok {
			out = append(out, l+" "+model.PlainText(bl.Inlines))
		}
		return true
	})
	return out
}

// Headings' outline numbering and captions' numbers come back from the
// formats that have them: Word's numbering on headings and SEQ fields,
// ODF's outline and sequences.
func TestCountersCarried(t *testing.T) {
	b, err := bundle.Parse(countersSrc)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"1. Intro", "1.1 Scope", "Figure 1 A cat.", "2. Method", "Figure 2 A dog.", "Appendix A Data"}
	if got := labels(b); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("labels %q", got)
	}
	for _, name := range []string{"docx", "odt"} {
		b, _ := bundle.Parse(countersSrc)
		back := roundTrip(t, name, b)
		if got := labels(back); strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("%s: labels %q\n%s\n%s", name, got, back.Content, back.StylesTOML)
		}
	}
}
