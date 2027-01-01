package pdfread

import (
	"bytes"
	"fmt"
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

// mrcPDF is a one-page layered scan as the Internet Archive makes
// them: a JPXDecode foreground (dummy bytes; the mask is what OCR
// reads) shown through a 1-bit SMask, 16x8, ink in columns 2 and 3.
// In a mask 0 is transparent (paper) and 1 opaque (ink), through the
// Decode array: with the default the ink bits are 1, with [1 0] the
// paper bits are.
func mrcPDF(decode string, mask []byte) []byte {
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 16 8] /Resources << /XObject << /Im0 4 0 R >> >> >>",
		"<< /Type /XObject /Subtype /Image /Width 16 /Height 8 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /JPXDecode /SMask 5 0 R /Length 4 >>\nstream\nxxxx\nendstream",
		fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width 16 /Height 8 /ColorSpace /DeviceGray /BitsPerComponent 1 %s /Length %d >>\nstream\n%s\nendstream",
			decode, len(mask), mask),
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offs := make([]int, len(objs))
	for i, o := range objs {
		offs[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)
	return b.Bytes()
}

// The mask OCR reads is alpha, not a picture: rendering it as one
// gives white ink on black paper, which OCR reads as nothing. The
// page image must come out ink black on paper white, either Decode.
func TestSMaskScanIsInkOnPaper(t *testing.T) {
	for _, tc := range []struct {
		name   string
		decode string
		row    []byte
	}{
		{"default Decode", "", []byte{0x30, 0x00}},
		{"Decode [1 0]", "/Decode [1 0]", []byte{0xcf, 0xff}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := mrcPDF(tc.decode, bytes.Repeat(tc.row, 8))
			r, err := pdfparse.NewReader(bytes.NewReader(data), int64(len(data)))
			if err != nil {
				t.Fatal(err)
			}
			img, err := PageImage(r.Pages()[0])
			if err != nil {
				t.Fatal(err)
			}
			gray := func(x, y int) uint8 {
				return color.GrayModel.Convert(img.At(x, y)).(color.Gray).Y
			}
			if g := gray(0, 0); g != 255 {
				t.Errorf("paper pixel is %d, want 255 (white)", g)
			}
			if g := gray(2, 0); g != 0 {
				t.Errorf("ink pixel is %d, want 0 (black)", g)
			}
		})
	}
}
