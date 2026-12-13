package style

import (
	"strings"

	"github.com/LaPingvino/inquire/units"
)

// Boxes (docs/DESIGN.md §4.4): a paragraph style's background, border
// (all sides, or one), padding, radius and badge draw a box round its
// paragraph's lines; a div of such a style, or with them on it, is a
// callout: one box round all its blocks.

// boxKeys are the properties of a box, as styles.toml and attributes
// name them.
var boxKeys = []string{"background", "border", "border-top", "border-right", "border-bottom", "border-left",
	"padding", "padding-top", "padding-right", "padding-bottom", "padding-left", "radius",
	"badge", "badge-image", "badge-size", "badge-fill", "badge-color", "badge-corner"}

// BoxKeys are a box's properties' names.
func BoxKeys() []string { return boxKeys }

// HasBox reports whether p draws a box round its lines: a background, a
// border, padding, a badge (a radius alone rounds nothing).
func HasBox(p Props) bool {
	return p.Background != nil || p.Border != nil || p.BorderTop != nil || p.BorderRight != nil || p.BorderBottom != nil ||
		p.BorderLeft != nil || p.Padding != nil || p.PaddingTop != nil || p.PaddingRight != nil || p.PaddingBottom != nil ||
		p.PaddingLeft != nil || p.Badge != nil || p.BadgeImage != nil
}

// BoxOnly is p's box: its properties of a box alone.
func BoxOnly(p Props) Props {
	var out Props
	for _, k := range boxKeys {
		if v := directValue(p, k); v != "" {
			setDirect(&out, k, v)
		}
	}
	return out
}

// Unboxed is p without its box, its indents and its page break: what a
// callout's blocks take from the callout's style, the box being the
// callout's.
func Unboxed(p Props) Props {
	p.Background, p.Border, p.BorderTop, p.BorderRight, p.BorderBottom, p.BorderLeft = nil, nil, nil, nil, nil, nil
	p.Padding, p.PaddingTop, p.PaddingRight, p.PaddingBottom, p.PaddingLeft, p.Radius = nil, nil, nil, nil, nil, nil
	p.Badge, p.BadgeImage, p.BadgeSize, p.BadgeFill, p.BadgeColor, p.BadgeCorner = nil, nil, nil, nil, nil, nil
	p.IndentLeft, p.IndentRight, p.PageBreakBefore, p.KeepWithNext = nil, nil, nil, nil
	return p
}

// BoxMarkText is a paragraph style's box as a custom property keeps it
// in an office file, which has no radius or badge and pads only what it
// borders: its properties a line each ("radius=4pt"); "" for none.
func BoxMarkText(p Props) string {
	var lines []string
	for _, k := range boxKeys {
		if v := directValue(p, k); v != "" && k != "background" {
			lines = append(lines, k+"="+strings.ReplaceAll(v, "\n", " "))
		}
	}
	return strings.Join(lines, "\n")
}

// ReadBoxMarkText sets the box properties a mark keeps over p's.
func ReadBoxMarkText(p *Props, mark string) {
	for _, l := range strings.Split(mark, "\n") {
		if k, v, ok := strings.Cut(l, "="); ok {
			setDirect(p, strings.TrimSpace(k), strings.TrimSpace(v))
		}
	}
}

// BoxPadding is a box's padding on each side (top, right, bottom,
// left), in points: padding, its sides' over it.
func BoxPadding(p Props) [4]float64 {
	pad := p.Padding.Box()
	for i, side := range []*units.Length{p.PaddingTop, p.PaddingRight, p.PaddingBottom, p.PaddingLeft} {
		if side != nil {
			pad[i] = side.Pt()
		}
	}
	return pad
}

// Padded reports whether p sets a box's padding.
func Padded(p Props) bool {
	return p.Padding != nil || p.PaddingTop != nil || p.PaddingRight != nil || p.PaddingBottom != nil || p.PaddingLeft != nil
}

// BoxBorders are a box's borders on each side (top, right, bottom,
// left) as written ("4pt #007a33", "none"; "" for none set): border,
// its sides' over it.
func BoxBorders(p Props) [4]string {
	var out [4]string
	for i, side := range []*string{p.BorderTop, p.BorderRight, p.BorderBottom, p.BorderLeft} {
		switch {
		case side != nil:
			out[i] = strings.TrimSpace(*side)
		case p.Border != nil:
			out[i] = strings.TrimSpace(*p.Border)
		}
	}
	return out
}
