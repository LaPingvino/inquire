package pptx

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// Footnotes go to a footnotes box at the slide's foot, the reference a
// superscript of its own; read back they are footnotes and references
// again, a note no slide cites on the last slide, and a superscript
// that is no note stays one.
func TestFootnotesRoundTrip(t *testing.T) {
	b, err := bundle.Parse("+++\n[meta]\nkind = \"slides\"\n+++\n## One\n\nA footnote[^1] and two[^1][^2] and x^2^.\n\n## Two\n\nPlain.\n\n" +
		"[^1]: The first note.\n\n[^2]: The second note.\n\n[^e]: An endnote nobody cites.\n")
	if err != nil {
		t.Fatal(err)
	}
	data, err := Write(b)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"A footnote[^1] and two[^1][^2] and x^2^.", "[^1]: The first note.", "[^2]: The second note.", "[^e]: An endnote nobody cites."} {
		if !strings.Contains(back.Content, want) {
			t.Errorf("missing %q in\n%s", want, back.Content)
		}
	}
}
