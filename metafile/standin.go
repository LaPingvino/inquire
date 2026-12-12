// SPDX-License-Identifier: MIT

package metafile

import "math"

// The resolution and the largest side of the PNG a writer puts in for a
// metafile its format cannot show (StandIn): sharp in print at the size
// it is shown, and small enough to keep documents light.
const (
	StandInDPI     = 200
	MaxStandInSide = 2400
)

// Drawable decodes data as a metafile that draws something: nil for
// data that is no metafile, an EMF+-only one (whose EMF+ records are
// not played), one that draws nothing or has no size.
func Drawable(data []byte) *Picture {
	if KindOf(data) == "" {
		return nil
	}
	p, err := Decode(data)
	if err != nil || p.PlusOnly || p.Empty() || !(p.W > 0 && p.H > 0) || !finite(p.W) || !finite(p.H) {
		return nil
	}
	return p
}

// StandIn is the picture as a PNG, for a format that cannot show its
// kind: drawn for a box w points wide (0: its own width) at StandInDPI,
// its longer side MaxStandInSide pixels at most.
func (p *Picture) StandIn(w float64) ([]byte, error) {
	if !(w > 0) || !finite(w) {
		w = p.W
	}
	dpi := StandInDPI * w / p.W
	if side := math.Max(p.W, p.H) * dpi / 72; side > MaxStandInSide {
		dpi *= MaxStandInSide / side
	}
	return p.PNG(dpi)
}

// DrawableSVG decodes data as an SVG with text that draws as vectors
// (its text in the computer's fonts: DecodeSVG), nil otherwise: a
// writer's PNG of it has its text, which the raster path (oksvg) leaves
// out. One without text is left to oksvg, which draws a gradient's
// middle stops too.
func DrawableSVG(data []byte) *Picture {
	if !IsSVG(data) {
		return nil
	}
	p, err := DecodeSVG(data)
	if err != nil || len(p.Labels()) == 0 || !(p.W > 0 && p.H > 0) || !finite(p.W) || !finite(p.H) {
		return nil
	}
	return p
}
