package style

import (
	"testing"

	"github.com/LaPingvino/inquire/units"
)

// A style sheet's reset (border none, padding 0, a transparent
// background) draws no box: an imported page's wrapper div stays a div,
// not a kept-together callout.
func TestHasBoxReset(t *testing.T) {
	none, transparent := "none", "transparent"
	zero := Padding("0")
	if HasBox(Props{Border: &none, Padding: &zero, Background: &transparent}) {
		t.Error("a reset is a box")
	}
	l, thin := units.Length(0), "0pt #000000"
	if HasBox(Props{PaddingLeft: &l, BorderLeft: &thin}) {
		t.Error("a zero side is a box")
	}
	bar, pad := "4pt #007a33", Padding("6pt")
	for _, p := range []Props{{BorderLeft: &bar}, {Padding: &pad}, {Background: &bar}} {
		if !HasBox(p) {
			t.Errorf("%+v is no box", p)
		}
	}
}

// The office mark keeps only what the file cannot say: an edit made in
// Word or LibreOffice to the border or padding is not undone on reading.
func TestBoxMarkTextOnlyTheRest(t *testing.T) {
	bar, pad, r := "4pt #007a33", Padding("6pt"), units.Length(4)
	badge := "!"
	got := BoxMarkText(Props{BorderLeft: &bar, Padding: &pad, Radius: &r, Badge: &badge})
	if got != "radius=4pt\nbadge=!" && got != "badge=!\nradius=4pt" {
		t.Errorf("mark %q, want the radius and badge only", got)
	}
	big := Padding("40pt")
	if BoxMarkText(Props{Padding: &big}) != "padding=40pt" {
		t.Errorf("padding past 31pt not kept: %q", BoxMarkText(Props{Padding: &big}))
	}
}
