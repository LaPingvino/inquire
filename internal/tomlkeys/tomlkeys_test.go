package tomlkeys

import "testing"

func TestSuggest(t *testing.T) {
	known := []string{"color", "page-break-before", "letter-spacing", "space-before", "indent-left"}
	aliases := map[string]string{"colour": "color", "tracking": "letter-spacing"}
	for in, want := range map[string]string{
		"colour":         "color",             // an alias
		"break-before":   "page-break-before", // contained
		"Color":          "color",             // its case
		"letter_spacing": "letter-spacing",    // its underscore
		"spase-before":   "space-before",      // a typo
		"tracking":       "letter-spacing",
		"zebra":          "", // nothing near
	} {
		if got := Suggest(in, known, aliases); got != want {
			t.Errorf("Suggest(%q) = %q, want %q", in, got, want)
		}
	}
}
