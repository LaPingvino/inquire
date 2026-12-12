// SPDX-License-Identifier: MIT

package syntax

import (
	"regexp"
	"strings"
	"unicode"
)

// Literal brackets in text, for the Djot and Markdown writers: a bracket
// is escaped only where a reader would take it for markup, so that
// "**[Decided — 2026-12-10]:**" goes through a round trip as it is
// (handover 102). A writer escapes a text's other characters, marks its
// brackets (MarkBrackets), and once the whole document is written,
// ResolveBrackets writes each pair as it is or escaped, by what is
// around it there.
//
// A pair is left as it is only when it is a pair within one text (a
// bracket without its partner in the same text is escaped: what lies
// between two texts, emphasis or a link, could pair it otherwise), and
// none of these holds:
//
//   - a "(", "[" or "{" follows it: a link, a reference link, a span;
//   - it opens with "^" (a note) or holds "@" (a citation), or an
//     unescaped "^" stands before it (^[…], pandoc's inline note: a
//     superscript's text);
//   - it is a nested pair's outer one at its edges ("[[x]]", a wiki link
//     to some readers);
//   - it starts a line (after the marks of a list item, a quote, a
//     heading) and ":" follows it (a reference or note definition), or
//     it is "[ ]", "[x]" or "[X]" (a task list's box);
//   - its text is a label the document defines ("[label]: url" at a
//     line's start): a shortcut reference link in Markdown;
//   - it holds the other brackets a writer keeps as they are (a
//     citation's).
//
// The marks are noncharacters, Unicode's own for a program's internal
// use; one in the text itself is quoted (litQuote before it).
const (
	litOpen  = '﷐'
	litClose = '﷑'
	litQuote = '﷒'
)

// MarkBrackets marks the brackets of s, a text escaped but for them:
// each pair (balanced, nested) for ResolveBrackets to decide, the
// others escaped (\[, \]).
func MarkBrackets(s string) string {
	if !strings.ContainsAny(s, "[]\uFDD0\uFDD1\uFDD2") {
		return s
	}
	r := []rune(s)
	paired := pairedBrackets(r)
	var b strings.Builder
	for i, c := range r {
		switch {
		case c == litOpen || c == litClose || c == litQuote:
			b.WriteRune(litQuote)
			b.WriteRune(c)
		case c != '[' && c != ']' || escaped(r, i): // (one escaped by the writer already)
			b.WriteRune(c)
		case paired[i]:
			b.WriteRune(map[rune]rune{'[': litOpen, ']': litClose}[c])
		default:
			b.WriteByte('\\')
			b.WriteRune(c)
		}
	}
	return b.String()
}

// pairedBrackets tells which of r's brackets (not escaped) are in a
// pair, balanced and nested.
func pairedBrackets(r []rune) []bool {
	paired := make([]bool, len(r))
	var stack []int
	for i, c := range r {
		switch {
		case c != '[' && c != ']' || escaped(r, i):
		case c == '[':
			stack = append(stack, i)
		case len(stack) > 0:
			paired[i], paired[stack[len(stack)-1]] = true, true
			stack = stack[:len(stack)-1]
		}
	}
	return paired
}

// escaped: r[i] follows an odd number of backslashes.
func escaped(r []rune, i int) bool {
	n := 0
	for j := i - 1; j >= 0 && r[j] == '\\'; j-- {
		n++
	}
	return n%2 == 1
}

// BracketRune is the character a mark stands for ('[' or ']'), what a
// writer looking at its own output (CommonMark's flanking rules) takes
// it for; any other rune as it is.
func BracketRune(c rune) rune {
	switch c {
	case litOpen:
		return '['
	case litClose:
		return ']'
	}
	return c
}

var (
	refDefLine = regexp.MustCompile(`(?m)^ {0,3}\[([^\]\n]+)\]:`)
	// lineMarks are what may stand before a line's text: indentation,
	// a quote's >, a list item's mark, a heading's #s, a definition's :,
	// a table's |
	lineMarks = regexp.MustCompile(`^(?:[ \t]|>|[-*+:][ \t]|\(?[0-9A-Za-z]{1,9}[.)][ \t]|#{1,6}[ \t]|\|)*$`)
)

// ResolveBrackets writes the marked brackets of a document's text
// (MarkBrackets) as they are, or escaped where a reader would take them
// for markup.
//
//nolint:gocyclo // one test a reading
func ResolveBrackets(out string) string {
	if !strings.ContainsAny(out, "﷐﷑﷒") {
		return out
	}
	defs := map[string]bool{}
	for _, m := range refDefLine.FindAllStringSubmatch(out, -1) {
		defs[label(m[1])] = true
	}
	r := []rune(out)
	esc := make([]bool, len(r))
	type open struct {
		at      int
		tainted bool // a bracket kept as it is inside
	}
	var stack []open
	var pairs [][2]int
	for i := 0; i < len(r); i++ {
		switch r[i] {
		case litQuote:
			i++
		case litOpen:
			stack = append(stack, open{at: i})
		case litClose:
			n := len(stack)
			if n == 0 {
				esc[i] = true
				continue
			}
			o := stack[n-1]
			stack = stack[:n-1]
			if o.tainted {
				esc[o.at], esc[i] = true, true
				continue
			}
			pairs = append(pairs, [2]int{o.at, i})
		case '[', ']':
			if !escaped(r, i) {
				for j := range stack {
					stack[j].tainted = true
				}
			}
		}
	}
	for _, o := range stack {
		esc[o.at] = true
	}
	at := func(i int) rune {
		if i < 0 || i >= len(r) {
			return 0
		}
		return r[i]
	}
	for _, p := range pairs {
		o, c := p[0], p[1]
		inner := string(r[o+1 : c])
		next := at(c + 1)
		ls := o
		for ls > 0 && r[ls-1] != '\n' {
			ls--
		}
		atLineStart := lineMarks.MatchString(string(r[ls:o]))
		if strings.ContainsRune("([{", next) || next == litOpen ||
			at(o-1) == '^' && !escaped(r, o-1) || // ^[…]: pandoc's inline note
			strings.HasPrefix(inner, "^") || strings.ContainsRune(inner, '@') ||
			at(o+1) == litOpen && at(c-1) == litClose ||
			atLineStart && (next == ':' || inner == " " || inner == "x" || inner == "X") ||
			defs[label(inner)] {
			esc[o], esc[c] = true, true
		}
	}
	var b strings.Builder
	for i := 0; i < len(r); i++ {
		switch c := r[i]; {
		case c == litQuote && i+1 < len(r):
			i++
			b.WriteRune(r[i])
		case c == litOpen || c == litClose:
			if esc[i] {
				b.WriteByte('\\')
			}
			b.WriteRune(BracketRune(c))
		default:
			b.WriteRune(c)
		}
	}
	return b.String()
}

// label is a reference label as a reader matches it: unescaped, its
// marks as brackets, case folded, its spaces collapsed.
func label(s string) string {
	var b strings.Builder
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		c := BracketRune(rs[i])
		if c == litQuote {
			continue
		}
		if c == '\\' && i+1 < len(rs) && rs[i+1] < 0x80 && (unicode.IsPunct(rs[i+1]) || unicode.IsSymbol(rs[i+1])) {
			continue // an escape
		}
		b.WriteRune(c)
	}
	return strings.ToLower(strings.Join(strings.Fields(b.String()), " "))
}
