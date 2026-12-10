package pdfread

import (
	"strings"
	"testing"
)

// Small capitals (a word processor's small caps: lower case drawn as
// smaller capitals) are read back in lower case; capitals at one size
// alone, or a font with too few such words on the page, stay.
func TestSmallCapitals(t *testing.T) {
	type g struct {
		x    float64
		size float64
		s    string
		font string
	}
	var gs []g
	word := func(x float64, font string, letters ...any) float64 {
		for k := 0; k+1 < len(letters); k += 2 {
			size, _ := letters[k].(float64)
			s, _ := letters[k+1].(string)
			gs = append(gs, g{x, size, s, font})
			x += 0.1
		}
		gs = append(gs, g{x, 12, " ", font})
		return x + 0.1
	}
	x := 1.0
	for _, w := range []string{"Bizima", "Steals", "The"} {
		args := []any{12.0, string(w[0])}
		for _, c := range strings.ToUpper(w[1:]) {
			args = append(args, 9.4, string(c))
		}
		x = word(x, "Times", args...)
	}
	x = word(x, "Times", 9.4, "P", 9.4, "H", 9.4, "O", 9.4, "N", 9.4, "E")
	word(x, "Times", 12.0, "N", 12.0, "A", 12.0, "S", 12.0, "A")
	word(1, "Arial", 12.0, "A", 9.4, "B")
	smallCapitals(len(gs), func(i int) (float64, float64, float64, string, string) {
		return gs[i].x, 1, gs[i].size, gs[i].s, gs[i].font
	}, func(i int, full float64) {
		gs[i].s = strings.ToLower(gs[i].s)
		gs[i].size = full
	})
	var b strings.Builder
	for _, c := range gs {
		b.WriteString(c.s)
	}
	if got, want := b.String(), "Bizima Steals The phone NASA AB "; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
