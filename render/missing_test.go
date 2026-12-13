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
