package model

import (
	"slices"
	"testing"
)

// A PageBreak class is passed over for the style when a class follows it
// ({.PageBreak} on its own line before # Title {.Part}); SetStyle and
// Unstyled keep it.
func TestStyleAfterPageBreak(t *testing.T) {
	for _, c := range []struct {
		classes  []string
		style    string
		unstyled []string
	}{
		{nil, "", nil},
		{[]string{"PageBreak"}, "PageBreak", []string{}},
		{[]string{"PageBreak", "Gap"}, "Gap", []string{"PageBreak"}},
		{[]string{"Gap", "PageBreak"}, "Gap", []string{"PageBreak"}},
		{[]string{"PageBreak", "Gap", "x"}, "Gap", []string{"PageBreak", "x"}},
	} {
		a := Attr{Classes: c.classes}
		if a.Style() != c.style || !slices.Equal(a.Unstyled(), c.unstyled) {
			t.Errorf("%v: style %q, unstyled %v", c.classes, a.Style(), a.Unstyled())
		}
	}
	a := Attr{Classes: []string{"PageBreak", "Gap", "x"}}
	a.SetStyle("Part")
	if !slices.Equal(a.Classes, []string{"PageBreak", "Part", "x"}) {
		t.Errorf("SetStyle: %v", a.Classes)
	}
	a = Attr{Classes: []string{"PageBreak"}}
	a.SetStyle("Part")
	if !slices.Equal(a.Classes, []string{"PageBreak", "Part"}) {
		t.Errorf("SetStyle on a lone PageBreak: %v", a.Classes)
	}
	a.SetStyle("")
	if !slices.Equal(a.Classes, []string{"PageBreak"}) {
		t.Errorf("SetStyle(\"\"): %v", a.Classes)
	}
}

// leaders= takes one leader a level from the first listed (the last for
// the levels after); separator= puts its ornament between the groups by
// default, where separator-at says otherwise.
func TestTOCStyledAttrs(t *testing.T) {
	b := &Block{Kind: Div, Attr: Attr{Classes: []string{TOCClass}}}
	b.Attr.Set("levels", "2-4")
	b.Attr.Set("leaders", "none dots")
	b.Attr.Set("separator", "✦")
	toc := TOCOf(b)
	if toc.LeaderAt(2) != "" || toc.LeaderAt(3) != "." || toc.LeaderAt(4) != "." || toc.Leader != "" {
		t.Errorf("leaders: %+v", toc)
	}
	if toc.Separator != "✦" || !toc.SeparatorAt["groups"] || len(toc.SeparatorAt) != 1 {
		t.Errorf("separator: %+v", toc)
	}
	b.Attr.Set("leaders", "dashes")
	b.Attr.Set("separator-at", "title end")
	toc = TOCOf(b)
	if toc.LeaderAt(4) != "-" || toc.SeparatorAt["groups"] || !toc.SeparatorAt["title"] || !toc.SeparatorAt["end"] {
		t.Errorf("one leader, title and end: %+v", toc)
	}
	has := func(fam, n string) bool { return n == "TOCPage" || n == "TOCPage2" || n == "TOCSubtitle" }
	if p, s, pg, l := TOCLook(2, has); p != "TOC2" || s != "TOCSubtitle" || pg != "TOCPage2" || l != "" {
		t.Errorf("TOCLook(2): %s %s %s %s", p, s, pg, l)
	}
	if _, _, pg, _ := TOCLook(1, has); pg != "TOCPage" {
		t.Errorf("TOCLook(1) page: %s", pg)
	}
}
