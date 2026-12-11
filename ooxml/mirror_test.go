package ooxml

import (
	"bytes"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// Mirrored margins and the gutter come back from the office file, the
// margins as written (the gutter not in the left one).
func TestMirrorRoundTrip(t *testing.T) {
	b, err := bundle.Parse("+++\n[layout.page]\nmargins = \"36pt 36pt 36pt 72pt\"\nmirror-margins = true\ngutter = \"18pt\"\n+++\nText.\n")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Export(b, &out); err != nil {
		t.Fatal(err)
	}
	back, err := Read(out.Bytes(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	p := back.Layout.Page
	if !p.MirrorMargins || p.Gutter.Pt() < 17.9 || p.Gutter.Pt() > 18.1 {
		t.Errorf("mirror %v gutter %v", p.MirrorMargins, p.Gutter)
	}
	m := back.Styles.Page["margins"]
	if p.Margins != nil {
		m = p.Margins
	}
	if m != "0.5in 0.5in 0.5in 1in" {
		t.Errorf("margins read back: %v", m)
	}
}
