package formats

import (
	"io"
	"strconv"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/slides"
	"github.com/LaPingvino/inquire/style"
)

// inFlow writes a deck to a document format with its blocks in the
// flow: a block a slide put in its second column (frame=body2) is in a
// document's frame= an anchored frame, a text box, so the mark is left
// out (as regrouping with --to doc does) unless the layout has an
// anchored frame of that name.
func inFlow(w WriteFunc) WriteFunc {
	return func(b *bundle.Bundle, out io.Writer, opt Options) error {
		if b == nil || b.Doc == nil || !b.Meta.Slides() {
			return w(b, out, opt)
		}
		column := func(bl *model.Block) bool {
			name := bl.Attr.Get("frame")
			if slides.BodyIndex(name) < 2 {
				return false
			}
			if b.Layout != nil {
				if _, ok := b.Layout.Anchored(name); ok {
					return false
				}
			}
			return true
		}
		marked := false
		model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
			marked = marked || column(bl)
			return !marked
		})
		if !marked {
			return w(b, out, opt)
		}
		nb := *b
		nb.Doc = &model.Doc{Blocks: model.CloneBlocks(b.Doc.Blocks)}
		model.Walk(nb.Doc.Blocks, func(bl, _ *model.Block) bool {
			if column(bl) {
				bl.Attr.Delete("frame")
			}
			return true
		})
		return w(&nb, out, opt)
	}
}

// coverKept writes a document whose first page holds only frames
// anchored to it (a cover), its text starting with a page break, with an
// empty paragraph before that text: office suites drop a page break
// before a document's first paragraph, so without one the text would
// print on the cover and every page-anchored frame after it a page early
// (InQuire's PDF keeps the break: findings 091 §5).
func coverKept(w WriteFunc) WriteFunc {
	return func(b *bundle.Bundle, out io.Writer, opt Options) error {
		if i := heldBreak(b); i >= 0 {
			nb := *b
			blocks := make([]*model.Block, 0, len(b.Doc.Blocks)+1)
			blocks = append(blocks, b.Doc.Blocks[:i]...)
			blocks = append(blocks, &model.Block{Kind: model.Para})
			nb.Doc = &model.Doc{Blocks: append(blocks, b.Doc.Blocks[i:]...)}
			return w(&nb, out, opt)
		}
		return w(b, out, opt)
	}
}

// heldBreak is the index of b's first flowing block when it starts with
// a page break and page 1 holds frames anchored to it; else -1.
func heldBreak(b *bundle.Bundle) int {
	if b == nil || b.Doc == nil || b.Layout == nil || b.Meta.Slides() {
		return -1
	}
	if _, imported := b.Files[office.IndexFile]; imported { // an office file patched: as it was
		return -1
	}
	held := false
	for _, f := range b.Layout.AnchoredFrames {
		held = held || f.Anchor == layout.AnchorPage && f.Page <= 1 && f.Pages == "" && f.Region == ""
	}
	if !held {
		return -1
	}
	for i, bl := range b.Doc.Blocks {
		if f, ok := b.Layout.Anchored(bl.Attr.Get("frame")); ok && f.Anchor == layout.AnchorPage {
			continue
		}
		if breaksBefore(b, bl) {
			return i
		}
		return -1
	}
	return -1
}

// breaksBefore reports whether a block starts a page: its paragraph
// style's page-break-before, {.PageBreak} or its own attribute.
func breaksBefore(b *bundle.Bundle, bl *model.Block) bool {
	def := "Normal"
	if bl.Kind == model.Heading {
		def = "Heading" + strconv.Itoa(min(max(bl.Level, 1), 6))
	}
	name := bl.Attr.Style()
	if name == "" || !b.Styles.Has(style.Paragraph, name) {
		name = def
	}
	p := b.Styles.Resolve(style.Paragraph, name)
	return p.PageBreakBefore.On() || bl.Attr.HasClass("PageBreak") ||
		pageBreakAttr(bl)
}

// pageBreakAttr reports whether a block's own page-break-before breaks
// (true, or a side).
func pageBreakAttr(b *model.Block) bool {
	br, ok := style.ParseBreak(b.Attr.Get("page-break-before"))
	return ok && br.On()
}
