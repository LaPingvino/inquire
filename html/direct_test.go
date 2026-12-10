package html

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// TestWriteDirect: a paragraph's own formatting is its style attribute,
// in em of its style's size; its data- attributes stay.
func TestWriteDirect(t *testing.T) {
	b, err := bundle.Parse("+++\n[styles.paragraph.Cue]\nsize = 12\n+++\n" +
		"{.Cue space-before=12pt page-break-before=true}\nANNA\n\nPlain.\n")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := Write(b, &buf, Options{}); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, `style="margin-top: 1em; page-break-before: always; break-before: page"`) ||
		!strings.Contains(out, `data-space-before="12pt"`) {
		t.Errorf("%s", out)
	}
	if strings.Contains(out, `<p style`) {
		t.Errorf("a plain paragraph with a style:\n%s", out)
	}
}
