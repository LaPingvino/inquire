// Package scripts names the fonts text in each script is set in.
package scripts

import "unicode"

// fonts are the families text in a script is set in, for tools that
// take no other font for what a run's font has no glyphs for (Scribus)
// or need to be told which to fall back on (SILE): the Noto family for
// the script.
var fonts = []struct {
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

// Family is the family a character's script is set in ("" for Latin
// and other scripts the usual fonts have), and whether it has a script
// of its own (false: neutral, it goes with the text around it).
func Family(r rune) (string, bool) {
	if unicode.In(r, unicode.Common, unicode.Inherited) {
		return "", false // neutral: goes with the text around it
	}
	if r < 0x0370 {
		return "", true
	}
	for _, s := range fonts {
		if unicode.Is(s.table, r) {
			return s.family, true
		}
	}
	return "", true
}

// Segment is a stretch of text in one script's family.
type Segment struct{ Text, Family string }

// Segments cuts text where its script's family changes ("" the run's
// own font).
func Segments(text string) []Segment {
	var out []Segment
	cur, start := "", 0
	for i, r := range text {
		f, decided := Family(r)
		if !decided || f == cur {
			continue
		}
		if i > start {
			out = append(out, Segment{text[start:i], cur})
		}
		cur, start = f, i
	}
	return append(out, Segment{text[start:], cur})
}

// Families are the families text needs beside the usual fonts, in the
// order the table has them.
func Families(text string) []string {
	need := map[string]bool{}
	for _, r := range text {
		if f, _ := Family(r); f != "" {
			need[f] = true
		}
	}
	var out []string
	for _, s := range fonts {
		if need[s.family] {
			need[s.family] = false
			out = append(out, s.family)
		}
	}
	return out
}
