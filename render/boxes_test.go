package render

import (
	"io"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/layout"
)

// TestBoxes: every block with an id has its box on its page, a frame
// its box whole, a table's cells theirs; boxes are in the page.
func TestBoxes(t *testing.T) {
	b, err := bundle.Parse("{#h}\n# Rivers\n\n{#p1}\nEvery river starts small.\n\n" +
		"{#t}\n| Word | Meaning |\n|---|---|\n| Bank | The land along a river. |\n\n" +
		"{#side frame=side}\n:::\n{#s1}\nDid you know?\n:::\n")
	if err != nil {
		t.Fatal(err)
	}
	if b.Layout, err = layout.Parse("[[frames]]\nname = \"side\"\nanchor = \"page\"\npage = 1\n" +
		"x = \"400pt\"\ny = \"100pt\"\nw = \"120pt\"\nh = \"80pt\"\n"); err != nil {
		t.Fatal(err)
	}
	res, err := PDF(b, io.Discard, Options{})
	if err != nil {
		t.Fatal(err)
	}
	w, h := PageSize(b)
	for _, id := range []string{"h", "p1", "t", "t/r2c2", "side", "s1"} {
		bs := res.BoxesOf(id)
		if len(bs) != 1 {
			t.Errorf("%s: %d boxes, want 1 (%+v)", id, len(bs), res.Boxes)
			continue
		}
		x := bs[0]
		if x.Page != 1 || x.X < 0 || x.Y < 0 || x.W <= 0 || x.H <= 0 || x.X+x.W > w+0.1 || x.Y+x.H > h+0.1 {
			t.Errorf("%s: box %+v not on page 1", id, x)
		}
	}
	side, s1 := res.BoxesOf("side")[0], res.BoxesOf("s1")
	if side.X != 400 || side.Y != 100 || side.W != 120 || side.H != 80 {
		t.Errorf("frame box %+v, want 400,100 120×80", side)
	}
	if len(s1) == 1 && (s1[0].X < side.X || s1[0].Y < side.Y || s1[0].X+s1[0].W > side.X+side.W+0.1) {
		t.Errorf("the frame's paragraph %+v is not in the frame %+v", s1[0], side)
	}
	hb, pb := res.BoxesOf("h"), res.BoxesOf("p1")
	if len(hb) == 1 && len(pb) == 1 && pb[0].Y < hb[0].Y+hb[0].H-0.1 {
		t.Errorf("the paragraph %+v is not under the heading %+v", pb[0], hb[0])
	}
}
