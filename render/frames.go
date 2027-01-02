package render

import (
	"strconv"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/typeset"
	"github.com/LaPingvino/inquire/units"
)

// Anchored frames (docs/DESIGN.md §5): a block with frame=name whose
// frame layout.toml places is a float: one anchored to the page is put
// on its page before the text flows; one anchored to a paragraph where
// it stands in the text (before the paragraph that anchors it), the
// text going around it as its wrap says.

var wraps = map[string]typeset.Wrap{layout.WrapNone: typeset.WrapNone, layout.WrapLeft: typeset.WrapLeft,
	layout.WrapRight: typeset.WrapRight, layout.WrapAround: typeset.WrapAround, layout.WrapThrough: typeset.WrapThrough}

// float is a frame's block as a float, with its frame's layout (ok false
// when layout.toml does not place it: it flows with the text).
func (r *renderer) float(b *model.Block) (*typeset.Float, layout.Frame, bool) {
	name := layout.FrameOf(b)
	if name == "" || r.b.Layout == nil {
		return nil, layout.Frame{}, false
	}
	lf, ok := r.b.Layout.Anchored(name)
	if !ok {
		return nil, layout.Frame{}, false
	}
	f := &typeset.Float{Frame: typeset.Frame{X: lf.X.Pt(), Y: lf.Y.Pt(), W: lf.W.Pt(), H: lf.H.Pt()},
		HPos: lf.HPos, VPos: lf.VPos, HRel: lf.HRel, VRel: lf.VRel, Grow: lf.Grow, FitWidth: lf.FitWidth,
		Wrap: wraps[lf.Wrap], Z: lf.Z, Fill: rgb(lf.Background), Gradient: gradient(lf.Background),
		Padding: lf.Padding, Radius: lf.Radius.Pt(), Box: name, Rotate: float64(lf.Rotate), NoClip: lf.Clip != nil && !*lf.Clip}
	if lf.Anchor == layout.AnchorChar {
		f.Wrap, f.Inline = typeset.WrapNone, true
	}
	if lf.Margin != nil {
		if box, err := units.ParseBox(lf.Margin); err == nil {
			f.Gap = [4]float64(box)
		}
	}
	if lf.Border != "" {
		f.Border, f.BorderColor = border(lf.Border)
	}
	if img := layout.FramePicture(b); img != nil {
		f.Image = r.image(img.URL)
		f.Image.Alt, f.Image.Title = img.Text, img.Title
		// the picture's own style is its mat where the frame's
		// layout says nothing: background, border, padding, radius
		props := r.pictureProps(img)
		applyFit(f.Image, props)
		if mat := r.matOf(props); mat != nil {
			if f.Fill == nil && f.Gradient == nil {
				f.Fill = mat.Fill
			}
			if f.Border == 0 && mat.Lines[0].W > 0 && mat.Lines[1] == mat.Lines[0] && mat.Lines[2] == mat.Lines[0] && mat.Lines[3] == mat.Lines[0] {
				f.Border, f.BorderColor = mat.Lines[0].W, mat.Lines[0].Color
			}
			if f.Padding == [4]float64{} {
				f.Padding = mat.Padding
			}
			if f.Radius == 0 {
				f.Radius = mat.Radius
			}
		}
		frameFit(f.Image, lf) // the frame's fit over the picture's
		return f, lf, true
	}
	if lf.Image != "" { // a picture behind its text, filling it
		f.Image = r.image(lf.Image)
		frameFit(f.Image, lf)
	}
	for _, c := range layout.FrameBlocks(b) {
		if r.inLine(c) {
			continue // drawn where its paragraph sets it
		}
		if bs, ok := r.framed(c); ok { // a frame in the frame
			f.Blocks = append(f.Blocks, bs...)
			continue
		}
		f.Blocks = append(f.Blocks, r.blocks([]*model.Block{c}, "")...)
	}
	return f, lf, true
}

// inLine reports whether a block is a frame set as a character that a
// paragraph has a place for ([]{frame=name}): it is drawn there.
func (r *renderer) inLine(b *model.Block) bool {
	name := layout.FrameOf(b)
	if name == "" || !r.inlineFrames[name] {
		return false
	}
	lf, ok := r.b.Layout.Anchored(name)
	return ok && lf.Anchor == layout.AnchorChar
}

// collectFrames notes the frames' blocks by name and the frames
// paragraphs set in their lines.
func (r *renderer) collectFrames(bs []*model.Block) {
	r.frameBlocks, r.inlineFrames = map[string]*model.Block{}, map[string]bool{}
	var inl func(ins []model.Inline)
	inl = func(ins []model.Inline) {
		for _, in := range ins {
			if in.Kind == model.Span && len(in.Children) == 0 && in.Attr.Get("frame") != "" {
				r.inlineFrames[in.Attr.Get("frame")] = true
			}
			inl(in.Children)
		}
	}
	model.Walk(bs, func(b, _ *model.Block) bool {
		if name := layout.FrameOf(b); name != "" {
			r.frameBlocks[name] = b
		}
		inl(b.Inlines)
		return true
	})
}

// box is the frame a paragraph sets in its line, as a float (nil: none
// to set).
func (r *renderer) box(name string) *typeset.Float {
	b := r.frameBlocks[name]
	if b == nil || !r.inLine(b) {
		return nil
	}
	f, _, ok := r.float(b)
	if !ok {
		return nil
	}
	f.Inline = false // (its place is the line's: Y from the baseline)
	return f
}

// noteFields keeps a page frame whose text shows a page field to lay it
// out again on each page it is on (onPage). A frame holding frames of
// its own is not (its text says the field as written).
func (r *renderer) noteFields(f *typeset.Float, b *model.Block) {
	fields, nested := false, false
	for _, c := range layout.FrameBlocks(b) {
		model.Walk([]*model.Block{c}, func(bl, _ *model.Block) bool {
			nested = nested || layout.FrameOf(bl) != ""
			return true
		})
	}
	model.WalkInlines(layout.FrameBlocks(b), func(in *model.Inline) {
		if in.Kind == model.Field && (in.Text == "page" || in.Text == "pages" || in.Text == "section" || in.Text == "subsection") {
			fields = true
			r.needPages = r.needPages || in.Text == "pages"
			// a heading's text, or a part's numbers: known when the page's text is laid out
			r.needFirst = r.needFirst || in.Text != "pages" && (in.Text != "page" || len(r.b.Layout.Parts) > 0)
		}
	})
	if !fields || nested || f.Image != nil && len(f.Blocks) == 0 {
		return
	}
	if r.numbered == nil {
		r.numbered = map[*typeset.Float]*model.Block{}
	}
	r.numbered[f] = b
}

// onPage is a page frame as page n has it: one showing a page field
// laid out again with page n's number (a copy; again: drawn on an
// earlier page, so the page's furniture).
func (r *renderer) onPage(f *typeset.Float, n int, again bool) *typeset.Float {
	b, ok := r.numbered[f]
	if !ok {
		return f
	}
	known := r.run // (what the page knows while it is laid out: a first laying out's, if one was made)
	if r.o.prev != nil {
		known = r.o.prev
	}
	r.page = known.label(r.b.Layout, n)
	r.section, r.subsection = known.heading(n, 1), known.heading(n, 2)
	if r.o.pages > 0 {
		r.pages = strconv.Itoa(r.o.pages)
	}
	defer func() { r.page, r.pages, r.section, r.subsection = "", "", "", "" }()
	nf := *f
	nf.Blocks, nf.Again = nil, again
	for _, c := range layout.FrameBlocks(b) {
		if !r.inLine(c) {
			nf.Blocks = append(nf.Blocks, r.blocks([]*model.Block{c}, "")...)
		}
	}
	return &nf
}

// pageFloat is a float on every page from page from on.
type pageFloat struct {
	f    *typeset.Float
	from int
}

// border reads "0.5pt #469fbe" (a width, a colour; black by default).
func border(s string) (float64, canvas.Ink) {
	w, c := 0.5, canvas.Ink{}
	for _, f := range units.Fields(s) {
		if rgb := rgb(f); rgb != nil {
			c = *rgb
		} else if l, err := units.ParseLength(f); err == nil {
			w = l
		}
	}
	return w, c
}

// framed lowers a top-level block that is an anchored frame: a page's
// float is kept for its page (nil), a paragraph's is a block in the flow.
func (r *renderer) framed(b *model.Block) ([]*typeset.Block, bool) {
	f, lf, ok := r.float(b)
	if !ok {
		return nil, false
	}
	if lf.Anchor == layout.AnchorPage || lf.AnchorTo != "" {
		if r.pageFloats == nil {
			r.pageFloats = map[int][]*typeset.Float{}
		}
		n := max(lf.Page, 1)
		if lf.AnchorTo != "" {
			// on the page its block starts on, wherever reflow put
			// it (settled over layings out, as a page reference is);
			// until that is known, its page number stands
			r.needAnchor = true
			if at := r.o.anchorPages[lf.AnchorTo]; at > 0 {
				n = at
			}
		}
		r.noteFields(f, b)
		switch lf.Pages {
		case "all":
			f.Repeated = true
			r.everyFloats = append(r.everyFloats, pageFloat{f, 1})
		case "after":
			f.Repeated = true
			r.everyFloats = append(r.everyFloats, pageFloat{f, n + 1})
		default:
			r.pageFloats[n] = append(r.pageFloats[n], f)
			r.lastFloatPage = max(r.lastFloatPage, n)
			if lf.Region == "" { // a frame of the page's own, not its header or footer
				if r.heldPages == nil {
					r.heldPages = map[int]bool{}
				}
				r.heldPages[n] = true
			}
		}
		return nil, true
	}
	return []*typeset.Block{{Kind: typeset.Para, Float: f}}, true
}

// columns are the text area cut into n columns gap apart.
func columns(n int, gap float64, area typeset.Frame) []typeset.Frame {
	if n < 2 {
		return []typeset.Frame{area}
	}
	w := (area.W - gap*float64(n-1)) / float64(n)
	var out []typeset.Frame
	for i := range n {
		out = append(out, typeset.Frame{X: area.X + float64(i)*(w+gap), Y: area.Y, W: w, H: area.H})
	}
	return out
}
