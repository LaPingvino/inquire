package office

import (
	"slices"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// Margin notes ({margin-note="12"} on a paragraph) have no element of
// their own in a word processor: a fresh ODT or DOCX has each as a text
// frame anchored to its paragraph, in the page's margin on the notes'
// side (MarginNotesOut), named MarginNotePrefix and a number, which a
// read turns back into the note (MarginNotesIn).

// MarginNotePrefix starts the name of a frame that is a margin note.
const MarginNotePrefix = "MarginNote-"

// MarginNotesOut is b with its margin notes as frames anchored to their
// paragraphs (b itself when it has none): each a div before its
// paragraph holding the note in the MarginNote style, in a frame as
// wide as the margin less the gap, against the page's edge on the
// notes' side (outside and inside follow the page's side), its first
// baseline about on its paragraph's.
func MarginNotesOut(b *bundle.Bundle) *bundle.Bundle {
	has := false
	model.Walk(b.Doc.Blocks, func(x, _ *model.Block) bool {
		has = has || x.Attr.Get("margin-note") != ""
		return !has
	})
	if !has {
		return b
	}
	nb := *b
	doc := *b.Doc
	nb.Doc = &doc
	lay := layout.Layout{}
	if b.Layout != nil {
		lay = *b.Layout
	}
	lay.AnchoredFrames = slices.Clone(lay.AnchoredFrames)
	nb.Layout = &lay
	b = &nb
	n := 0
	var walk func(bs []*model.Block) []*model.Block
	walk = func(bs []*model.Block) []*model.Block {
		var out []*model.Block
		for _, x := range bs {
			note := x.Attr.Get("margin-note")
			if note == "" || x.Kind != model.Para && x.Kind != model.Heading {
				if len(x.Children) > 0 && x.Kind != model.List {
					c := *x
					c.Children = walk(x.Children)
					x = &c
				}
				out = append(out, x)
				continue
			}
			n++
			f, div := marginFrame(b, x, note, n)
			lay.AnchoredFrames = append(lay.AnchoredFrames, f)
			c := *x
			c.Attr.KV = slices.Clone(c.Attr.KV)
			c.Attr.Delete("margin-note")
			c.Attr.Delete("margin-side")
			out = append(out, div, &c)
		}
		return out
	}
	doc.Blocks = walk(b.Doc.Blocks)
	return &nb
}

// marginFrame is the frame and its div a paragraph's margin note is.
func marginFrame(b *bundle.Bundle, para *model.Block, note string, n int) (layout.Frame, *model.Block) {
	side := cmpOr(para.Attr.Get("margin-side"), b.Layout.Page.MarginNotes, layout.MarginOutside)
	_, _, m := Page(b, b.Styles)
	g := b.Layout.Page.Gutter.Pt()
	margin := map[string]float64{layout.MarginOutside: m[1], layout.MarginInside: m[3] + g, "left": m[3], "right": m[1]}[side]
	if !b.Layout.Page.MirrorMargins && side == "left" {
		margin += g
	}
	gap := b.Layout.Page.MarginNoteGap.Pt()
	if gap <= 0 {
		gap = 9
	}
	w := margin - gap
	if b.Layout.Page.MarginNoteWidth > 0 {
		w = b.Layout.Page.MarginNoteWidth.Pt()
	}
	name := MarginNotePrefix + strconv.Itoa(n)
	f := layout.Frame{Name: name, Anchor: layout.AnchorParagraph, HPos: side, HRel: "page",
		Y: units.Length(baselineDrop(b.Styles, para) - baselineDrop(b.Styles, &model.Block{Attr: model.Attr{Classes: []string{"MarginNote"}}})),
		W: units.Length(max(w, 12)), H: units.Length(lineOf(b.Styles, "MarginNote")), Grow: true, Wrap: layout.WrapThrough}
	np := &model.Block{Kind: model.Para, Attr: model.Attr{Classes: []string{"MarginNote"}}, Inlines: djot.ParseInlines(note)}
	if a := b.Styles.Resolve(style.Paragraph, "MarginNote").Align; a == nil { // toward the text; centred when the side swaps
		np.Attr.Set("align", map[string]string{"left": "right", "right": "left"}[side])
		if side == layout.MarginOutside || side == layout.MarginInside {
			np.Attr.Set("align", "center")
		}
	}
	div := &model.Block{Kind: model.Div, Attr: model.Attr{KV: []model.KV{{Key: "frame", Value: name}}}, Children: []*model.Block{np}}
	return f, div
}

// lineOf is a paragraph style's line height (size × leading).
func lineOf(s *style.Sheet, name string) float64 {
	p := s.Resolve(style.Paragraph, name)
	size, lead := 11.0, 1.3
	if p.Size != nil {
		size = p.Size.Pt()
	}
	if p.Leading != nil {
		lead = *p.Leading
	}
	return size * lead
}

// baselineDrop is how far under its line's top a paragraph's first
// baseline is, about (its style's line and size).
func baselineDrop(s *style.Sheet, b *model.Block) float64 {
	name := b.Attr.Style()
	if name == "" || !s.Has(style.Paragraph, name) {
		name = "Body"
		if b.Kind == model.Heading {
			name = "Heading" + strconv.Itoa(min(max(b.Level, 1), 6))
		}
	}
	p := s.Resolve(style.Paragraph, name)
	size := 11.0
	if p.Size != nil {
		size = p.Size.Pt()
	}
	return lineOf(s, name)/2 + 0.3*size
}

func cmpOr(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}

// MarginLosses are what a patched file loses of b's margin notes: a
// patch writes no new frames, so a note added to a paragraph of an
// imported file is not written (one read from it stays its frame).
func MarginLosses(b *bundle.Bundle, patched bool) []string {
	n := 0
	model.Walk(b.Doc.Blocks, func(x, _ *model.Block) bool {
		if x.Attr.Get("margin-note") != "" {
			n++
		}
		return true
	})
	if !patched || n == 0 {
		return nil
	}
	return []string{strconv.Itoa(n) + " margin note(s) on the paragraphs of a patched file are not written (a patch adds " +
		"no frames): convert to a fresh file (from the .dj) to keep them"}
}

// MarginNotesIn turns the frames a fresh ODT or DOCX has margin notes
// as (MarginNotesOut) back into the notes on their paragraphs, the
// notes' side into the layout's [page] margin-notes.
func MarginNotesIn(blocks []*model.Block, lay *layout.Layout) []*model.Block {
	notes := map[string]layout.Frame{}
	for _, f := range lay.AnchoredFrames {
		if strings.HasPrefix(f.Name, MarginNotePrefix) {
			notes[f.Name] = f
		}
	}
	if len(notes) == 0 {
		return blocks
	}
	sides := map[string]int{}
	var walk func(bs []*model.Block) []*model.Block
	walk = func(bs []*model.Block) []*model.Block {
		var out []*model.Block
		for i := 0; i < len(bs); i++ {
			x := bs[i]
			f, ok := notes[layout.FrameOf(x)]
			if ok && i+1 < len(bs) && (bs[i+1].Kind == model.Para || bs[i+1].Kind == model.Heading) {
				var ins []model.Inline
				model.Walk(x.Children, func(c, _ *model.Block) bool {
					if c.Kind == model.Para && ins == nil {
						ins = c.Inlines
					}
					return true
				})
				if x.Kind == model.Para {
					ins = x.Inlines
				}
				bs[i+1].Attr.Set("margin-note", djot.WriteInlines(ins))
				sides[f.HPos]++
				delete(notes, f.Name)
				lay.AnchoredFrames = slices.DeleteFunc(lay.AnchoredFrames, func(g layout.Frame) bool { return g.Name == f.Name })
				continue
			}
			if len(x.Children) > 0 {
				x.Children = walk(x.Children)
			}
			out = append(out, x)
		}
		return out
	}
	blocks = walk(blocks)
	side, most := "", 0
	for s, k := range sides {
		if k > most || k == most && s < side {
			side, most = s, k
		}
	}
	if side != "" && side != layout.MarginOutside {
		lay.Page.MarginNotes = side
	}
	return blocks
}
