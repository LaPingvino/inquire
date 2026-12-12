package check

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// The same colours on spans throughout are said once, with how often.
func TestLowContrastOnce(t *testing.T) {
	b := bundle.New("document")
	b.Content = "[red]{color=#FF0000} one.\n\n[red]{color=#ff0000} two.\n\n[red]{color=#FF0000} three.\n"
	b.Reparse()
	var got []string
	for _, p := range Run(b) {
		if p.Code == CodeLowContrast {
			got = append(got, p.Message)
		}
	}
	if len(got) != 1 || !strings.Contains(got[0], "in 3 places") {
		t.Errorf("got %q", got)
	}
}
