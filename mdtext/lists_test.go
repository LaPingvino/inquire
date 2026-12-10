package mdtext

import (
	"testing"

	"github.com/LaPingvino/inquire/djot"
)

// Lettered and roman lists and the enclosed marker, which CommonMark's
// marks cannot say, go through the twin on the list's attribute line.
// (A tight sublist from a number other than 1 the twin cannot say at all:
// in CommonMark it cannot interrupt its item's paragraph.)
func TestTwinListNumbering(t *testing.T) {
	src := "1. top\n\n   a) one\n   b) two\n\n(iv) roman\n(v) next\n\n{bullet=➢}\n- arrow\n"
	d := djot.Parse(src)
	md := Write(d.Blocks)
	back := Parse(md, Options{})
	if got := djot.Write(back.Blocks); got != src {
		t.Errorf("through %q:\n%s", md, got)
	}
}
