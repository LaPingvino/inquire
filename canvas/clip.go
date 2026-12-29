package canvas

import "image"

// Clipped drawing: what is drawn between Clip and EndClip shows only
// inside a rectangle (a frame's text that runs past its foot). The PDF
// says it with a clipping path in a saved graphics state; the recorded
// drawing with a Clip mark and a ClipEnd after what it clips, which
// Paint follows.

// Clip is the start of marks shown only inside X, Y, W, H (points from
// the page's top left), up to the ClipEnd that matches it.
type Clip struct{ X, Y, W, H float64 }

// ClipEnd ends a Clip's marks.
type ClipEnd struct{}

func (Clip) mark()    {}
func (ClipEnd) mark() {}

// Clipper draws clipped: Doc and Recorder are Clippers.
type Clipper interface {
	Clip(x, y, w, h float64)
	EndClip()
}

var _ Clipper = (*Doc)(nil)

// Clip shows what is drawn from now until EndClip only inside the
// rectangle x, y, w, h (in the unit, from the page's top left).
func (d *Doc) Clip(x, y, w, h float64) {
	p := d.cur()
	if p == nil || d.err != nil {
		return
	}
	d.clips = append(d.clips, turnSaved{*d.state(), d.page})
	p.Save()
	p.ClipRect(x*d.k, y*d.k, w*d.k, h*d.k)
	if d.record {
		d.add(Clip{X: x * d.k, Y: y * d.k, W: w * d.k, H: h * d.k})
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
// of which only the clip's rectangle is put back.
func (r *Rasterizer) paintClipped(img *image.RGBA, p DrawnPage, marks []Mark, c Clip, scale float64) {
	layer := image.NewRGBA(img.Bounds())
	copy(layer.Pix, img.Pix)
	r.paintMarks(layer, p, marks, scale)
	rect := image.Rect(int(c.X*scale+0.5), int(c.Y*scale+0.5), int((c.X+c.W)*scale+0.5), int((c.Y+c.H)*scale+0.5)).Intersect(img.Bounds())
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		i := img.PixOffset(rect.Min.X, y)
		copy(img.Pix[i:i+4*rect.Dx()], layer.Pix[i:i+4*rect.Dx()])
	}
}
