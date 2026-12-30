// Package press is print colour: parametric CMYK separations for two
// named press conditions (FOGRA39 coated, FOGRA47 uncoated), the proof
// statistics a check reports (total ink, out-of-gamut share), and a
// generated ICC output profile describing the separation, for a PDF's
// output intent.
//
// Honesty first: these are not the ICC profiles their names evoke.
// The FOGRA39 (ISO Coated v2) and PSO Uncoated (FOGRA47) profiles are
// other people's measurement data under their own licences, so
// InQuire does not bundle them. What is here is a parametric model —
// grey-component replacement with a black-generation curve, per-ink
// tone (dot-gain) compensation, a total-ink limit, and a gamut
// boundary estimated in Lab — whose parameters are chosen for the
// named condition and written down in Profile. It separates like a
// press profile in shape (black text stays on the black ink alone,
// saturated darks are ink-limited, uncoated paper takes less ink and
// gains more), and the ICC profile it generates describes this model,
// not a measured press. A printer who asks for their own profile
// still wants theirs; this is for making a sane CMYK file and
// proofing it before that conversation.
package press

import (
	"image"
	"image/color"
	"math"
)

// Intent is a rendering intent: how colours the press cannot print
// are brought into its gamut.
type Intent string

const (
	// Perceptual compresses saturation toward the gamut, keeping
	// relations between colours: the painting default.
	Perceptual Intent = "perceptual"
	// Relative clips at the gamut boundary and the ink limit,
	// keeping in-gamut colours as they are.
	Relative Intent = "relative"
	// Saturation boosts saturation, at the cost of hue accuracy.
	Saturation Intent = "saturation"
	// Absolute simulates the paper white: white prints as the
	// paper's own tint, not as no ink.
	Absolute Intent = "absolute"
)

// IntentOf reads an intent's name ("" is Perceptual, the default for
// pictures); ok false for a name that is none of them.
func IntentOf(s string) (Intent, bool) {
	switch Intent(s) {
	case "":
		return Perceptual, true
	case Perceptual, Relative, Saturation, Absolute:
		return Intent(s), true
	}
	return "", false
}

// Profile is a press condition as the parametric model knows it.
// Every number is a house parameter for the named condition, not
// measured data (see the package comment).
type Profile struct {
	// Name is the profile's name as documents give it ("fogra39").
	Name string
	// Label names the condition for people and for a PDF's output
	// intent ("FOGRA39 / ISO Coated v2").
	Label string
	// Condition is the output-condition identifier (the registry
	// name a PDF/X output intent carries).
	Condition string
	// InkLimit is the most total ink (C+M+Y+K, 3.0 is 300%) the
	// separation lays down, and the proof check's limit.
	InkLimit float64
	// GCR is how much of the grey component (the least of C, M, Y)
	// the black ink takes over at full strength; BlackStart is the
	// grey component under which black generation only begins, so
	// light colours keep their chromatic inks.
	GCR, BlackStart float64
	// DotGain is the midtone tone-value increase compensated for
	// (0.14: a 50% dot prints at about 57% before compensation).
	DotGain float64
	// Paper is the paper white in Lab (D50), for the absolute
	// intent and the generated ICC profile's white point.
	PaperL, PaperA, PaperB float64
	// MaxChroma is the gamut boundary's greatest Lab chroma (at
	// mid lightness), for the out-of-gamut estimate.
	MaxChroma float64
	// Compress is the perceptual intent's saturation compression
	// at full saturation (uncoated paper compresses more).
	Compress float64
}

// FOGRA39 is coated paper (ISO Coated v2's condition): a 300% ink
// limit, moderate dot gain.
var FOGRA39 = Profile{
	Name: "fogra39", Label: "FOGRA39 / ISO Coated v2", Condition: "FOGRA39",
	InkLimit: 3.00, GCR: 0.90, BlackStart: 0.10, DotGain: 0.14,
	PaperL: 95, PaperA: 0, PaperB: -2, MaxChroma: 88, Compress: 0.18,
}

// FOGRA47 is uncoated paper (PSO Uncoated's condition): less ink
// (260%), more dot gain, a smaller gamut, a warmer paper.
var FOGRA47 = Profile{
	Name: "fogra47", Label: "FOGRA47 / PSO Uncoated", Condition: "FOGRA47",
	InkLimit: 2.60, GCR: 0.95, BlackStart: 0.12, DotGain: 0.22,
	PaperL: 93, PaperA: 0.5, PaperB: 2, MaxChroma: 72, Compress: 0.28,
}

// Profiles are the press conditions by name.
var Profiles = map[string]Profile{"fogra39": FOGRA39, "fogra47": FOGRA47}

// Of reads a profile by name; ok false for a name that is none.
func Of(name string) (Profile, bool) {
	p, ok := Profiles[name]
	return p, ok
}

// CMYK is a separation: the four inks, 0–1 each.
type CMYK struct{ C, M, Y, K float64 }

// Total is the total ink (3.0 is 300%).
func (c CMYK) Total() float64 { return c.C + c.M + c.Y + c.K }

// Convert separates an sRGB colour (channels 0–1) for the profile
// under the intent. A grey, black included, separates onto the black
// ink alone (K100 text stays K100); any other colour by grey-
// component replacement, tone compensation and the ink limit.
func (p Profile) Convert(r, g, b float64, intent Intent) CMYK {
	r, g, b = clamp01(r), clamp01(g), clamp01(b)
	if r == g && g == b {
		// a grey is the black ink alone, whatever the intent: text
		// and rules must not become a rich black by conversion
		return CMYK{K: 1 - r}
	}
	r, g, b = p.intentRGB(r, g, b, intent)
	c, m, y := 1-r, 1-g, 1-b
	grey := min(c, m, y)
	k := p.black(grey)
	if k > 0 && k < 1 {
		c, m, y = (c-k)/(1-k), (m-k)/(1-k), (y-k)/(1-k)
	} else if k >= 1 {
		c, m, y = 0, 0, 0
	}
	c, m, y = p.tone(c), p.tone(m), p.tone(y)
	k = p.toneK(k)
	out := CMYK{c, m, y, k}
	if intent == Absolute {
		out = p.paperTint(out)
	}
	return p.limit(out)
}

// black is the black generation curve: nothing under BlackStart,
// rising to GCR of the grey component.
func (p Profile) black(grey float64) float64 {
	if grey <= p.BlackStart {
		return 0
	}
	t := (grey - p.BlackStart) / (1 - p.BlackStart)
	return p.GCR * grey * math.Pow(t, 0.6)
}

// tone compensates an ink's dot gain: less dot area asked for than
// the naive share, most at the midtone.
func (p Profile) tone(a float64) float64 {
	return clamp01(a - p.DotGain*a*(1-a))
}

// toneK is tone for the black ink, whose gain is compensated less
// (black generation already shapes it).
func (p Profile) toneK(a float64) float64 {
	return clamp01(a - 0.6*p.DotGain*a*(1-a))
}

// limit brings a separation under the ink limit by taking the
// chromatic inks down together (hue kept, black kept).
func (p Profile) limit(c CMYK) CMYK {
	total := c.Total()
	if total <= p.InkLimit {
		return c
	}
	chroma := c.C + c.M + c.Y
	if chroma <= 0 {
		return c
	}
	f := (p.InkLimit - c.K) / chroma
	if f < 0 {
		f = 0
	}
	c.C, c.M, c.Y = c.C*f, c.M*f, c.Y*f
	return c
}

// paperTint adds the paper's own tint under the absolute intent: a
// white is the paper, slightly warm or cool, not no ink at all. The
// tint is small and fades as the colour darkens.
func (p Profile) paperTint(c CMYK) CMYK {
	light := 1 - c.K
	// paper b* negative (coated, bluish): a touch of cyan; positive
	// (uncoated, warm): a touch of yellow
	if p.PaperB < 0 {
		c.C += 0.02 * light
	} else {
		c.Y += 0.03 * light
		c.M += 0.01 * light
	}
	c.C, c.M, c.Y = clamp01(c.C), clamp01(c.M), clamp01(c.Y)
	return c
}

// intentRGB is the intent's pre-transform in sRGB.
func (p Profile) intentRGB(r, g, b float64, intent Intent) (float64, float64, float64) {
	lum := 0.2126*r + 0.7152*g + 0.0722*b
	sat := max(r, g, b) - min(r, g, b)
	switch intent {
	case Perceptual:
		// compress saturation toward the grey of the same
		// lightness, more the more saturated (relations kept)
		f := p.Compress * sat
		r, g, b = r+(lum-r)*f, g+(lum-g)*f, b+(lum-b)*f
	case Saturation:
		f := 1.15
		r, g, b = lum+(r-lum)*f, lum+(g-lum)*f, lum+(b-lum)*f
	}
	return clamp01(r), clamp01(g), clamp01(b)
}

// Lab is an sRGB colour in CIE Lab (D50, the print white).
func Lab(r, g, b float64) (l, a, bb float64) {
	lin := func(v float64) float64 {
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	r, g, b = lin(clamp01(r)), lin(clamp01(g)), lin(clamp01(b))
	// sRGB to XYZ (D65), then Bradford adaptation to D50
	x := 0.4124*r + 0.3576*g + 0.1805*b
	y := 0.2126*r + 0.7152*g + 0.0722*b
	z := 0.0193*r + 0.1192*g + 0.9505*b
	x, y, z = 0.9556*x-0.0230*y+0.0632*z, -0.0283*x+1.0099*y+0.0210*z, 0.0123*x-0.0205*y+1.3300*z
	f := func(t float64) float64 {
		if t > 0.008856 {
			return math.Cbrt(t)
		}
		return 7.787*t + 16.0/116
	}
	// D50 white
	fx, fy, fz := f(x/0.9642), f(y/1.0), f(z/0.8251)
	return 116*fy - 16, 500 * (fx - fy), 200 * (fy - fz)
}

// OutOfGamut reports whether an sRGB colour is estimated outside the
// profile's gamut: its Lab chroma past the boundary at its
// lightness. An estimate, for a proof warning, not a measurement.
func (p Profile) OutOfGamut(r, g, b float64) bool {
	l, a, bb := Lab(r, g, b)
	chroma := math.Hypot(a, bb)
	// the boundary: widest at mid lightness, closing to the paper
	// white and to black
	t := (l - 50) / 58
	bound := p.MaxChroma * math.Max(0, 1-t*t)
	return chroma > bound
}

// Stats is a picture's proof numbers under a profile.
type Stats struct {
	// Pixels counted (a sample, for a large picture: ProofOf).
	Pixels int
	// MaxInk and MeanInk are the total ink after separation
	// (3.0 is 300%): the most any pixel lays down, and the mean.
	MaxInk, MeanInk float64
	// OutOfGamut is the share of pixels (0–1) estimated outside
	// the gamut before separation.
	OutOfGamut float64
}

// ProofOf measures a picture under the profile and intent without
// converting it: what the separation would lay down, and how much
// of it the press cannot print as seen. A large picture is sampled
// (about a million pixels at most), so a proof is quick.
func (p Profile) ProofOf(img image.Image, intent Intent) Stats {
	return p.proof(img, intent, true)
}

func (p Profile) proof(img image.Image, intent Intent, sample bool) Stats {
	b := img.Bounds()
	step := 1
	if sample {
		for (b.Dx()/step)*(b.Dy()/step) > 1<<20 {
			step++
		}
	}
	var st Stats
	var ink, out float64
	for y := b.Min.Y; y < b.Max.Y; y += step {
		for x := b.Min.X; x < b.Max.X; x += step {
			r, g, bl := rgbAt(img, x, y)
			total := p.Convert(r, g, bl, intent).Total()
			ink += total
			st.MaxInk = max(st.MaxInk, total)
			if p.OutOfGamut(r, g, bl) {
				out++
			}
			st.Pixels++
		}
	}
	if st.Pixels > 0 {
		st.MeanInk = ink / float64(st.Pixels)
		st.OutOfGamut = out / float64(st.Pixels)
	}
	return st
}

// ConvertImage separates a picture: an opaque RGB picture becomes a
// CMYK one, pixel for pixel, with its proof statistics. A picture
// already CMYK or grey is returned as it is (converted false): a
// press file's own separation is not re-separated.
func (p Profile) ConvertImage(img image.Image, intent Intent) (out *image.CMYK, st Stats, converted bool) {
	switch img.(type) {
	case *image.CMYK, *image.Gray, *image.Gray16:
		return nil, Stats{}, false
	}
	b := img.Bounds()
	out = image.NewCMYK(b)
	var ink, outN float64
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl := rgbAt(img, x, y)
			c := p.Convert(r, g, bl, intent)
			out.SetCMYK(x, y, color.CMYK{
				uint8(math.Round(c.C * 255)), uint8(math.Round(c.M * 255)),
				uint8(math.Round(c.Y * 255)), uint8(math.Round(c.K * 255)),
			})
			ink += c.Total()
			st.MaxInk = max(st.MaxInk, c.Total())
			if p.OutOfGamut(r, g, bl) {
				outN++
			}
			st.Pixels++
		}
	}
	if st.Pixels > 0 {
		st.MeanInk = ink / float64(st.Pixels)
		st.OutOfGamut = outN / float64(st.Pixels)
	}
	return out, st, true
}

// Opaque reports whether every pixel of a picture is opaque (a
// transparent picture keeps its alpha in RGB; a CMYK separation has
// nowhere to put it).
func Opaque(img image.Image) bool {
	if o, ok := img.(interface{ Opaque() bool }); ok {
		return o.Opaque()
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a != 0xffff {
				return false
			}
		}
	}
	return true
}

func rgbAt(img image.Image, x, y int) (r, g, b float64) {
	rr, gg, bb, _ := img.At(x, y).RGBA()
	return float64(rr>>8) / 255, float64(gg>>8) / 255, float64(bb>>8) / 255
}

func clamp01(v float64) float64 { return min(max(v, 0), 1) }
