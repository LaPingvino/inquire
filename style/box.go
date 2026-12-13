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
// border, padding, a badge (a radius alone rounds nothing; a border of
// none, padding of 0 and a transparent background draw nothing: a
// style sheet's reset makes no box).
func HasBox(p Props) bool {
	if p.Badge != nil && *p.Badge != "" || p.BadgeImage != nil && *p.BadgeImage != "" {
		return true
	}
	if p.Background != nil {
		if v := strings.ToLower(strings.TrimSpace(*p.Background)); v != "" && v != "none" && v != "transparent" {
			return true
		}
	}
	for _, b := range BoxBorders(p) {
		if b != "" && b != "none" && !zeroWidth(b) {
			return true
		}
	}
	for _, v := range BoxPadding(p) {
		if v > 0 {
			return true
		}
	}
	return false
}

// zeroWidth reports whether a border says a width of 0.
func zeroWidth(b string) bool {
	for _, f := range strings.Fields(b) {
		if l, err := units.ParseLength(f); err == nil && l == 0 {
			return true
		}
	}
	return false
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

// BoxMarkText is what of a paragraph style's box an office file cannot
// say, as a custom property keeps it: its radius, its badge and padding
// past Word's 31 pt, a line each ("radius=4pt"); "" for none. Its
// borders, fill and padding are the file's own (read back from it, an
// edit made there kept).
func BoxMarkText(p Props) string {
	var lines []string
	for _, k := range boxKeys {
		v := directValue(p, k)
		if v == "" || !strings.HasPrefix(k, "badge") && k != "radius" && !strings.HasPrefix(k, "padding") {
			continue
		}
		if strings.HasPrefix(k, "padding") && max(BoxPadding(p)[0], BoxPadding(p)[1], BoxPadding(p)[2], BoxPadding(p)[3]) <= 31 {
			continue
		}
		lines = append(lines, k+"="+strings.ReplaceAll(v, "\n", " "))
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
