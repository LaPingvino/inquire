package pdfread

import (
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/bidi"
	"golang.org/x/text/unicode/norm"
)

// Right-to-left scripts (Hebrew, Arabic, Persian): their PDFs print the
// text in the order it is seen, right to left, and lay it out from the
// right margin. A page mostly in such letters is mirrored, so it reads as
// a left-to-right one: its runs from the other edge, their text in the
// order it is written.

// rtlPage reports whether most of the letters on a page are written right
// to left.
func rtlPage(ls []Line) bool {
	rtl, ltr := 0, 0
	for _, l := range ls {
		for _, r := range l.Text() {
			switch class(r) {
			case bidi.R, bidi.AL:
				rtl++
			case bidi.L:
				ltr++
			}
		}
	}
	return rtl > ltr
}

func class(r rune) bidi.Class {
	p, _ := bidi.LookupRune(r)
	return p.Class()
}

// mirror lays a right-to-left page's lines out from the right edge of a
// page width inches wide; seen holds whether the runs' text is as seen
// (a text layer) or as written, word by word (OCR).
func mirror(ls []Line, width float64, seen bool) {
	for i := range ls {
		runs := ls[i].Runs
		for j := range runs {
			r := &runs[j]
			r.X, r.End = width-r.End, width-r.X
			if !seen {
				r.Text = asSeen(r.Text)
			}
			r.Text = tidy(asWritten(r.Text))
		}
		sort.SliceStable(runs, func(a, b int) bool { return runs[a].X < runs[b].X })
	}
}

// asSeen is OCR's words, each as written, in the order they are seen.
func asSeen(text string) string {
	words := strings.Split(text, " ")
	for i, w := range words {
		if strings.IndexFunc(w, func(r rune) bool { c := class(r); return c == bidi.R || c == bidi.AL }) >= 0 {
			words[i] = mirrored(reversed(w))
		}
	}
	return strings.Join(words, " ")
}

// asWritten is right-to-left text as written, from the order it is seen:
// turned around, but with its stretches of left-to-right text (numbers,
// Latin) kept the way round they are, and brackets turned.
func asWritten(seen string) string {
	rs := []rune(reversed(stripMarks(seen)))
	for i := 0; i < len(rs); {
		if !ltr(rs[i]) && (class(rs[i]) != bidi.NSM || !markedLetter(rs, i)) {
			i++
			continue
		}
		j := i + 1
		for j < len(rs) && (ltr(rs[j]) || (inside(rs[j]) && j+1 < len(rs) && ltr(rs[j+1])) || between(rs[j]) && nextLetter(rs, j)) {
			j++
		}
		for a, b := i, j-1; a < b; a, b = a+1, b-1 {
			rs[a], rs[b] = rs[b], rs[a]
		}
		i = j
	}
	return mirrored(string(rs))
}

// ltr: a left-to-right letter or a number.
func ltr(r rune) bool {
	switch class(r) {
	case bidi.L, bidi.EN, bidi.AN:
		return true
	}
	return false
}

// inside: what may stand inside a left-to-right stretch: 3.5, 12:30, A-B.
func inside(r rune) bool {
	switch class(r) {
	case bidi.CS, bidi.ES, bidi.ET:
		return true
	}
	return false
}

// between: what may stand between two pieces of one: spaces, signs, a
// letter's marks (Devanagari's vowel signs) when a letter follows in the
// stretch: "Windows 10", "你好 · नमस्ते".
func between(r rune) bool {
	switch class(r) {
	case bidi.WS, bidi.ON, bidi.NSM:
		return true
	}
	return inside(r)
}

// nextLetter: the first of rs from k that is not between is a left-to-
// right letter (not a number: "456 وكلمة").
func nextLetter(rs []rune, k int) bool {
	for k < len(rs) && between(rs[k]) {
		k++
	}
	return k < len(rs) && class(rs[k]) == bidi.L
}

// markedLetter: the marks of rs from k are a left-to-right letter's,
// seen before it (a Devanagari vowel sign), not a right-to-left letter's
// before a space.
func markedLetter(rs []rune, k int) bool {
	for k < len(rs) && class(rs[k]) == bidi.NSM {
		k++
	}
	return k < len(rs) && class(rs[k]) == bidi.L
}

// The spaces a right-to-left text layer's gaps suggest around its signs:
// "הומה , שילוב" is "הומה, שילוב", "( הפסקה )" is "(הפסקה)", "ג ' ורג" is
// "ג'ורג".
var (
	spaceBefore = regexp.MustCompile(` +([,.;:?!)\]]+)`)
	spaceAfter  = regexp.MustCompile(`([(\[]) +`)
	geresh      = regexp.MustCompile(`(\p{Hebrew}) ?(['"׳״]) ?(\p{Hebrew})`)
)

func tidy(s string) string {
	s = spaceBefore.ReplaceAllString(s, "$1")
	s = spaceAfter.ReplaceAllString(s, "$1")
	return geresh.ReplaceAllString(s, "$1$2$3")
}

func reversed(s string) string {
	rs := []rune(s)
	for a, b := 0, len(rs)-1; a < b; a, b = a+1, b-1 {
		rs[a], rs[b] = rs[b], rs[a]
	}
	return string(rs)
}

// mirrored turns brackets the other way: ( for ).
func mirrored(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '(':
			return ')'
		case ')':
			return '('
		case '[':
			return ']'
		case ']':
			return '['
		case '{':
			return '}'
		case '}':
			return '{'
		case '<':
			return '>'
		case '>':
			return '<'
		case '«':
			return '»'
		case '»':
			return '«'
		}
		return r
	}, s)
}

// stripMarks takes out the invisible marks that set text's direction.
func stripMarks(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '‎' || r == '‏' || (r >= '‪' && r <= '‮') || (r >= '⁦' && r <= '⁩') {
			return -1
		}
		return r
	}, s)
}

// readLine puts a tagged page's line in the order it is written: a line
// mostly in right-to-left letters, printed in the order it is seen,
// mirrored (its runs from the other edge, their text as written); in a
// left-to-right line, each stretch of right-to-left letters turned
// around. Its spans become one a run, the run's text.
// A line in a right-to-left language (rtl: its element's) with right-to-
// left letters in it is right to left whatever else it holds.
func readLine(l *Line, width float64, rtl bool) {
	if rtlPage([]Line{*l}) || rtl && strings.ContainsFunc(l.Text(), isRTL) || rtlEnds(l.Text()) {
		mirror([]Line{*l}, width, true)
	} else {
		for i := range l.Runs {
			l.Runs[i].Text = ltrWithRTL(l.Runs[i].Text)
		}
	}
	for i := range l.Runs {
		r := &l.Runs[i]
		// (a ZWNJ keeps a word's letters apart, it does not end it)
		r.Text = strings.NewReplacer(" \u200c", "\u200c", "\u200c ", "\u200c").Replace(unpresent(r.Text))
		if len(r.Spans) > 0 && JoinSpans(r.Spans) != r.Text {
			sp := r.Spans[0]
			sp.Text, sp.X, sp.End = r.Text, r.X, r.End
			r.Spans = []Span{sp}
		}
	}
}

// JoinSpans is spans' text together, its spaces tidied as a run's.
func JoinSpans(sps []Span) string {
	var b strings.Builder
	for _, sp := range sps {
		b.WriteString(sp.Text)
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// rtlStretch is a stretch of right-to-left letters (and the spaces and
// signs between them, the marks of its last letter seen before it) in a
// left-to-right line.
var rtlStretch = regexp.MustCompile(strings.NewReplacer("R", `\p{Hebrew}\p{Arabic}\p{Syriac}\p{Thaana}\p{Nko}`).
	Replace(`\p{Mn}*[R](?:[R\p{Mn} ,.'"׳״]*[R\p{Mn}])?`))

// ltrWithRTL is a left-to-right line's text with its right-to-left
// stretches, printed as seen, as written.
func ltrWithRTL(text string) string {
	return rtlStretch.ReplaceAllStringFunc(text, func(s string) string { return tidy(asWritten(s)) })
}

// rtlEnds: the strong letters at both ends of a line, as seen, are right
// to left (a paragraph's first letter is where it starts, and so is its
// last line's last): a right-to-left line with left-to-right words in it.
func rtlEnds(seen string) bool {
	first := strings.IndexFunc(seen, strong)
	last := strings.LastIndexFunc(seen, strong)
	if first < 0 {
		return false
	}
	a, _ := utf8.DecodeRuneInString(seen[first:])
	b, _ := utf8.DecodeRuneInString(seen[last:])
	return isRTL(a) && isRTL(b)
}

func strong(r rune) bool { c := class(r); return c == bidi.L || c == bidi.R || c == bidi.AL }

func isRTL(r rune) bool { c := class(r); return c == bidi.R || c == bidi.AL }

// langOf is the language e's text is in: its own, an ancestor's, else
// the document's (lang).
func langOf(e *Elem, lang string) string {
	for ; e != nil; e = e.Parent {
		if e.Lang != "" {
			return e.Lang
		}
	}
	return lang
}

// rtlLang: a language written right to left (by its BCP 47 tag's
// language or script).
func rtlLang(tag string) bool {
	t := strings.ToLower(tag)
	if strings.Contains(t, "-arab") || strings.Contains(t, "-hebr") || strings.Contains(t, "-syrc") || strings.Contains(t, "-thaa") {
		return true
	}
	base, _, _ := strings.Cut(t, "-")
	switch base {
	case "ar", "he", "iw", "fa", "ur", "ps", "sd", "ug", "yi", "dv", "syr", "ckb", "ku":
		return base != "ku" || strings.Contains(t, "-arab")
	}
	return false
}

// unpresent is text with its presentation forms (Arabic letters in
// their joined shapes, Hebrew letters with their points, as some PDFs
// print them) as the letters they are written as.
func unpresent(text string) string {
	if !strings.ContainsFunc(text, isPresentation) {
		return text
	}
	var b strings.Builder
	for _, r := range text {
		if isPresentation(r) {
			b.WriteString(norm.NFKC.String(string(r)))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func isPresentation(r rune) bool {
	return r >= 0xFB1D && r <= 0xFDFF || r >= 0xFE70 && r <= 0xFEFF
}
