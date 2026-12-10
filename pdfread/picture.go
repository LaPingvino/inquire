package pdfread

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"

	"github.com/LaPingvino/inquire/pdfparse"
)

// pictureFile is an image XObject as a picture file: a JPEG as it is
// stored (its own file), else its pixels decoded (grey, RGB or CMYK, 1 to
// 8 bits, a palette; its soft mask as alpha) as a PNG; nil when it
// cannot be read (JPEG 2000, an unknown colour space).
func pictureFile(x pdfparse.Value) (data []byte, ext string) {
	defer func() {
		if p := recover(); p != nil {
			data, ext = nil, ""
		}
	}()
	if filterOf(x) == "DCTDecode" && x.Key("SMask").IsNull() && components(x.Key("ColorSpace")) != 4 {
		if raw, err := io.ReadAll(x.RawReader()); err == nil && len(raw) > 0 {
			return raw, ".jpg"
		}
	}
	img, err := colourImage(x)
	if err != nil {
		return nil, ""
	}
	if m := x.Key("SMask"); m.Kind() == pdfparse.Stream {
		if alpha, err := colourImage(m); err == nil && alpha.Bounds() == img.Bounds() {
			img = withAlpha(img, alpha)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return nil, ""
	}
	return b.Bytes(), ".png"
}

// colourImage decodes an image XObject in its colours: JPEG, fax and
// JBIG2 through DecodeImage (they are grey or come decoded), else its
// samples by its colour space.
//
//nolint:gocyclo // a case a colour space and depth
func colourImage(x pdfparse.Value) (image.Image, error) {
	switch filterOf(x) {
	case "DCTDecode", "CCITTFaxDecode", "JBIG2Decode":
		return DecodeImage(x)
	case "JPXDecode":
		return nil, fmt.Errorf("JPEG 2000 is not read")
	}
	w, h := int(x.Key("Width").Int64()), int(x.Key("Height").Int64())
	bits := int(x.Key("BitsPerComponent").Int64())
	if x.Key("ImageMask").Bool() {
		bits = 1
	}
	if w <= 0 || h <= 0 || w*h > 1<<26 || bits <= 0 || bits > 8 {
		return nil, fmt.Errorf("an image of %dx%d, %d bits", w, h, bits)
	}
	data, err := io.ReadAll(x.Reader())
	if err != nil {
		return nil, err
	}
	cs := x.Key("ColorSpace")
	var palette []color.Color
	comps := components(cs)
	if cs.Kind() == pdfparse.Array && cs.Len() >= 4 && cs.Index(0).Name() == "Indexed" {
		palette = paletteOf(cs)
		comps = 1
	}
	if x.Key("ImageMask").Bool() || cs.IsNull() {
		comps = 1
	}
	if comps != 1 && comps != 3 && comps != 4 {
		return nil, fmt.Errorf("%d colour components", comps)
	}
	stride := (w*comps*bits + 7) / 8
	if len(data) < stride*h {
		return nil, fmt.Errorf("the image's data is short")
	}
	max := float64(int(1)<<bits - 1)
	sample := func(row []byte, i int) int { // the i-th sample of a row
		bit := i * bits
		v := 0
		for k := 0; k < bits; k++ {
			b := row[(bit+k)/8] >> (7 - uint((bit+k)%8)) & 1
			v = v<<1 | int(b)
		}
		return v
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	scale := func(v int) uint8 { return uint8(float64(v) / max * 255) }
	for y := 0; y < h; y++ {
		row := data[y*stride : (y+1)*stride]
		for px := 0; px < w; px++ {
			var c color.NRGBA
			switch {
			case palette != nil:
				i := sample(row, px)
				if i < len(palette) {
					r, g, b, _ := palette[i].RGBA()
					c = color.NRGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), 255}
				}
			case comps == 1:
				v := scale(sample(row, px)) // (an image mask's 0 is ink: black)
				c = color.NRGBA{v, v, v, 255}
			case comps == 3:
				c = color.NRGBA{scale(sample(row, px*3)), scale(sample(row, px*3+1)), scale(sample(row, px*3+2)), 255}
			default: // CMYK
				k := sample(row, px*4+3)
				ink := func(v int) uint8 { return uint8(255 - min(255, int(float64(v+k)/max*255))) }
				c = color.NRGBA{ink(sample(row, px*4)), ink(sample(row, px*4+1)), ink(sample(row, px*4+2)), 255}
			}
			out.SetNRGBA(px, y, c)
		}
	}
	return out, nil
}

// paletteOf is an Indexed colour space's colours.
func paletteOf(cs pdfparse.Value) []color.Color {
	var lookup []byte
	switch l := cs.Index(3); l.Kind() {
	case pdfparse.String:
		lookup = []byte(l.RawString())
	case pdfparse.Stream:
		lookup, _ = io.ReadAll(l.Reader())
	}
	n := components(cs.Index(1))
	if n != 1 && n != 3 && n != 4 {
		return nil
	}
	var out []color.Color
	for i := 0; i+n <= len(lookup); i += n {
		e := lookup[i : i+n]
		switch n {
		case 1:
			out = append(out, color.Gray{e[0]})
		case 3:
			out = append(out, color.NRGBA{e[0], e[1], e[2], 255})
		default:
			out = append(out, color.CMYK{e[0], e[1], e[2], e[3]})
		}
	}
	return out
}

// withAlpha is img with alpha's grey as its alpha.
func withAlpha(img, alpha image.Image) image.Image {
	b := img.Bounds()
	out := image.NewNRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c, _ := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			a, _ := color.GrayModel.Convert(alpha.At(x, y)).(color.Gray)
			c.A = a.Y
			out.SetNRGBA(x, y, c)
		}
	}
	return out
}
