package pdfread

import (
	"bytes"
	"compress/zlib"
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A PDF encrypted with AES-256 (/V 5 /R 6) and no user password, made by
// qpdf --encrypt "" owner 256 from an invented two-line page: read.
func TestAES256(t *testing.T) {
	pages, err := Pages("testdata/aes256.pdf")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range pages {
		for _, l := range p {
			got = append(got, l.Text)
		}
	}
	if strings.Join(got, "|") != "INT. HALL - DAY|Ada waits by the door." {
		t.Errorf("got %q", got)
	}
}

// garbledLines are a scan's text layer as a poor OCR made it: stray
// marks of the scan at the lines' ends, a word broken, glued punctuation.
var garbledLines = []string{
	"_ MARTA (softly) ol ruen",
	"The boat is late again. We wait by the pier. |",
	"(she folds the map ond puts it away) }",
	"CUT TO: -",
	"a THE OLD“MILL” AT DUSK :",
	"Rain on the roof. Ivo and the dog come ~",
	"in from the yard, shaking off the water, |",
	"and sit down by the stove. _",
	"Ivo_(pointing at the clock on the wall)",
	"Half past six and still no word from her —",
	"Maybe the road is closed, maybe she is |",
	"still at the mar- | ket in the town.",
}

var cleanLines = []string{
	"MARTA (softly)",
	"The boat is late again. We wait by the pier.",
	"(she folds the map and puts it away)",
	"CUT TO:",
	"THE OLD MILL AT DUSK",
	"Rain on the roof. Ivo and the dog come",
	"in from the yard, shaking off the water,",
	"and sit down by the stove.",
	"IVO (pointing at the clock on the wall)",
	"Half past six and still no word from her.",
	"Maybe the road is closed, maybe she is",
	"still at the market in the town.",
}

// scanPDF is a one-page PDF as a scanner makes it: a page-sized image
// (blank, 100 dots an inch) with lines over it as its text layer, drawn
// invisible (an OCR's).
func scanPDF(lines ...string) []byte {
	const w, h = 850, 1100
	var pix bytes.Buffer
	z := zlib.NewWriter(&pix)
	if _, err := z.Write(bytes.Repeat([]byte{0xff}, w*h)); err != nil {
		panic(err)
	}
	if err := z.Close(); err != nil {
		panic(err)
	}
	var content strings.Builder
	content.WriteString("q 612 0 0 792 0 0 cm /Im0 Do Q\nBT 3 Tr /F1 12 Tf 14 TL 72 700 Td\n")
	for _, l := range lines {
		l = strings.NewReplacer(`\`, `\\`, "(", `\(`, ")", `\)`).Replace(l)
		fmt.Fprintf(&content, "(%s) Tj T*\n", l)
	}
	content.WriteString("ET")
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 5 0 R >> /XObject << /Im0 6 0 R >> >> /Contents 4 0 R >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", content.Len(), content.String()),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Courier /FirstChar 32 /LastChar 126 /Widths [" +
			strings.Repeat("600 ", 95) + "] >>",
		fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream",
			w, h, pix.Len(), pix.String()),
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

// wordsOCR reads every scan as one line of words.
type wordsOCR string

func (o wordsOCR) HOCR(context.Context, image.Image) (string, error) {
	return `<div class='ocr_page'><span class='ocr_line' title="bbox 100 100 600 112"><span class='ocrx_word' title='bbox 100 100 600 112'>` +
		string(o) + `</span></span></div>`, nil
}

// A scan whose text layer is garbled is counted, and with OCRText OCR
// reads it in place of the layer; a scan with a good layer is not
// counted, and without OCRText the layer is read.
func TestGarbledScan(t *testing.T) {
	dir := t.TempDir()
	garbled, clean := filepath.Join(dir, "garbled.pdf"), filepath.Join(dir, "clean.pdf")
	data := scanPDF(garbledLines...)
	if err := os.WriteFile(garbled, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(clean, scanPDF(cleanLines...), 0o600); err != nil {
		t.Fatal(err)
	}
	if g, pages, err := GarbledPages(garbled); g != 1 || pages != 1 || err != nil {
		layers, _ := TextLayers(garbled)
		t.Errorf("garbled: %d of %d (%v) %+v", g, pages, err, layers)
	}
	if g, _, err := GarbledPages(clean); g != 0 || err != nil {
		layers, _ := TextLayers(clean)
		t.Errorf("clean: %d garbled (%v) %+v", g, err, layers)
	}
	if s, _, _ := ScannedPages(garbled); s != 0 {
		t.Errorf("a scan with a text layer is no scan to ScannedPages: %d", s)
	}
	read := func(opts Options) string {
		d, err := Read(bytes.NewReader(data), int64(len(data)), opts)
		if err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		for _, p := range d.Pages {
			for _, l := range p {
				if !l.Scanned && !l.OCR {
					t.Errorf("a scan's line not marked: %+v", l)
				}
				b.WriteString(l.Text() + "\n")
			}
		}
		return b.String()
	}
	if got := read(Options{OCR: wordsOCR("READ BY OCR"), OCRText: true}); !strings.Contains(got, "READ BY OCR") || strings.Contains(got, "MARTA") {
		t.Errorf("OCRText read:\n%s", got)
	}
	if got := read(Options{OCR: wordsOCR("READ BY OCR")}); strings.Contains(got, "READ BY OCR") || !strings.Contains(got, "MARTA") {
		t.Errorf("without OCRText read:\n%s", got)
	}
}
