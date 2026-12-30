package spec

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/press"
	"github.com/LaPingvino/inquire/render"
	"github.com/LaPingvino/inquire/units"
)

// pressDoc is the book with a press proof's numbers on its Drawing.
func pressDoc(t *testing.T) Doc {
	t.Helper()
	b, err := bundle.Parse(book)
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, color.RGBA{120, 140, 160, 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	b.Files["map.png"] = pngBuf.Bytes()
	res, err := render.PDF(b, &bytes.Buffer{}, render.Options{})
	if err != nil {
		t.Fatal(err)
	}
	d := Doc{Res: res, Margins: units.Box{72, 72, 72, 72}, Blocks: b.Doc.Blocks, TOC: render.TOCPages(b)}
	dr := &d.Res.Drawing
	dr.Press = "fogra39"
	dr.OutputIntent = true
	dr.PageInk = map[int]float64{1: 2.7}
	dr.ImageProof = map[string]press.Stats{}
	for name := range dr.Images {
		dr.ImageProof[name] = press.Stats{OutOfGamut: 0.03, MaxInk: 2.7}
		dr.Images[name] = image.NewCMYK(image.Rect(0, 0, 32, 32))
	}
	return d
}

func TestPressKeys(t *testing.T) {
	d := pressDoc(t)
	mustPass(t, run(t, d, "color-space = \"fogra39\"\nmax-ink = 300\nblack-text = true\noutput-intent = \"fogra39\"\nmax-gamut = 5"))
	mustFail(t, run(t, d, "color-space = \"fogra47\""), "colour space")
	mustFail(t, run(t, d, "color-space = \"rgb\""), "colour space")
	mustFail(t, run(t, d, "max-ink = 240"), "total ink")
	mustFail(t, run(t, d, "max-gamut = 0"), "gamut")
	mustFail(t, run(t, d, "output-intent = \"fogra47\""), "output intent")
	// rich black fails black-text, naming the page
	d.Res.Drawing.RichBlack = map[int]canvas.Ink{1: {CMYK: true, C: 0.6, M: 0.4, Y: 0.4, K: 1}}
	os := run(t, d, "black-text = true")
	mustFail(t, os, "black text")
	// an RGB document fails cmyk, passes rgb
	rgb, _ := bookDoc(t)
	rgb.Res.Drawing.RGB = true
	mustFail(t, run(t, rgb, "color-space = \"cmyk\""), "colour space")
	mustPass(t, run(t, rgb, "color-space = \"rgb\""))
	// parse errors say the key
	for _, src := range []string{"color-space = \"pantone\"", "max-ink = 500", "max-gamut = 101", "house = \"acme\"", "output-intent = \"pdfx\""} {
		if _, err := Parse(src); err == nil {
			t.Errorf("%q parsed", src)
		}
	}
}

// A house preset expands to its colour assertions; an explicit key
// overrides the preset's.
func TestHousePreset(t *testing.T) {
	d := pressDoc(t)
	// ingram: fogra39, ink ≤240 (the doc's 270 fails), gamut 0 (3% fails)
	os := run(t, d, "house = \"ingram\"")
	mustFail(t, os, "total ink")
	mustFail(t, os, "gamut")
	var names []string
	for _, o := range os {
		names = append(names, o.Name)
	}
	for _, want := range []string{"colour space", "black text", "output intent", "pictures CMYK"} {
		if !strings.Contains(strings.Join(names, ","), want) {
			t.Errorf("ingram preset lacks %q: %v", want, names)
		}
	}
	// explicit keys override: the same doc passes with its numbers
	mustPass(t, run(t, d, "house = \"ingram\"\nmax-ink = 300\nmax-gamut = 5"))
	// kdp: no colour-space demand (it converts RGB), black text only
	rgb, _ := bookDoc(t)
	rgb.Res.Drawing.RGB = true
	mustPass(t, run(t, rgb, "house = \"kdp\""))
}
