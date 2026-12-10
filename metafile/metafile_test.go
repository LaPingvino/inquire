package metafile

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"io"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/canvas"
)

// le builds little-endian bytes.
type le struct{ bytes.Buffer }

func (b *le) u16(v ...int) *le {
	for _, x := range v {
		_ = binary.Write(&b.Buffer, binary.LittleEndian, uint16(int16(x)))
	}
	return b
}

func (b *le) u32(v ...int) *le {
	for _, x := range v {
		_ = binary.Write(&b.Buffer, binary.LittleEndian, uint32(int32(x)))
	}
	return b
}

func (b *le) f32(v ...float32) *le {
	for _, x := range v {
		_ = binary.Write(&b.Buffer, binary.LittleEndian, x)
	}
	return b
}

// wmfRecord appends a WMF record: its function and 16-bit parameters.
func wmfRecord(b *le, fn int, params ...int) {
	b.u32(3 + len(params)).u16(fn).u16(params...)
}

// testWMF is a placeable WMF 1 inch by half an inch (1440 units an
// inch): a red rectangle over its left half, a blue ellipse in its right
// half drawn under an anisotropic window.
func testWMF() []byte {
	var b le
	b.u32(0x9AC6CDD7).u16(0, 0, 0, 1440, 720, 1440).u32(0).u16(0)
	b.u16(1, 9, 0x300).u32(0).u16(2).u32(0).u16(0)
	wmfRecord(&b, 0x020B, 0, 0)          // window origin
	wmfRecord(&b, 0x020C, 720, 1440)     // window extent (y, x)
	wmfRecord(&b, 0x02FC, 0, 0xFF, 0, 0) // a red solid brush (style, colorref, hatch)
	wmfRecord(&b, 0x012D, 0)
	wmfRecord(&b, 0x02FA, 5, 0, 0, 0, 0) // the null pen
	wmfRecord(&b, 0x012D, 1)
	wmfRecord(&b, 0x041B, 720, 720, 0, 0) // rectangle: bottom, right, top, left
	wmfRecord(&b, 0x02FC, 0, 0, 0xFF, 0)  // blue brush
	wmfRecord(&b, 0x012D, 2)
	wmfRecord(&b, 0x0418, 720, 1440, 0, 720) // ellipse
	wmfRecord(&b, 0x0000)
	return b.Bytes()
}

// emfRecord appends an EMF record.
func emfRecord(b *le, typ int, body []byte) {
	b.u32(typ, 8+len(body))
	b.Write(body)
}

// testEMF is an EMF 100 by 50 mm (a 1000 by 500 pixel device, 10
// pixels a millimetre): a green rectangle over its left half; its right
// half a polygon turned by a world transform.
func testEMF() []byte {
	var b le
	var h le
	h.u32(0, 0, 999, 499)    // bounds
	h.u32(0, 0, 10000, 5000) // frame, hundredths of a millimetre
	h.u32(0x464D4520, 0x10000, 0, 0)
	h.u16(1, 0).u32(0, 0, 0)
	h.u32(1000, 500, 100, 50)
	emfRecord(&b, 1, h.Bytes())
	var r le
	emfRecord(&b, 39, r.u32(1, 0, 0x00FF00, 0).Bytes()) // brush 1: green
	r.Reset()
	emfRecord(&b, 37, r.u32(1).Bytes())
	r.Reset()
	emfRecord(&b, 37, r.u32(0x80000008).Bytes()) // NULL_PEN
	r.Reset()
	emfRecord(&b, 43, r.u32(0, 0, 500, 500).Bytes())
	r.Reset()
	// a world transform: a square of 200 turned by 45°, about its centre
	c, s := float32(math.Cos(math.Pi/4)), float32(math.Sin(math.Pi/4))
	emfRecord(&b, 35, r.f32(c, s, -s, c, 750, 250).Bytes())
	r.Reset()
	emfRecord(&b, 39, r.u32(2, 0, 0xFF0000, 0).Bytes()) // brush 2: blue (0x00BBGGRR)
	r.Reset()
	emfRecord(&b, 37, r.u32(2).Bytes())
	r.Reset()
	r.u32(0, 0, 0, 0, 4)
	r.u16(-100, -100, 100, -100, 100, 100, -100, 100)
	emfRecord(&b, 86, r.Bytes())
	r.Reset()
	emfRecord(&b, 14, r.u32(0, 0, 20).Bytes())
	return b.Bytes()
}

// svmAction appends an SVM action.
func svmAction(b *le, typ int, body []byte) {
	b.u16(typ, 1).u32(len(body))
	b.Write(body)
}

// testSVM is an SVM 20 by 10 mm (hundredths): a yellow rectangle on its
// left half, its right half a linear gradient black to white, and
// "Hi" in red.
func testSVM() []byte {
	var acts, a le
	a.u32(0x00FFFF00) // the fill colour, and set
	a.WriteByte(1)
	svmAction(&acts, 133, a.Bytes())
	a.Reset()
	a.u32(0)
	a.WriteByte(0)
	svmAction(&acts, 132, a.Bytes()) // no line
	a.Reset()
	svmAction(&acts, 103, a.u32(0, 0, 999, 999).Bytes())
	a.Reset()
	// gradient: rect, then Gradient (compat 1, 2+2*8+... bytes)
	a.u32(1000, 0, 1999, 999)
	var g le
	g.u16(0).u16(0x8000, 0, 0, 0).u16(0x8000, 0xFFFF, 0xFFFF, 0xFFFF).u16(900, 0, 50, 50, 100, 100, 0)
	a.u16(1).u32(g.Len())
	a.Write(g.Bytes())
	svmAction(&acts, 125, a.Bytes())
	a.Reset()
	svmAction(&acts, 134, a.u32(0x00FF0000).Bytes()) // text colour red
	a.Reset()
	svmAction(&acts, 136, a.u16(1).Bytes()) // baseline
	a.Reset()
	var f le
	f.u16(5).WriteString("Arial")
	f.u16(0).u32(0, 400).u16(1, 0, 0, 5, 0, 0, 0, 0, 0, 0)
	a.u16(1).u32(f.Len())
	a.Write(f.Bytes())
	svmAction(&acts, 138, a.Bytes())
	a.Reset()
	a.u32(100, 700).u16(2).WriteString("Hi")
	a.u16(0, 2).u16(2, 'H', 'i')
	svmAction(&acts, 112, a.Bytes())
	var b le
	b.WriteString("VCLMTF")
	var hdr le
	hdr.u32(0)
	hdr.u16(1).u32(27).u16(0).u32(0, 0, 1, 1, 1, 1)
	hdr.WriteByte(1)
	hdr.u32(2000, 1000, 8)
	b.u16(1).u32(hdr.Len())
	b.Write(hdr.Bytes())
	b.Write(acts.Bytes())
	return b.Bytes()
}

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
	pic := decode(t, testWMF(), WMF)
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
	pic := decode(t, testEMF(), EMF)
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
	pic := decode(t, testSVM(), SVM)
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
	if !(l.R < 80 && r.R > 180) {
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
	for _, data := range [][]byte{testWMF(), testEMF(), testSVM()} {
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
	pic := decode(t, testSVM(), SVM)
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
	for _, s := range [][]byte{testWMF(), testEMF(), testSVM()} {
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
