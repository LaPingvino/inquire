package pdfread

import (
	"image/color"
	"testing"

	"github.com/LaPingvino/inquire/pdfparse"
)

// testdata/jpx.pdf is synthetic: two pages, an RGB and a grey JPXDecode
// (JPEG 2000) image XObject each, codestreams written by OpenJPEG via
// Pillow. Before internal/jpeg2000 both pages were unreadable.
func TestJPXDecodePages(t *testing.T) {
	f, r, err := pdfparse.Open("testdata/jpx.pdf")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if len(r.Pages()) != 2 {
		t.Fatalf("%d pages, want 2", len(r.Pages()))
	}
	for i, p := range r.Pages() {
		img, err := PageImage(p)
		if err != nil {
			t.Fatalf("page %d: %v", i+1, err)
		}
		if b := img.Bounds(); b.Dx() != 850 || b.Dy() != 400 {
			t.Fatalf("page %d bounds %v, want 850x400", i+1, b)
		}
		var sum, dark, n int
		for y := 0; y < 400; y++ {
			for x := 0; x < 850; x++ {
				g := color.GrayModel.Convert(img.At(x, y)).(color.Gray).Y
				sum += int(g)
				n++
				if g < 128 {
					dark++
				}
			}
		}
		mean := float64(sum) / float64(n)
		if mean < 200 || mean > 255 {
			t.Errorf("page %d mean luminance %.1f, want a mostly-white page", i+1, mean)
		}
		if dark < 1000 {
			t.Errorf("page %d has %d dark pixels, want the text and bars", i+1, dark)
		}
	}
}
