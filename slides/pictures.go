package slides

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"image"
	_ "image/gif" // picture sizes
	_ "image/jpeg"
	_ "image/png"
	"math"
	"net/url"
	"path"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/images"
	"github.com/LaPingvino/inquire/metafile"
	"github.com/LaPingvino/inquire/model"
)

// Pic is a picture a slide shows in a box of its own: a figure's, or one
// that stood in text (a paragraph, a list item, a table cell, a title, a
// note), with the link it stood in.
type Pic struct {
	Image model.Inline
	Link  string // the link around it ("" none)
}

// Pictures are the pictures in inlines that are not a figure's, in
// order: pictures inside links carry the link's target.
func Pictures(ins []model.Inline) []Pic {
	var out []Pic
	var walk func(ins []model.Inline, link string)
	walk = func(ins []model.Inline, link string) {
		for _, in := range ins {
			switch in.Kind {
			case model.Image:
				out = append(out, Pic{Image: in, Link: link})
			case model.Link:
				l := link
				if !strings.HasPrefix(in.URL, "#") {
					l = in.URL
				}
				walk(in.Children, l)
			case model.Delete, model.Comment, model.RawInline:
			default:
				walk(in.Children, link)
			}
		}
	}
	walk(ins, "")
	return out
}

// blockPictures are the pictures in blocks' text (paragraphs, headings,
// list items, quotes, divs, table cells), figures included.
func blockPictures(bs []*model.Block) []Pic {
	var out []Pic
	model.Walk(bs, func(bl, _ *model.Block) bool {
		if bl.Kind == model.Code || bl.Kind == model.Raw {
			return false
		}
		out = append(out, Pictures(bl.Inlines)...)
		for _, r := range bl.Rows {
			for _, c := range r {
				out = append(out, Pictures(c)...)
			}
		}
		return true
	})
	return out
}

// PictureData is a picture's bytes and type (its extension, lower case,
// without the dot): the bundle's file, or a data: URL's content. ok is
// false for a picture named by a URL or a path the bundle lacks: a
// writer links it.
func PictureData(b *bundle.Bundle, u string) (data []byte, ext string, ok bool) {
	if d, have := b.Files[u]; have {
		return d, strings.ToLower(strings.TrimPrefix(path.Ext(u), ".")), true
	}
	rest, isData := strings.CutPrefix(u, "data:")
	if !isData {
		return nil, "", false
	}
	meta, payload, found := strings.Cut(rest, ",")
	if !found {
		return nil, "", false
	}
	mt, _, _ := strings.Cut(meta, ";")
	ext = map[string]string{"image/png": "png", "image/jpeg": "jpeg", "image/gif": "gif", "image/svg+xml": "svg",
		"image/bmp": "bmp", "image/webp": "webp", "image/tiff": "tiff", "image/x-emf": "emf", "image/x-wmf": "wmf"}[mt]
	if ext == "" {
		return nil, "", false
	}
	if strings.HasSuffix(meta, ";base64") {
		d, err := base64.StdEncoding.DecodeString(payload)
		if err != nil {
			return nil, "", false
		}
		return d, ext, true
	}
	s, err := url.PathUnescape(payload)
	if err != nil {
		return nil, "", false
	}
	return []byte(s), ext, true
}

// PictureSize is a picture's size in its own units (pixels, or a
// metafile's frame), for its aspect: PNG, JPEG, GIF, SVG and the
// metafiles (EMF, WMF, SVM); ok false when unknown.
func PictureSize(data []byte, ext string) (w, h float64, ok bool) {
	switch ext {
	case "emf":
		// EMR_HEADER: type 1, then the bounds (RECTL, device units)
		if len(data) >= 24 && binary.LittleEndian.Uint32(data) == 1 {
			l, t := int32(binary.LittleEndian.Uint32(data[8:])), int32(binary.LittleEndian.Uint32(data[12:]))
			r, b := int32(binary.LittleEndian.Uint32(data[16:])), int32(binary.LittleEndian.Uint32(data[20:]))
			w, h = float64(r-l), float64(b-t)
		}
	case "wmf":
		// the placeable header: its key, a handle, then the box (int16)
		if len(data) >= 14 && binary.LittleEndian.Uint32(data) == 0x9AC6CDD7 {
			l, t := int16(binary.LittleEndian.Uint16(data[6:])), int16(binary.LittleEndian.Uint16(data[8:]))
			r, b := int16(binary.LittleEndian.Uint16(data[10:])), int16(binary.LittleEndian.Uint16(data[12:]))
			w, h = math.Abs(float64(r-l)), math.Abs(float64(b-t))
		}
	case "svg":
		if img, err := images.DrawSVG(data, 64); err == nil {
			w, h = float64(img.Bounds().Dx()), float64(img.Bounds().Dy())
		}
	default:
		if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
			w, h = float64(cfg.Width), float64(cfg.Height)
		}
	}
	if !(w > 0 && h > 0) && metafile.KindOf(data) != "" { // an SVM, a WMF without its placeable header
		if p, err := metafile.Decode(data); err == nil {
			w, h = p.Bounds()
		}
	}
	return w, h, w > 0 && h > 0
}

// Fit is the box a picture of size w×h takes in box, keeping its aspect,
// centred (box itself when the size is unknown).
func Fit(box Box, data []byte, ext string) Box {
	w, h, ok := PictureSize(data, ext)
	if !ok {
		return box
	}
	scale := min(box.W/w, box.H/h)
	w, h = w*scale, h*scale
	return Box{X: box.X + (box.W-w)/2, Y: box.Y + (box.H-h)/2, W: w, H: h}
}

// EditedPictures are the pictures an edit put in a slide's text, which
// a patching writer (one that keeps the deck it read and writes again
// only what changed) adds as picture shapes of their own, as Arrange
// does: in the title when titleChanged, in body blocks (not figures)
// and notes blocks for which changed reports true.
func EditedPictures(s Slide, titleChanged bool, changed func(bl *model.Block) bool) []Pic {
	var out []Pic
	if titleChanged {
		out = append(out, Pictures(s.Title)...)
	}
	for _, bl := range append(append([]*model.Block{}, s.Body...), s.Notes...) {
		if bl.Kind != model.Raw && !IsFigure(bl) && changed(bl) {
			out = append(out, blockPictures([]*model.Block{bl})...)
		}
	}
	return out
}

// PictureBoxes lays n pictures out in box, side by side in rows.
func PictureBoxes(n int, box Box) []Box { return grid(n, box, 6) }

// grid lays n pictures out in box: rows of equal cells, as many columns
// as keeps the cells about as wide as tall.
func grid(n int, box Box, gap float64) []Box {
	if n <= 0 {
		return nil
	}
	cols := 1
	for cols < n {
		rows := (n + cols - 1) / cols
		cw := (box.W - gap*float64(cols-1)) / float64(cols)
		ch := (box.H - gap*float64(rows-1)) / float64(rows)
		if cw <= ch {
			break
		}
		cols++
	}
	rows := (n + cols - 1) / cols
	cw := max((box.W-gap*float64(cols-1))/float64(cols), 1)
	ch := max((box.H-gap*float64(rows-1))/float64(rows), 1)
	out := make([]Box, n)
	for i := range out {
		r, c := i/cols, i%cols
		out[i] = Box{X: box.X + float64(c)*(cw+gap), Y: box.Y + float64(r)*(ch+gap), W: cw, H: ch}
	}
	return out
}
