// Package direction tells which way a line of text reads: right to left
// or left to right, by a direction mark at its start or its first strong
// letter, as editors and the PDF writers read it.
package direction

import (
	"strings"

	"golang.org/x/text/unicode/bidi"
)

// A line's direction can be set with a mark at its start, which other
// apps read the same way: right to left (RLM) or left to right (LRM).
const (
	LRM = '‎'
	RLM = '‏'
)

// Own is the direction a line has of its own: by its first
// direction mark, or else its first strong letter (Hebrew, Arabic… read
// right to left, Latin, Cyrillic… left to right). ok is false for a line
// with neither ("…", "2.", a bare number): that one takes its language's
// direction (a screenplay's, in Lexington), the last resort only.
func Own(line string) (rtl, ok bool) {
	for _, r := range line {
		switch r {
		case RLM:
			return true, true
		case LRM:
			return false, true
		}
		p, _ := bidi.LookupRune(r)
		switch p.Class() {
		case bidi.R, bidi.AL:
			return true, true
		case bidi.L:
			return false, true
		}
	}
	return false, false
}

// LineRTL tells whether a line reads right to left: by its own direction,
// or, having none, by its language's (rtl).
func LineRTL(line string, rtl bool) bool {
	if r, ok := Own(line); ok {
		return r
	}
	return rtl
}

// IsControl tells whether a character is a direction control (a mark, an
// embedding, an isolate): it sets the order and prints as nothing
// (Courier Badi gives each a blank cell).
func IsControl(r rune) bool {
	return r == LRM || r == RLM || r == 0x061C || r >= 0x202A && r <= 0x202E || r >= 0x2066 && r <= 0x2069
}

// LangRTL tells whether a language (a BCP 47 tag) is written right to
// left: by its script subtag when it has one (az-Arab, dv-Thaa), else
// by its primary subtag. A language this does not know reads left to
// right.
func LangRTL(lang string) bool {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(lang)), "-")
	for _, p := range parts[1:] {
		switch p {
		case "arab", "hebr", "thaa", "nkoo", "syrc", "mand", "samr":
			return true
		case "latn", "cyrl", "grek", "armn", "geor", "deva", "beng", "taml", "thai", "laoo", "khmr", "mymr", "ethi", "hani", "hans", "hant", "jpan", "kore", "hang", "mong", "tibt", "sinh", "mlym", "knda", "telu", "gujr", "guru", "orya":
			return false
		}
	}
	switch parts[0] {
	case "ar", "fa", "ur", "he", "ps", "ckb", "sd", "ug", "yi", "dv",
		"bal", "brh", "kas", "snd", "pus", "tuk", "raj", "nqo", "syr":
		return true
	}
	return false
}
