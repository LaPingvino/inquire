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
