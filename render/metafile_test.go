package render

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/metafile/metafiletest"
)

// A metafile picture is drawn into the PDF as vectors, at the width the
// document gives it (else its own size), and the page's picture shows
// it through its recorded stand-in; one that draws nothing stays a
// placeholder with its description.
func TestMetafilePictures(t *testing.T) {
	b, err := bundle.Parse("Before.\n\n![svm alt](assets/o.svm){width=4cm}\n\n![wmf alt](assets/m.wmf)\n\n![dead alt](assets/x.svm)\n")
	if err != nil {
		t.Fatal(err)
	}
	b.Files["assets/o.svm"] = metafiletest.SVM() // 20 by 10 mm: yellow left half
	b.Files["assets/m.wmf"] = metafiletest.WMF() // 1 by 0.5 inch: red left half
	b.Files["assets/x.svm"] = []byte("VCLMTF\x01\x00")
	var pdf bytes.Buffer
	res, err := PDF(b, &pdf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	pg := res.Drawing.Pages[0]
	var vecs []canvas.Image
	for _, m := range pg.Marks {
		if im, ok := m.(canvas.Image); ok && strings.HasPrefix(im.Name, "vector#") {
			vecs = append(vecs, im)
		}
	}
	if len(vecs) != 2 {
		t.Fatalf("%d metafiles drawn, want 2: %+v", len(vecs), pg.Marks)
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 1 }
	if svm := vecs[0]; !near(svm.W, 4*72/2.54) || !near(svm.H, 2*72/2.54) {
		t.Errorf("the SVM at %.1f×%.1f, want the 4 cm its width says", svm.W, svm.H)
	}
	if wmf := vecs[1]; !near(wmf.W, 72) || !near(wmf.H, 36) {
		t.Errorf("the WMF at %.1f×%.1f, want its own inch by half", wmf.W, wmf.H)
	}
	ts := texts(pg)
	if find(ts, "svm alt") != nil || find(ts, "wmf alt") != nil {
		t.Error("a drawn metafile's description printed")
	}
	if find(ts, "dead") == nil {
		t.Error("no placeholder for the SVM that draws nothing")
	}
	img := Image(res, 1, 2)
	at := func(m canvas.Image, fx, fy float64) (r, g, bl uint32) {
		r, g, bl, _ = img.At(int((m.X+fx*m.W)*2), int((m.Y+fy*m.H)*2)).RGBA()
		return r >> 8, g >> 8, bl >> 8
	}
	if r, g, bl := at(vecs[0], 0.25, 0.5); r < 200 || g < 200 || bl > 60 {
		t.Errorf("the SVM's left half on the page's picture: %d,%d,%d, want yellow", r, g, bl)
	}
	if r, g, bl := at(vecs[1], 0.25, 0.5); r < 200 || g > 60 || bl > 60 {
		t.Errorf("the WMF's left half on the page's picture: %d,%d,%d, want red", r, g, bl)
	}
}
