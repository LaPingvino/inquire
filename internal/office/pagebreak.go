package office

import (
	"slices"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

// View is b as a fresh ODT or DOCX writes it: margin notes as frames,
// page breaks as the formats have them, frames on every page in the
// header and footer.
func View(b *bundle.Bundle) *bundle.Bundle { return CalloutsOut(RegionsOut(PageBreaksOut(MarginNotesOut(b)))) }

// PageBreaksOut is b with each {.PageBreak} as a page break the office
// formats know (b itself when it has none): a paragraph's or heading's
// page-break-before="page" (unless it says a side of its own); on a
// div, list or quote, on its first paragraph; an empty div's on the
// block after it; before a table or code, which have no paragraph to
// carry it, and at the end, an empty paragraph on the new page.
func PageBreaksOut(b *bundle.Bundle) *bundle.Bundle {
	has := false
	model.Walk(b.Doc.Blocks, func(x, _ *model.Block) bool {
		has = has || x.Attr.HasClass("PageBreak")
		return !has
	})
	if !has {
		return b
	}
	nb := *b
	doc := *b.Doc
	doc.Blocks = breaksOut(b.Doc.Blocks)
	nb.Doc = &doc
	return &nb
}

func breaksOut(bs []*model.Block) []*model.Block {
	var out []*model.Block
	pending := false
	for _, x := range bs {
		brk := x.Attr.HasClass("PageBreak")
		if brk || len(x.Children) > 0 {
			c := *x
			c.Attr = unbroken(x.Attr)
			c.Children = breaksOut(x.Children)
			x = &c
		}
		if brk && x.Kind == model.Div && len(x.Children) == 0 && len(x.Inlines) == 0 {
			pending = true // (on what follows)
			continue
		}
		if x.Attr.Get("frame") != "" { // a frame's text is not on the page's flow: the break is its anchor's
			pending = pending || brk
			out = append(out, x)
			continue
		}
		if brk || pending {
			pending = false
			if carries(x) {
				x = withBreak(x)
			} else {
				out = append(out, breakPara()) // (a table, code: no paragraph of their own to carry it)
			}
		}
		out = append(out, x)
	}
	if pending {
		out = append(out, breakPara())
	}
	return out
}

// breakPara is an empty paragraph on a new page.
func breakPara() *model.Block {
	p := &model.Block{Kind: model.Para}
	p.Attr.Set("page-break-before", "true")
	return p
}

// carries reports whether a block starts with a paragraph or heading.
func carries(x *model.Block) bool {
	for x != nil {
		if x.Kind == model.Para || x.Kind == model.Heading {
			return true
		}
		if len(x.Children) == 0 {
			return false
		}
		x = x.Children[0]
	}
	return false
}

// unbroken is an attribute set without the PageBreak class.
func unbroken(a model.Attr) model.Attr {
	a.Classes = slices.DeleteFunc(slices.Clone(a.Classes), func(c string) bool { return c == "PageBreak" })
	a.KV = slices.Clone(a.KV)
	return a
}

// withBreak is a block (already a copy) starting on a new page: its first
// paragraph or heading set to break before (a copy of the way down).
func withBreak(x *model.Block) *model.Block {
	if x.Kind == model.Para || x.Kind == model.Heading {
		if !x.Attr.Has("page-break-before") {
			x.Attr.KV = slices.Clone(x.Attr.KV)
			x.Attr.Set("page-break-before", "true")
		}
		return x
	}
	if len(x.Children) == 0 {
		return x
	}
	c := *x
	c.Children = slices.Clone(x.Children)
	f := *c.Children[0]
	c.Children[0] = withBreak(&f)
	return &c
}

// PageBreaksIn reads a paragraph's or heading's own plain page break
// (page-break-before=true, no side) as {.PageBreak}, as it was written.
func PageBreaksIn(bs []*model.Block) {
	model.Walk(bs, func(x, _ *model.Block) bool {
		if v := x.Attr.Get("page-break-before"); (v == "true" || v == "page") && !x.Attr.HasClass("PageBreak") &&
			(x.Kind == model.Para || x.Kind == model.Heading) {
			x.Attr.Delete("page-break-before")
			x.Attr.Classes = append(x.Attr.Classes, "PageBreak")
		}
		return true
	})
}

// BreakStandIn is what an empty paragraph read raw stands for when it
// only breaks the page (as PageBreaksOut writes one before a table): an
// empty {.PageBreak} div; nil for any other.
func BreakStandIn(raw *model.Block) *model.Block {
	v, kind := raw.Attr.Get("page-break-before"), raw.Attr.Get("kind")
	if raw.Kind != model.Raw || v != "true" && v != "page" || strings.TrimSpace(raw.Text) != "" ||
		kind != "w:p" && kind != "text:p" && kind != "text:h" {
		return nil
	}
	return &model.Block{Kind: model.Div, Attr: model.Attr{Classes: []string{"PageBreak"}}}
}
