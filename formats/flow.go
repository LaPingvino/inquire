package formats

import (
	"io"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/slides"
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
