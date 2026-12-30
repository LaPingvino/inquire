package canvas

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/pdfw"
	"github.com/LaPingvino/inquire/units"
)

// Gradient is a linear gradient as CSS's linear-gradient() says it:
// Angle in degrees clockwise from "to top" (180: top to bottom, the
// default; 90: left to right), its stops' inks at offsets along the line
// (0–1, rising) that runs through the box's centre long enough for its
// corners to take the end colours.
type Gradient struct {
	Angle float64
	Stops []GradientStop
}

// GradientStop is a colour at an offset (0–1) on a gradient's line.
type GradientStop struct {
	Ink Ink
	At  float64
}

// GradientOf reads CSS's "linear-gradient(180deg, #001d3d, #003566 60%,
// #000814)": an angle (deg, turn, rad, or "to bottom", "to top right"…;
// default to bottom), then two or more colours (canvas.InkOf: "#rrggbb",
// "cmyk(…)"), each with an offset as a percentage or not (spread evenly
// between those that have one). ok false for anything else.
func GradientOf(s string) (Gradient, bool) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(strings.ToLower(s), "linear-gradient(") || !strings.HasSuffix(s, ")") {
		return Gradient{}, false
	}
	args := splitTop(s[len("linear-gradient(") : len(s)-1])
	g := Gradient{Angle: 180}
	if len(args) > 0 {
		if a, ok := gradientAngle(args[0]); ok {
			g.Angle, args = a, args[1:]
		}
	}
	if len(args) < 2 {
		return Gradient{}, false
	}
	at := make([]float64, len(args))
	for i, a := range args {
		f := units.Fields(a)
		if len(f) == 0 || len(f) > 2 {
			return Gradient{}, false
		}
		ink, ok := InkOf(f[0])
		if !ok {
			return Gradient{}, false
		}
		at[i] = math.NaN()
		if len(f) == 2 {
			v, err := strconv.ParseFloat(strings.TrimSuffix(f[1], "%"), 64)
			if err != nil || !strings.HasSuffix(f[1], "%") {
				return Gradient{}, false
			}
			at[i] = v / 100
		}
		g.Stops = append(g.Stops, GradientStop{Ink: ink})
	}
	spread(at)
	for i := range at {
		g.Stops[i].At = at[i]
	}
	return g, true
}

// spread sets the offsets not given (NaN): the ends 0 and 1, the others
// evenly between their neighbours that have one; each no less than the
// one before.
func spread(at []float64) {
	if math.IsNaN(at[0]) {
		at[0] = 0
	}
	if math.IsNaN(at[len(at)-1]) {
		at[len(at)-1] = 1
	}
	for i := 1; i < len(at); i++ {
		if !math.IsNaN(at[i]) {
			continue
		}
		j := i
		for math.IsNaN(at[j]) {
			j++
		}
		for k := i; k < j; k++ {
			at[k] = at[i-1] + (at[j]-at[i-1])*float64(k-i+1)/float64(j-i+1)
		}
	}
	for i := 1; i < len(at); i++ {
		at[i] = max(at[i], at[i-1])
	}
}

// splitTop splits s at commas not inside parentheses.
func splitTop(s string) []string {
	var out []string
	depth, start := 0, 0
	for i, r := range s {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	return append(out, strings.TrimSpace(s[start:]))
}

// gradientAngle reads a gradient's direction: an angle or "to" a side or
// corner (a corner as the diagonal's direction, not CSS's box-dependent
// one: 45° steps).
func gradientAngle(s string) (float64, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if side, ok := strings.CutPrefix(s, "to "); ok {
		f := strings.Fields(side)
		v := map[string][2]float64{"top": {0, 1}, "bottom": {0, -1}, "right": {1, 0}, "left": {-1, 0}}
		var x, y float64
		for _, w := range f {
			d, ok := v[w]
			if !ok {
				return 0, false
			}
			x, y = x+d[0], y+d[1]
		}
		if x == 0 && y == 0 {
			return 0, false
		}
		return math.Mod(math.Atan2(x, y)*180/math.Pi+360, 360), true
	}
	for unit, per := range map[string]float64{"deg": 1, "turn": 360, "rad": 180 / math.Pi, "grad": 0.9} {
		if num, ok := strings.CutSuffix(s, unit); ok {
			v, err := strconv.ParseFloat(num, 64)
			if err != nil {
				return 0, false
			}
			return math.Mod(v*per+360*16, 360), true
		}
	}
	return 0, false
}

// line is the gradient's line in a box (x, y, w, h; y down): from its
// start to its end, through the box's centre.
func (g Gradient) line(x, y, w, h float64) (x0, y0, x1, y1 float64) {
	s, c := math.Sincos(g.Angle * math.Pi / 180)
	half := (math.Abs(w*s) + math.Abs(h*c)) / 2
	cx, cy := x+w/2, y+h/2
	dx, dy := s*half, -c*half // (CSS's 0deg points up: y down is minus)
	return cx - dx, cy - dy, cx + dx, cy + dy
}

// at is the gradient's colour at t (0–1 along its line), in RGB.
func (g Gradient) at(t float64) color.RGBA {
	st := g.Stops
	if t <= st[0].At {
		return st[0].Ink.rgba()
	}
	for i := 1; i < len(st); i++ {
		if t <= st[i].At {
			a, b := st[i-1], st[i]
			f := 0.0
			if b.At > a.At {
				f = (t - a.At) / (b.At - a.At)
			}
			mix := func(p, q uint8) uint8 { return uint8(math.Round(float64(p) + (float64(q)-float64(p))*f)) }
			return color.RGBA{mix(a.Ink.R, b.Ink.R), mix(a.Ink.G, b.Ink.G), mix(a.Ink.B, b.Ink.B), 255}
		}
	}
	return st[len(st)-1].Ink.rgba()
}

// FillGradient fills the rectangle x, y, w, h (its corners rounded to r)
// with a gradient: in the PDF an axial shading, in device CMYK when every
// stop is CMYK (or the document paints in it: SetDeviceCMYK), else in
// RGB, a CMYK stop by its RGB stand-in.
func (d *Doc) FillGradient(x, y, w, h, r float64, g Gradient) {
	if d.err != nil || d.cur() == nil || len(g.Stops) < 2 || w <= 0 || h <= 0 {
		return
	}
	k := d.k
	X, Y, W, H, R := x*k, y*k, w*k, h*k, min(r, w/2, h/2)*k
	cmyk := d.deviceCMYK
	if !cmyk {
		cmyk = true
		for _, s := range g.Stops {
			cmyk = cmyk && s.Ink.CMYK
		}
	}
	space := "DeviceRGB"
	if cmyk {
		space = "DeviceCMYK"
	} else {
		d.paintedRGB = true
	}
	offsets := make([]float64, len(g.Stops))
	colors := make([][]float64, len(g.Stops))
	for i, s := range g.Stops {
		offsets[i] = s.At
		if cmyk {
			c := d.painted(s.Ink)
			d.noteInk(c.C + c.M + c.Y + c.K)
			colors[i] = []float64{c.C, c.M, c.Y, c.K}
		} else {
			colors[i] = []float64{float64(s.Ink.R) / 255, float64(s.Ink.G) / 255, float64(s.Ink.B) / 255}
		}
	}
	x0, y0, x1, y1 := g.line(X, Y, W, H)
	d.content(false, func() {
		p := d.cur()
		p.Save()
		roundedPath(p, X, Y, W, H, R)
		p.Clip(false)
		p.AxialShading(space, x0, y0, x1, y1, offsets, colors)
		p.Restore()
	})
	if d.record {
		gg := g
		d.add(Box{X: X, Y: Y, W: W, H: H, Radius: R, Fill: true, FillColor: g.Stops[0].Ink.rgba(), Gradient: &gg, Paint: d.paint()})
	}
}

// roundedPath makes a rectangle's path, its corners rounded to r.
func roundedPath(p *pdfw.Page, x, y, w, h, r float64) {
	if r <= 0 {
		p.MoveTo(x, y)
		p.LineTo(x+w, y)
		p.LineTo(x+w, y+h)
		p.LineTo(x, y+h)
		p.ClosePath()
		return
	}
	c := r * 0.5523
	p.MoveTo(x+r, y)
	p.LineTo(x+w-r, y)
	p.CurveTo(x+w-r+c, y, x+w, y+r-c, x+w, y+r)
	p.LineTo(x+w, y+h-r)
	p.CurveTo(x+w, y+h-r+c, x+w-r+c, y+h, x+w-r, y+h)
	p.LineTo(x+r, y+h)
	p.CurveTo(x+r-c, y+h, x, y+h-r+c, x, y+h-r)
	p.LineTo(x, y+r)
	p.CurveTo(x, y+r-c, x+r-c, y, x+r, y)
	p.ClosePath()
}

// gradientBox paints a box filled with a gradient pixel by pixel (its
// rounded corners as roundBox's).
func gradientBox(img *image.RGBA, b Box, scale float64) {
	x0, y0, x1, y1, rad := b.X*scale, b.Y*scale, (b.X+b.W)*scale, (b.Y+b.H)*scale, b.Radius*scale
	lx0, ly0, lx1, ly1 := b.Gradient.line(x0, y0, x1-x0, y1-y0)
	dx, dy := lx1-lx0, ly1-ly0
	l2 := dx*dx + dy*dy
	bounds := img.Bounds()
	for py := max(int(y0), bounds.Min.Y); py < min(int(math.Ceil(y1)), bounds.Max.Y); py++ {
		for px := max(int(x0), bounds.Min.X); px < min(int(math.Ceil(x1)), bounds.Max.X); px++ {
			fx, fy := float64(px)+0.5, float64(py)+0.5
			if rad > 0 {
				cx, cy := min(max(fx, x0+rad), x1-rad), min(max(fy, y0+rad), y1-rad)
				if math.Hypot(fx-cx, fy-cy) > rad {
					continue
				}
			}
			t := 0.0
			if l2 > 0 {
				t = ((fx-lx0)*dx + (fy-ly0)*dy) / l2
			}
			fillRect(img, float64(px), float64(py), float64(px+1), float64(py+1), b.Gradient.at(t), b.Paint)
		}
	}
}
