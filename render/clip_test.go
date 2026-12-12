package render

import (
	"bytes"
	"image"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
)

const clipSrc = `+++
[layout.page]
paper = "288pt×432pt"
page-numbers = false
[[layout.frames]]
name = "Narrow"
anchor = "page"
page = 1
x = "24pt"
y = "24pt"
w = "100pt"
h = "60pt"
wrap = "through"
border = "1pt solid #000000"
padding = "4pt"
+++
::: {#Narrow frame=Narrow}
One two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen seventeen eighteen nineteen twenty.
:::
`

// clipInk renders src and counts the dark pixels under the frame's foot
// (84pt) and inside it, at 2 pixels a point.
func clipInk(t *testing.T, src string) (under, inside int, d canvas.Drawing) {
	t.Helper()
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	img := res.Drawing.Image(0, 2)
	count := func(r image.Rectangle) int {
		n := 0
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				if c := img.RGBAAt(x, y); c.R < 128 {
					n++
				}
			}
		}
		return n
	}
	return count(image.Rect(2*26, 2*86, 2*122, 2*200)), count(image.Rect(2*30, 2*30, 2*118, 2*80)), res.Drawing
}

// A frame's text that runs past its foot is cut at the frame's edges
// (finding 091 §3: it painted on under the frame); clip = false prints it.
func TestFrameClip(t *testing.T) {
	under, inside, d := clipInk(t, clipSrc)
	if inside == 0 {
		t.Fatal("no text in the frame")
	}
	if under != 0 {
		t.Errorf("%d dark pixels under the frame's foot: its text is not cut there", under)
	}
	clips := 0
	for _, m := range d.Pages[0].Marks {
		if _, ok := m.(canvas.Clip); ok {
			clips++
		}
	}
	if clips != 1 {
		t.Errorf("%d clips recorded, want 1", clips)
	}
	under, _, _ = clipInk(t, strings.Replace(clipSrc, `padding = "4pt"`, "padding = \"4pt\"\nclip = false", 1))
	if under == 0 {
		t.Error("clip = false: the text past the frame's foot is not printed")
	}
}
