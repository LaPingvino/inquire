package odf

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LaPingvino/inquire/bundle"
)

// loPNG writes b as an ODT, has LibreOffice print it and draws its first
// page at dpi; the test is skipped when LibreOffice or pdftoppm cannot
// (not installed, or no room to run: a sandbox).
func loPNG(t *testing.T, b *bundle.Bundle, dpi string) image.Image {
	t.Helper()
	soffice, err := exec.LookPath("soffice")
	if err != nil {
		t.Skip("no LibreOffice")
	}
	ppm, err := exec.LookPath("pdftoppm")
	if err != nil {
		t.Skip("no pdftoppm")
	}
	dir := t.TempDir()
	var out bytes.Buffer
	if err := Export(b, &out); err != nil {
		t.Fatal(err)
	}
	odt := filepath.Join(dir, "doc.odt")
	if err := os.WriteFile(odt, out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, soffice, "-env:UserInstallation=file://"+filepath.Join(dir, "profile"),
		"--headless", "--convert-to", "pdf", "--outdir", dir, odt)
	cmd.Env = append(os.Environ(), "TMPDIR="+dir)
	_ = cmd.Run()
	pdf := filepath.Join(dir, "doc.pdf")
	if _, err := os.Stat(pdf); err != nil {
		t.Skip("LibreOffice made no PDF here")
	}
	if err := exec.CommandContext(ctx, ppm, "-png", "-r", dpi, "-f", "1", "-l", "1", "-singlefile", pdf, filepath.Join(dir, "page")).Run(); err != nil {
		t.Skipf("pdftoppm: %v", err)
	}
	f, err := os.Open(filepath.Join(dir, "page.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// solidPNG is a picture of one colour.
func solidPNG(w, h int, c color.Color) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// Page columns under a page frame reserving the masthead, with a picture
// frame anchored in the column flow: in LibreOffice, as in InQuire, the
// reserve stays clear (no picture, no text over it) and the picture is
// drawn below it (the 0.6.0 workaround newsletter's masthead was
// reported covered from 0.8.0's ODT).
func TestReservePhotoLibreOffice(t *testing.T) {
	src, err := os.ReadFile("testdata/reserve-photo.dj")
	if err != nil {
		t.Fatal(err)
	}
	for name, doc := range map[string]string{"in the flow": string(src), "first": photoFirst(string(src))} {
		t.Run(name, func(t *testing.T) {
			b, err := bundle.Parse(doc)
			if err != nil {
				t.Fatal(err)
			}
			b.Files = map[string][]byte{"photo.png": solidPNG(50, 40, color.RGBA{20, 40, 200, 255})}
			img := loPNG(t, b, "36")
			cm := func(v float64) int { return int(v / 2.54 * 36) }
			blue := func(c color.Color) bool { r, g, bl, _ := c.RGBA(); return bl > 0x9000 && r < 0x6000 && g < 0x6000 }
			for y := cm(3); y < cm(6.8); y++ { // the reserve below its label: its pink only
				for x := cm(2.3); x < cm(18.7); x++ {
					if r, g, bl, _ := img.At(x, y).RGBA(); r < 0xe000 || g < 0xa000 || bl < 0xa000 {
						t.Fatalf("the reserve covered at %.1fcm, %.1fcm", float64(x)/36*2.54, float64(y)/36*2.54)
					}
				}
			}
			found := false
			for y := cm(7); y < cm(27.7) && !found; y++ {
				for x := cm(2); x < cm(19); x++ {
					if blue(img.At(x, y)) {
						found = true
						break
					}
				}
			}
			if !found {
				t.Error("the picture is not below the reserve")
			}
		})
	}
}

// photoFirst is the fixture with its picture frame the body's first
// block.
func photoFirst(src string) string {
	const photo = "::: {#Photo frame=Photo}\n![](photo.png){width=5cm}\n:::\n\n"
	src = strings.Replace(src, photo, "", 1)
	return strings.Replace(src, ":::\n\nLorem", ":::\n\n"+photo+"Lorem", 1)
}
