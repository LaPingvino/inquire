package spec

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/model"
)

func TestSelectorParse(t *testing.T) {
	for _, good := range []string{
		"para", "heading", "#intro", ".warning", ".warning.reviewed",
		"heading.chapter", "para#intro", "Title", `"Single tickets"`,
		`heading "Intro" para`, "div.chapter para", "picture, table",
		"heading#part-one.lead",
	} {
		if _, err := parseSelector(good); err != nil {
			t.Errorf("parseSelector(%q): %v", good, err)
		}
	}
	for _, bad := range []string{"", " ", "#", ".", "para#", `"unterminated`, "para,", ",para", "para > p"} {
		if _, err := parseSelector(bad); err == nil {
			t.Errorf("parseSelector(%q) passed, want an error", bad)
		}
	}
	if _, err := parseSelector("para > p"); err == nil || !strings.Contains(err.Error(), "para > p") {
		t.Errorf("the error must name the selector, got %v", err)
	}
}

func blk(kind model.Kind, id, style string, classes []string, text string, kids ...*model.Block) *model.Block {
	b := &model.Block{Kind: kind}
	if id != "" || style != "" || len(classes) > 0 {
		cs := classes
		if style != "" {
			cs = append([]string{style}, cs...)
		}
		b.Attr = model.Attr{ID: id, Classes: cs}
	}
	if text != "" {
		b.Inlines = []model.Inline{{Kind: model.Text, Text: text}}
	}
	b.Children = kids
	return b
}

func fixtureIndex() *index {
	h1 := blk(model.Heading, "chap", "", nil, "Chapter")
	h1.Level = 1
	warn := blk(model.Para, "", "Warning", []string{"reviewed"}, "Careful now")
	plain := blk(model.Para, "", "", nil, "Just words")
	h2 := blk(model.Heading, "sec", "", nil, "Section")
	h2.Level = 2
	inSec := blk(model.Para, "", "", []string{"draft"}, "Draft words")
	div := blk(model.Div, "", "", []string{"chapter"}, "", blk(model.Para, "inner", "", nil, "Inside"))
	return buildIndex([]*model.Block{h1, warn, plain, div, h2, inSec}, nil)
}

func TestSelectorMatch(t *testing.T) {
	ix := fixtureIndex()
	count := func(sel string) int {
		s, err := parseSelector(sel)
		if err != nil {
			t.Fatal(err)
		}
		return len(ix.selectAll(s))
	}
	for sel, want := range map[string]int{
		"para":                 4, // warn, plain, inSec, inner
		"heading":              2,
		"#chap":                1,
		".reviewed":            1,
		".warning":             0, // a class is not a style
		"Warning":              1, // a style name
		"para.reviewed":        1,
		"para.draft":           1,
		`"Section"`:            1,
		`heading "Section" para`: 1, // the section's paragraphs
		"div.chapter para":     1, // the descendant combinator over the tree
		"div para":             1,
		"#inner":               1,
		"table, #sec":          1,
		"para, heading":        6,
	} {
		if got := count(sel); got != want {
			t.Errorf("select %q: %d, want %d", sel, got, want)
		}
	}
}
