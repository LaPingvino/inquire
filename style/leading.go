package style

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/units"
)

// Leading in an office file (docs/DESIGN.md §4): InQuire's leading is a
// multiple of the font's size, an office's proportional line height one
// of the font's own line (its ascent, descent and line gap), some 15%
// taller. A fresh ODT or DOCX gives a paragraph style that sets its size
// or leading the line exactly size × leading high, so both renderers set
// it alike, and names the leading in a custom property (LeadingMark)
// so it reads back as leading where the height still is that.

// ExactLeading is the exact line height (in points) an office file gives
// the paragraph style own, res it resolved; false when the style needs
// none of its own (it sets neither size nor leading, it inherits the
// line height, or an office line height rules).
func ExactLeading(own, res Props) (float64, bool) {
	if res.LineHeight != nil || res.Leading == nil || *res.Leading <= 0 {
		return 0, false
	}
	if own.Leading == nil && own.Size == nil {
		return 0, false
	}
	return math.Round(sizeOf(res)**res.Leading*100) / 100, true
}

// BodySize is the size of text no style sizes (typeset's), in points.
const BodySize = 11.0

// sizeOf is a resolved style's size in points, BodySize when none sets
// one.
func sizeOf(res Props) float64 {
	if res.Size != nil {
		return res.Size.Pt()
	}
	return BodySize
}

// WithExactLeading is the style own as an office file writes it: its
// leading as an exact line height (ExactLeading), and the mark that
// reads it back ("" when it has none).
func (s *Sheet) WithExactLeading(name string, own *Props) (*Props, string) {
	if own == nil {
		return own, ""
	}
	res := s.Resolve(Paragraph, name)
	pt, ok := ExactLeading(*own, res)
	if !ok {
		if g := s.GrownLine(name); g != "" && own.Size != nil { // a bigger size under an exact line: at least it
			q := *own
			q.LineHeight, q.Leading = &g, nil
			return &q, "line " + g
		}
		return own, ""
	}
	q := *own
	lh := strconv.FormatFloat(pt, 'f', -1, 64) + "pt"
	q.LineHeight = &lh
	return &q, LeadingMark(*res.Leading, sizeOf(res), own.Leading != nil)
}

// LeadingMarkProp is the name of the custom property marking a paragraph
// style's exact line height as InQuire's leading.
func LeadingMarkProp(name string) string { return "inquire:leading:" + name }

// LeadingMark is the mark's value: the leading, the size it was set for,
// and whether the style sets the leading itself.
func LeadingMark(leading, size float64, own bool) string {
	v := strconv.FormatFloat(leading, 'f', -1, 64) + " " + strconv.FormatFloat(math.Round(size*100)/100, 'f', -1, 64) + "pt"
	if !own {
		v += " inherited"
	}
	return v
}

// ReadLeadingMark makes a style read from an office file whose exact
// line height is the one its mark names (the same size, the height
// size × leading) InQuire's leading again: the style's own leading when
// it set one, else none (inherited). It reports whether it did.
func ReadLeadingMark(p *Props, mark string) bool {
	f := strings.Fields(mark)
	if len(f) == 3 && f[0] == "line" { // a line grown under an exact one (GrownLine)
		if p == nil || p.LineHeight == nil || !sameLine(*p.LineHeight, f[1]+" "+f[2]) {
			return false // its line height changed since: an office line height of its own
		}
		p.LineHeight = nil
		return true
	}
	if p != nil && len(f) == 2 && f[1] == "shadowed" { // a leading under an inherited line height (as 0.9.0 wrote it)
		lead, err := strconv.ParseFloat(f[0], 64)
		if err != nil || p.LineHeight != nil || p.Leading != nil {
			return false
		}
		p.Leading = &lead
		return true
	}
	if p == nil || p.LineHeight == nil || len(f) < 2 {
		return false
	}
	lead, err := strconv.ParseFloat(f[0], 64)
	size, err2 := units.ParseLength(f[1])
	lh, ok := ParseLineHeight(*p.LineHeight)
	if err != nil || err2 != nil || !ok || lh.Exact <= 0 || math.Abs(lh.Exact-lead*size) > 0.06 {
		return false // its line height changed since: an office line height of its own
	}
	if p.Size != nil && math.Abs(p.Size.Pt()-size) > 0.01 {
		return false // its size changed: the line height is the office's now
	}
	p.LineHeight = nil
	if len(f) < 3 || f[2] != "inherited" {
		p.Leading = &lead
	}
	return true
}

// DirectLeading is the line height an office file gives a paragraph in
// style st with the direct formatting d ("" when none): its leading as
// an exact line for a size of its own, or at least that line when it
// holds a picture (an exact line would clip the picture's line, which
// InQuire makes as tall as the picture).
func (s *Sheet) DirectLeading(st string, d Props, picture bool) string {
	res := s.Resolve(Paragraph, st)
	if d.LineHeight == nil && d.Leading == nil {
		if g := grownBy(res, d); g != "" {
			return g
		}
	}
	if d.LineHeight != nil || res.LineHeight != nil || res.Leading == nil || *res.Leading <= 0 {
		return ""
	}
	size := sizeOf(res)
	if d.Size != nil {
		size = d.Size.Pt()
	}
	if !picture && d.Size == nil {
		return ""
	}
	v := strconv.FormatFloat(math.Round(size**res.Leading*100)/100, 'f', -1, 64) + "pt"
	if picture {
		v = "at-least " + v
	}
	return v
}

// An exact line height is the line of the style that sets it (a body
// grid: line-height = "14pt" on a 12pt Normal); a style based on it that
// sets a bigger size would have its text clipped by it, lines over
// lines. Such a style's line is at least that height instead (InQuire's
// layout and the office files alike; written on the style, a mark
// reading it back as inherited); a smaller or equal size keeps the exact
// line, and so does a line height of the style's own.

// GrownLine is the line height ("at-least 14pt") the paragraph style
// name gets for an exact line a style it is based on sets, when its size
// is bigger than that style's; "" when it keeps what it inherits.
func (s *Sheet) GrownLine(name string) string {
	chain := s.Chain(Paragraph, name)
	if !slices.Contains(chain, "Normal") {
		chain = append(chain, s.Chain(Paragraph, "Normal")...)
	}
	for i, n := range chain {
		p := s.family(Paragraph)[n]
		if p != nil && p.Leading != nil && p.LineHeight == nil {
			return "" // a leading rules over the line height under it (Over)
		}
		if p == nil || p.LineHeight == nil {
			continue
		}
		lh, ok := ParseLineHeight(*p.LineHeight)
		if i == 0 || !ok || lh.Exact <= 0 {
			return ""
		}
		if sizeOf(s.Resolve(Paragraph, name)) > sizeOf(s.Resolve(Paragraph, n))+0.01 {
			return "at-least " + strconv.FormatFloat(math.Round(lh.Exact*100)/100, 'f', -1, 64) + "pt"
		}
		return ""
	}
	return ""
}

// sameLine reports whether two line heights are one, a DOCX's rounding
// to twentieths of a point aside.
func sameLine(a, b string) bool {
	x, ok := ParseLineHeight(a)
	y, ok2 := ParseLineHeight(b)
	near := func(p, q float64) bool { return math.Abs(p-q) < 0.06 }
	return ok && ok2 && (x.Exact > 0) == (y.Exact > 0) && (x.AtLeast > 0) == (y.AtLeast > 0) && x.Pct == y.Pct &&
		near(x.Exact, y.Exact) && near(x.AtLeast, y.AtLeast)
}

// grownBy is the line ("at-least 14pt") a paragraph of the resolved
// style res gets for a direct size d bigger than res's under res's exact
// line (GrownLine), "" when it keeps the style's line.
func grownBy(res, d Props) string {
	if d.Size == nil || res.LineHeight == nil {
		return ""
	}
	lh, ok := ParseLineHeight(*res.LineHeight)
	if !ok || lh.Exact <= 0 || d.Size.Pt() <= sizeOf(res)+0.01 {
		return ""
	}
	return "at-least " + strconv.FormatFloat(math.Round(lh.Exact*100)/100, 'f', -1, 64) + "pt"
}

// GrownBy is Over(res, d) with the line a bigger direct size gets under
// res's exact line (grownBy): what InQuire's layout sets.
func GrownBy(res, d Props) Props {
	g := grownBy(res, d)
	p := Over(res, d)
	if g != "" && d.LineHeight == nil && d.Leading == nil {
		p.LineHeight = &g
	}
	return p
}
