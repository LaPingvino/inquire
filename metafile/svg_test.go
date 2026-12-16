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

// A pattern fill (InqWire's striped range: a 6×6 userSpaceOnUse tile
// of two colours, turned 45°) tiles its content clipped to the shape
// instead of dropping to white.
func TestSVGPatternFill(t *testing.T) {
	p, err := DecodeSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100" viewBox="0 0 100 100">` +
		`<defs><pattern id="range" patternUnits="userSpaceOnUse" width="6" height="6" patternTransform="rotate(45)">` +
		`<rect width="6" height="6" fill="#F6C177"/><rect width="3" height="6" fill="#9B5DE5"/></pattern></defs>` +
		`<rect x="10" y="10" width="80" height="80" fill="url(#range)"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Unsupported) > 0 {
		t.Errorf("unsupported %v", p.Unsupported)
	}
	// the copies of each colour joined: one compound path a colour,
	// clipped to the shape alone (no tile clips, so no seams)
	fills := map[color.RGBA]int{}
	for _, o := range p.ops {
		if o.Kind != opFill || o.Clip == nil || len(o.Clip.paths) != 1 {
			t.Fatalf("op kind %d with %d clips, want fills clipped to the shape alone", o.Kind, len(o.Clip.paths))
		}
		fills[o.Fill]++
	}
	if len(p.ops) != 2 || fills[color.RGBA{0xf6, 0xc1, 0x77, 255}] != 1 || fills[color.RGBA{0x9b, 0x5d, 0xe5, 255}] != 1 {
		t.Fatalf("%d ops, colours %v: want one path for each stripe colour", len(p.ops), fills)
	}
	img, err := p.Image(72)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[color.RGBA]bool{}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			seen[img.RGBAAt(x, y)] = true
		}
	}
	if !seen[color.RGBA{0xf6, 0xc1, 0x77, 255}] || !seen[color.RGBA{0x9b, 0x5d, 0xe5, 255}] {
		t.Errorf("raster lacks a stripe colour: %v", seen)
	}
	if c := img.RGBAAt(2, 2); c.A != 0 {
		t.Errorf("outside the shape painted %v, want clear", c)
	}
}

// Bounding-box pattern units (the default) and a pattern viewBox
// tile too, the second through an href to the first's tile size.
func TestSVGPatternUnits(t *testing.T) {
	p, err := DecodeSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="100" height="50" viewBox="0 0 100 50">` +
		`<defs>` +
		`<pattern id="dots" width="0.25" height="0.5"><rect width="12" height="25" fill="#ff0000"/></pattern>` +
		`<pattern id="rings" patternUnits="userSpaceOnUse" width="10" height="10" viewBox="0 0 10 10">` +
		`<circle cx="5" cy="5" r="4" fill="#0000ff"/></pattern></defs>` +
		`<rect width="50" height="50" fill="url(#dots)"/>` +
		`<rect x="50" width="50" height="50" fill="url(#rings)"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Unsupported) > 0 {
		t.Errorf("unsupported %v", p.Unsupported)
	}
	img, err := p.Image(72)
	if err != nil {
		t.Fatal(err)
	}
	// px are 0.75pt, so the 100×50 picture is 75×37.5pt at 72dpi
	red, blue := 0, 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			switch img.RGBAAt(x, y) {
			case color.RGBA{255, 0, 0, 255}:
				red++
			case color.RGBA{0, 0, 255, 255}:
				blue++
			}
		}
	}
	if red < 100 || blue < 100 {
		t.Errorf("red %d blue %d pixels, want both tiles well drawn", red, blue)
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

// A pattern's content starts at its tile's corner, not at the shape's:
// a shape away from the origin, its tile in bounding-box units with
// user-unit content (the default), or the other way round, still
// prints its tile instead of nothing.
func TestSVGPatternAwayFromOrigin(t *testing.T) {
	for _, pat := range []string{
		`<pattern id="p" width="0.25" height="0.5"><rect width="6" height="12" fill="#ff0000"/></pattern>`,
		`<pattern id="p" patternUnits="userSpaceOnUse" patternContentUnits="objectBoundingBox" width="12" height="24">` +
			`<rect width="0.12" height="0.24" fill="#ff0000"/></pattern>`,
		`<pattern id="p" width="0.2" height="0.2" viewBox="0 0 10 10"><rect width="5" height="5" fill="#ff0000"/></pattern>`,
	} {
		p, err := DecodeSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="200" height="100" viewBox="0 0 200 100">` +
			`<defs>` + pat + `</defs><rect x="130" y="45" width="50" height="50" fill="url(#p)"/></svg>`))
		if err != nil {
			t.Fatal(err)
		}
		img, err := p.Image(72)
		if err != nil {
			t.Fatal(err)
		}
		red := 0
		b := img.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				if img.RGBAAt(x, y) == (color.RGBA{255, 0, 0, 255}) {
					red++
				}
			}
		}
		if red < 100 {
			t.Errorf("%s: %d red pixels, want the tile drawn in the shape", pat, red)
		}
	}
}

// What a pattern's tile cannot draw is named in the picture's
// Unsupported, not lost with the tile.
func TestSVGPatternTileUnsupported(t *testing.T) {
	p, err := DecodeSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="40" height="40">` +
		`<defs><pattern id="p" patternUnits="userSpaceOnUse" width="10" height="10">` +
		`<rect width="5" height="5" fill="#ff0000" filter="url(#f)"/><foo/></pattern></defs>` +
		`<rect width="40" height="40" fill="url(#p)"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Unsupported) == 0 {
		t.Errorf("the tile's filter went unsaid")
	}
}

// Tiles that print nothing are not drawn: a turned tiling's corners
// outside the shape's box are culled, so a large shape stays under the
// tile cap instead of printing flat.
func TestSVGPatternCull(t *testing.T) {
	p, err := DecodeSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="1000" height="40" viewBox="0 0 1000 40">` +
		`<defs><pattern id="p" patternUnits="userSpaceOnUse" width="2" height="2" patternTransform="rotate(45)">` +
		`<rect width="1" height="2" fill="#ff0000"/><rect x="1" width="1" height="2" fill="#0000ff"/></pattern></defs>` +
		`<rect width="1000" height="40" fill="url(#p)"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Unsupported) > 0 {
		t.Errorf("unsupported %v: the turned box's empty corners counted against the cap", p.Unsupported)
	}
}
