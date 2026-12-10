package canvas

import (
	"image"
	"strconv"

	"github.com/LaPingvino/inquire/pdfw"
)

// Vector pictures: a writer that draws in PDF's own operators (a
// metafile's paths, text and pictures) does so through DrawVector,
// which places it on the page and keeps the page's state as it was. A
// Recorder has no marks for paths: it records the picture as a stand-in
// image of how it looks, which the Rasterizer paints.

// DrawVector draws a picture into the rectangle x, y, w, h (in the
// unit) of the page: draw writes it to the page's content in points
// from the rectangle's top left corner, y down (the transformation set,
// the drawing clipped to the rectangle, the graphics state saved and
// restored around it). standIn is the picture as an image, asked for
// only when the drawing is recorded (nil: none recorded).
func (d *Doc) DrawVector(x, y, w, h float64, draw func(p *pdfw.Page), standIn func() image.Image) {
	p := d.cur()
	if d.err != nil || p == nil || draw == nil {
		return
	}
	k := d.k
	figure := d.tags != nil && d.tags.cur != nil && d.tags.cur.Type == "Figure"
	d.content(figure, func() {
		p.Save()
		p.ClipRect(x*k, y*k, w*k, h*k)
		// points from the rectangle's top left, y down
		p.Transform(1, 0, 0, -1, x*k, p.H-y*k)
		draw(p)
		p.Restore()
	})
	if d.record && standIn != nil {
		if img := standIn(); img != nil {
			d.vectors++
			name := "vector#" + strconv.Itoa(d.vectors)
			d.drawing.Images[name] = img
			d.add(Image{X: x * k, Y: y * k, W: w * k, H: h * k, Name: name, Paint: d.paint()})
		}
	}
}
