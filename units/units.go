// Package units reads lengths ("2.5cm", "12pt", 11), paper sizes
// ("a4", "13.333in×7.5in") and colours ("#rrggbb") as InQuire's TOML
// layers write them. Lengths are kept in points.
package units

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Length is a length in points, read from a number (points) or a string
// with a unit: pt, cm, mm, in, px (1/96 in).
type Length float64

// UnmarshalTOML reads a TOML number or string.
func (l *Length) UnmarshalTOML(v any) error {
	switch x := v.(type) {
	case int64:
		*l = Length(x)
	case float64:
		*l = Length(x)
	case string:
		pt, err := ParseLength(x)
		if err != nil {
			return err
		}
		*l = Length(pt)
	default:
		return fmt.Errorf("length: want a number or a string, got %T", v)
	}
	return nil
}

// Pt is the length in points.
func (l Length) Pt() float64 { return float64(l) }

var perUnit = map[string]float64{"pt": 1, "cm": 72 / 2.54, "mm": 72 / 25.4, "in": 72, "px": 0.75, "": 1}

// ParseLength reads "2.5cm", "12pt", "1in", "10" (points).
func ParseLength(s string) (float64, error) {
	s = strings.TrimSpace(s)
	i := len(s)
	for i > 0 && (s[i-1] >= 'a' && s[i-1] <= 'z') {
		i--
	}
	num, unit := strings.TrimSpace(s[:i]), s[i:]
	f, err := strconv.ParseFloat(num, 64)
	k, ok := perUnit[unit]
	if err != nil || !ok {
		return 0, fmt.Errorf("not a length: %q (want e.g. 12pt, 2.5cm, 10mm, 1in)", s)
	}
	return f * k, nil
}

// Box is four lengths: top, right, bottom, left.
type Box [4]float64

// ParseBox reads one to four lengths, as CSS margins.
func ParseBox(v any) (Box, error) {
	var parts []string
	switch x := v.(type) {
	case string:
		parts = strings.Fields(x)
	case int64:
		parts = []string{strconv.FormatInt(x, 10)}
	case float64:
		parts = []string{strconv.FormatFloat(x, 'f', -1, 64)}
	}
	var ls []float64
	for _, p := range parts {
		f, err := ParseLength(p)
		if err != nil {
			return Box{}, err
		}
		ls = append(ls, f)
	}
	switch len(ls) {
	case 1:
		return Box{ls[0], ls[0], ls[0], ls[0]}, nil
	case 2:
		return Box{ls[0], ls[1], ls[0], ls[1]}, nil
	case 3:
		return Box{ls[0], ls[1], ls[2], ls[1]}, nil
	case 4:
		return Box{ls[0], ls[1], ls[2], ls[3]}, nil
	}
	return Box{}, fmt.Errorf("margins: want 1 to 4 lengths, got %v", v)
}

// UnmarshalTOML reads one to four lengths (a number is points), as CSS
// does: a frame's padding.
func (b *Box) UnmarshalTOML(v any) error {
	box, err := ParseBox(v)
	if err != nil {
		return err
	}
	*b = box
	return nil
}

// Even is a box of four equal lengths: that length.
func Even(l float64) Box { return Box{l, l, l, l} }

// Uniform reports whether its four lengths are one.
func (b Box) Uniform() bool { return b[0] == b[1] && b[1] == b[2] && b[2] == b[3] }

// Zero reports whether it has no length at all.
func (b Box) Zero() bool { return b == Box{} }

// Horizontal and Vertical are its left and right, its top and bottom
// together.
func (b Box) Horizontal() float64 { return b[1] + b[3] }

// Vertical is its top and bottom together.
func (b Box) Vertical() float64 { return b[0] + b[2] }

// Papers are the named paper sizes, in points (portrait).
var Papers = map[string][2]float64{
	"a4":     {595.28, 841.89},
	"a5":     {419.53, 595.28},
	"a3":     {841.89, 1190.55},
	"letter": {612, 792},
	"legal":  {612, 1008},
	"16:9":   {960, 540},       // 13.333in × 7.5in, PowerPoint's widescreen
	"4:3":    {720, 540},       // 10in × 7.5in
	"16:10":  {720, 450},       // 10in × 6.25in
	"slides": {960, 540},       // the default for slides
	"beamer": {364.19, 273.14}, // 128mm × 96mm
}

// Paper reads a paper name or "W×H" (or "WxH") with units; "" is A4.
func Paper(s string) (w, h float64, err error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		s = "a4"
	}
	landscape := strings.HasSuffix(s, " landscape")
	s = strings.TrimSuffix(s, " landscape")
	if p, ok := Papers[s]; ok {
		w, h = p[0], p[1]
	} else {
		a, b, ok := strings.Cut(strings.ReplaceAll(s, "×", "x"), "x")
		if !ok {
			return 0, 0, fmt.Errorf("unknown paper %q (a4, a5, letter, 16:9, or W×H like 16cm×9cm)", s)
		}
		if w, err = ParseLength(a); err == nil {
			h, err = ParseLength(b)
		}
		if err != nil {
			return 0, 0, err
		}
	}
	if landscape && w < h {
		w, h = h, w
	}
	return w, h, nil
}

// Color reads "#rrggbb" or "#rgb", or a CMYK colour (CMYK) as the RGB
// that stands for it on a screen; ok false for anything else.
func Color(s string) (r, g, b uint8, ok bool) {
	if c, m, y, k, isCMYK := CMYK(s); isCMYK {
		r, g, b = CMYKToRGB(c, m, y, k)
		return r, g, b, true
	}
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return uint8(v >> 16), uint8(v >> 8), uint8(v), true
}

// CMYK reads a device CMYK colour: "cmyk(c, m, y, k)" or CSS's
// "device-cmyk(c m y k)", each ink a percentage ("40%") or a number: a
// share from 0 to 1, or, when any bare number is over 1, a percentage
// too (cmyk(0, 60, 100, 0) is cmyk(0%, 60%, 100%, 0%)); c, m, y, k from
// 0 to 1. ok false for anything else.
func CMYK(s string) (c, m, y, k float64, ok bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	var args string
	switch {
	case strings.HasPrefix(s, "cmyk(") && strings.HasSuffix(s, ")"):
		args = s[len("cmyk(") : len(s)-1]
	case strings.HasPrefix(s, "device-cmyk(") && strings.HasSuffix(s, ")"):
		args = s[len("device-cmyk(") : len(s)-1]
	default:
		return 0, 0, 0, 0, false
	}
	f := strings.FieldsFunc(args, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
	if len(f) != 4 {
		return 0, 0, 0, 0, false
	}
	var v [4]float64
	pct, bareOver1 := [4]bool{}, false
	for i, x := range f {
		if strings.HasSuffix(x, "%") {
			pct[i], x = true, strings.TrimSuffix(x, "%")
		}
		n, err := strconv.ParseFloat(x, 64)
		if err != nil || n < 0 {
			return 0, 0, 0, 0, false
		}
		v[i] = n
		bareOver1 = bareOver1 || !pct[i] && n > 1
	}
	for i := range v {
		if pct[i] || bareOver1 {
			v[i] /= 100
		}
		if v[i] > 1 {
			return 0, 0, 0, 0, false
		}
	}
	return v[0], v[1], v[2], v[3], true
}

// CMYKString writes a CMYK colour (inks 0–1) as InQuire's files do:
// "cmyk(0%, 60%, 100%, 0%)".
func CMYKString(c, m, y, k float64) string {
	p := func(v float64) string { return strconv.FormatFloat(math.Round(v*10000)/100, 'f', -1, 64) + "%" }
	return "cmyk(" + p(c) + ", " + p(m) + ", " + p(y) + ", " + p(k) + ")"
}

// CMYKToRGB is the RGB that stands for a CMYK colour on a screen (the
// naive conversion, no profile: a press's colour is the CMYK itself).
func CMYKToRGB(c, m, y, k float64) (r, g, b uint8) {
	ch := func(x float64) uint8 { return uint8(math.Round(255 * (1 - x) * (1 - k))) }
	return ch(c), ch(m), ch(y)
}

// Fields are s's words split at spaces, a parenthesised group one word
// however many spaces it holds ("1pt solid cmyk(0, 0, 0, 1)": three).
func Fields(s string) []string {
	var out []string
	depth, start := 0, -1
	for i, r := range s {
		switch {
		case r == '(':
			depth++
		case r == ')' && depth > 0:
			depth--
		case (r == ' ' || r == '\t' || r == '\n') && depth == 0:
			if start >= 0 {
				out = append(out, s[start:i])
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		out = append(out, s[start:])
	}
	return out
}

// Hex is a colour as "#rrggbb" (a CMYK colour's RGB stand-in), s itself
// when it is no colour Color reads.
func Hex(s string) string {
	r, g, b, ok := Color(s)
	if !ok {
		return s
	}
	return fmt.Sprintf("#%02x%02x%02x", r, g, b)
}

// Readable writes a length in points the way a person would: in the
// unit (pt, cm, mm or in) that says it with the fewest digits, close
// enough for what an office file keeps (a twentieth of a point): 1cm
// read back from a Word file as 28.35pt is "1cm" again, 6pt stays
// "6pt".
func Readable(pt float64) string {
	const tol = 0.03
	type cand struct {
		unit   string
		per    float64
		places int
	}
	best, bestDigits := "", 0
	for _, c := range []cand{{"pt", 1, 2}, {"cm", perUnit["cm"], 2}, {"mm", perUnit["mm"], 1}, {"in", perUnit["in"], 2}} {
		for d := 0; d <= c.places; d++ {
			p := math.Pow(10, float64(d))
			v := math.Round(pt/c.per*p) / p
			if math.Abs(v*c.per-pt) >= tol && (c.unit != "pt" || d != c.places) {
				continue
			}
			s := strconv.FormatFloat(v, 'f', -1, 64)
			digits := len(strings.TrimLeft(strings.NewReplacer(".", "", "-", "").Replace(s), "0"))
			if best == "" || digits < bestDigits || digits == bestDigits && len(s+c.unit) < len(best) {
				best, bestDigits = s+c.unit, digits
			}
			break
		}
	}
	return best
}

// Col is a table column's width as a document asks it (columns=): Pt
// points, Pct a share of the text's width (0–1), Share a weight of what
// is left after those; all 0: as its text needs (auto).
type Col struct {
	Pt, Pct, Share float64
}

// Columns reads a table's columns= ("3cm 2cm", "30% 70%", "2* 1*",
// "auto 4cm"): a length (a bare number is points), a percentage, a
// weight (N*, * one), or auto.
func Columns(spec string) []Col {
	var out []Col
	for _, f := range strings.Fields(spec) {
		var c Col
		switch {
		case strings.HasSuffix(f, "%"):
			if n, err := strconv.ParseFloat(strings.TrimSuffix(f, "%"), 64); err == nil && n > 0 {
				c.Pct = n / 100
			}
		case strings.HasSuffix(f, "*"):
			c.Share = 1
			if n, err := strconv.ParseFloat(strings.TrimSuffix(f, "*"), 64); err == nil && n > 0 {
				c.Share = n
			}
		default:
			if l, err := ParseLength(f); err == nil && l > 0 {
				c.Pt = l
			}
		}
		out = append(out, c)
	}
	return out
}

// ColumnsIn are n columns' widths in points in a text avail wide, as
// cols ask them; a column with no width asked (auto, or past the list)
// shares what is left evenly with the weighted ones (each a weight of
// 1); asked wider than avail, all are set narrower in proportion.
func ColumnsIn(cols []Col, n int, avail float64) []float64 {
	ws := make([]float64, n)
	fixed, weights := 0.0, 0.0
	for i := range ws {
		var c Col
		if i < len(cols) {
			c = cols[i]
		}
		switch {
		case c.Pt > 0:
			ws[i] = c.Pt
		case c.Pct > 0:
			ws[i] = c.Pct * avail
		case c.Share > 0:
			weights += c.Share
		default:
			weights++
		}
		fixed += ws[i]
	}
	if fixed > avail {
		for i := range ws {
			ws[i] *= avail / fixed
		}
		fixed = avail
	}
	for i := range ws {
		if ws[i] > 0 {
			continue
		}
		w := 1.0
		if i < len(cols) && cols[i].Share > 0 {
			w = cols[i].Share
		}
		ws[i] = (avail - fixed) * w / weights
	}
	return ws
}
