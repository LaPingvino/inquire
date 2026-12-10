package canvas_test

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/canvas/fidelity"
)

// picture is a test picture: blocks of colour, w × h pixels (their edges
// on a JPEG's 16-pixel blocks for w and h multiples of 32).
func picture(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBA{200, 40, 40, 255}
			if x >= w/2 {
				c = color.NRGBA{40, 60, 200, 255}
			}
			if y >= h/2 {
				c.G = 180
			}
			img.Set(x, y, c)
		}
	}
	return img
}

func encoded(t *testing.T, format string, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	var err error
	switch format {
	case "png":
		err = png.Encode(&b, img)
	case "png16":
		img16 := image.NewNRGBA64(img.Bounds())
		for y := 0; y < img.Bounds().Dy(); y++ {
			for x := 0; x < img.Bounds().Dx(); x++ {
				img16.Set(x, y, img.At(x, y))
			}
		}
		err = png.Encode(&b, img16)
	case "jpeg":
		err = jpeg.Encode(&b, img, &jpeg.Options{Quality: 95})
	case "gif":
		err = gif.Encode(&b, img, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// imagePDF is a page with a picture on it.
func imagePDF(t *testing.T, data []byte, record bool) ([]byte, canvas.Drawing) {
	t.Helper()
	f := canvas.NewDoc("P", "pt", "A5")
	f.SetCreationDate(fixedDate)
	var d canvas.Drawer = f
	var r *canvas.Recorder
	if record {
		r = canvas.NewRecorder(f)
		d = r
	}
	d.AddPage()
	w, h, err := canvas.AddImage(d, "pic", data)
	if err != nil {
		t.Fatal(err)
	}
	if w != 2*h {
		t.Fatalf("size %d×%d", w, h)
	}
	canvas.DrawImage(d, "pic", 40, 70, 240, 120)
	var b bytes.Buffer
	if err := d.Output(&b); err != nil {
		t.Fatal(err)
	}
	if r == nil {
		return b.Bytes(), canvas.Drawing{}
	}
	return b.Bytes(), r.Drawing()
}

// A picture in each format is drawn into the PDF, the same PDF recorded
// or not; the drawing has it where it was put, and paints it as pdftoppm
// paints the PDF (enlarged, made smaller, enlarged more than four times).
func TestImages(t *testing.T) {
	for _, c := range []struct {
		format string
		w, h   int
	}{{"png", 128, 64}, {"png16", 128, 64}, {"jpeg", 128, 64}, {"gif", 128, 64}, {"png", 64, 32}, {"jpeg", 512, 256}} {
		format := c.format
		t.Run(fmt.Sprintf("%s-%d", format, c.w), func(t *testing.T) {
			data := encoded(t, format, picture(c.w, c.h))
			plain, _ := imagePDF(t, data, false)
			recorded, d := imagePDF(t, data, true)
			if !bytes.Equal(plain, recorded) {
				t.Error("the PDF differs when recorded")
			}
			var got []canvas.Image
			for _, m := range d.Pages[0].Marks {
				if im, ok := m.(canvas.Image); ok {
					got = append(got, im)
				}
			}
			if len(got) != 1 || got[0].X != 40 || got[0].Y != 70 || got[0].W != 240 || got[0].H != 120 || d.Images["pic"] == nil {
				t.Fatalf("recorded %+v", got)
			}
			if !d.Pages[0].Equal(d.Pages[0]) {
				t.Error("a page with a picture is not equal to itself")
			}
			if _, err := exec.LookPath("pdftoppm"); err != nil {
				return
			}
			if dir := os.Getenv("INQUIRE_FIDELITY"); dir != "" {
				if err := os.WriteFile(filepath.Join(dir, "image-"+format+".pdf"), recorded, 0o644); err != nil {
					t.Log(err)
				}
			}
			shots := fidelity.Pdftoppm(t, recorded)
			painted := canvas.NewRasterizer(&d).Page(0, fidelity.DPI/72.0)
			// (Poppler smooths an enlarged picture's edges over a pixel or
			// two more than x/image's bilinear scaling)
			if m := fidelity.Compare(painted, shots[0]); m.Size != "" || m.Score() < 0.99 {
				fidelity.SaveFailure(t, os.Getenv("INQUIRE_FIDELITY"), "image-"+format, 0, painted, shots[0])
				t.Errorf("painted unlike the PDF: %v", m)
			}
		})
	}
}

// What is not a picture is AddImage's error, and the PDF is still made.
func TestImageNotAPicture(t *testing.T) {
	r := canvas.NewRecorder(fixedDoc("P", "pt", "A5"))
	r.AddPage()
	if _, _, err := canvas.AddImage(r, "x", []byte("<svg/>")); err == nil {
		t.Error("an SVG read as a picture")
	}
	var b bytes.Buffer
	if err := r.Output(&b); err != nil {
		t.Errorf("the PDF failed: %v", err)
	}
}

// A BMP and a TIFF (as Word files carry them) go into the PDF as their
// pixels, not as a placeholder.
func TestImageBMPAndTIFF(t *testing.T) {
	for name, b64 := range map[string]string{
		"bmp":  "Qk1OAAAAAAAAADYAAAAoAAAAAwAAAAIAAAABABgAAAAAABgAAAAAAAAAAAAAAAAAAAAAAAAA////CgrI////AAAA////////////AAAA",
		"tiff": "SUkqACAAAAD/////////////////////yAoK//////8NAAABAwABAAAAAwAAAAEBAwABAAAAAgAAAAIBAwAEAAAAwgAAAAMBAwABAAAAAQAAAAYBAwABAAAAAgAAABEBBAABAAAACAAAABUBAwABAAAABAAAABYBAwABAAAAAgAAABcBBAABAAAAGAAAABoBBQABAAAAygAAABsBBQABAAAA0gAAACgBAwABAAAAAgAAAFIBAwABAAAAAgAAAAAAAAAIAAgACAAIAEgAAAABAAAASAAAAAEAAAA=",
	} {
		data, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			t.Fatal(err)
		}
		r := canvas.NewRecorder(fixedDoc("P", "pt", "A5"))
		r.AddPage()
		w, h, err := canvas.AddImage(r, name, data)
		if err != nil || w != 3 || h != 2 {
			t.Fatalf("%s: %d×%d %v", name, w, h, err)
		}
		canvas.DrawImage(r, name, 10, 10, 30, 20)
		var b bytes.Buffer
		if err := r.Output(&b); err != nil || !bytes.Contains(b.Bytes(), []byte("/Subtype /Image")) {
			t.Errorf("%s: the PDF has no picture (%v)", name, err)
		}
	}
}
