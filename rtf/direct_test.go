package rtf

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// TestWriteDirect: a paragraph's own formatting follows its style's, and
// a heading of a style of its own is written in that style at its level.
func TestWriteDirect(t *testing.T) {
	b, err := bundle.Parse("+++\n[styles.paragraph.Scene]\nbold = true\n+++\n" +
		"## INT. BARN {.Scene page-break-before=true}\n\n{space-before=12pt indent-left=1in align=right keep-with-next=true}\nText.\n")
	if err != nil {
		t.Fatal(err)
	}
	out := write(t, b, Options{})
	for _, want := range []string{`\outlinelevel1\pagebb`, `\sb240\li1440\keepn`, `\qr`} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	if !strings.Contains(out, `Scene;}`) {
		t.Errorf("no Scene style in\n%s", out)
	}
}
