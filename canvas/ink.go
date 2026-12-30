package canvas

import (
	"image"
	"image/color"

	"github.com/LaPingvino/inquire/pdfw"
	"github.com/LaPingvino/inquire/press"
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

// SetPressProfile paints for a press condition: every colour
// separated by the profile's parametric model (press), RGB pictures
// separated as they are registered, and the PDF carrying the
// condition's output intent with the generated ICC profile embedded.
// Black and greys stay on the black ink alone.
func (d *Doc) SetPressProfile(p press.Profile, intent press.Intent) {
	d.press, d.pressIntent, d.deviceCMYK = &p, intent, true
	d.pdf.OutputIntent = &pdfw.OutputIntent{
		Identifier: p.Condition,
		Info:       p.Label + " (InQuire parametric separation)",
		Profile:    p.ICCProfile(),
	}
}

// PressProfile is the press condition painted for, if any.
func (d *Doc) PressProfile() (press.Profile, press.Intent, bool) {
	if d.press == nil {
		return press.Profile{}, "", false
	}
	return *d.press, d.pressIntent, true
}

// painted is an ink as this document paints it: a press profile's
// separation, device CMYK's naive one, or as given.
func (d *Doc) painted(c Ink) Ink {
	if c.CMYK {
		return c
	}
	if d.press != nil {
		s := d.press.Convert(float64(c.R)/255, float64(c.G)/255, float64(c.B)/255, d.pressIntent)
		return Ink{R: c.R, G: c.G, B: c.B, CMYK: true, C: s.C, M: s.M, Y: s.Y, K: s.K}
	}
	if d.deviceCMYK {
		return c.Device()
	}
	return c
}

// noteInk records a total ink (3.0 is 300%) painted on the current
// page (Drawing.PageInk).
func (d *Doc) noteInk(total float64) {
	if d.page <= 0 || total <= 0 {
		return
	}
	if d.pageInk == nil {
		d.pageInk = map[int]float64{}
	}
	d.pageInk[d.page] = max(d.pageInk[d.page], total)
}

// noteTextInk records text printed in a rich black (Drawing.RichBlack):
// chromatic inks together over 30% under a black of 70% or more, where
// K100 (or a grey on K alone) is what small text wants.
func (d *Doc) noteTextInk() {
	c := d.painted(d.txt)
	if !c.CMYK || c.K < 0.7 || c.C+c.M+c.Y <= 0.3 || d.page <= 0 {
		return
	}
	if d.richBlack == nil {
		d.richBlack = map[int]Ink{}
	}
	if _, ok := d.richBlack[d.page]; !ok {
		d.richBlack[d.page] = c
	}
}

// proofInto fills a Drawing's proof fields from the document.
func (d *Doc) proofInto(out *Drawing) {
	if d.press != nil {
		out.Press = d.press.Name
		out.OutputIntent = d.pdf.OutputIntent != nil
	}
	out.ImageProof = d.imageProof
	out.PageInk = d.pageInk
	out.RichBlack = d.richBlack
}

// pictureInk is a CMYK or grey picture's most total ink, sampled;
// ok false for an RGB one (its ink is a conversion's to say).
func pictureInk(img image.Image) (float64, bool) {
	b := img.Bounds()
	step := 1
	for (b.Dx()/step)*(b.Dy()/step) > 1<<20 {
		step++
	}
	var most float64
	switch img.(type) {
	case *image.CMYK:
		for y := b.Min.Y; y < b.Max.Y; y += step {
			for x := b.Min.X; x < b.Max.X; x += step {
				c := color.CMYKModel.Convert(img.At(x, y)).(color.CMYK)
				most = max(most, (float64(c.C)+float64(c.M)+float64(c.Y)+float64(c.K))/255)
			}
		}
		return most, true
	case *image.Gray, *image.Gray16:
		for y := b.Min.Y; y < b.Max.Y; y += step {
			for x := b.Min.X; x < b.Max.X; x += step {
				g := color.GrayModel.Convert(img.At(x, y)).(color.Gray)
				most = max(most, 1-float64(g.Y)/255)
			}
		}
		return most, true
	}
	return 0, false
}

func (d *Doc) setFill(p *pdfw.Page, c Ink) {
	c = d.painted(c)
	if c.CMYK {
		d.noteInk(c.C + c.M + c.Y + c.K)
		p.SetFillCMYK(c.C, c.M, c.Y, c.K)
		return
	}
	d.paintedRGB = true
	p.SetFillRGB(c.R, c.G, c.B)
}

func (d *Doc) setStroke(p *pdfw.Page, c Ink) {
	c = d.painted(c)
	if c.CMYK {
		d.noteInk(c.C + c.M + c.Y + c.K)
		p.SetStrokeCMYK(c.C, c.M, c.Y, c.K)
		return
	}
	d.paintedRGB = true
	p.SetStrokeRGB(c.R, c.G, c.B)
}
