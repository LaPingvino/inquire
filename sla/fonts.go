package sla

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/LaPingvino/inquire/units"
)

// Scribus names a font by its face: the family and the style, "Liberation
// Serif Bold Italic"; bold and italic are faces, not properties.

// styleWords are the words a face name ends in that say its style, not
// its family.
var styleWords = map[string]bool{
	"regular": true, "roman": true, "book": true, "normal": true, "medium": true,
	"bold": true, "italic": true, "oblique": true, "light": true, "thin": true,
	"semibold": true, "demibold": true, "extrabold": true, "black": true, "heavy": true,
	"condensed": true, "extralight": true, "ultralight": true, "semilight": true,
	"demi": true, "semi": true, "extra": true, "ultra": true,
}

// face splits a Scribus face name into its family and whether it is bold
// and italic.
func face(name string) (family string, bold, italic bool) {
	words := strings.Fields(name)
	n := len(words)
	for n > 1 && styleWords[strings.ToLower(words[n-1])] {
		switch w := strings.ToLower(words[n-1]); w {
		case "bold", "semibold", "demibold", "extrabold", "black", "heavy":
			bold = true
		case "italic", "oblique":
			italic = true
		}
		n--
	}
	return strings.Join(words[:n], " "), bold, italic
}

// faceName is the Scribus face of a family, bold and italic or not.
func faceName(family string, bold, italic bool) string {
	switch {
	case bold && italic:
		return family + " Bold Italic"
	case bold:
		return family + " Bold"
	case italic:
		return family + " Italic"
	}
	return family + " Regular"
}

// color is a colour of the document's list: RGB, or CMYK as Scribus
// keeps it (0–100 each).
type color struct {
	cmyk       bool
	r, g, b    float64 // 0–255
	c, m, y, k float64 // 0–100
}

// hex is the colour as #rrggbb (a CMYK colour by the naive conversion;
// the CMYK values themselves stay in the source a passthrough keeps).
func (c color) hex() string {
	r, g, b := c.r, c.g, c.b
	if c.cmyk {
		r = 255 * (1 - c.c/100) * (1 - c.k/100)
		g = 255 * (1 - c.m/100) * (1 - c.k/100)
		b = 255 * (1 - c.y/100) * (1 - c.k/100)
	}
	clamp := func(v float64) int { return int(math.Max(0, math.Min(255, math.Round(v)))) }
	return fmt.Sprintf("#%02x%02x%02x", clamp(r), clamp(g), clamp(b))
}

// shaded is the colour at a shade (100: itself; 0: white), as Scribus
// tints a named colour.
func shaded(hex string, shade float64) string {
	if shade >= 100 || shade < 0 {
		return hex
	}
	r, g, b, ok := units.Color(hex)
	if !ok {
		return hex
	}
	t := func(v uint8) int { return int(math.Round(255 - (255-float64(v))*shade/100)) }
	return fmt.Sprintf("#%02x%02x%02x", t(r), t(g), t(b))
}

// parseColor reads a COLOR element's values ("SPACE" RGB or CMYK, or
// the older RGB="#…" and CMYK="#…" forms).
func parseColor(get func(string) string) (color, bool) {
	f := func(k string) float64 { v, _ := strconv.ParseFloat(get(k), 64); return v }
	switch get("SPACE") {
	case "RGB":
		return color{r: f("R"), g: f("G"), b: f("B")}, true
	case "CMYK":
		return color{cmyk: true, c: f("C"), m: f("M"), y: f("Y"), k: f("K")}, true
	case "Lab":
		return color{r: 255 * f("L") / 100, g: 255 * f("L") / 100, b: 255 * f("L") / 100}, true
	}
	if h := get("RGB"); h != "" {
		if r, g, b, ok := units.Color(h); ok {
			return color{r: float64(r), g: float64(g), b: float64(b)}, true
		}
	}
	if h := strings.TrimPrefix(get("CMYK"), "#"); len(h) == 8 {
		v, err := strconv.ParseUint(h, 16, 32)
		if err == nil {
			p := func(x uint64) float64 { return float64(x&0xff) / 2.55 }
			return color{cmyk: true, c: p(v >> 24), m: p(v >> 16), y: p(v >> 8), k: p(v)}, true
		}
	}
	return color{}, false
}

// scriptFonts are the families text in a script is set in: Scribus
// takes no other font for what the run's font has no glyphs for, so
// InQuire names one (the Noto family for the script).
var scriptFonts = []struct {
	table  *unicode.RangeTable
	family string
}{
	{unicode.Arabic, "Noto Sans Arabic"}, {unicode.Hebrew, "Noto Sans Hebrew"},
	{unicode.Devanagari, "Noto Sans Devanagari"}, {unicode.Bengali, "Noto Sans Bengali"},
	{unicode.Tamil, "Noto Sans Tamil"}, {unicode.Thai, "Noto Sans Thai"}, {unicode.Ethiopic, "Noto Sans Ethiopic"},
	{unicode.Armenian, "Noto Sans Armenian"}, {unicode.Georgian, "Noto Sans Georgian"},
	{unicode.Han, "Noto Sans CJK SC"}, {unicode.Hiragana, "Noto Sans CJK JP"}, {unicode.Katakana, "Noto Sans CJK JP"},
	{unicode.Hangul, "Noto Sans CJK KR"},
}

func scriptFont(r rune) (string, bool) {
	if unicode.In(r, unicode.Common, unicode.Inherited) {
		return "", false // neutral: goes with the text around it
	}
	if r < 0x0370 {
		return "", true
	}
	for _, s := range scriptFonts {
		if unicode.Is(s.table, r) {
			return s.family, true
		}
	}
	return "", true
}

type segment struct{ text, family string }

// scriptSegments cuts text where its script's font changes ("" the
// run's own font).
func scriptSegments(text string) []segment {
	var out []segment
	cur, start := "", 0
	for i, r := range text {
		f, decided := scriptFont(r)
		if !decided || f == cur {
			continue
		}
		if i > start {
			out = append(out, segment{text[start:i], cur})
		}
		cur, start = f, i
	}
	return append(out, segment{text[start:], cur})
}
