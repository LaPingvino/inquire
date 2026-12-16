package typeset

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LaPingvino/inquire/hyphen"
)

// Hyphenation (Look.Hyphenate): a word that does not fit at a line's end
// is broken at the last place its language's patterns allow whose first
// part, with its hyphen, still fits, or after a hyphen of its own. Only
// the letters the patterns know are hyphenated (a transliteration's á, a
// word of another script, stays whole); a word in pieces that are not
// plain text (a picture, a note's number, right-to-left text) is not.

// hyphenator is a language's patterns, nil when it has none (said once
// a language: no_hyphenation).
func (p *pdfWriter) hyphenator(lang string) *hyphen.Hyphenator {
	h := hyphen.For(lang)
	if h == nil {
		what := "the document has no language"
		if lang != "" {
			what = "InQuire has no hyphenation patterns for " + lang
		}
		p.doc.warn("no_hyphenation", "hyphenation = true, but "+what+" ("+strings.Join(hyphen.Languages(), ", ")+
			" have patterns): its words are not hyphenated")
	}
	return h
}

// wordBreak is a place a word may break: the characters before it, and
// whether a hyphen is drawn there (not after a hyphen of its own).
type wordBreak struct {
	at     int
	hyphen bool
}

// wordBreaks are the places a word's text may break, in order.
func wordBreaks(h *hyphen.Hyphenator, text []rune) []wordBreak {
	var out []wordBreak
	for i := 0; i < len(text); {
		if !unicode.IsLetter(text[i]) {
			if (text[i] == '-' || text[i] == '‐') && i > 0 && i < len(text)-1 {
				out = append(out, wordBreak{i + 1, false})
			}
			i++
			continue
		}
		j := i
		for j < len(text) && (unicode.IsLetter(text[j]) || unicode.Is(unicode.Mn, text[j])) {
			j++
		}
		for _, k := range h.Points(string(text[i:j])) {
			out = append(out, wordBreak{i + k, true})
		}
		i = j
	}
	return out
}

// hyphenated is a word's pieces broken at the last place it may break
// whose first part (head, with its hyphen) is no wider than room, and
// the rest (tail); ok false when there is none.
func (p *pdfWriter) hyphenated(word []piece, room float64) (head, tail []piece, ok bool) {
	if len(word) == 0 || word[0].st.hyph == nil {
		return nil, nil, false
	}
	h := word[0].st.hyph
	var text []rune
	for _, pc := range word {
		if pc.pic != nil || pc.box != nil || pc.anchored != nil || pc.tab || pc.brk || pc.rtl || pc.glyphs || pc.note != nil ||
			pc.pad || pc.figure != "" || pc.st.hyph != h {
			return nil, nil, false
		}
		text = append(text, []rune(pc.text)...)
	}
	bs := wordBreaks(h, text)
	for k := len(bs) - 1; k >= 0; k-- {
		head, tail := p.splitWord(word, bs[k])
		if lineWidth(head) <= room {
			return head, tail, true
		}
	}
	return nil, nil, false
}

// splitWord cuts a word's pieces at a break, a hyphen drawn at the end
// of the first part when the break asks for one.
func (p *pdfWriter) splitWord(word []piece, b wordBreak) (head, tail []piece) {
	at := b.at
	for k, pc := range word {
		n := utf8.RuneCountInString(pc.text)
		if at >= n {
			at -= n
			head = append(head, pc)
			continue
		}
		if at > 0 {
			h, t := pc.cut(0, at), pc.cut(at, n)
			t.off = pc.off + at
			h.w, t.w = p.width(h), p.width(t)
			head = append(head, h)
			tail = append(tail, t)
		} else {
			tail = append(tail, pc)
		}
		tail = append(tail, word[k+1:]...)
		break
	}
	if b.hyphen && len(head) > 0 {
		last := head[len(head)-1]
		last.text += "-"
		last.marks = nil // (its marks' places not known: the hyphen has none)
		last.w, last.hyphen = p.width(last), true
		head = append(head[:len(head)-1:len(head)-1], last)
	}
	return head, tail
}

// hyphenless is a piece's text as it reads: a hyphen hyphenation drew
// left off.
func hyphenless(pc piece) string {
	if pc.actual != "" {
		return pc.actual // (a hyphen drawn after it is not in it)
	}
	if pc.hyphen {
		return strings.TrimSuffix(pc.text, "-")
	}
	return pc.text
}
