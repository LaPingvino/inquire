package ooxml

import (
	"bytes"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// The first page's number and whether page 1 has InQuire's number come
// back from the office file (findings 091 §6).
func TestNumberingRoundTrip(t *testing.T) {
	b, err := bundle.Parse("+++\n[layout.page]\nfirst-number = 0\nnumber-first-page = false\n+++\nCover.\n")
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
	if p.FirstNumber == nil || *p.FirstNumber != 0 {
		t.Errorf("first-number: %v", p.FirstNumber)
	}
	if p.NumberFirstPage == nil || *p.NumberFirstPage {
		t.Errorf("number-first-page: %v", p.NumberFirstPage)
	}
}
