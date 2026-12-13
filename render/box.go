package render

import (
	"strings"

	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/typeset"
	"github.com/LaPingvino/inquire/units"
)

// Boxes (docs/DESIGN.md §4.4): a paragraph style's background, border
// (all sides or one), padding, radius and badge draw a box round its
// paragraph's lines; a div of such a style (or with them on it) is a
// callout: one box round all its blocks, which moves with the text.

// HasBox reports whether p draws a box round its lines: a background, a
// border, padding, a badge (a radius alone rounds nothing).
func HasBox(p style.Props) bool {
	return p.Background != nil || boxEdges(p) || p.Badge != nil || p.BadgeImage != nil
}

// boxEdges reports whether p sets a border or padding.
func boxEdges(p style.Props) bool {
	return p.Border != nil || p.BorderTop != nil || p.BorderRight != nil || p.BorderBottom != nil || p.BorderLeft != nil ||
		p.Padding != nil || p.PaddingTop != nil || p.PaddingRight != nil || p.PaddingBottom != nil || p.PaddingLeft != nil
}

// boxOf is the typesetter's box for p (nil when it draws none).
func (r *renderer) boxOf(p style.Props) *typeset.Box {
	if !HasBox(p) {
		return nil
	}
	bx := &typeset.Box{Fill: rgb(deref(p.Background))}
	all := deref(p.Border)
	for i, side := range []*string{p.BorderTop, p.BorderRight, p.BorderBottom, p.BorderLeft} {
		v := all
		if side != nil {
			v = *side
		}
		if v = strings.TrimSpace(v); v != "" && v != "none" {
			bx.Lines[i].W, bx.Lines[i].Color = border(v)
		}
	}
	bx.Padding = p.Padding.Box()
	for i, side := range []*units.Length{p.PaddingTop, p.PaddingRight, p.PaddingBottom, p.PaddingLeft} {
		if side != nil {
			bx.Padding[i] = side.Pt()
		}
	}
	if p.Radius != nil {
		bx.Radius = p.Radius.Pt()
	}
	if p.Badge != nil || p.BadgeImage != nil {
		g := &typeset.Badge{Fill: rgb(deref(p.BadgeFill)), Color: rgb(deref(p.BadgeColor)), Corner: badgeCorner(deref(p.BadgeCorner))}
		if p.BadgeSize != nil {
			g.Size = p.BadgeSize.Pt()
		}
		if p.Badge != nil {
			g.Text = r.spans(djot.ParseInlines(*p.Badge))
		}
		if p.BadgeImage != nil {
			g.Image = r.image(*p.BadgeImage)
		}
		bx.Badge = g
	}
	return bx
}

// badgeCorner is a badge-corner value read ("" for the default,
// top-left; one not known is top-left too, check says so).
func badgeCorner(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	switch v {
	case "top-right", "bottom-left", "bottom-right":
		return v
	}
	return ""
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// unboxed is p without what a box draws or where it stands (its
// background, borders, padding, radius, badge, indents, page break):
// what a callout's blocks take from its style, the box being its own.
func unboxed(p style.Props) style.Props {
	p.Background, p.Border, p.BorderTop, p.BorderRight, p.BorderBottom, p.BorderLeft = nil, nil, nil, nil, nil, nil
	p.Padding, p.PaddingTop, p.PaddingRight, p.PaddingBottom, p.PaddingLeft, p.Radius = nil, nil, nil, nil, nil, nil
	p.Badge, p.BadgeImage, p.BadgeSize, p.BadgeFill, p.BadgeColor, p.BadgeCorner = nil, nil, nil, nil, nil, nil
	p.IndentLeft, p.IndentRight, p.PageBreakBefore, p.KeepWithNext = nil, nil, nil, nil
	return p
}

// divProps are a div's style's properties (its class, when that is a
// paragraph style) with its own attributes over them.
func (r *renderer) divProps(b *model.Block) style.Props {
	var p style.Props
	if s := b.Attr.Style(); s != "" && r.b.Styles.Has(style.Paragraph, s) {
		p = r.b.Styles.Resolve(style.Paragraph, s)
	}
	if d, ok := style.Direct(b.Attr, false); ok {
		p = style.Over(p, d)
	}
	return p
}

// callout lowers a div that draws a box: one group in it, its space and
// indents outside, kept together when it fits on a page (keep-together
// = false lets it break anywhere), its blocks in its style without the
// box's properties.
func (r *renderer) callout(b *model.Block, p style.Props, def string) *typeset.Block {
	name := r.styleOf(b, def)
	was := r.unboxedStyle
	r.unboxedStyle = name
	inner := r.blocks(b.Children, name)
	r.unboxedStyle = was
	l := &typeset.Look{Box: r.boxOf(p)}
	if p.SpaceBefore != nil {
		v := p.SpaceBefore.Pt()
		l.SpaceBefore = &v
	}
	if p.SpaceAfter != nil {
		v := p.SpaceAfter.Pt()
		l.SpaceAfter = &v
	}
	if p.IndentLeft != nil {
		l.IndentLeft = p.IndentLeft.Pt()
	}
	if p.IndentRight != nil {
		l.IndentRight = p.IndentRight.Pt()
	}
	l.KeepTogether, l.KeepSoft = p.KeepTogether == nil || *p.KeepTogether, p.KeepTogether == nil
	l.KeepWithNext = p.KeepWithNext != nil && *p.KeepWithNext
	l.Break = r.blockLook(b).Break
	if l.Break == typeset.BreakNone {
		l.Break = breakOf(p.PageBreakBefore)
	}
	return &typeset.Block{Kind: typeset.Group, Children: inner, Look: l}
}
