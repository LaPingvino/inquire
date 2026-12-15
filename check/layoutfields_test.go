package check

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// A {{field}} in a running head or a frame's text that nothing fills
// warns (handover 116: a dictionary's guide-words printed literally);
// builtins and data fields do not.
func TestLayoutFields(t *testing.T) {
	b, err := bundle.Parse("+++\ntitle = \"D\"\n[layout.page]\n" +
		"header = \"{{first-headword}} – {{last-headword}} {{section}}\"\n" +
		"footer = \"{{page}} {{edition}}\"\n[edition]\n" + // not data: a table
		"+++\nText.\n")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range Run(b) {
		if p.Code == "unknown_field" {
			got = append(got, p.Address+" "+strings.Fields(p.Message)[0])
		}
	}
	want := "layout [page] header {{first-headword}}|layout [page] header {{last-headword}}|layout [page] footer {{edition}}"
	if strings.Join(got, "|") != want {
		t.Errorf("%q, want %q", got, want)
	}
}
