package sla

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// A CMYK colour is a CMYK COLOR in Scribus, and reads back as cmyk(…).
func TestCMYKColour(t *testing.T) {
	b, err := bundle.Parse("+++\n[styles.paragraph.Normal]\ncolor = \"cmyk(0, 60%, 100%, 0)\"\n+++\nOrange text.\n")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Write(b, &out, Options{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `SPACE="CMYK" C="0" M="60" Y="100" K="0"`) {
		t.Errorf("no CMYK COLOR written")
	}
	back, err := Read(out.Bytes(), ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(back.StylesTOML, "cmyk(") {
		t.Errorf("CMYK colour not read back:\n%s", back.StylesTOML)
	}
	// a Scribus file's own CMYK colour, at a shade, reads as cmyk(…) with its inks so much fainter
	rd := &reader{d: &doc{colors: map[string]color{"Orange": {cmyk: true, m: 60, y: 100}}}}
	if got := rd.colorOf("Orange", "50"); got != "cmyk(0%, 30%, 50%, 0%)" {
		t.Errorf("colorOf(Orange, 50) = %q", got)
	}
}
