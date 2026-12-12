package render

import (
	"bytes"
	"math"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// Margin notes print in the outside margin beside their paragraph's
// first line, its baseline on the paragraph's, following mirrored
// margins (a recto's right, a verso's left); a note that would overlap
// the one before goes down under it; inside puts them by the binding.
func TestMarginNotes(t *testing.T) {
	src := func(side string) string {
		return `+++
[styles.paragraph.Break]
based-on = "Body"
page-break-before = true
[layout.page]
paper = "432pt×648pt"
margins = "58pt 72pt 62pt 52pt"
mirror-margins = true
page-numbers = false
margin-notes = "` + side + `"
+++
{#a margin-note="1"}
First numbered paragraph of the book, its number in the margin.

{#b margin-note="2 a long note that wraps over lines in the margin"}
Short.

{#c margin-note="3"}
Short too.

{#d .Break margin-note="4"}
On a verso.
`
	}
	for _, c := range []struct {
		side              string
		rectoX, versoX    float64 // where the notes' boxes start
		rectoRight, verso bool
	}{
		{"outside", 432 - 72 + 9, 0, true, false},
		{"inside", 0, 432 - 52 + 9, false, true},
	} {
		b, err := bundle.Parse(src(c.side))
		if err != nil {
			t.Fatal(err)
		}
		res, err := PDF(b, &bytes.Buffer{}, Options{})
		if err != nil {
			t.Fatal(err)
		}
		box := func(id string) Box {
			bs := res.BoxesOf(id)
			if len(bs) == 0 {
				t.Fatalf("%s: no box %s", c.side, id)
			}
			return bs[0]
		}
		a, na := box("a"), box("a/margin")
		if na.Page != 1 || (c.rectoRight != (na.X > a.X+a.W)) || c.rectoRight && math.Abs(na.X-c.rectoX) > 0.5 {
			t.Errorf("%s: recto note at %+v, its paragraph at %+v", c.side, na, a)
		}
		// first baselines together: the note's line is shorter than the body's
		if d := (a.Y + res.BodyLine*0.5) - (na.Y + na.H*0.5); math.Abs(d) > 3 {
			t.Errorf("%s: note's line %v from its paragraph's", c.side, d)
		}
		nb, nc := box("b/margin"), box("c/margin")
		if nc.Y < nb.Y+nb.H-0.01 {
			t.Errorf("%s: note 3 at %v overlaps note 2 ending at %v", c.side, nc.Y, nb.Y+nb.H)
		}
		d, nd := box("d"), box("d/margin")
		if nd.Page != 2 || (c.verso != (nd.X > d.X+d.W)) || c.verso && math.Abs(nd.X-c.versoX) > 0.5 {
			t.Errorf("%s: verso note at %+v, its paragraph at %+v", c.side, nd, d)
		}
	}
}
