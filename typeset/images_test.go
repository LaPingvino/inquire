// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package typeset

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/canvas"

	"github.com/LaPingvino/inquire/images"
)

// testPNG is a w × h picture in two colours, as a PNG.
func testPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBA{30, 90, 160, 255}
			if x < w/2 {
				c = color.NRGBA{220, 140, 30, 255}
			}
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// picturesDoc is a document with a block picture (titled), one in a
// line, one missing, one on the web and one as a data: URI, in a folder.
func picturesDoc(t *testing.T) (string, *images.Loader) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "assets", "harbour.png"), testPNG(t, 800, 400))
	writeFile(t, filepath.Join(dir, "dot.png"), testPNG(t, 20, 20))
	data := "data:image/png;base64," + base64.StdEncoding.EncodeToString(testPNG(t, 60, 30))
	md := "# Pictures\n\n" +
		"![The harbour at dawn](assets/harbour.png \"The harbour, 1920\")\n\n" +
		"A dot ![dot](dot.png) in a line.\n\n" +
		"![A lost one](nowhere/lost.png)\n\n" +
		"![On the web](https://example.com/web.png)\n\n" +
		"![Inline data](" + data + ")\n"
	return md, images.New(images.Dir(dir))
}

// The PDF has the pictures: the block one at the text's width (it is
// larger), under the heading, its caption under it; the line's as high
// as its line; the missing and the remote one as placeholders with their
// alt text and where they are — the remote one never fetched.
func TestImagesInPDF(t *testing.T) {
	md, loader := picturesDoc(t)
	d := FromMarkdown(md, loader)
	var b bytes.Buffer
	drawing, err := d.WritePDF(&b, PDFFonts{})
	if err != nil {
		t.Fatal(err)
	}
	var pics []canvas.Image
	var text strings.Builder
	for _, p := range drawing.Pages {
		for _, m := range p.Marks {
			switch m := m.(type) {
			case canvas.Image:
				pics = append(pics, m)
			case canvas.Text:
				text.WriteString(m.Text + " ")
			}
		}
	}
	if len(pics) != 3 {
		t.Fatalf("%d pictures drawn, want 3 (block, inline, data)", len(pics))
	}
	pageW := drawing.Pages[0].Width
	if w := pics[0].W; w < pageW-2*72-1 || w > pageW-2*72+1 {
		t.Errorf("the block picture %.0fpt wide, not the text's width", w)
	}
	if r := pics[0].W / pics[0].H; r < 1.99 || r > 2.01 {
		t.Errorf("its shape changed: %.2f", r)
	}
	if h := pics[1].H; h > textSize*1.5 {
		t.Errorf("the picture in a line %.0fpt high", h)
	}
	if w := pics[2].W; w > 60*0.75+0.01 {
		t.Errorf("a small picture made larger: %.1fpt", w)
	}
	all := strings.Join(strings.Fields(text.String()), " ")
	for _, want := range []string{"The harbour, 1920", "A lost one", "nowhere/lost.png (not found)", "On the web",
		"https://example.com/web.png (on the web, not fetched)"} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in %q", want, all)
		}
	}
	// it paints
	img := canvas.NewRasterizer(&drawing).Page(0, 1)
	if c := img.At(int(pics[0].X+10), int(pics[0].Y+10)); c == (color.RGBA{255, 255, 255, 255}) {
		t.Error("the picture not painted")
	}
}

// A picture too tall for a page is made smaller to fit one.
func TestTallImageFitsAPage(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "tall.png"), testPNG(t, 300, 3000))
	d := FromMarkdown("Text.\n\n![tall](tall.png)\n", images.New(images.Dir(dir)))
	var b bytes.Buffer
	drawing, err := d.WritePDF(&b, PDFFonts{})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range drawing.Pages {
		for _, m := range p.Marks {
			if im, ok := m.(canvas.Image); ok && (im.Y < 71 || im.Y+im.H > p.Height-71) {
				t.Errorf("the picture from %.0f to %.0f, past the margins", im.Y, im.Y+im.H)
			}
		}
	}
}

// writeFile writes a test's file, failing the test if it cannot.
func writeFile(t *testing.T, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(name, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// Pictures in a line with only spaces between them (pills in a table
// cell) lay out, wrapping in the cell: a space between two pictures has
// no face of its neighbours to measure, which once panicked (handover 111).
func TestPicturesBetweenSpacesInACell(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "pill.png"), testPNG(t, 60, 20))
	pills := strings.TrimSpace(strings.Repeat("![4600](pill.png) ", 12))
	md := "| Hub | Lines |\n|---|---|\n| Oriente | " + pills + " |\n"
	d := FromMarkdown(md, images.New(images.Dir(dir)))
	var b bytes.Buffer
	drawing, err := d.WritePDF(&b, PDFFonts{})
	if err != nil {
		t.Fatal(err)
	}
	n, rows := 0, map[float64]bool{}
	for _, p := range drawing.Pages {
		for _, m := range p.Marks {
			if im, ok := m.(canvas.Image); ok {
				n++
				rows[im.Y] = true
			}
		}
	}
	if n != 12 {
		t.Errorf("%d pictures drawn, want 12", n)
	}
	if len(rows) < 2 {
		t.Errorf("the pictures on %d line(s), want them wrapped in the cell", len(rows))
	}
}
