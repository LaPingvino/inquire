package render

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// {.PageBreak} breaks the page on a paragraph, as an empty div (before
// what follows) and on a div of blocks.
func TestPageBreakDiv(t *testing.T) {
	b, err := bundle.Parse("One.\n\n{.PageBreak}\nTwo.\n\n::: {.PageBreak}\n:::\n\nThree.\n\n::: {.PageBreak}\nFour.\n\nStill four.\n:::\n")
	if err != nil {
		t.Fatal(err)
	}
	res, err := PDF(b, &bytes.Buffer{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"One.", "Two.", "Three.", "Four. Still four."}
	if len(res.Drawing.Pages) != len(want) {
		t.Fatalf("%d pages", len(res.Drawing.Pages))
	}
	for i, w := range want {
		if got := pageText(res, i); !strings.HasPrefix(got, w) {
			t.Errorf("page %d: %q", i+1, got)
		}
	}
}
