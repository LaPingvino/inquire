package check

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// A layout or styles table written at the top of the front matter is
// said, with where it belongs; data tables and [check] are not.
func TestFrontMatterTables(t *testing.T) {
	b, err := bundle.Parse("+++\n[master.Body]\nmargins = \"1in\"\n[paragraph.Body]\nsize = \"12pt\"\n" +
		"[check]\nignore = [\"dialect_spelling\"]\n[things]\na = 1\n[[frames]]\nname = \"f\"\n+++\nText.\n")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range Run(b) {
		if p.Code == CodeFrontMatterTable {
			got = append(got, p.Message[strings.LastIndex(p.Message, "write ")+6:])
		}
	}
	if strings.Join(got, " ") != "[layout.frames] [layout.master.Body] [styles.paragraph.Body]" {
		t.Errorf("%q", got)
	}
}
