package canvas

import (
	"math"
	"testing"
)

// GradientOf reads CSS's linear-gradient: its angle (default to bottom,
// "to right" 90°), its stops' colours and offsets (spread evenly where
// not given).
func TestGradientOf(t *testing.T) {
	g, ok := GradientOf("linear-gradient(#000000, #ff0000 25%, cmyk(0, 0, 0, 0), #0000ff)")
	if !ok || g.Angle != 180 || len(g.Stops) != 4 {
		t.Fatalf("GradientOf = %+v %v", g, ok)
	}
	want := []float64{0, 0.25, 0.625, 1}
	for i, s := range g.Stops {
		if math.Abs(s.At-want[i]) > 1e-9 {
			t.Errorf("stop %d at %v, want %v", i, s.At, want[i])
		}
	}
	if !g.Stops[2].Ink.CMYK || g.Stops[2].Ink.R != 255 {
		t.Errorf("CMYK stop = %+v", g.Stops[2].Ink)
	}
	for in, angle := range map[string]float64{
		"linear-gradient(to right, #000, #fff)":     90,
		"linear-gradient(to top right, #000, #fff)": 45,
		"linear-gradient(0.5turn, #000, #fff)":      180,
		"linear-gradient(-90deg, #000, #fff)":       270,
	} {
		if g, ok := GradientOf(in); !ok || math.Abs(g.Angle-angle) > 1e-9 {
			t.Errorf("GradientOf(%q) angle %v %v, want %v", in, g.Angle, ok, angle)
		}
	}
	for _, bad := range []string{"#ff0000", "linear-gradient(#fff)", "radial-gradient(#000, #fff)", "linear-gradient(red, blue)"} {
		if _, ok := GradientOf(bad); ok {
			t.Errorf("GradientOf(%q) read", bad)
		}
	}
}

// Device paints a grey on the black ink alone, a CMYK ink as it is.
func TestInkDevice(t *testing.T) {
	if d := RGBInk(0, 0, 0).Device(); !d.CMYK || d.C != 0 || d.M != 0 || d.Y != 0 || d.K != 1 {
		t.Errorf("black = %+v", d)
	}
	if d := RGBInk(255, 0, 0).Device(); d.C != 0 || d.M != 1 || d.Y != 1 || d.K != 0 {
		t.Errorf("red = %+v", d)
	}
	c := CMYKInk(0.1, 0.2, 0.3, 0.4)
	if c.Device() != c {
		t.Errorf("CMYK ink changed: %+v", c.Device())
	}
}
