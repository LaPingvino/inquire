package check

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// A leading beside a line height does nothing: the line height rules,
// and check says so; over an inherited line height the leading rules.
func TestShadowedLeading(t *testing.T) {
	b, err := bundle.Parse("+++\n[styles.paragraph.Normal]\nline-height = \"14pt\"\n" +
		"[styles.paragraph.Body]\nleading = 1.3\n[styles.paragraph.Quote]\nleading = 1.2\nline-height = \"120%\"\n+++\n\nText.\n")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range Run(b) {
		if p.Code == "shadowed_leading" {
			got = append(got, p.String())
		}
	}
	if len(got) != 1 || !strings.Contains(got[0], "[paragraph.Quote]: leading = 1.2 does nothing") {
		t.Errorf("%q", got)
	}
}
