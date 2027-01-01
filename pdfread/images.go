package pdfread

import (
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"

	"golang.org/x/image/ccitt"

	"github.com/LaPingvino/inquire/internal/jbig2"
	"github.com/LaPingvino/inquire/internal/jpeg2000"

	"github.com/LaPingvino/inquire/pdfparse"
)

// PageImage is the largest image on a page: the scan of a scanned page.
func PageImage(p pdfparse.Page) (image.Image, error) {
	x, mask := scanOf(p)
	if x.IsNull() {
		return nil, fmt.Errorf("no text and no image on the page")
	}
	img, err := DecodeImage(x)
	if err != nil || !mask {
		return img, err
	}
	// A mask is alpha, not a picture: 0 is transparent (the paper)
	// and 1 opaque (the ink), through its Decode array either way,
	// so rendering it as a picture gives white ink on black paper.
	// Turn it round: ink black, paper white, as OCR expects.
	return inverted(img), nil
}

// inverted is img with its luminance turned round.
func inverted(img image.Image) image.Image {
	b := img.Bounds()
	gray := image.NewGray(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			g := color.GrayModel.Convert(img.At(x, y)).(color.Gray)
			gray.SetGray(x, y, color.Gray{Y: 255 - g.Y})
		}
	}
	return gray
}

// scanOf is the image on a page OCR reads: the largest; for a scan in
// layers (the Internet Archive's: a JPEG 2000 foreground, coloured,
// shown through a 1-bit mask), the mask, which is the ink, and then
// mask is true. Null if the page has no image.
func scanOf(p pdfparse.Page) (pdfparse.Value, bool) {
	xobjects := p.V.Key("Resources").Key("XObject")
	var best pdfparse.Value
	area := int64(0)
	for _, name := range xobjects.Keys() {
		x := xobjects.Key(name)
		if x.Key("Subtype").Name() != "Image" {
			continue
		}
		if a := x.Key("Width").Int64() * x.Key("Height").Int64(); a > area {
			best, area = x, a
		}
	}
	if filterOf(best) == "JPXDecode" {
		if m := best.Key("SMask"); m.Kind() == pdfparse.Stream && m.Key("BitsPerComponent").Int64() == 1 && readable(m) {
			return m, true
		}
	}
	return best, false
}

// filterOf is the name of an image's own filter (the last one).
func filterOf(x pdfparse.Value) string {
	filter := x.Key("Filter")
	if filter.Kind() == pdfparse.Array {
		if n := filter.Len(); n > 0 {
			filter = filter.Index(n - 1)
		}
	}
	return filter.Name()
}

// readable says if DecodeImage can decode an image.
func readable(x pdfparse.Value) bool { return !x.IsNull() }

// DecodeImage decodes a PDF image: JPEG, JPEG 2000, fax (CCITT), JBIG2
// or plain pixels.
func DecodeImage(x pdfparse.Value) (img image.Image, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("decoding the image: %v", p)
		}
	}()
	w, h := int(x.Key("Width").Int64()), int(x.Key("Height").Int64())
	filter := x.Key("Filter")
	params := x.Key("DecodeParms")
	if filter.Kind() == pdfparse.Array { // the last filter is the image's own
		if n := filter.Len(); n > 0 {
			filter, params = filter.Index(n-1), params.Index(n-1)
		}
	}
	switch filter.Name() {
	case "DCTDecode":
		return jpeg.Decode(x.RawReader())
	case "CCITTFaxDecode":
		sf := ccitt.Group3
		if params.Key("K").Int64() < 0 {
			sf = ccitt.Group4
		}
		if cols := params.Key("Columns").Int64(); cols > 0 {
			w = int(cols)
		}
		gray := image.NewGray(image.Rect(0, 0, w, h))
		// fax is white on black unless BlackIs1
		ferr := ccitt.DecodeIntoGray(gray, x.RawReader(), ccitt.MSB, sf,
			&ccitt.Options{Align: params.Key("EncodedByteAlign").Bool(), Invert: params.Key("BlackIs1").Bool()})
		if ferr != nil && ferr != io.ErrUnexpectedEOF {
			return nil, ferr
		}
		return gray, nil
	case "JBIG2Decode":
		data, rerr := io.ReadAll(x.RawReader())
		if rerr != nil {
			return nil, rerr
		}
		var globals []byte
		if g := params.Key("JBIG2Globals"); g.Kind() == pdfparse.Stream {
			if globals, err = io.ReadAll(g.Reader()); err != nil {
				return nil, err
			}
		}
		gray, jerr := jbig2.Decode(data, globals, w, h)
		if jerr != nil {
			return nil, jerr
		}
		// ink is black, unless the PDF turns its samples round: a Decode
		// of [1 0], or a palette whose first entry is light (some scanners
		// store the paper as 1s)
		if paperIsZero(x) {
			for i := range gray.Pix {
				gray.Pix[i] = 255 - gray.Pix[i]
			}
		}
		return gray, nil
	case "JPXDecode":
		// The stream is a JPEG 2000 codestream (sometimes a whole JP2
		// file). Its colour is the codestream's own. One case it
		// cannot know: a PDF ColorSpace of DeviceCMYK over four
		// components, where the decoder takes the fourth component
		// for opacity — colours come out wrong, luminance roughly
		// right, which is what OCR reads.
		img, jerr := jpeg2000.Decode(x.RawReader())
		if jerr != nil {
			return nil, fmt.Errorf("the JPEG 2000 scan: %w", jerr)
		}
		return img, nil
	}
	// plain pixels, perhaps Flate-compressed
	data, err := io.ReadAll(x.Reader())
	if err != nil {
		return nil, err
	}
	bits := int(x.Key("BitsPerComponent").Int64())
	img, err = rawImage(data, w, h, bits, components(x.Key("ColorSpace")))
	if err == nil && bits == 1 && paperIsZero(x) {
		// as with JBIG2 above: the PDF turns its samples round
		img = inverted(img)
	}
	return img, err
}

func components(cs pdfparse.Value) int {
	name := cs.Name()
	if cs.Kind() == pdfparse.Array && cs.Len() > 0 {
		name = cs.Index(0).Name()
		if name == "ICCBased" {
			return int(cs.Index(1).Key("N").Int64())
		}
	}
	switch name {
	case "DeviceRGB", "CalRGB":
		return 3
	case "DeviceCMYK":
		return 4
	}
	return 1
}

// rawImage is uncompressed image data as a grey image.
func rawImage(data []byte, w, h, bits, comps int) (image.Image, error) {
	if bits == 0 {
		bits = 8
	}
	stride := (w*bits*comps + 7) / 8
	if len(data) < stride*h {
		return nil, fmt.Errorf("the image's data is short")
	}
	gray := image.NewGray(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		row := data[y*stride : (y+1)*stride]
		for x := 0; x < w; x++ {
			var v uint8
			switch {
			case bits == 1:
				if row[x/8]&(0x80>>(x%8)) != 0 {
					v = 255
				}
			case bits == 8 && comps == 1:
				v = row[x]
			case bits == 8 && comps >= 3:
				r, g, b := row[x*comps], row[x*comps+1], row[x*comps+2]
				if comps == 4 { // CMYK: light where there is little ink
					v = uint8(255 - min(255, (int(r)+int(g)+int(b))/3+int(row[x*comps+3])))
				} else {
					gc, _ := color.GrayModel.Convert(color.RGBA{r, g, b, 255}).(color.Gray)
					v = gc.Y
				}
			default:
				return nil, fmt.Errorf("images with %d bits per component cannot be read", bits)
			}
			gray.SetGray(x, y, color.Gray{Y: v})
		}
	}
	return gray, nil
}

// paperIsZero reports whether a 1-bit image's 0 samples are the paper
// (light) rather than the ink: through its Decode array or its palette.
func paperIsZero(x pdfparse.Value) bool {
	inverted := false
	if d := x.Key("Decode"); d.Len() == 2 && d.Index(0).Float64() > d.Index(1).Float64() {
		inverted = true
	}
	cs := x.Key("ColorSpace")
	if cs.Kind() != pdfparse.Array || cs.Len() < 4 || cs.Index(0).Name() != "Indexed" {
		return inverted
	}
	var lookup []byte
	switch l := cs.Index(3); l.Kind() {
	case pdfparse.String:
		lookup = []byte(l.RawString())
	case pdfparse.Stream:
		lookup, _ = io.ReadAll(l.Reader())
	}
	n := components(cs.Index(1)) // bytes per palette entry
	if n < 1 || len(lookup) < 2*n {
		return inverted
	}
	light := func(e []byte) int {
		sum := 0
		for _, b := range e {
			sum += int(b)
		}
		if n == 4 { // CMYK: ink makes it dark
			return 255 - sum/4
		}
		return sum / n
	}
	// sample 0 is the palette's first entry (after Decode)
	first, second := lookup[:n], lookup[n:2*n]
	if inverted {
		first, second = second, first
	}
	return light(first) > light(second)
}
