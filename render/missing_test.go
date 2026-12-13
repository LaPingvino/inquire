package render

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
)

// findings 112 §6: a character no font has, the document's nor the
// computer's, is said (glyph_missing) with its code point, once, not
// left to print as a blank unsaid; a variation selector no font has is
// not.
func TestGlyphMissingSaid(t *testing.T) {
	const none = '\U0002FFFD' // unassigned: no font has it
	if canvas.SystemFont(none, false, "") != nil {
		t.Skip("a font on this computer has U+2FFFD")
	}
	b, err := bundle.Parse("Tip \U0002FFFD here, and \U0002FFFD again; ⚠\uFE0F.\n")
	if err != nil {
		t.Fatal(err)
	}
	res, err := PDF(b, &bytes.Buffer{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, w := range res.Warnings {
		if w.Code == "glyph_missing" {
			said = append(said, w.Message)
		}
	}
	if len(said) != 1 || !strings.Contains(said[0], "(U+2FFFD)") || strings.Contains(said[0], "FE0F") {
		t.Errorf("glyph_missing said %q", said)
	}
}

// A character only a callout's badge has (in the style, not the text) is
// said too: the badge is drawn through the same runs.
func TestGlyphMissingInBadge(t *testing.T) {
	const none = '\U0002FFFD'
	if canvas.SystemFont(none, false, "") != nil {
		t.Skip("a font on this computer has U+2FFFD")
	}
	b, err := bundle.Parse("+++\n[styles.paragraph.Tip]\nbackground = \"#EEF6F3\"\npadding = \"12pt\"\nbadge = \"\U0002FFFD\"\n+++\n" +
		"::: Tip\nInside.\n:::\n")
	if err != nil {
		t.Fatal(err)
	}
	res, err := PDF(b, &bytes.Buffer{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	glyph, badge := false, false
	for _, w := range res.Warnings {
		glyph = glyph || w.Code == "glyph_missing" && strings.Contains(w.Message, "(U+2FFFD)") &&
			strings.Contains(w.Message, "prints as a box")
		badge = badge || w.Code == "box_property" && strings.Contains(w.Message, "badge = \"\U0002FFFD\"") &&
			strings.Contains(w.Message, "badge-image")
	}
	if !glyph || !badge {
		t.Errorf("a badge's missing glyph unsaid (glyph_missing %v, box_property naming the badge %v): %+v", glyph, badge, res.Warnings)
	}
}
