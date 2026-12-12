package office

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// FlatView gives a format with RGB only the stand-ins and a gradient's
// first colour, said; keepCMYK keeps the CMYK colours as given.
func TestFlatView(t *testing.T) {
	b, err := bundle.Parse("+++\n[layout.page]\nbackground = \"linear-gradient(cmyk(0, 0, 0, 100%), #ffffff)\"\n" +
		"[styles.paragraph.Normal]\ncolor = \"cmyk(0, 100%, 100%, 0)\"\n+++\nText.\n")
	if err != nil {
		t.Fatal(err)
	}
	f, losses := FlatView(b, "HTML", false)
	if c := f.Styles.Get("paragraph", "Normal").Color; c == nil || *c != "#ff0000" || f.Layout.Page.Background != "#000000" {
		t.Errorf("flat: color %v, background %q", c, f.Layout.Page.Background)
	}
	if l := strings.Join(losses, "\n"); !strings.Contains(l, "1 gradient") || !strings.Contains(l, "CMYK colour") {
		t.Errorf("losses %q", l)
	}
	k, _ := FlatView(b, "Scribus", true)
	if c := k.Styles.Get("paragraph", "Normal").Color; c == nil || *c != "cmyk(0, 100%, 100%, 0)" ||
		k.Layout.Page.Background != "cmyk(0%, 0%, 0%, 100%)" {
		t.Errorf("keepCMYK: color %v, background %q", c, k.Layout.Page.Background)
	}
	if b.Layout.Page.Background == f.Layout.Page.Background {
		t.Errorf("the bundle itself changed")
	}
}
