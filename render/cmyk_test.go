package render

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/pdfparse"
)

// pageOps renders src and returns page 1's content stream and the PDF.
func pageOps(t *testing.T, src string) (string, string, *Result) {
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
	r, err := pdfparse.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	rc := r.Page(1).V.Key("Contents").Reader()
	defer rc.Close()
	ops, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	return string(ops), string(inflatedPDF(t, buf.Bytes())), res
}

const cmykSrc = `+++
[layout.page]
paper = "288pt×432pt"
page-numbers = false
background = "linear-gradient(to bottom, cmyk(100%, 60%, 0%, 40%), cmyk(0, 0, 0, 0))"
[styles.paragraph.Normal]
color = "cmyk(0, 100%, 100%, 0)"
+++
Red on the press.
`

// A CMYK colour is painted in device CMYK (k), a page's gradient as an
// axial shading in DeviceCMYK when its stops are CMYK; the raster shows
// the gradient's ends.
func TestCMYKColour(t *testing.T) {
	ops, pdf, res := pageOps(t, cmykSrc)
	if !strings.Contains(ops, "0 1 1 0 k") {
		t.Errorf("no CMYK red (0 1 1 0 k) in the content:\n%s", ops)
	}
	if !strings.Contains(ops, "/Sh1 sh") {
		t.Errorf("no shading painted:\n%s", ops)
	}
	if !strings.Contains(pdf, "/ShadingType 2 /ColorSpace /DeviceCMYK") {
		t.Errorf("the shading is not an axial DeviceCMYK one")
	}
	img := res.Drawing.Image(0, 1)
	top, foot := img.RGBAAt(5, 2), img.RGBAAt(5, img.Bounds().Dy()-3)
	if top.B <= top.R || top.B >= 200 || foot.R < 240 || foot.G < 240 {
		t.Errorf("gradient ends: top %v, foot %v", top, foot)
	}
}

// color-space = "cmyk" paints InQuire's own RGB colours in device CMYK
// too: a grey on the black ink alone, no RGB operator left.
func TestDeviceCMYK(t *testing.T) {
	src := `+++
[layout.page]
paper = "288pt×432pt"
color-space = "cmyk"
[styles.paragraph.Normal]
color = "#808080"
[styles.paragraph.Note]
color = "#ff0000"
+++
Grey text.

{.Note}
Red one.

| a | b |
|---|---|
| 1 | 2 |
`
	ops, _, _ := pageOps(t, src)
	if strings.Contains(ops, " rg\n") || strings.Contains(ops, " RG\n") {
		t.Errorf("an RGB colour left in a device CMYK PDF:\n%s", ops)
	}
	if !strings.Contains(ops, "0 0 0 0.498 k") && !strings.Contains(ops, "0 0 0 0.4980 k") {
		t.Errorf("grey not on the black ink alone:\n%s", ops)
	}
}
