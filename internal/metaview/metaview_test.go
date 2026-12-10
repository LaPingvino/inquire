package metaview_test

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/epub"
	"github.com/LaPingvino/inquire/fb2"
	"github.com/LaPingvino/inquire/html"
	"github.com/LaPingvino/inquire/internal/metaview"
	"github.com/LaPingvino/inquire/metafile"
	"github.com/LaPingvino/inquire/metafile/metafiletest"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/odf"
	"github.com/LaPingvino/inquire/ooxml"
)

// sample has an SVM (20 by 10 mm) twice, once 8 cm wide, a WMF (an inch
// by half), and an SVM that draws nothing.
func sample(t *testing.T) *bundle.Bundle {
	t.Helper()
	b, err := bundle.Parse("![s](assets/o.svm) and ![big](assets/o.svm){width=8cm}\n\n![w](assets/m.wmf)\n\n![dead](assets/x.svm)\n")
	if err != nil {
		t.Fatal(err)
	}
	b.Files["assets/o.svm"] = metafiletest.SVM()
	b.Files["assets/m.wmf"] = metafiletest.WMF()
	b.Files["assets/x.svm"] = []byte("VCLMTF\x01\x00")
	return b
}

func images(b *bundle.Bundle) map[string]string {
	out := map[string]string{}
	model.WalkInlines(b.Doc.Blocks, func(in *model.Inline) {
		if in.Kind == model.Image {
			out[in.Text] = in.URL + " " + in.Attr.Get("width")
		}
	})
	return out
}

// View draws the kinds asked for as PNGs beside them (once, for the
// widest use), the pictures naming those with their own width when they
// had none, the metafiles left out; the bundle given is not changed.
func TestView(t *testing.T) {
	b := sample(t)
	v := metaview.View(b, func(k metafile.Kind) bool { return k == metafile.SVM })
	got := images(v)
	for alt, want := range map[string]string{"s": "assets/o.svm.png 2cm", "big": "assets/o.svm.png 8cm",
		"w": "assets/m.wmf ", "dead": "assets/x.svm "} {
		if got[alt] != want {
			t.Errorf("%s: %q, want %q", alt, got[alt], want)
		}
	}
	if v.Files["assets/o.svm"] != nil || v.Files["assets/x.svm"] == nil || v.Files["assets/m.wmf"] == nil {
		t.Error("the files kept")
	}
	if !bytes.HasPrefix(v.Files["assets/o.svm.png"], []byte("\x89PNG")) {
		t.Error("no PNG drawing")
	}
	if b.Files["assets/o.svm.png"] != nil || images(b)["s"] != "assets/o.svm " {
		t.Error("the bundle given was changed")
	}
	if metaview.View(b, func(metafile.Kind) bool { return false }) != b {
		t.Error("a copy with nothing to draw")
	}
}

func unzip(t *testing.T, data []byte) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range zr.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		d, _ := io.ReadAll(r)
		r.Close()
		out[f.Name] = string(d)
	}
	return out
}

// HTML, EPUB and FB2 show no metafile: each that draws is its PNG.
// Word shows WMF and EMF, not SVM; ODT shows them all.
func TestWriters(t *testing.T) {
	var buf bytes.Buffer
	if err := html.Write(sample(t), &buf, html.Options{}); err != nil {
		t.Fatal(err)
	}
	if s := buf.String(); strings.Count(s, "data:image/png;base64,") != 3 || !strings.Contains(s, `style="width: 8cm"`) {
		t.Errorf("HTML: want three PNG pictures (two the SVM's, the WMF's):\n%.600s", s)
	}
	buf.Reset()
	if err := epub.Write(sample(t), &buf, epub.Options{}); err != nil {
		t.Fatal(err)
	}
	parts := unzip(t, buf.Bytes())
	var names []string
	for n := range parts {
		names = append(names, n)
	}
	all := strings.Join(names, " ")
	if !strings.Contains(all, "o.svm.png") || !strings.Contains(all, "m.wmf.png") {
		t.Errorf("EPUB files: %s", all)
	}
	for n := range parts {
		if strings.HasSuffix(n, "/o.svm") || strings.HasSuffix(n, "/m.wmf") {
			t.Errorf("EPUB carries %s", n)
		}
	}
	buf.Reset()
	if err := fb2.Write(sample(t), &buf, fb2.Options{}); err != nil {
		t.Fatal(err)
	}
	if s := buf.String(); strings.Count(s, `content-type="image/png"`) != 2 {
		t.Errorf("FB2: want two PNG binaries:\n%.800s", s)
	}
	buf.Reset()
	if err := ooxml.Export(sample(t), &buf); err != nil {
		t.Fatal(err)
	}
	parts = unzip(t, buf.Bytes())
	if _, ok := parts["word/media/o.svm.png"]; !ok {
		t.Errorf("DOCX: no PNG of the SVM: %v", keys(parts))
	}
	if _, ok := parts["word/media/m.wmf"]; !ok {
		t.Errorf("DOCX: the WMF not kept: %v", keys(parts))
	}
	if !strings.Contains(parts["word/document.xml"], `<wp:extent cx="914400" cy="457200"/>`) {
		t.Error("DOCX: the WMF not at its own inch by half")
	}
	buf.Reset()
	if err := odf.Export(sample(t), &buf); err != nil {
		t.Fatal(err)
	}
	parts = unzip(t, buf.Bytes())
	if _, ok := parts["Pictures/o.svm"]; !ok {
		t.Errorf("ODT: the SVM not kept: %v", keys(parts))
	}
	if !strings.Contains(parts["content.xml"], `svg:width="2cm"`) && !strings.Contains(parts["content.xml"], `svg:width="56.69`) {
		t.Errorf("ODT: the SVM not at its own 2 cm:\n%.1500s", parts["content.xml"])
	}
}

func keys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}
