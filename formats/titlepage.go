package formats

import (
	"io"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

// titled writes with w the document with its title page (layout.toml's
// title-page) as its first blocks, for the formats with pages and no
// title page of their own (a PDF's is the typesetter's): the title and
// the author centred a third down the page, in the Title and Subtitle
// styles, the text from the next page on.
func titled(w WriteFunc) WriteFunc {
	return func(b *bundle.Bundle, out io.Writer, opt Options) error {
		if b == nil || b.Doc == nil || b.Layout == nil || !b.Layout.Page.TitlePage || b.Meta.Slides() {
			return w(b, out, opt)
		}
		nb := *b
		var bs []*model.Block
		for i, line := range b.TitleLines() {
			at := model.Attr{Classes: []string{"Subtitle"}, KV: []model.KV{{Key: "align", Value: "center"}}}
			if i == 0 {
				at = model.Attr{Classes: []string{"Title"}, KV: []model.KV{{Key: "align", Value: "center"},
					{Key: "space-before", Value: "3in"}}}
			}
			bs = append(bs, &model.Block{Kind: model.Para, Attr: at, Inlines: []model.Inline{model.T(line)}})
		}
		rest := b.Doc.Blocks
		if len(rest) > 0 {
			first := *rest[0]
			first.Attr = model.Attr{Classes: append([]string(nil), first.Attr.Classes...), ID: first.Attr.ID,
				KV: append([]model.KV(nil), first.Attr.KV...)}
			first.Attr.Set("page-break-before", "true")
			rest = append([]*model.Block{&first}, rest[1:]...)
		}
		nb.Doc = &model.Doc{Blocks: append(bs, rest...)}
		return w(&nb, out, opt)
	}
}
