// SPDX-License-Identifier: MIT

package metafile

import (
	"fmt"
	"math"
)

// Label is a run of text a picture draws (an SVG's <text>): what it
// says and its box, in points from the picture's top left (a rotated
// run: the box around it); Rotated, a run not level.
type Label struct {
	Text       string
	X, Y, W, H float64
	Rotated    bool
	clipped    bool // drawn under a clip path of its own
}

// Labels are the runs of text the picture draws, in order.
func (p *Picture) Labels() []Label {
	var out []Label
	for _, o := range p.ops {
		if o.Kind != opText || o.Text == nil {
			continue
		}
		t := o.Text
		up, down := 0.72*t.Size, 0.2*t.Size // the ascent and descent of a standard font, near enough
		sn, cs := math.Sincos(t.Angle)
		// the corners: along the baseline (cs, -sn), up from it (-sn, -cs)
		corner := func(a, u float64) (float64, float64) {
			return t.Origin.X + a*cs - u*sn, t.Origin.Y - a*sn - u*cs
		}
		x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
		for _, c := range [][2]float64{{0, up}, {t.Width, up}, {0, -down}, {t.Width, -down}} {
			x, y := corner(c[0], c[1])
			x0, y0, x1, y1 = math.Min(x0, x), math.Min(y0, y), math.Max(x1, x), math.Max(y1, y)
		}
		out = append(out, Label{Text: t.Text, X: x0, Y: y0, W: x1 - x0, H: y1 - y0,
			Rotated: math.Abs(math.Sin(t.Angle)) > 0.01, clipped: o.Clip != nil})
	}
	return out
}

// labelSlack is how far labels may touch, or run past the picture's
// edge, before it is said: a glyph's bearing, the box's guess.
const labelSlack = 1.0

// LabelFaults are the picture's labels that overlap one another (level
// ones: a rotated label's box is too rough to tell) or run past its
// edges (the viewBox, which cuts them), each said in words: none, a
// picture whose text is clear.
func (p *Picture) LabelFaults() []string {
	ls := p.Labels()
	var out []string
	for i, a := range ls {
		if a.clipped {
			continue
		}
		var cut []string
		if a.X < -labelSlack {
			cut = append(cut, "left")
		}
		if a.Y < -labelSlack {
			cut = append(cut, "top")
		}
		if a.X+a.W > p.W+labelSlack {
			cut = append(cut, "right")
		}
		if a.Y+a.H > p.H+labelSlack {
			cut = append(cut, "bottom")
		}
		if len(cut) > 0 {
			out = append(out, fmt.Sprintf("%q runs past the picture's %s edge: cut off", a.Text, joinAnd(cut)))
		}
		for _, b := range ls[i+1:] {
			if a.Rotated || b.Rotated {
				continue
			}
			dx := math.Min(a.X+a.W, b.X+b.W) - math.Max(a.X, b.X)
			dy := math.Min(a.Y+a.H, b.Y+b.H) - math.Max(a.Y, b.Y)
			if dx > labelSlack && dy > labelSlack {
				out = append(out, fmt.Sprintf("%q overlaps %q (by %.0f×%.0fpt)", a.Text, b.Text, dx, dy))
			}
		}
	}
	return out
}

func joinAnd(s []string) string {
	switch len(s) {
	case 0:
		return ""
	case 1:
		return s[0]
	}
	out := s[0]
	for _, w := range s[1 : len(s)-1] {
		out += ", " + w
	}
	return out + " and " + s[len(s)-1]
}
