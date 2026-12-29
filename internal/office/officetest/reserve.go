package officetest

import (
	"bytes"
	"context"
	_ "embed" // the reserve fixture
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LaPingvino/inquire/bundle"
)

// reservePhoto: page columns under a page frame reserving the masthead,
// with a picture frame anchored in the column flow.
//
//go:embed testdata/reserve-photo.dj
var reservePhoto string

// ReservePhotoDocs are the reserve fixture with its picture frame in the
// flow and as the body's first block, by name.
func ReservePhotoDocs() map[string]string {
	const photo = "::: {#Photo frame=Photo}\n![](photo.png){width=5cm}\n:::\n\n"
	first := strings.Replace(reservePhoto, photo, "", 1)
	first = strings.Replace(first, ":::\n\nLorem", ":::\n\n"+photo+"Lorem", 1)
	return map[string]string{"in the flow": reservePhoto, "first": first}
}

// ReservePhotoBundle is one of ReservePhotoDocs as a bundle, its picture
// one blue.
func ReservePhotoBundle(t *testing.T, doc string) *bundle.Bundle {
	t.Helper()
	b, err := bundle.Parse(doc)
	if err != nil {
		t.Fatal(err)
	}
	b.Files = map[string][]byte{"photo.png": SolidPNG(50, 40, color.RGBA{20, 40, 200, 255})}
	return b
}

// ReservePhotoLibreOffice has LibreOffice print the reserve fixture, in
// both forms, as export writes it (to a file of extension ext), and checks
// that the reserve stays clear (no picture, no text over it) and the
// picture is drawn below it.
func ReservePhotoLibreOffice(t *testing.T, ext string, export func(*bundle.Bundle) ([]byte, error)) {
	for name, doc := range ReservePhotoDocs() {
		t.Run(name, func(t *testing.T) {
			data, err := export(ReservePhotoBundle(t, doc))
			if err != nil {
				t.Fatal(err)
			}
			img := LibreOfficePage(t, data, ext, "36")
			cm := func(v float64) int { return int(v / 2.54 * 36) }
			blue := func(c color.Color) bool { r, g, bl, _ := c.RGBA(); return bl > 0x9000 && r < 0x6000 && g < 0x6000 }
			for y := cm(3); y < cm(6.8); y++ { // the reserve below its label: its pink only
				for x := cm(2.3); x < cm(18.7); x++ {
					if r, g, bl, _ := img.At(x, y).RGBA(); r < 0xe000 || g < 0xa000 || bl < 0xa000 {
						t.Fatalf("the reserve covered at %.1fcm, %.1fcm", float64(x)/36*2.54, float64(y)/36*2.54)
					}
				}
			}
			for y := cm(7); y < cm(27.7); y++ {
				for x := cm(2); x < cm(19); x++ {
					if blue(img.At(x, y)) {
						return
					}
				}
			}
			t.Error("the picture is not below the reserve")
		})
	}
}

// LibreOfficePage has LibreOffice print an office file (of extension
// ext) and draws its first page at dpi; the test is skipped when
// LibreOffice or pdftoppm cannot (not installed, or no room to run: a
// sandbox).
func LibreOfficePage(t *testing.T, data []byte, ext, dpi string) image.Image {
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
	doc := filepath.Join(dir, "doc"+ext)
	if err = os.WriteFile(doc, data, 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, soffice, "-env:UserInstallation=file://"+filepath.Join(dir, "profile"),
		"--headless", "--convert-to", `pdf:writer_pdf_Export:{"IsSkipEmptyPages":{"type":"boolean","value":"false"}}`, // (its blank pages too)
		"--outdir", dir, doc)
	cmd.Env = append(os.Environ(), "TMPDIR="+dir)
	_ = cmd.Run()
	pdf := filepath.Join(dir, "doc.pdf")
	if _, err = os.Stat(pdf); err != nil {
		t.Skip("LibreOffice made no PDF here")
	}
	if err = exec.CommandContext(ctx, ppm, "-png", "-r", dpi, "-f", "1", "-l", "1", "-singlefile", pdf,
		filepath.Join(dir, "page")).Run(); err != nil {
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

// SolidPNG is a picture of one colour.
func SolidPNG(w, h int, c color.Color) []byte {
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

// LibreOfficeVersion is the installed LibreOffice's version ("24.2.7.2"),
// "" when there is none: a skip tied to a known filter limitation names
// the version it was seen on.
func LibreOfficeVersion() string {
	soffice, err := exec.LookPath("soffice")
	if err != nil {
		return ""
	}
	out, err := exec.Command(soffice, "--version").Output()
	if err != nil {
		return ""
	}
	v := strings.TrimSpace(strings.TrimPrefix(string(out), "LibreOffice "))
	if i := strings.IndexByte(v, ' '); i >= 0 {
		v = v[:i]
	}
	return v
}

// LibreOfficePDF has LibreOffice print an office file (of extension
// ext) and gives the PDF's path; the test is skipped when LibreOffice
// cannot (not installed, or no room to run: a sandbox).
func LibreOfficePDF(t *testing.T, data []byte, ext string) string {
	t.Helper()
	soffice, err := exec.LookPath("soffice")
	if err != nil {
		t.Skip("no LibreOffice")
	}
	dir := t.TempDir()
	doc := filepath.Join(dir, "doc"+ext)
	if err = os.WriteFile(doc, data, 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, soffice, "-env:UserInstallation=file://"+filepath.Join(dir, "profile"),
		"--headless", "--convert-to", `pdf:writer_pdf_Export:{"IsSkipEmptyPages":{"type":"boolean","value":"false"}}`, // (its blank pages too)
		"--outdir", dir, doc)
	cmd.Env = append(os.Environ(), "TMPDIR="+dir)
	_ = cmd.Run()
	pdf := filepath.Join(dir, "doc.pdf")
	if _, err = os.Stat(pdf); err != nil {
		t.Skip("LibreOffice made no PDF here")
	}
	return pdf
}

// PDFText is the text of each page of a PDF (pdftotext; args: -layout,
// -bbox …); the test is skipped without pdftotext.
func PDFText(t *testing.T, pdf string, args ...string) []string {
	t.Helper()
	ptt, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("no pdftotext")
	}
	out, err := exec.Command(ptt, append(args, pdf, "-")...).Output()
	if err != nil {
		t.Skipf("pdftotext: %v", err)
	}
	sep := "\f"
	if slices.Contains(args, "-bbox") {
		sep = "<page "
	}
	pages := strings.Split(string(out), sep)
	if sep != "\f" {
		pages = pages[1:]
	}
	if len(pages) > 0 && strings.TrimSpace(pages[len(pages)-1]) == "" {
		pages = pages[:len(pages)-1]
	}
	return pages
}

// LibreOfficeText has LibreOffice print an office file (of extension
// ext) and gives the text of each page of the PDF (pdftotext -layout).
func LibreOfficeText(t *testing.T, data []byte, ext string) []string {
	t.Helper()
	return PDFText(t, LibreOfficePDF(t, data, ext), "-layout")
}
