package ooxml

import (
	"bytes"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// letter-spacing is written as the format's own (ODF fo:letter-spacing,
// DOCX w:spacing in w:rPr) and read back: a style's and a span's.
func TestLetterSpacingRoundTrip(t *testing.T) {
	b, err := bundle.Parse("+++\n[styles.paragraph.Tracked]\nletter-spacing = \"3pt\"\n+++\n{.Tracked}\nWide.\n\nA [spaced]{letter-spacing=1.5pt} word.\n")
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
	p := back.Styles.Resolve(style.Paragraph, "Tracked")
	if p.LetterSpacing == nil || *p.LetterSpacing != units.Length(3) {
		t.Errorf("style letter-spacing read back as %v, want 3pt", p.LetterSpacing)
	}
	if !bytes.Contains([]byte(back.Content), []byte("letter-spacing=1.5pt")) {
		t.Errorf("the span's letter-spacing is lost:\n%s", back.Content)
	}
}
