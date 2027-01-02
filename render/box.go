package render

import (
	"reflect"
	"slices"
	"strings"

	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/typeset"
	"github.com/LaPingvino/inquire/units"
)

// boxOf is the typesetter's box for p (nil when it draws none).
func (r *renderer) boxOf(p style.Props) *typeset.Box {
	if !style.HasBox(p) {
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

// joinBoxes draws paragraphs in a row with the same box (its fill,
// borders, padding, radius, badge and indents alike) as one box round
// them all, as Word and LibreOffice join their borders and shading: a
// group of them, its space before the first's, after the last's. A
// paragraph that asks space before it (its style's space-before, or
// its own) starts a box of its own instead, that space standing
// between the boxes, unfilled: two sidebars in a row are two boxes,
// not one merged. Space after a paragraph inside the joined box
// stays paragraph spacing within it, as Word has it.
func joinBoxes(bs []*typeset.Block) []*typeset.Block {
	boxed := func(b *typeset.Block) bool {
		return (b.Kind == typeset.Para || b.Kind == typeset.Heading) && b.Float == nil && b.Look != nil && b.Look.Box != nil
	}
	alike := func(a, b *typeset.Block) bool {
		return a.Look.IndentLeft == b.Look.IndentLeft && a.Look.IndentRight == b.Look.IndentRight &&
			b.Look.Break == typeset.BreakNone && b.Look.Frame == "" && b.Look.Master == "" && reflect.DeepEqual(a.Look.Box, b.Look.Box) &&
			(b.Look.SpaceBefore == nil || *b.Look.SpaceBefore <= 0)
	}
	var out []*typeset.Block
	for i := 0; i < len(bs); {
		j := i + 1
		for boxed(bs[i]) && j < len(bs) && boxed(bs[j]) && alike(bs[i], bs[j]) {
			j++
		}
		if j-i < 2 {
			out = append(out, bs[i])
			i++
			continue
		}
		first, last := bs[i].Look, bs[j-1].Look
		l := &typeset.Look{Box: first.Box, IndentLeft: first.IndentLeft, IndentRight: first.IndentRight,
			SpaceBefore: first.SpaceBefore, SpaceAfter: last.SpaceAfter, Break: first.Break, KeepSpace: first.KeepSpace}
		run := bs[i:j]
		for _, c := range run {
			lk := *c.Look
			lk.Box, lk.Background, lk.IndentLeft, lk.IndentRight, lk.Break = nil, nil, 0, 0, typeset.BreakNone
			c.Look = &lk
		}
		out = append(out, &typeset.Block{Kind: typeset.Group, Children: slices.Clone(run), Look: l})
		i = j
	}
	return out
}

// pictureProps are a picture's own properties: its class's paragraph
// style (a picture style: its mat and fit), its direct attributes
// over it ({width=252pt .Framed}, {fit=cover focal="30% 70%"}).
func (r *renderer) pictureProps(in *model.Inline) style.Props {
	var p style.Props
	if s := in.Attr.Style(); s != "" && r.b.Styles.Has(style.Paragraph, s) {
		p = r.b.Styles.Resolve(style.Paragraph, s)
	}
	if d, ok := style.Direct(in.Attr, false); ok {
		p = style.Over(p, d)
	}
	return p
}

// applyFit sets a picture's fit and focal point from properties
// (a value check cannot read, picture_fit, is left out: the picture
// prints stretched, or centred).
func applyFit(img *typeset.Image, p style.Props) {
	if p.Fit != nil {
		img.Fit = style.FitOf(*p.Fit)
	}
	if p.Focal != nil {
		if x, y, ok := style.ParseFocal(*p.Focal); ok {
			img.FocalX, img.FocalY, img.FocalSet = x, y, true
		}
	}
}

// frameFit sets a picture's fit and focal point from its frame's
// layout (fit and focal in layout.toml), over the picture's own.
func frameFit(img *typeset.Image, lf layout.Frame) {
	applyFit(img, style.Props{Fit: strPtr(lf.Fit), Focal: strPtr(lf.Focal)})
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// matOf is a picture's mat from properties: its box, or a radius
// alone (it clips the picture's corners, drawing nothing else).
func (r *renderer) matOf(p style.Props) *typeset.Box {
	if bx := r.boxOf(p); bx != nil {
		return bx
	}
	if p.Radius != nil && p.Radius.Pt() > 0 {
		return &typeset.Box{Radius: p.Radius.Pt()}
	}
	return nil
}
