// SPDX-License-Identifier: MIT

package metafile

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"slices"

	"github.com/srwiley/rasterx"
	"golang.org/x/image/math/fixed"
)

// A picture is painted here by a scanline filler of its own (even-odd
// and non-zero fills, which rasterx's scanner lacks: GDI fills
// alternately by default), anti-aliased by sub-scanlines with the spans'
// ends exact; strokes are outlined by rasterx's stroker and filled.

// maxPixels caps a PNG's size; a larger one is made at a lower
// resolution.
const maxPixels = 16 << 20

// ErrTooLarge is a picture with no size to paint.
var ErrTooLarge = errors.New("metafile: picture has no size")

// PNG paints the picture at dpi dots an inch, on a transparent ground.
func (p *Picture) PNG(dpi float64) ([]byte, error) {
	img, err := p.Image(dpi)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Image paints the picture at dpi dots an inch (fewer if it would be
// very large), on a transparent ground.
func (p *Picture) Image(dpi float64) (img *image.RGBA, err error) {
	if !(p.W > 0 && p.H > 0) || !finite(p.W) || !finite(p.H) {
		return nil, ErrTooLarge
	}
	if !(dpi > 0) || !finite(dpi) {
		dpi = 96
	}
	scale := dpi / 72
	for p.W*scale*p.H*scale > maxPixels {
		scale /= 2
	}
	w, h := max(1, int(math.Ceil(p.W*scale))), max(1, int(math.Ceil(p.H*scale)))
	r := &painter{dst: image.NewRGBA(image.Rect(0, 0, w, h)), scale: scale}
	for _, o := range p.ops {
		r.paint(o)
	}
	return r.dst, nil
}

// painter paints ops on dst at scale pixels a point.
type painter struct {
	dst   *image.RGBA
	scale float64
	cov   []float32 // the op's coverage, reused
	// the last clip and its coverage
	lastClip *clip
	lastMask *clipMask
}

func (r *painter) paint(o op) {
	if recovering {
		defer func() { _ = recover() }() // a stroke rasterx cannot outline is left out
	}
	switch o.Kind {
	case opFill:
		r.fill(r.polys(o.Path), o.EvenOdd, o.Clip, uniform(o.Fill))
	case opStroke:
		r.fillOutline(r.strokePolys(o.Path, o.Pen), false, true, o.Clip, uniform(o.Pen.Color))
	case opText:
		r.text(o.Text, o.Clip)
	case opImage:
		r.image(o.Image, o.Clip)
	case opGradient:
		r.fill(r.polys(o.Path), o.EvenOdd, o.Clip, r.gradient(o.Grad))
	}
}

// shade is a colour by pixel (premultiplied, 0–1).
type shade func(x, y int) [4]float32

func uniform(c color.RGBA) shade {
	a := float32(c.A) / 255
	v := [4]float32{float32(c.R) / 255 * a, float32(c.G) / 255 * a, float32(c.B) / 255 * a, a}
	return func(int, int) [4]float32 { return v }
}

// fpt is a point in pixels.
type fpt struct{ X, Y float64 }

// polys flattens a path (in points) into polygons in pixels.
func (r *painter) polys(p path) [][]fpt {
	var out [][]fpt
	var cur []fpt
	var start fpt
	px := func(a pt) fpt { return fpt{a.X * r.scale, a.Y * r.scale} }
	flush := func() {
		if len(cur) > 1 {
			out = append(out, cur)
		}
		cur = nil
	}
	for _, s := range p {
		switch s.K {
		case segMove:
			flush()
			start = px(s.P[0])
			cur = []fpt{start}
		case segLine:
			if cur == nil {
				cur = []fpt{start}
			}
			cur = append(cur, px(s.P[0]))
		case segCubic:
			if cur == nil {
				cur = []fpt{start}
			}
			a := cur[len(cur)-1]
			b, c, d := px(s.P[0]), px(s.P[1]), px(s.P[2])
			n := int(math.Ceil(math.Sqrt((math.Hypot(b.X-a.X, b.Y-a.Y) + math.Hypot(c.X-b.X, c.Y-b.Y) +
				math.Hypot(d.X-c.X, d.Y-c.Y)) * 2)))
			n = min(max(n, 2), 200)
			for i := 1; i <= n; i++ {
				t := float64(i) / float64(n)
				u := 1 - t
				cur = append(cur, fpt{u*u*u*a.X + 3*u*u*t*b.X + 3*u*t*t*c.X + t*t*t*d.X,
					u*u*u*a.Y + 3*u*u*t*b.Y + 3*u*t*t*c.Y + t*t*t*d.Y})
			}
		case segClose:
			flush()
			cur = []fpt{start}
		}
	}
	flush()
	return out
}

// collector is a rasterx scanner keeping the outline it is given.
type collector struct {
	polys [][]fpt
}

func (c *collector) Start(a fixed.Point26_6) {
	c.polys = append(c.polys, []fpt{{float64(a.X) / 64, float64(a.Y) / 64}})
}
func (c *collector) Line(b fixed.Point26_6) {
	if len(c.polys) == 0 {
		c.Start(b)
		return
	}
	n := len(c.polys) - 1
	c.polys[n] = append(c.polys[n], fpt{float64(b.X) / 64, float64(b.Y) / 64})
}
func (c *collector) Draw()                              {}
func (c *collector) GetPathExtent() fixed.Rectangle26_6 { return fixed.Rectangle26_6{} }
func (c *collector) SetBounds(int, int)                 {}
func (c *collector) SetColor(any)                       {}
func (c *collector) SetWinding(bool)                    {}
func (c *collector) Clear()                             { c.polys = nil }
func (c *collector) SetClip(image.Rectangle)            {}

func fix(a fpt) fixed.Point26_6 {
	return fixed.Point26_6{X: fixed.Int26_6(math.Round(a.X * 64)), Y: fixed.Int26_6(math.Round(a.Y * 64))}
}

// strokePolys is the outline of a path stroked by a pen, in pixels.
func (r *painter) strokePolys(p path, pn pen) [][]fpt {
	w := pn.Width * r.scale
	if w < 1 {
		w = 1 // the thinnest line shows
	}
	c := &collector{}
	capF := rasterx.ButtCap
	switch pn.Cap {
	case 1:
		capF = rasterx.RoundCap
	case 2:
		capF = rasterx.SquareCap
	}
	join := rasterx.Miter
	gap := rasterx.FlatGap
	switch pn.Join {
	case 1:
		join, gap = rasterx.Round, rasterx.RoundGap
	case 2:
		join = rasterx.Bevel
	}
	var dashes []float64
	for _, d := range pn.Dashes {
		dashes = append(dashes, d*r.scale)
	}
	d := rasterx.NewDasher(r.dst.Bounds().Dx(), r.dst.Bounds().Dy(), c)
	d.SetStroke(fixed.Int26_6(w*64), fixed.Int26_6(10*64), capF, nil, gap, join, dashes, 0)
	open := false
	for _, s := range r.polysOpen(p) {
		d.Start(fix(s.pts[0]))
		for _, q := range s.pts[1:] {
			d.Line(fix(q))
		}
		d.Stop(s.closed)
		open = true
	}
	if !open {
		return nil
	}
	return c.polys
}

// subpath is a flattened subpath and whether it is closed.
type subpath struct {
	pts    []fpt
	closed bool
}

// polysOpen flattens a path, keeping which subpaths are closed.
func (r *painter) polysOpen(p path) []subpath {
	var out []subpath
	var cur path
	flush := func(closed bool) {
		if len(cur) > 0 {
			for _, q := range r.polys(cur) {
				if len(q) > 1 {
					out = append(out, subpath{q, closed})
				}
			}
		}
		cur = nil
	}
	var start seg
	for _, s := range p {
		switch s.K {
		case segMove:
			flush(false)
			start = s
			cur = path{s}
		case segClose:
			flush(true)
			cur = path{start}
		default:
			if cur == nil {
				cur = path{start}
			}
			cur = append(cur, s)
		}
	}
	flush(false)
	return out
}

// edge is a polygon's edge, y0 < y1, dir its winding (+1 down).
type edge struct {
	x0, y0, x1, y1 float64
	dir            int
}

// sub is the sub-scanlines a pixel row is sampled at.
const sub = 5

// coverage fills polygons by a fill rule into cov, the coverage of the
// rectangle rc (row by row), and is the part of rc touched.
//
// Polygons are closed; an outline (a stroke's, from rasterx) is lines
// that close up together: open.
func coverage(polys [][]fpt, evenOdd, open bool, rc image.Rectangle, cov []float32) image.Rectangle {
	edges := edgesOf(polys, open)
	box := polyBox(polys).Intersect(rc)
	if box.Empty() || len(edges) == 0 {
		return image.Rectangle{}
	}
	type cross struct {
		x   float64
		dir int
	}
	var active []edge
	var xs []cross
	next := 0
	stride := rc.Dx()
	const wgt = 1.0 / sub
	for y := box.Min.Y; y < box.Max.Y; y++ {
		row := cov[(y-rc.Min.Y)*stride:]
		for s := range sub {
			sy := float64(y) + (float64(s)+0.5)/sub
			for next < len(edges) && edges[next].y0 <= sy {
				active = append(active, edges[next])
				next++
			}
			xs = xs[:0]
			k := 0
			for _, e := range active {
				if e.y1 <= sy {
					continue
				}
				active[k] = e
				k++
				if e.y0 <= sy {
					xs = append(xs, cross{e.x0 + (sy-e.y0)*(e.x1-e.x0)/(e.y1-e.y0), e.dir})
				}
			}
			active = active[:k]
			slices.SortFunc(xs, func(a, b cross) int {
				switch {
				case a.x < b.x:
					return -1
				case a.x > b.x:
					return 1
				}
				return 0
			})
			wind := 0
			for i := 0; i+1 < len(xs); i++ {
				if evenOdd {
					wind ^= 1
				} else {
					wind += xs[i].dir
				}
				if wind == 0 {
					continue
				}
				span(row, rc.Min.X, box.Min.X, box.Max.X, xs[i].x, xs[i+1].x, wgt)
			}
		}
	}
	return box
}

// edgesOf are polygons' edges (closed; open: as they are), sorted by
// their tops.
func edgesOf(polys [][]fpt, open bool) []edge {
	var edges []edge
	for _, pl := range polys {
		n := len(pl)
		if open {
			n--
		}
		for i := 0; i < n; i++ {
			a, b := pl[i], pl[(i+1)%len(pl)]
			if a.Y == b.Y {
				continue
			}
			e := edge{a.X, a.Y, b.X, b.Y, 1}
			if a.Y > b.Y {
				e = edge{b.X, b.Y, a.X, a.Y, -1}
			}
			edges = append(edges, e)
		}
	}
	slices.SortFunc(edges, func(a, b edge) int {
		switch {
		case a.y0 < b.y0:
			return -1
		case a.y0 > b.y0:
			return 1
		}
		return 0
	})
	return edges
}

// span adds w of coverage from xa to xb to a row (whose first value is
// at x0), within [lo, hi).
func span(row []float32, x0, lo, hi int, xa, xb float64, w float32) {
	xa, xb = math.Max(xa, float64(lo)), math.Min(xb, float64(hi))
	if xb <= xa {
		return
	}
	ia, ib := int(math.Floor(xa)), int(math.Floor(xb))
	if ia == ib {
		row[ia-x0] += float32(xb-xa) * w
		return
	}
	row[ia-x0] += float32(float64(ia+1)-xa) * w
	for i := ia + 1; i < ib; i++ {
		row[i-x0] += w
	}
	if ib < hi {
		row[ib-x0] += float32(xb-float64(ib)) * w
	}
}

// clipMask is a clip's coverage of the box it leaves open (nil cov and
// an empty box: nothing is open).
type clipMask struct {
	box image.Rectangle
	cov []float32
}

// clipCov is a clip's coverage (nil: no clip); the last clip's is kept,
// as ops sharing a clip come together.
func (r *painter) clipCov(c *clip) *clipMask {
	if c == nil {
		return nil
	}
	if r.lastClip == c {
		return r.lastMask
	}
	box := r.dst.Bounds()
	polys := make([][][]fpt, len(c.paths))
	for i, p := range c.paths {
		polys[i] = r.polys(p)
		box = box.Intersect(polyBox(polys[i]))
	}
	m := &clipMask{box: box}
	if !box.Empty() {
		var acc []float32
		for i := range c.paths {
			cv := make([]float32, box.Dx()*box.Dy())
			coverage(polys[i], c.evenOdd[i], false, box, cv)
			if acc == nil {
				acc = cv
				continue
			}
			for j := range acc {
				acc[j] *= min(cv[j], 1)
			}
		}
		for j := range acc {
			acc[j] = min(acc[j], 1)
		}
		m.cov = acc
	}
	r.lastClip, r.lastMask = c, m
	return m
}

// polyBox is the pixels polygons touch.
func polyBox(polys [][]fpt) image.Rectangle {
	lo, hi := fpt{math.Inf(1), math.Inf(1)}, fpt{math.Inf(-1), math.Inf(-1)}
	for _, pl := range polys {
		for _, a := range pl {
			lo.X, lo.Y, hi.X, hi.Y = math.Min(lo.X, a.X), math.Min(lo.Y, a.Y), math.Max(hi.X, a.X), math.Max(hi.Y, a.Y)
		}
	}
	if lo.X > hi.X {
		return image.Rectangle{}
	}
	lim := func(v float64) int { return int(math.Max(-1e6, math.Min(1e6, v))) }
	return image.Rect(lim(math.Floor(lo.X)), lim(math.Floor(lo.Y)), lim(math.Ceil(hi.X))+1, lim(math.Ceil(hi.Y))+1)
}

// fill paints polygons by a rule in a shade, within the clip.
func (r *painter) fill(polys [][]fpt, evenOdd bool, c *clip, sh shade) {
	r.fillOutline(polys, evenOdd, false, c, sh)
}

// fillOutline is fill, of polygons or (open) an outline.
func (r *painter) fillOutline(polys [][]fpt, evenOdd, open bool, c *clip, sh shade) {
	if len(polys) == 0 {
		return
	}
	b := r.dst.Bounds()
	if r.cov == nil {
		r.cov = make([]float32, b.Dx()*b.Dy())
	}
	box := coverage(polys, evenOdd, open, b, r.cov)
	cm := r.clipCov(c)
	stride := b.Dx()
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			i := y*stride + x
			a := min(r.cov[i], 1)
			r.cov[i] = 0
			if cm != nil {
				if !(image.Point{x, y}).In(cm.box) {
					continue
				}
				a *= cm.cov[(y-cm.box.Min.Y)*cm.box.Dx()+x-cm.box.Min.X]
			}
			if a <= 0 {
				continue
			}
			r.blend(x, y, sh(x, y), a)
		}
	}
}

// blend paints a premultiplied colour over pixel x, y at coverage a.
func (r *painter) blend(x, y int, s [4]float32, a float32) {
	o := r.dst.PixOffset(x, y)
	px := r.dst.Pix[o : o+4 : o+4]
	inv := 1 - s[3]*a
	for k := range 4 {
		v := s[k]*a*255 + float32(px[k])*inv
		px[k] = uint8(min(max(v+0.5, 0), 255))
	}
}

// glyphPath is a run's glyphs' outlines, in the picture's points.
func glyphPath(t *textRun) path {
	sn, cs := math.Sincos(t.Angle)
	dir := pt{cs, -sn} // along the baseline
	up := pt{-sn, -cs} // up from it
	var p path
	for _, g := range layout(t) {
		if g.segs == nil {
			continue
		}
		k := t.Size / g.upem
		at := func(q fixed.Point26_6) pt {
			gx, gy := float64(q.X)/64*k*g.sx+g.x, -float64(q.Y)/64*k // glyph y is down: up is -y
			return t.Origin.add(dir.mul(gx)).add(up.mul(gy))
		}
		for _, s := range g.segs {
			switch s.Op {
			case 0: // move
				p.close()
				p.moveTo(at(s.Args[0]))
			case 1: // line
				p.lineTo(at(s.Args[0]))
			case 2: // quadratic: as a cubic
				q0 := p.last()
				q1, q2 := at(s.Args[0]), at(s.Args[1])
				p.cubicTo(lerp(q0, q1, 2.0/3), lerp(q2, q1, 2.0/3), q2)
			case 3:
				p.cubicTo(at(s.Args[0]), at(s.Args[1]), at(s.Args[2]))
			}
		}
		p.close()
	}
	return p
}

// text paints a run of text as its glyphs' outlines.
func (r *painter) text(t *textRun, c *clip) {
	sn, cs := math.Sincos(t.Angle)
	dir := pt{cs, -sn} // along the baseline
	up := pt{-sn, -cs} // up from it
	p := glyphPath(t)
	if t.Underline || t.Strike {
		w := 0.0
		gl := layout(t)
		if n := len(gl); n > 0 {
			w = gl[n-1].x + t.Size*0.5
			if t.Advances != nil {
				w = 0
				for _, a := range t.Advances {
					w += a
				}
			} else if t.Width > 0 {
				w = t.Width
			}
		}
		th := math.Max(t.Size*0.06, 0.5)
		for _, at := range []struct {
			on bool
			y  float64
		}{{t.Underline, -t.Size * 0.12}, {t.Strike, t.Size * 0.28}} {
			if !at.on {
				continue
			}
			o := t.Origin.add(up.mul(at.y))
			q := []pt{o.add(up.mul(th / 2)), o.add(up.mul(th / 2)).add(dir.mul(w)),
				o.add(up.mul(-th / 2)).add(dir.mul(w)), o.add(up.mul(-th / 2))}
			p = append(p, poly(q, true)...)
		}
	}
	r.fill(r.polys(p), false, c, uniform(t.Color))
}

// last is the path's current point.
func (p path) last() pt {
	for i := len(p) - 1; i >= 0; i-- {
		switch p[i].K {
		case segMove, segLine:
			return p[i].P[0]
		case segCubic:
			return p[i].P[2]
		case segClose:
			for j := i - 1; j >= 0; j-- {
				if p[j].K == segMove {
					return p[j].P[0]
				}
			}
		}
	}
	return pt{}
}

// image paints a picture into its parallelogram, sampled bilinearly.
func (r *painter) image(im *imageOp, c *clip) {
	src := toRGBA(im.Img)
	sb := src.Bounds()
	sw, sh := float64(sb.Dx()), float64(sb.Dy())
	if sw == 0 || sh == 0 {
		return
	}
	// pixel space: origin, the axes
	o := fpt{im.At.X * r.scale, im.At.Y * r.scale}
	ax, ay := fpt{im.X.X * r.scale, im.X.Y * r.scale}, fpt{im.Y.X * r.scale, im.Y.Y * r.scale}
	det := ax.X*ay.Y - ax.Y*ay.X
	if math.Abs(det) < 1e-9 {
		return
	}
	corners := []fpt{o, {o.X + ax.X, o.Y + ax.Y}, {o.X + ax.X + ay.X, o.Y + ax.Y + ay.Y}, {o.X + ay.X, o.Y + ay.Y}}
	sample := func(x, y int) [4]float32 {
		px, py := float64(x)+0.5-o.X, float64(y)+0.5-o.Y
		u := (px*ay.Y - py*ay.X) / det
		v := (ax.X*py - ax.Y*px) / det
		return bilinear(src, u*sw-0.5, v*sh-0.5)
	}
	r.fill([][]fpt{corners}, false, c, sample)
}

// bilinear samples a picture at x, y (pixels, centres at whole numbers),
// premultiplied.
func bilinear(src *image.RGBA, x, y float64) [4]float32 {
	b := src.Bounds()
	x0, y0 := int(math.Floor(x)), int(math.Floor(y))
	fx, fy := float32(x-float64(x0)), float32(y-float64(y0))
	at := func(x, y int) [4]float32 {
		x = min(max(x, b.Min.X), b.Max.X-1)
		y = min(max(y, b.Min.Y), b.Max.Y-1)
		o := src.PixOffset(x, y)
		p := src.Pix[o : o+4 : o+4]
		return [4]float32{float32(p[0]) / 255, float32(p[1]) / 255, float32(p[2]) / 255, float32(p[3]) / 255}
	}
	a, b2, c, d := at(x0, y0), at(x0+1, y0), at(x0, y0+1), at(x0+1, y0+1)
	var out [4]float32
	for k := range 4 {
		top := a[k]*(1-fx) + b2[k]*fx
		bot := c[k]*(1-fx) + d[k]*fx
		out[k] = top*(1-fy) + bot*fy
	}
	return out
}

// toRGBA is a picture as premultiplied RGBA.
func toRGBA(img image.Image) *image.RGBA {
	if m, ok := img.(*image.RGBA); ok {
		return m
	}
	b := img.Bounds()
	m := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(m, m.Bounds(), img, b.Min, draw.Src)
	return m
}

// gradient is a gradient's shade by pixel.
func (r *painter) gradient(g *gradientOp) shade {
	from, to := uniform(g.From)(0, 0), uniform(g.To)(0, 0)
	steps := g.Steps
	mix := func(t float64) [4]float32 {
		t = math.Min(math.Max(t, 0), 1)
		if steps > 1 {
			t = math.Round(t*float64(steps-1)) / float64(steps-1)
		}
		var out [4]float32
		for k := range 4 {
			out[k] = from[k] + (to[k]-from[k])*float32(t)
		}
		return out
	}
	p0, p1 := g.P0.mul(r.scale), g.P1.mul(r.scale)
	d := p1.sub(p0)
	l2 := d.X*d.X + d.Y*d.Y
	switch g.Kind {
	case gradRadial:
		rad := g.R * r.scale
		ry := g.Ry
		if ry == 0 {
			ry = 1
		}
		return func(x, y int) [4]float32 {
			q := pt{float64(x) + 0.5, float64(y) + 0.5}.sub(p0)
			if rad <= 0 {
				return mix(1)
			}
			return mix(1 - math.Hypot(q.X, q.Y/ry)/rad)
		}
	case gradAxial:
		return func(x, y int) [4]float32 {
			if l2 == 0 {
				return mix(0)
			}
			q := pt{float64(x) + 0.5, float64(y) + 0.5}.sub(p0)
			return mix(1 - math.Abs((q.X*d.X+q.Y*d.Y)/l2))
		}
	}
	return func(x, y int) [4]float32 {
		if l2 == 0 {
			return mix(0)
		}
		q := pt{float64(x) + 0.5, float64(y) + 0.5}.sub(p0)
		return mix((q.X*d.X + q.Y*d.Y) / l2)
	}
}
