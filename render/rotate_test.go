package render

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
)

func rotatedDoc(t *testing.T, rotate string) *Result {
	t.Helper()
	src := fmt.Sprintf(`+++
[layout.page]
paper = "432pt×648pt"
page-numbers = false
[[layout.frames]]
name = "Spine"
anchor = "page"
page = 1
x = "200pt"
y = "100pt"
w = "30pt"
h = "300pt"
rotate = %s
wrap = "through"
+++
::: {#s frame=Spine}
ONE TWO THREE
:::
`, rotate)
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	res, err := PDF(b, &bytes.Buffer{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// A frame turned 90° prints its text in its box reading bottom to top;
// 270° top to bottom ("90deg" as 90); the page's picture has the ink
// there, and the frame's box is the one it covers.
func TestRotatedFrame(t *testing.T) {
	for _, c := range []struct {
		rotate string
		up     bool
	}{{"90", true}, {`"90deg"`, true}, {"270", false}} {
		res := rotatedDoc(t, c.rotate)
		var words []canvas.Box
		for _, m := range canvas.Unturned(res.Drawing.Pages[0].Marks) {
			if bx, ok := m.(canvas.Box); ok && bx.Fill {
				words = append(words, bx)
			}
		}
		if len(words) < 3 { // (the words, the spaces between them maybe)
			t.Fatalf("rotate %s: %d runs turned, want 3 words", c.rotate, len(words))
		}
		for _, w := range words {
			if w.H < 4 { // (a space: as wide as the text is high, turned)
				continue
			}
			if w.X < 199 || w.X+w.W > 231 || w.Y < 99 || w.Y+w.H > 401 || w.H < w.W {
				t.Errorf("rotate %s: a word at %.0f,%.0f %.0f×%.0f, not upright in the frame", c.rotate, w.X, w.Y, w.W, w.H)
			}
		}
		last := words[len(words)-1]
		if up := last.Y < words[0].Y; up != c.up {
			t.Errorf("rotate %s: the last word at y %.0f, the first at %.0f: reads up %v, want %v", c.rotate, last.Y, words[0].Y, up, c.up)
		}
		if bs := res.BoxesOf("Spine"); len(bs) == 0 || bs[0].W != 30 || bs[0].H != 300 {
			t.Errorf("rotate %s: the frame's box %v", c.rotate, bs)
		}
		img := res.Drawing.Image(0, 1)
		ink := func(x0, y0, x1, y1 int) (n int) {
			for y := y0; y < y1; y++ {
				for x := x0; x < x1; x++ {
					if img.RGBAAt(x, y).R < 128 {
						n++
					}
				}
			}
			return n
		}
		if in, out := ink(200, 100, 230, 400), ink(0, 0, 432, 99)+ink(0, 401, 432, 648)+ink(0, 0, 199, 648); in < 50 || out > 0 {
			t.Errorf("rotate %s: %d dark pixels in the frame, %d outside", c.rotate, in, out)
		}
	}
}

// A master's text frame turns too (a watermark at 45°): its text's box
// on the page is about as tall as it is wide.
func TestRotatedMasterFrame(t *testing.T) {
	b, err := bundle.Parse(`+++
[layout.page]
paper = "432pt×648pt"
page-numbers = false
[layout.master.Default]
[[layout.master.Default.frames]]
name = "Text"
x = "50pt"
y = "50pt"
w = "332pt"
h = "548pt"
flow = "main"
[[layout.master.Default.frames]]
name = "Watermark"
x = "66pt"
y = "274pt"
w = "300pt"
h = "100pt"
text = "DRAFT"
style = "Mark"
rotate = 45
[styles.paragraph.Mark]
based-on = "Normal"
size = 60
+++
Body.
`)
	if err != nil {
		t.Fatal(err)
	}
	res, err := PDF(b, &bytes.Buffer{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var mark *canvas.Box
	for _, m := range canvas.Unturned(res.Drawing.Pages[0].Marks) {
		if bx, ok := m.(canvas.Box); ok && bx.W > 100 {
			mark = &bx
		}
	}
	if mark == nil || mark.H < 0.7*mark.W || mark.H > 1.4*mark.W {
		t.Errorf("the watermark's box on the page: %+v, want about square (turned 45°)", mark)
	}
}
