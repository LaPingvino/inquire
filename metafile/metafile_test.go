package metafile

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"io"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/metafile/metafiletest"
)


// at is the colour of the picture's point x, y (fractions of its size)
// at 72 dpi.
func at(t *testing.T, img *image.RGBA, fx, fy float64) color.RGBA {
	t.Helper()
	b := img.Bounds()
	return img.RGBAAt(b.Min.X+int(fx*float64(b.Dx())), b.Min.Y+int(fy*float64(b.Dy())))
}

func near(c, want color.RGBA) bool {
	d := func(a, b uint8) int { return max(int(a)-int(b), int(b)-int(a)) }
	return d(c.R, want.R) < 30 && d(c.G, want.G) < 30 && d(c.B, want.B) < 30 && d(c.A, want.A) < 30
}

func decode(t *testing.T, data []byte, kind Kind) *Picture {
	t.Helper()
	if k := KindOf(data); k != kind {
		t.Fatalf("KindOf = %q, want %q", k, kind)
	}
	pic, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	return pic
}

func TestWMF(t *testing.T) {
	pic := decode(t, metafiletest.WMF(), WMF)
	if w, h := pic.Bounds(); math.Abs(w-72) > 0.01 || math.Abs(h-36) > 0.01 {
		t.Errorf("bounds %v×%v, want 72×36", w, h)
	}
	img, err := pic.Image(144)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		x, y float64
		want color.RGBA
	}{{0.25, 0.5, rgb(255, 0, 0)}, {0.75, 0.5, rgb(0, 0, 255)}, {0.52, 0.05, color.RGBA{}}} {
		if got := at(t, img, c.x, c.y); !near(got, c.want) {
			t.Errorf("at %v,%v: %v, want %v", c.x, c.y, got, c.want)
		}
	}
}

func TestEMF(t *testing.T) {
	pic := decode(t, metafiletest.EMF(), EMF)
	if w, h := pic.Bounds(); math.Abs(w-100*72/25.4) > 0.1 || math.Abs(h-50*72/25.4) > 0.1 {
		t.Errorf("bounds %v×%v", w, h)
	}
	img, err := pic.Image(72)
	if err != nil {
		t.Fatal(err)
	}
	// the green rectangle; the turned square's centre and its corner
	// (straight up from the centre, at 141 of the 250 half-height)
	for _, c := range []struct {
		x, y float64
		want color.RGBA
	}{{0.25, 0.5, rgb(0, 255, 0)}, {0.75, 0.5, rgb(0, 0, 255)}, {0.75, 0.5 - 0.13*2, rgb(0, 0, 255)},
		{0.75 + 0.09, 0.5 - 0.17*2, color.RGBA{}}} {
		if got := at(t, img, c.x, c.y); !near(got, c.want) {
			t.Errorf("at %v,%v: %v, want %v", c.x, c.y, got, c.want)
		}
	}
}

func TestSVM(t *testing.T) {
	pic := decode(t, metafiletest.SVM(), SVM)
	if w, h := pic.Bounds(); math.Abs(w-20*72/25.4) > 0.1 || math.Abs(h-10*72/25.4) > 0.1 {
		t.Errorf("bounds %v×%v", w, h)
	}
	img, err := pic.Image(144)
	if err != nil {
		t.Fatal(err)
	}
	if got := at(t, img, 0.25, 0.2); !near(got, rgb(255, 255, 0)) {
		t.Errorf("rectangle: %v", got)
	}
	// angle 90°: left (start, black) to right (end, white)
	l, r := at(t, img, 0.55, 0.5), at(t, img, 0.95, 0.5)
	if l.R >= 80 || r.R <= 180 {
		t.Errorf("gradient from %v to %v", l, r)
	}
	var text *textRun
	for _, o := range pic.ops {
		if o.Kind == opText {
			text = o.Text
		}
	}
	if text == nil || text.Text != "Hi" || text.Color != rgb(255, 0, 0) || math.Abs(text.Size-400*72/2540.0) > 0.01 {
		t.Errorf("text %+v", text)
	}
}

func TestDecodeRejects(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("hello"), make([]byte, 100), []byte("VCLMTF\x01\x00")} {
		if _, err := Decode(data); err == nil {
			t.Errorf("Decode(%q) did not fail", data)
		}
	}
}

// TestTruncated: a file cut anywhere decodes without panicking.
func TestTruncated(t *testing.T) {
	for _, data := range [][]byte{metafiletest.WMF(), metafiletest.EMF(), metafiletest.SVM()} {
		for n := range len(data) {
			if pic, err := Decode(data[:n]); err == nil && pic.W > 0 {
				_, _ = pic.Image(20)
			}
		}
	}
}

// TestDraw draws a picture as vectors into a PDF, and into a recorded
// one: its stand-in is a picture of it.
func TestDraw(t *testing.T) {
	pic := decode(t, metafiletest.SVM(), SVM)
	doc := canvas.NewDoc("P", "mm", "A4")
	rec := canvas.NewRecorder(doc)
	rec.AddPage()
	pic.Draw(rec, 10, 20, 100, 50)
	var buf bytes.Buffer
	if err := rec.Output(&buf); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(buf.Bytes(), []byte("%PDF")) {
		t.Fatal("no PDF")
	}
	d := rec.Drawing()
	var marks []canvas.Image
	for _, m := range d.Pages[0].Marks {
		if im, ok := m.(canvas.Image); ok {
			marks = append(marks, im)
		}
	}
	if len(marks) != 1 || d.Images[marks[0].Name] == nil {
		t.Fatalf("stand-in marks %+v", marks)
	}
	if m := marks[0]; math.Abs(m.X-10*72/25.4) > 0.01 || math.Abs(m.W-100*72/25.4) > 0.01 {
		t.Errorf("stand-in at %+v", m)
	}
	page := d.Image(0, 1)
	x, y := (10+25)*72/25.4, (20+10)*72/25.4
	if c := page.RGBAAt(int(x), int(y)); !near(c, rgb(255, 255, 0)) {
		t.Errorf("painted page at the rectangle: %v", c)
	}
}

// corpusFile reads a part of a document of the committed corpus.
func corpusFile(t *testing.T, doc, part string) []byte {
	t.Helper()
	z, err := zip.OpenReader("../testdata/corpus/" + doc)
	if err != nil {
		t.Skip(err)
	}
	defer z.Close()
	f, err := z.Open(part)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// coverage is the part of a picture painted (not transparent).
func coverageOf(img *image.RGBA) float64 {
	n := 0
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] > 0 {
			n++
		}
	}
	return float64(n) / float64(len(img.Pix)/4)
}

// TestCorpus plays the committed corpus's metafiles: a LibreOffice chart
// (SVM), a formula (SVM), Word's clip art (WMF, EMF).
func TestCorpus(t *testing.T) {
	for _, c := range []struct {
		doc, part string
		kind      Kind
		w, h      float64 // points
		lo, hi    float64 // the part painted
		texts     []string
	}{
		{"odp/odftoolkit-charts.odp", "ObjectReplacements/Object 1", SVM, 903, 442, 0.15, 0.6,
			[]string{"Row 1", "Column 3", "12"}},
		{"odt/tika-ooo3-features.odt", "ObjectReplacements/Object 2", SVM, 147, 15, 0.05, 0.5, []string{"classic", "+"}},
		{"docx/poi-various-pictures.docx", "word/media/image1.wmf", WMF, 136, 146, 0.3, 0.9, nil},
		{"docx/poi-various-pictures.docx", "word/media/image3.emf", EMF, 191, 134, 0.3, 0.95, nil},
		{"docx/poi-various-pictures.docx", "word/media/image4.emf", EMF, 168, 102, 0.2, 0.8, nil},
	} {
		t.Run(c.part, func(t *testing.T) {
			pic := decode(t, corpusFile(t, c.doc, c.part), c.kind)
			if math.Abs(pic.W-c.w) > 1 || math.Abs(pic.H-c.h) > 1 {
				t.Errorf("size %.0f×%.0f, want %.0f×%.0f", pic.W, pic.H, c.w, c.h)
			}
			img, err := pic.Image(72)
			if err != nil {
				t.Fatal(err)
			}
			if cv := coverageOf(img); cv < c.lo || cv > c.hi {
				t.Errorf("painted %.2f of it, want %.2f–%.2f", cv, c.lo, c.hi)
			}
			var all strings.Builder
			for _, o := range pic.ops {
				if o.Kind == opText {
					all.WriteString(o.Text.Text + "\n")
				}
			}
			for _, s := range c.texts {
				if !strings.Contains(all.String(), s) {
					t.Errorf("no text %q in %q", s, all.String())
				}
			}
		})
	}
}

func FuzzDecode(f *testing.F) {
	for _, s := range [][]byte{metafiletest.WMF(), metafiletest.EMF(), metafiletest.SVM()} {
		f.Add(s)
	}
	// real files as seeds, when a directory of them is given
	if dir := os.Getenv("METAFILE_SAMPLES"); dir != "" {
		files, _ := os.ReadDir(dir)
		for _, e := range files {
			if data, err := os.ReadFile(dir + "/" + e.Name()); err == nil && len(data) < 64<<10 {
				f.Add(data)
			}
		}
	}
	recovering = false
	defer func() { recovering = true }()
	f.Fuzz(func(t *testing.T, data []byte) {
		pic, err := Decode(data)
		if err != nil {
			return
		}
		if pic.W > 0 && pic.H > 0 && pic.W*pic.H < 1e6 {
			_, _ = pic.Image(4)
			doc := canvas.NewDocSize(100, 100)
			doc.AddPage()
			pic.Draw(doc, 0, 0, 100, 100)
			_ = doc.Output(io.Discard)
		}
	})
}
