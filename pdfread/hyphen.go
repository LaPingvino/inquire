package pdfread

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// How a line goes on from the one before it (lineJoin).
const (
	joinSpace  = iota // after a space: a new word
	joinBroken        // a word broken at the line's end: its hyphen dropped
	joinHyphen        // a hyphenated word broken at its hyphen: kept, no space
)

// words counts the words of lines' text, in lower case, without the
// punctuation around them: what a document spells, to tell a word
// broken at a line's end from a hyphenated one (lineJoin).
func words(texts ...string) map[string]int {
	m := map[string]int{}
	for _, t := range texts {
		for _, w := range strings.Fields(t) {
			if w = bareWord(w); w != "" && !strings.HasSuffix(w, "-") {
				m[strings.ToLower(w)]++
			}
		}
	}
	return m
}

// bareWord is w without the punctuation around it (a hyphen at its end
// kept: a word broken there).
func bareWord(w string) string {
	w = strings.TrimLeftFunc(w, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	hy := strings.HasSuffix(w, "-")
	w = strings.TrimRightFunc(w, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if hy && w != "" {
		w += "-"
	}
	return w
}

// lineJoin is how the line next goes on from text, the line before it,
// when that ends with a hyphen after a letter and next starts with a
// letter: a hyphenated word broken at its hyphen (joinHyphen) when the
// word after it starts in upper case ("Anglo-" "Saxon"), or the
// document spells the word with the hyphen more often than without;
// a word broken at the line's end (joinBroken, the hyphen a word
// processor's) when it spells it joined. A number, an address, a single
// letter before the hyphen, or a capital after a hyphen in the word after
// it, keep it too. Spelt neither way, a part
// before the hyphen in upper case that is a word of its own in the
// document is a hyphenated name ("Dutch-" "speaking", "NATO-" "led");
// else the word was broken ("ex-" "ample", "hyph-" "enation").
// words are the document's (words); nil reads every such word as broken.
func lineJoin(text, next string, words map[string]int) int {
	text = strings.TrimRight(text, " ")
	if !strings.HasSuffix(text, "-") || len(text) < 2 {
		return joinSpace
	}
	before, _ := utf8.DecodeLastRuneInString(text[:len(text)-1])
	if !unicode.IsLetter(before) && !unicode.IsDigit(before) {
		return joinSpace
	}
	f := strings.Fields(text)
	raw := f[len(f)-1]
	a := strings.TrimSuffix(bareWord(raw), "-")
	nf := strings.Fields(next)
	if len(nf) == 0 || a == "" {
		return joinSpace
	}
	b := bareWord(nf[0])
	if lead, _ := utf8.DecodeRuneInString(nf[0]); !unicode.IsLetter(lead) {
		return joinSpace
	}
	first, _ := utf8.DecodeRuneInString(b)
	// a number's ("20-" "year"), an address's ("…/some-" "page"), a
	// letter's ("x-" "axis"), a name's ("Jean-" "de-La-Fontaine"): a word
	// processor breaks these at their own hyphens only
	if unicode.IsUpper(first) || unicode.IsDigit(before) || strings.ContainsAny(raw, "/@") ||
		utf8.RuneCountInString(a) == 1 || capitalAfterHyphen(b) {
		return joinHyphen
	}
	joined, hyph := strings.ToLower(a+b), strings.ToLower(a+"-"+b)
	r := joinBroken
	switch {
	case words[hyph] > words[joined]:
		r = joinHyphen
	case words[joined] > 0:
	default:
		head, _ := utf8.DecodeRuneInString(a)
		if unicode.IsUpper(head) && words[strings.ToLower(a)] > 0 {
			r = joinHyphen
		}
	}
	return r
}

// capitalAfterHyphen: w has a hyphen with a capital after it
// ("de-La-Fontaine").
func capitalAfterHyphen(w string) bool {
	for i := strings.Index(w, "-"); i >= 0; {
		r, _ := utf8.DecodeRuneInString(w[i+1:])
		if unicode.IsUpper(r) {
			return true
		}
		j := strings.Index(w[i+1:], "-")
		if j < 0 {
			break
		}
		i += 1 + j
	}
	return false
}
