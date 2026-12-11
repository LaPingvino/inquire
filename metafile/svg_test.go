// SPDX-License-Identifier: MIT

package metafile

import (
	"image/color"
	"math"
	"os"
	"strings"
	"testing"
)

// The star of findings 091 §1: a polygon in a viewBox, drawn as one
// filled path at its size in points (px are 0.75pt).
func TestSVGStar(t *testing.T) {
	p, err := DecodeSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100" viewBox="0 0 100 100">` +
		`<polygon points="50,2 61,35 98,35 68,57 79,91 50,70 21,91 32,57 2,35 39,35" fill="#d4a037"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	if p.W != 75 || p.H != 75 || p.Kind != SVG {
		t.Errorf("size %v×%v kind %s, want 75×75 svg", p.W, p.H, p.Kind)
	}
	if len(p.ops) != 1 || p.ops[0].Kind != opFill || p.ops[0].Fill != (color.RGBA{0xd4, 0xa0, 0x37, 255}) {
		t.Fatalf("ops %+v", p.ops)
	}
	lo, hi, _ := p.ops[0].Path.bounds()
	if math.Abs(lo.X-1.5) > 0.01 || math.Abs(hi.Y-68.25) > 0.01 {
		t.Errorf("star spans %v–%v, want from x 1.5 to y 68.25", lo, hi)
	}
	if len(p.Unsupported) > 0 {
		t.Errorf("unsupported %v", p.Unsupported)
	}
	if png, err := p.PNG(72); err != nil || len(png) == 0 {
		t.Errorf("no picture of it: %v", err)
	}
}

// A file using groups, transforms, gradients, <use>, a clip path, arcs,
// dashes, text and a filter: all drawn but the filter, which is named.
func TestSVGRich(t *testing.T) {
	data, err := os.ReadFile("testdata/rich.svg")
	if err != nil {
		t.Fatal(err)
	}
	p, err := DecodeSVG(data)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[int]int{}
	clipped, dashed := 0, 0
	for _, o := range p.ops {
		kinds[o.Kind]++
		if o.Clip != nil {
			clipped++
		}
		if len(o.Pen.Dashes) > 0 {
			dashed++
		}
	}
	if kinds[opGradient] != 2 || kinds[opText] != 1 || kinds[opFill] < 4 || kinds[opStroke] < 3 {
		t.Errorf("ops by kind %v", kinds)
	}
	if clipped != 1 || dashed != 1 {
		t.Errorf("%d clipped, %d dashed; want 1, 1", clipped, dashed)
	}
	if strings.Join(p.Unsupported, ";") != "filter" {
		t.Errorf("unsupported %q, want filter", p.Unsupported)
	}
}

// Path data: relative and absolute commands, implicit lines after a
// move, numbers run together, arcs, smooth curves.
func TestSVGPathData(t *testing.T) {
	p := parsePathData("M10-10l5.5.5h4v-1zm1 1 2 2c1,1 2,2 3,3s1 1 2 2Q0 0 1 1T2 2A5 5 0 0110 10")
	var ks []int
	for _, s := range p {
		ks = append(ks, s.K)
	}
	if p[1].P[0] != (pt{15.5, -9.5}) {
		t.Errorf("l after M: %v", p[1].P[0])
	}
	if p[2].P[0] != (pt{19.5, -9.5}) || p[3].P[0] != (pt{19.5, -10.5}) {
		t.Errorf("h, v: %v %v", p[2].P[0], p[3].P[0])
	}
	last := p[len(p)-1]
	if last.K != segCubic || math.Abs(last.P[2].X-10) > 1e-9 || math.Abs(last.P[2].Y-10) > 1e-9 {
		t.Errorf("the arc ends at %v, want 10,10", last.P[2])
	}
	if len(ks) < 12 {
		t.Errorf("segments %v", ks)
	}
}

// Transforms compose in order; a viewBox keeps its aspect (meet).
func TestSVGTransforms(t *testing.T) {
	m := transformOf("translate(10,20) scale(2) rotate(90)")
	if got := m.apply(pt{1, 0}); math.Abs(got.X-10) > 1e-9 || math.Abs(got.Y-22) > 1e-9 {
		t.Errorf("(1,0) → %v, want (10,22)", got)
	}
	v := viewBoxM([4]float64{0, 0, 10, 20}, 100, 100, "")
	if got := v.apply(pt{10, 20}); math.Abs(got.X-75) > 1e-9 || math.Abs(got.Y-100) > 1e-9 {
		t.Errorf("viewBox corner → %v, want (75,100)", got)
	}
}

// Not an SVG, or one drawing nothing: an error or an empty picture.
func TestSVGNothing(t *testing.T) {
	if _, err := DecodeSVG([]byte("not xml at all")); err == nil {
		t.Error("no error for text")
	}
	p, err := DecodeSVG([]byte(`<svg width="10" height="10"><foo/></svg>`))
	if err != nil || !p.Empty() || len(p.Unsupported) != 1 {
		t.Errorf("empty svg: %v %v", err, p)
	}
}
