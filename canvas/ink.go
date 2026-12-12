package canvas

import (
	"image/color"

	"github.com/LaPingvino/inquire/pdfw"
	"github.com/LaPingvino/inquire/units"
)

// Ink is a colour as the PDF paints it: R, G, B (0–255), or, when CMYK
// is set, the device CMYK inks C, M, Y, K (0–1), R, G, B then the RGB
// that stands for them where only RGB is drawn (a raster, a screen).
type Ink struct {
	R, G, B    uint8
	CMYK       bool
	C, M, Y, K float64
}

// RGBInk is an RGB colour, each channel 0–255 (clamped).
func RGBInk(r, g, b int) Ink {
	c := func(v int) uint8 { return uint8(min(max(v, 0), 255)) }
	return Ink{R: c(r), G: c(g), B: c(b)}
}

// CMYKInk is a device CMYK colour, each ink 0–1.
func CMYKInk(c, m, y, k float64) Ink {
	r, g, b := units.CMYKToRGB(c, m, y, k)
	return Ink{R: r, G: g, B: b, CMYK: true, C: c, M: m, Y: y, K: k}
}

// InkOf reads a colour as InQuire's files write it ("#rrggbb",
// "cmyk(…)": units.Color, units.CMYK); ok false for anything else.
func InkOf(s string) (Ink, bool) {
	if c, m, y, k, ok := units.CMYK(s); ok {
		return CMYKInk(c, m, y, k), true
	}
	r, g, b, ok := units.Color(s)
	return Ink{R: r, G: g, B: b}, ok
}

func (c Ink) rgba() color.RGBA { return color.RGBA{c.R, c.G, c.B, 255} }

// Device is an ink as a PDF in device CMYK paints it (SetDeviceCMYK):
// a CMYK ink as it is, a grey (black too) on the black ink alone, any
// other RGB by the naive conversion (no profile).
func (c Ink) Device() Ink {
	if c.CMYK {
		return c
	}
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	if c.R == c.G && c.G == c.B {
		return Ink{R: c.R, G: c.G, B: c.B, CMYK: true, K: 1 - r}
	}
	k := 1 - max(r, g, b)
	return Ink{R: c.R, G: c.G, B: c.B, CMYK: true, C: (1 - r - k) / (1 - k), M: (1 - g - k) / (1 - k), Y: (1 - b - k) / (1 - k), K: k}
}

// SetDeviceCMYK paints every colour from now on in device CMYK (Device):
// a PDF for a press.
func (d *Doc) SetDeviceCMYK(on bool) { d.deviceCMYK = on }

func (d *Doc) setFill(p *pdfw.Page, c Ink) {
	if d.deviceCMYK {
		c = c.Device()
	}
	if c.CMYK {
		p.SetFillCMYK(c.C, c.M, c.Y, c.K)
		return
	}
	d.paintedRGB = true
	p.SetFillRGB(c.R, c.G, c.B)
}

func (d *Doc) setStroke(p *pdfw.Page, c Ink) {
	if d.deviceCMYK {
		c = c.Device()
	}
	if c.CMYK {
		p.SetStrokeCMYK(c.C, c.M, c.Y, c.K)
		return
	}
	d.paintedRGB = true
	p.SetStrokeRGB(c.R, c.G, c.B)
}
