package ooxml

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office/officetest"
)

// Running heads and feet, parts and recto starts go out as the format's
// own and come back as they were.
func TestRunningRoundTrip(t *testing.T) {
	officetest.Running(t, ".docx", func(b *bundle.Bundle) ([]byte, error) {
		var out bytes.Buffer
		err := Export(b, &out)
		return out.Bytes(), err
	}, func(d []byte) (*bundle.Bundle, error) { return Read(d, Options{}) }, "S: Dua")
}

// A recto start is Word's oddPage section type on the section that
// starts recto, the part's numbering its pgNumType restart, an opening
// section's first page its titlePg — which LibreOffice's DOCX filter
// collapses onto a parity-matching current page instead of breaking —
// so the encoding is pinned here, the print checked through ODT
// (officetest.Running).
func TestRunningEncoding(t *testing.T) {
	b, err := bundle.Parse(officetest.RunningSource)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Export(b, &out); err != nil {
		t.Fatal(err)
	}
	_, parts := officetest.Parts(t, out.Bytes())
	doc := string(parts["word/document.xml"])
	for what, want := range map[string]int{
		`<w:type w:val="oddPage"/>`:         2, // the part's section and Dua's
		`<w:pgNumType w:fmt="lowerRoman"/>`: 1,
		`<w:pgNumType w:start="1"/>`:        1,
		`<w:titlePg/>`:                      3,
		`<w:headerReference w:type="even"`:  3,
		`<w:footerReference w:type="first"`: 3,
	} {
		if n := strings.Count(doc, what); n != want {
			t.Errorf("%s: %d, want %d\n%s", what, n, want, doc)
		}
	}
	s := string(parts["word/settings.xml"])
	for _, what := range []string{"<w:mirrorMargins/>", "<w:evenAndOddHeaders/>"} {
		if !strings.Contains(s, what) {
			t.Errorf("settings.xml lacks %s:\n%s", what, s)
		}
	}
}
