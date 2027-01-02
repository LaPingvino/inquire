package style

import (
	"fmt"
	"math"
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
//
// A table style's border goes third ("2pt 5pt; ; 0.5pt #888888"): ODF's
// table styles have no borders of their cells (each cell carries them).
func BoxMark(p *Props) string {
	if p.Padding == nil && p.Radius == nil && p.Border == nil {
		return ""
	}
	pad, r := "", ""
	if p.Padding != nil {
		pad = string(*p.Padding)
	}
	if p.Radius != nil {
		r = Pt(*p.Radius)
	}
	if p.Border != nil {
		return pad + "; " + r + "; " + *p.Border
	}
	return pad + "; " + r
}

// BoxMarkProp is the custom property keeping a character style's box
// (BoxMark); a table style's is "inquire:box:table:Name".
func BoxMarkProp(fam, name string) string {
	switch fam {
	case Table:
		return "inquire:box:table:" + name
	case Paragraph: // (BoxMarkText)
		return "inquire:box:paragraph:" + name
	}
	return "inquire:box:" + name
}

// ReadBoxMark sets the padding and radius a mark keeps.
func ReadBoxMark(p *Props, mark string) {
	pad, r, ok := strings.Cut(mark, ";")
	if !ok {
		return
	}
	r, border, _ := strings.Cut(r, ";")
	if border = strings.TrimSpace(border); border != "" {
		p.Border = &border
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

// TableKeepMark is a table style's keeps as a custom property keeps
// them in a Word file ("together", "next", "together next"; "" none).
func TableKeepMark(p *Props) string {
	var ks []string
	if p.KeepTogether != nil && *p.KeepTogether {
		ks = append(ks, "together")
	}
	if p.KeepWithNext != nil && *p.KeepWithNext {
		ks = append(ks, "next")
	}
	return strings.Join(ks, " ")
}

// TableKeepMarkProp is the custom property keeping a table style's keeps.
func TableKeepMarkProp(name string) string { return "inquire:keep:" + name }

// ReadTableKeepMark sets the keeps a mark keeps.
func ReadTableKeepMark(p *Props, mark string) {
	t := true
	for _, k := range strings.Fields(mark) {
		switch k {
		case "together":
			p.KeepTogether = &t
		case "next":
			p.KeepWithNext = &t
		}
	}
}

// HeaderIsBold reports whether a table style draws its header row
// bold: as its header-bold says; without one, bold (the default every
// format draws a header row in) unless the style sets its cells' weight
// (weight, or bold = false), which the header row then takes too.
func (p Props) HeaderIsBold() bool {
	switch {
	case p.HeaderBold != nil:
		return *p.HeaderBold
	case p.Weight != nil:
		return false
	case p.Bold != nil:
		return *p.Bold
	}
	return true
}

// HeaderInk is a table style's header row's text colour: its
// header-color as written; else, with a header-background, black or
// white, whichever reads on that fill; else "" (the cells' colour).
func (p Props) HeaderInk() string {
	switch {
	case p.HeaderColor != nil:
		return *p.HeaderColor
	case p.HeaderBackground != nil:
		return ReadableOn(*p.HeaderBackground)
	}
	return ""
}

// ReadableOn is black or white, whichever contrasts more with the
// colour bg (WCAG relative luminance); "" when bg is no colour.
func ReadableOn(bg string) string {
	r, g, b, ok := units.Color(bg)
	if !ok {
		return ""
	}
	l := 0.2126*pow24(r) + 0.7152*pow24(g) + 0.0722*pow24(b)
	// contrast with white (1.05/(l+.05)) beats black ((l+.05)/.05)
	// while l is under sqrt(1.05*.05)-.05
	if l < 0.179 {
		return "#ffffff"
	}
	return "#000000"
}

func pow24(v uint8) float64 {
	s := float64(v) / 255
	if s <= 0.04045 {
		return s / 12.92
	}
	return math.Pow((s+0.055)/1.055, 2.4)
}

// TableText are a table style's properties that are its cells' text's:
// font, size, line, weight, slant, colour…
func TableText(p Props) Props {
	return Props{Font: p.Font, Size: p.Size, Leading: p.Leading, LineHeight: p.LineHeight, Weight: p.Weight,
		Bold: p.Bold, Italic: p.Italic, Underline: p.Underline, Strike: p.Strike, LetterSpacing: p.LetterSpacing,
		Mono: p.Mono, Color: p.Color}
}
