package canvas

import (
	"image"
	"image/color"
	"math"
)

// Turned drawing: what is drawn between Turn and EndTurn is rotated about
// a point (a frame turned for a book's spine, a landscape table, a
// watermark). The PDF says it with a matrix (cm) in a saved graphics
// state; the recorded drawing with a Turn mark and a TurnEnd after what
// it turns, which Paint and Unturned follow.

// Turn is the start of marks drawn rotated Deg degrees counter-clockwise
// about X, Y (points from the page's top left), up to the TurnEnd that
// matches it.
type Turn struct{ X, Y, Deg float64 }

// TurnEnd ends a Turn's marks.
type TurnEnd struct{}

func (Turn) mark()    {}
func (TurnEnd) mark() {}

// Turner draws turned: Doc and Recorder are Turners.
type Turner interface {
	Turn(x, y, deg float64)
	EndTurn()
}

var _ Turner = (*Doc)(nil)

// turnSaved is a Doc's page state when Turn saved the graphics state.
type turnSaved struct {
	state contentState
	page  int
}

// sinCos is an angle's sine and cosine, exact at quarter turns.
func sinCos(deg float64) (s, c float64) {
	switch math.Mod(math.Mod(deg, 360)+360, 360) {
	case 0:
		return 0, 1
	case 90:
		return 1, 0
	case 180:
		return 0, -1
	case 270:
		return -1, 0
	}
	return math.Sincos(deg * math.Pi / 180)
}

// Turn rotates what is drawn until EndTurn deg degrees counter-clockwise
// about x, y (in the unit, from the page's top left).
func (d *Doc) Turn(x, y, deg float64) {
	p := d.cur()
	if p == nil || d.err != nil {
		return
	}
	d.turns = append(d.turns, turnSaved{*d.state(), d.page})
	p.Save()
	s, c := sinCos(deg)
	cx, cy := x*d.k, (d.h-y)*d.k // (the PDF's: from the bottom, y up)
	p.Transform(c, s, -s, c, cx-c*cx+s*cy, cy-s*cx-c*cy)
	if d.record {
		d.add(Turn{X: x * d.k, Y: y * d.k, Deg: deg})
	}
}

// EndTurn ends what Turn turned.
func (d *Doc) EndTurn() {
	n := len(d.turns)
	p := d.cur()
	if n == 0 || p == nil || d.err != nil {
		return
	}
	t := d.turns[n-1]
	d.closeScoped() // marked content does not cross the graphics state
	d.turns = d.turns[:n-1]
	p.Restore()
	if t.page == d.page {
		*d.state() = t.state // (the colours set while turned are gone with the state)
	}
	if d.record {
		d.add(TurnEnd{})
	}
}

// turnPoint is x, y turned deg degrees counter-clockwise (as seen on
// the page, y down) about cx, cy.
func turnPoint(x, y, cx, cy, deg float64) (float64, float64) {
	s, c := sinCos(deg)
	dx, dy := x-cx, y-cy
	return cx + c*dx + s*dy, cy - s*dx + c*dy
}

// turnedBox is the box a rectangle turned covers.
func turnedBox(x, y, w, h float64, t Turn) (float64, float64, float64, float64) {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, c := range [][2]float64{{x, y}, {x + w, y}, {x, y + h}, {x + w, y + h}} {
		px, py := turnPoint(c[0], c[1], t.X, t.Y, t.Deg)
		x0, y0, x1, y1 = min(x0, px), min(y0, py), max(x1, px), max(y1, py)
	}
	return x0, y0, x1 - x0, y1 - y0
}

// Unturned are a page's marks with each turned one as the box it covers
// on the page (a text as a filled box of its colour, its width and size
// high), for what reads where ink lands; unturned ones as they are.
func Unturned(marks []Mark) []Mark {
	var out []Mark
	var turns []Turn
	for _, m := range marks {
		switch m := m.(type) {
		case Turn:
			turns = append(turns, m)
			continue
		case TurnEnd:
			if len(turns) > 0 {
				turns = turns[:len(turns)-1]
			}
			continue
		}
		if len(turns) == 0 {
			out = append(out, m)
			continue
		}
		var x, y, w, h float64
		b := Box{Fill: true}
		switch m := m.(type) {
		case Text:
			x, y, w, h, b.FillColor, b.Paint = m.X, m.Y-m.Size*0.8, m.Width, m.Size, m.Color, m.Paint
		case Box:
			x, y, w, h, b = m.X, m.Y, m.W, m.H, m
		case Image:
			x, y, w, h, b.Paint = m.X, m.Y, m.W, m.H, m.Paint
		default:
			continue
		}
		for i := len(turns) - 1; i >= 0; i-- {
			x, y, w, h = turnedBox(x, y, w, h, turns[i])
		}
		b.X, b.Y, b.W, b.H, b.Radius = x, y, w, h, 0
		if im, ok := m.(Image); ok {
			out = append(out, Image{X: x, Y: y, W: w, H: h, Name: im.Name, Paint: im.Paint})
			continue
		}
		out = append(out, b)
	}
	return out
}

// paintTurned paints marks drawn turned (t) on img: on a white layer of
// their own, put on the page turned (multiplied: ink over what is there).
func (r *Rasterizer) paintTurned(img *image.RGBA, p DrawnPage, marks []Mark, t Turn, scale float64) {
	layer := image.NewRGBA(img.Bounds())
	for k := range layer.Pix {
		layer.Pix[k] = 255
	}
	r.paintMarks(layer, p, marks, scale)
	b := img.Bounds()
	cx, cy := t.X*scale, t.Y*scale
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			// the layer's point that lands here: turned back
			sx, sy := turnPoint(float64(x)+0.5, float64(y)+0.5, cx, cy, -t.Deg)
			ix, iy := int(math.Floor(sx)), int(math.Floor(sy))
			if ix < b.Min.X || iy < b.Min.Y || ix >= b.Max.X || iy >= b.Max.Y {
				continue
			}
			src := layer.RGBAAt(ix, iy)
			if src == (color.RGBA{255, 255, 255, 255}) {
				continue
			}
			dst := img.RGBAAt(x, y)
			img.SetRGBA(x, y, color.RGBA{uint8(int(dst.R) * int(src.R) / 255), uint8(int(dst.G) * int(src.G) / 255),
				uint8(int(dst.B) * int(src.B) / 255), 255})
		}
	}
}
