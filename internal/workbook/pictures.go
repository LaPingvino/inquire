package workbook

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

// drawPNG draws a w×h picture with f giving each pixel, as an
// uncompressed PNG (the same bytes whatever Go's deflate does).
func drawPNG(w, h int, f func(x, y int) color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, f(x, y))
		}
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.NoCompression}
	if err := enc.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

// PlaceholderPNG is Word's grey "insert a picture" box: grey with a
// darker frame and a cross.
func PlaceholderPNG() []byte {
	return drawPNG(48, 32, func(x, y int) color.RGBA {
		switch {
		case x == 0 || y == 0 || x == 47 || y == 31:
			return color.RGBA{150, 150, 150, 255}
		case x*32 == y*48 || (47-x)*32 == y*48:
			return color.RGBA{180, 180, 180, 255}
		}
		return color.RGBA{225, 225, 225, 255}
	})
}

// RiverPNG is a small picture of a river under a sky.
func RiverPNG() []byte {
	return drawPNG(48, 32, func(x, y int) color.RGBA {
		wave := 18 + int(3*math.Sin(float64(x)/5))
		switch {
		case y < 12:
			return color.RGBA{170, 210, 240, 255}
		case y < wave:
			return color.RGBA{90, 160, 80, 255}
		case y < wave+8:
			return color.RGBA{40, 110, 190, 255}
		}
		return color.RGBA{90, 160, 80, 255}
	})
}

// LogoPNG is the series' small round logo (the header's), the same in
// the sample and the filled book.
func LogoPNG() []byte {
	return drawPNG(16, 16, func(x, y int) color.RGBA {
		dx, dy := float64(x)-7.5, float64(y)-7.5
		if dx*dx+dy*dy < 49 {
			return color.RGBA{230, 140, 40, 255}
		}
		return color.RGBA{255, 255, 255, 255}
	})
}

// StarsPNG is a row of stars that closes the exercises (decoration, the
// same in both).
func StarsPNG() []byte {
	return drawPNG(40, 8, func(x, y int) color.RGBA {
		cx := x%8 - 4
		if cx*cx+(y-4)*(y-4) < 6 {
			return color.RGBA{240, 200, 40, 255}
		}
		return color.RGBA{255, 255, 255, 255}
	})
}
