package style

import (
	"testing"

	"github.com/LaPingvino/inquire/units"
)

// A leading mark gives the leading back only while the style's size and
// exact line are still the ones it was written for.
func TestReadLeadingMark(t *testing.T) {
	lh, size, other := "12.48pt", units.Length(12), units.Length(14)
	for _, c := range []struct {
		lh   string
		size *units.Length
		mark string
		want bool
	}{
		{lh, &size, "1.04 12pt", true},
		{lh, nil, "1.04 12pt inherited", true},
		{"12.5pt", &size, "1.04 12pt", true}, // a DOCX's twips
		{"14pt", &size, "1.04 12pt", false},  // its line changed
		{lh, &other, "1.04 12pt", false},     // its size changed
		{"104%", &size, "1.04 12pt", false},
	} {
		p := Props{LineHeight: &c.lh, Size: c.size}
		got := ReadLeadingMark(&p, c.mark)
		if got != c.want || got && (p.LineHeight != nil || (p.Leading != nil) != (len(c.mark) < 12)) {
			t.Errorf("%s %v %q: %v, %+v", c.lh, c.size, c.mark, got, p)
		}
	}
}
