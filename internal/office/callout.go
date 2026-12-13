package office

import (
	"fmt"
	"slices"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
)

// CalloutsOut is b with each callout (a div drawing a box: docs/DESIGN.md
// §4.4) as its paragraphs carrying the box, the office formats' nearest
// (b itself when it has none): Word and LibreOffice join the borders and
// shading of paragraphs alike into one box. A paragraph of no style of
// its own takes the callout's; one of a style of its own, the callout's
// box as its direct formatting; the div's own box attributes go on each.
// The div itself is not kept (its paragraphs read back as paragraphs,
// which InQuire draws as one box again: render joins them).
func CalloutsOut(b *bundle.Bundle) *bundle.Bundle {
	if b.Doc == nil || b.Styles == nil {
		return b
	}
	has := false
	model.Walk(b.Doc.Blocks, func(x, _ *model.Block) bool {
		has = has || x.Kind == model.Div && style.HasBox(divBox(b.Styles, x))
		return !has
	})
	if !has {
		return b
	}
	nb := *b
	doc := *b.Doc
	doc.Blocks = calloutsOut(b.Styles, b.Doc.Blocks)
	nb.Doc = &doc
	return &nb
}

// divBox is a div's box: its paragraph style's (its class), its own
// attributes over it.
func divBox(s *style.Sheet, x *model.Block) style.Props {
	var p style.Props
	if n := x.Attr.Style(); n != "" && s.Has(style.Paragraph, n) {
		p = s.Resolve(style.Paragraph, n)
	}
	if d, ok := style.Direct(x.Attr, false); ok {
		p = style.Over(p, d)
	}
	return style.BoxOnly(p)
}

func calloutsOut(s *style.Sheet, bs []*model.Block) []*model.Block {
	out := make([]*model.Block, 0, len(bs))
	for _, x := range bs {
		if len(x.Children) > 0 {
			c := *x
			c.Children = calloutsOut(s, x.Children)
			x = &c
		}
		if x.Kind == model.Div && x.Attr.Get("table") == "" && x.Attr.Get("frame") == "" {
			if box := divBox(s, x); style.HasBox(box) {
				out = append(out, boxedChildren(s, x, box)...)
				continue
			}
		}
		out = append(out, x)
	}
	return out
}

// boxedChildren are a callout's blocks carrying its box.
func boxedChildren(s *style.Sheet, div *model.Block, box style.Props) []*model.Block {
	name := div.Attr.Style()
	if !s.Has(style.Paragraph, name) {
		name = ""
	}
	own, _ := style.Direct(div.Attr, false)
	own = style.BoxOnly(own)
	var out []*model.Block
	for i, x := range div.Children {
		if x.Kind != model.Para && x.Kind != model.Heading {
			out = append(out, x)
			continue
		}
		c := *x
		c.Attr = model.Attr{Classes: slices.Clone(x.Attr.Classes), ID: x.Attr.ID, KV: slices.Clone(x.Attr.KV)}
		switch st := x.Attr.Style(); {
		case st == "" && x.Kind == model.Para && name != "":
			c.Attr.Classes = append([]string{name}, c.Attr.Classes...)
			setUnset(&c.Attr, own)
		case st == "" && x.Kind == model.Para:
			setUnset(&c.Attr, own)
		default:
			setUnset(&c.Attr, box)
		}
		if i == 0 && div.Attr.ID != "" && c.Attr.ID == "" {
			c.Attr.ID = div.Attr.ID
		}
		out = append(out, &c)
	}
	return out
}

// setUnset writes p's properties on a as direct formatting where a has
// none of its own.
func setUnset(a *model.Attr, p style.Props) {
	var tmp model.Attr
	style.SetDirect(&tmp, p, false)
	for _, kv := range tmp.KV {
		if a.Get(kv.Key) == "" {
			a.Set(kv.Key, kv.Value)
		}
	}
}

// CalloutLosses say what an office format loses of b's callouts: the div
// itself (its paragraphs carry its box), and a radius or badge set on a
// block itself, which no style's custom property keeps.
func CalloutLosses(b *bundle.Bundle, format string) []string {
	if b.Doc == nil || b.Styles == nil {
		return nil
	}
	var out []string
	divs := 0
	model.Walk(b.Doc.Blocks, func(x, _ *model.Block) bool {
		if x.Kind == model.Div && x.Attr.Get("table") == "" && x.Attr.Get("frame") == "" && style.HasBox(divBox(b.Styles, x)) {
			divs++
		}
		for _, k := range []string{"radius", "badge", "badge-image"} {
			if x.Attr.Get(k) != "" && (x.Kind == model.Div || x.Kind == model.Para || x.Kind == model.Heading) {
				out = append(out, fmt.Sprintf("%s %s=%q on the block itself: %s's paragraphs cannot draw it, and only a style's "+
					"is kept (set it on a paragraph style)", where(x), k, x.Attr.Get(k), format))
			}
		}
		return true
	})
	if divs > 0 {
		out = append(out, fmt.Sprintf("%d callout(s) (a div drawing a box) written as their paragraphs carrying the box, which %s "+
			"joins into one box; a list or table in one is outside it, two callouts of one box in a row join into one, "+
			"and the div itself reads back as its paragraphs (drawn as one box again)", divs, format))
	}
	return out
}

func where(x *model.Block) string {
	if x.Attr.ID != "" {
		return "#" + x.Attr.ID
	}
	return "a " + map[model.Kind]string{model.Div: "div", model.Para: "paragraph", model.Heading: "heading"}[x.Kind]
}
