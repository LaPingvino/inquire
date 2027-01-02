package canvas

import "image"

// Clipped drawing: what is drawn between Clip and EndClip shows only
// inside a rectangle (a frame's text that runs past its foot), or one
// with rounded corners (a picture in a rounded frame or mat). The PDF
// says it with a clipping path in a saved graphics state; the recorded
// drawing with a Clip mark and a ClipEnd after what it clips, which
// Paint follows.

// Clip is the start of marks shown only inside X, Y, W, H (points from
// the page's top left), its corners rounded to Radius (0: square), up
// to the ClipEnd that matches it.
type Clip struct{ X, Y, W, H, Radius float64 }

// ClipEnd ends a Clip's marks.
type ClipEnd struct{}

func (Clip) mark()    {}
func (ClipEnd) mark() {}

// Clipper draws clipped: Doc and Recorder are Clippers.
type Clipper interface {
	Clip(x, y, w, h float64)
	// ClipRound is Clip with the rectangle's corners rounded to r.
	ClipRound(x, y, w, h, r float64)
	EndClip()
}

var _ Clipper = (*Doc)(nil)

// Clip shows what is drawn from now until EndClip only inside the
// rectangle x, y, w, h (in the unit, from the page's top left).
func (d *Doc) Clip(x, y, w, h float64) { d.clip(x, y, w, h, 0) }

// ClipRound is Clip with the rectangle's corners rounded to r.
func (d *Doc) ClipRound(x, y, w, h, r float64) { d.clip(x, y, w, h, r) }

func (d *Doc) clip(x, y, w, h, r float64) {
	p := d.cur()
	if p == nil || d.err != nil {
		return
	}
	r = min(r, w/2, h/2)
	d.clips = append(d.clips, turnSaved{*d.state(), d.page})
	p.Save()
	if r > 0 {
		p.ClipRoundRect(x*d.k, y*d.k, w*d.k, h*d.k, r*d.k)
	} else {
		p.ClipRect(x*d.k, y*d.k, w*d.k, h*d.k)
	}
	if d.record {
		d.add(Clip{X: x * d.k, Y: y * d.k, W: w * d.k, H: h * d.k, Radius: max(r, 0) * d.k})
	}
}

// EndClip ends what Clip clipped.
func (d *Doc) EndClip() {
	n := len(d.clips)
	p := d.cur()
	if n == 0 || p == nil || d.err != nil {
		return
	}
	c := d.clips[n-1]
	d.closeScoped() // marked content does not cross the graphics state
	d.clips = d.clips[:n-1]
	p.Restore()
	if c.page == d.page {
		*d.state() = c.state // (the colours set while clipped are gone with the state)
	}
	if d.record {
		d.add(ClipEnd{})
	}
}

// paintClipped paints marks drawn clipped (c) on img: on a copy of it,
// of which only the clip's rectangle (its corners rounded to its
// radius) is put back.
func (r *Rasterizer) paintClipped(img *image.RGBA, p DrawnPage, marks []Mark, c Clip, scale float64) {
	layer := image.NewRGBA(img.Bounds())
	copy(layer.Pix, img.Pix)
	r.paintMarks(layer, p, marks, scale)
	rect := image.Rect(int(c.X*scale+0.5), int(c.Y*scale+0.5), int((c.X+c.W)*scale+0.5), int((c.Y+c.H)*scale+0.5)).Intersect(img.Bounds())
	if c.Radius <= 0 {
		for y := rect.Min.Y; y < rect.Max.Y; y++ {
			i := img.PixOffset(rect.Min.X, y)
			copy(img.Pix[i:i+4*rect.Dx()], layer.Pix[i:i+4*rect.Dx()])
		}
		return
	}
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			// the pixel's centre, in the clip's coordinates: inside
			// unless it is past a corner's quarter circle
			px, py := (float64(x)+0.5)/scale-c.X, (float64(y)+0.5)/scale-c.Y
			cx := min(max(px, c.Radius), c.W-c.Radius)
			cy := min(max(py, c.Radius), c.H-c.Radius)
			if dx, dy := px-cx, py-cy; dx*dx+dy*dy > c.Radius*c.Radius {
				continue
			}
			i, j := img.PixOffset(x, y), layer.PixOffset(x, y)
			copy(img.Pix[i:i+4], layer.Pix[j:j+4])
		}
	}
}
