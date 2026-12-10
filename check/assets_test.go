package check

import (
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// A picture by URL, protocol-relative ones included, is not a missing
// asset; a bundle path that is not there is.
func TestPictureURLs(t *testing.T) {
	b := bundle.New("document")
	b.Content = "![a](https://example.org/a.png) ![b](//upload.example.org/b.png) ![c](assets/c.png)\n"
	b.Reparse()
	n := 0
	for _, p := range Run(b) {
		if p.Code == "missing_asset" {
			n++
			if p.Message != "picture assets/c.png is not in the bundle" {
				t.Errorf("flagged %s", p.Message)
			}
		}
	}
	if n != 1 {
		t.Errorf("%d missing assets, want 1", n)
	}
}
