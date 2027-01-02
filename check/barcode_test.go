package check

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// A barcode field that can be encoded is no unknown field; one that
// cannot is barcode_invalid, naming the right check digit. A drop
// cap on a table style, a header background on a paragraph style,
// are said to do nothing.
func TestBarcodeAndMagazineProperties(t *testing.T) {
	b, err := bundle.Parse(`+++
[styles.table.Tiles]
drop-cap = 3
header-background = "#224466"
[styles.paragraph.Lead]
drop-cap = 3
header-background = "#224466"
+++
{.Lead}
The harbour wakes {{barcode:5901234123457}} and {{barcode:5901234123458}}.
`)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range Run(b) {
		got = append(got, p.String())
	}
	all := strings.Join(got, "\n")
	for _, want := range []string{
		"barcode_invalid",
		"check digit is 7",
		"drop-cap is a paragraph style's initial letter: on a table style it does nothing",
		"header-background is a table style's header row's fill: on a paragraph style it does nothing",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in\n%s", want, all)
		}
	}
	if strings.Contains(all, "unknown_field") {
		t.Errorf("a barcode field is no unknown field:\n%s", all)
	}
	if strings.Contains(all, "paragraph.Lead: drop-cap") || strings.Contains(all, "table.Tiles: header-background") {
		t.Errorf("a property where it belongs was said:\n%s", all)
	}
}
