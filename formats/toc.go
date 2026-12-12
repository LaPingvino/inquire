package formats

import (
	"io"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/render"
)

// tocWritten is a writer for a format with no table of contents of its
// own (docs/DESIGN.md §1.7, an expansion): each toc block written out as
// its title and entries, linked to the headings, with the page numbers
// the PDF prints when the format has pages (paged), and said.
func tocWritten(paged bool, w WriteFunc) WriteFunc {
	return func(b *bundle.Bundle, out io.Writer, opt Options) error {
		if b == nil || b.Doc == nil || !model.HasTOC(b.Doc.Blocks) {
			return w(b, out, opt)
		}
		var pages map[string]string
		loss := "the table of contents written out as its entries (no table of contents of the format's own to update)"
		if paged {
			pages = render.TOCPages(b)
			loss = "the table of contents written out as its entries, with the pages InQuire's PDF has (no field to update)"
		}
		opt.warn([]string{loss})
		return w(render.TOCExpanded(b, pages), out, opt)
	}
}
