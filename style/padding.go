package style

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/units"
)

// Padding is one to four lengths, CSS's order (top right bottom left),
// as written: "2pt 6pt", or a number of points.
type Padding string

// UnmarshalTOML reads a number (points) or one to four lengths.
func (p *Padding) UnmarshalTOML(v any) error {
	switch x := v.(type) {
	case int64:
		*p = Padding(strconv.FormatInt(x, 10) + "pt")
		return nil
	case float64:
		*p = Padding(strconv.FormatFloat(x, 'f', -1, 64) + "pt")
		return nil
	case string:
		if _, err := units.ParseBox(x); err != nil {
			return fmt.Errorf("padding: %w", err)
		}
		*p = Padding(x)
		return nil
	}
	return fmt.Errorf("padding: want a number or one to four lengths, got %T", v)
}

// Box is the padding's four lengths in points (top, right, bottom, left).
func (p *Padding) Box() units.Box {
	if p == nil {
		return units.Box{}
	}
	b, _ := units.ParseBox(string(*p))
	return b
}

// BoxMark is a character style's padding and radius as a custom
// property keeps them in an office file ("1pt 4pt; 6pt"), "" when it has
// neither.
func BoxMark(p *Props) string {
	if p.Padding == nil && p.Radius == nil {
		return ""
	}
	pad, r := "", ""
	if p.Padding != nil {
		pad = string(*p.Padding)
	}
	if p.Radius != nil {
		r = Pt(*p.Radius)
	}
	return pad + "; " + r
}

// BoxMarkProp is the custom property keeping a character style's box
// (BoxMark).
func BoxMarkProp(name string) string { return "inquire:box:" + name }

// ReadBoxMark sets the padding and radius a mark keeps.
func ReadBoxMark(p *Props, mark string) {
	pad, r, ok := strings.Cut(mark, ";")
	if !ok {
		return
	}
	if pad = strings.TrimSpace(pad); pad != "" {
		if _, err := units.ParseBox(pad); err == nil {
			v := Padding(pad)
			p.Padding = &v
		}
	}
	if l, err := units.ParseLength(strings.TrimSpace(r)); err == nil && strings.TrimSpace(r) != "" {
		v := units.Length(l)
		p.Radius = &v
	}
}
