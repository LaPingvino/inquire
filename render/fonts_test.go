package render

import (
	"bytes"
	"image"
	"math"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
)

// rendered is a one-paragraph document's first page: its PDF's drawing
// and the page painted at scale pixels a point.
func rendered(t *testing.T, text string, scale float64) (*Result, *image.RGBA) {
	t.Helper()
	b, err := bundle.Parse(text + "\n")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	return res, res.Drawing.Image(0, scale)
}

// ink is the box of the dark pixels of img within x0..x1 (in pixels),
// and whether there are any.
func ink(img *image.RGBA, x0, x1 int) (image.Rectangle, bool) {
	var box image.Rectangle
	found := false
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := max(x0, b.Min.X); x < min(x1, b.Max.X); x++ {
			if c := img.RGBAAt(x, y); int(c.R)+int(c.G)+int(c.B) < 3*128 {
				p := image.Rect(x, y, x+1, y+1)
				if !found {
					box, found = p, true
				} else {
					box = box.Union(p)
				}
			}
		}
	}
	return box, found
}

// A character the text's fonts have not got prints in the computer's
// font for it, in the PDF and in its picture alike: Han from Noto Sans
// CJK, a face of a collection (.ttc), which the page's painter opens at
// the face the PDF embeds (the text's: ranked beside a proportional
// face, not a monospaced one).
func TestPNGPaintsSystemFallback(t *testing.T) {
	sys := canvas.SystemSansFont('中', false, "")
	if sys == nil {
		t.Skip("no font on this computer has Han")
	}
	const scale = 4
	res, img := rendered(t, "Hxx 中文字 Hxx", scale)
	var cjk *canvas.Text
	for _, tx := range texts(res.Drawing.Pages[0]) {
		if strings.Contains(tx.Text, "中") {
			cjk = &tx
		}
	}
	if cjk == nil {
		t.Fatal("no text mark holds the Han")
	}
	if !strings.HasPrefix(cjk.Font, "fallback#") {
		t.Fatalf("the Han is in %q, not the computer's font", cjk.Font)
	}
	if _, index := sys.Data(); res.Drawing.FontIndex[cjk.Font] != index {
		t.Errorf("the drawing has the fallback at face %d of its file, the PDF embeds face %d",
			res.Drawing.FontIndex[cjk.Font], index)
	}
	x0, x1 := int(math.Floor(cjk.X*scale)), int(math.Ceil((cjk.X+cjk.Width)*scale))
	box, ok := ink(img, x0, x1)
	if !ok {
		t.Fatal("the Han's place on the page is blank")
	}
	// three ideographs: ink across most of their width, near the size high
	if box.Dx() < (x1-x0)*2/3 || float64(box.Dy()) < 0.6*cjk.Size*scale {
		t.Errorf("the Han's ink is %v in its %d pixels at size %.0f", box, x1-x0, cjk.Size*scale)
	}
}
