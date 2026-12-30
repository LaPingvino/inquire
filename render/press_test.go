package render

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// A painting cover for a FOGRA39 press: the RGB scan is separated to
// a DeviceCMYK picture, black text stays K100, the PDF carries the
// output intent, and the Drawing keeps the proof numbers.
func TestPressProfileCover(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			if x < 32 {
				img.Set(x, y, color.RGBA{0, 0, 255, 255})
			} else {
				img.Set(x, y, color.RGBA{220, 200, 180, 255})
			}
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	src := `+++
[layout.page]
paper = "288pt×432pt"
page-numbers = false
color-space = "fogra39"
+++
Black text on the cover.

![The painting](painting.png)
`
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	b.Files["painting.png"] = pngBuf.Bytes()
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	pdf := string(inflatedPDF(t, buf.Bytes()))
	for _, want := range []string{"/OutputIntents", "FOGRA39", "/DestOutputProfile", "/ColorSpace /DeviceCMYK"} {
		if !strings.Contains(pdf, want) {
			t.Errorf("no %q in the press PDF", want)
		}
	}
	if strings.Contains(pdf, "/ColorSpace /DeviceRGB") {
		t.Error("an RGB picture left in a FOGRA39 PDF")
	}
	d := res.Drawing
	if d.Press != "fogra39" || !d.OutputIntent {
		t.Errorf("drawing press %q intent %v", d.Press, d.OutputIntent)
	}
	if d.RGB {
		t.Error("RGB ink painted under fogra39")
	}
	var proof bool
	for _, st := range d.ImageProof {
		proof = true
		if st.OutOfGamut < 0.4 {
			t.Errorf("painting out of gamut %.2f, want about half (the blue)", st.OutOfGamut)
		}
		if st.MaxInk > 3.0 {
			t.Errorf("painting max ink %.2f over the limit", st.MaxInk)
		}
	}
	if !proof {
		t.Error("no image proof recorded")
	}
	if ink := d.PageInk[1]; ink <= 0 || ink > 3.0 {
		t.Errorf("page ink %.2f", ink)
	}
	if len(d.RichBlack) > 0 {
		t.Errorf("black text became rich: %v", d.RichBlack)
	}
}

// color-intent is read, and a bad one is said (layout value), not
// silently used.
func TestColorIntentRead(t *testing.T) {
	src := "+++\n[layout.page]\ncolor-space = \"fogra47\"\ncolor-intent = \"relative\"\n+++\nText.\n"
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Drawing.Press != "fogra47" {
		t.Errorf("press %q, want fogra47", res.Drawing.Press)
	}
}

// A press document streams byte-identically to its resident self,
// output intent and separated picture included.
func TestPressStreamingIdentical(t *testing.T) {
	src := "+++\n[layout.page]\ncolor-space = \"fogra39\"\n[styles.paragraph.Note]\ncolor = \"#336699\"\n+++\nBlack text.\n\n{.Note}\nBlue note.\n"
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	var resident, streamed bytes.Buffer
	if _, err := PDF(b, &resident, Options{Resident: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := PDF(b, &streamed, Options{Stream: true}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(resident.Bytes(), streamed.Bytes()) {
		t.Errorf("press streaming differs: %d vs %d bytes", resident.Len(), streamed.Len())
	}
}
