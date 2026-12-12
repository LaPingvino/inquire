package style

import (
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

// true and false stay booleans in TOML (old files and their hashes
// unchanged); a side is a string.
func TestPageBreakTOML(t *testing.T) {
	for _, c := range []struct{ in, out string }{
		{"page-break-before = true", "page-break-before = true"},
		{"page-break-before = false", "page-break-before = false"},
		{`page-break-before = "recto"`, `page-break-before = "recto"`},
		{`page-break-before = "left"`, `page-break-before = "verso"`},
	} {
		var p Props
		if _, err := toml.Decode(c.in, &p); err != nil {
			t.Fatalf("%s: %v", c.in, err)
		}
		var b strings.Builder
		if err := toml.NewEncoder(&b).Encode(p); err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(b.String()); got != c.out {
			t.Errorf("%s: wrote %q, want %q", c.in, got, c.out)
		}
	}
	var p Props
	if _, err := toml.Decode(`page-break-before = "sideways"`, &p); err == nil {
		t.Error("sideways read as a break")
	}
}
