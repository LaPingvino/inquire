package check

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/mdtext"
)

// spelling finds marks spelled in the other dialect: in a .md, Djot's
// {-strike-}, {_x_} and {*x*} where Markdown's marks would do; in a .dj, Markdown's **bold**, __bold__ and
// ~~strike~~, and a lone *x* (strong in Djot) in a file that spells bold
// the Markdown way, where it was likely meant as italic. Each is said
// once a block.
func spelling(b *bundle.Bundle, addrs []string) []Problem {
	var ps []Problem
	mdBold := false
	marks := make([][]string, len(b.Doc.Blocks))
	for i, bl := range b.Doc.Blocks {
		r := bl.Src
		if r.End > len(b.Content) || r.Start > r.End {
			continue
		}
		marks[i] = scanMarks(b.Content[r.Start:r.End])
		for _, m := range marks[i] {
			mdBold = mdBold || m == "**" || m == "__"
		}
	}
	for i, ms := range marks {
		said := map[string]bool{}
		for _, m := range ms {
			if said[m] {
				continue
			}
			said[m] = true
			msg := ""
			if b.Dialect == bundle.Markdown {
				switch m {
				case "{-":
					msg = "{-x-} is Djot's strike: in Markdown write ~~x~~"
				case "{_":
					msg = "{_x_} is Djot's explicit emphasis: in Markdown *x* does it here"
				case "{*":
					msg = "{*x*} is Djot's explicit strong: in Markdown **x** does it here"
				}
			} else {
				switch m {
				case "**":
					msg = "**x** is Markdown's bold: in Djot write *x* (it reads as strong here too)"
				case "__":
					msg = "__x__ is Markdown's bold and plain text in Djot: write *x*"
				case "~~":
					msg = "~~x~~ is Markdown's strike: in Djot write {-x-} (it reads as strike here too)"
				case "*":
					if mdBold {
						msg = "*x* is strong in Djot; for italic write _x_ (this file spells bold the Markdown way too)"
					}
				}
			}
			if msg != "" {
				ps = append(ps, Problem{Warning, "dialect_spelling", addrs[i], msg})
			}
		}
	}
	return ps
}

// explicitNeedless tells whether Djot's explicit mark at s[i] ({-x-},
// {_x_}, {*x*}) closes and could have been spelled with Markdown's marks
// there (the twin writes the explicit ones where those cannot open or
// close).
func explicitNeedless(s string, i int) bool {
	end := strings.Index(s[i+2:], string(s[i+1])+"}")
	if end <= 0 {
		return false
	}
	inner := s[i+2 : i+2+end]
	prev, _ := utf8.DecodeLastRuneInString(s[:i])
	next, _ := utf8.DecodeRuneInString(s[i+2+end+2:])
	first, _ := utf8.DecodeRuneInString(inner)
	last, _ := utf8.DecodeLastRuneInString(inner)
	clean := func(r rune) rune {
		if r == utf8.RuneError {
			return 0
		}
		return r
	}
	return mdtext.Flanks(clean(prev), first, last, clean(next))
}

// scanMarks are the inline marks in a block's source that pair up
// ("**", "__", "~~", "*", "{-", "{_"), outside code and escapes.
//
//nolint:gocyclo // one case a mark
func scanMarks(s string) []string {
	var out []string
	fence := ""
	for i := 0; i < len(s); i++ {
		if i == 0 || s[i-1] == '\n' { // fenced code is skipped whole
			eol := strings.IndexByte(s[i:], '\n')
			if eol < 0 {
				eol = len(s) - i
			}
			line := strings.TrimLeft(s[i:i+eol], " \t>")
			if fence != "" || strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
				switch {
				case fence == "":
					fence = line[:3]
				case strings.HasPrefix(line, fence):
					fence = ""
				}
				i += eol
				continue
			}
		}
		c := s[i]
		switch {
		case c == '\\':
			i++
		case c == '`':
			n := 0
			for i+n < len(s) && s[i+n] == '`' {
				n++
			}
			if end := strings.Index(s[i+n:], strings.Repeat("`", n)); end >= 0 {
				i += n + end + n - 1
			} else {
				i += n - 1
			}
		case c == '{' && strings.HasPrefix(s[i:], "{-") && !strings.HasPrefix(s[i:], "{--"),
			c == '{' && (strings.HasPrefix(s[i:], "{_") || strings.HasPrefix(s[i:], "{*")):
			if explicitNeedless(s, i) {
				out = append(out, s[i:i+2])
			}
		case c == '{' && (strings.HasPrefix(s[i:], "{~~") || strings.HasPrefix(s[i:], "{--") || strings.HasPrefix(s[i:], "{++")):
			i += 2 // CriticMarkup, not strike
		case c == '*' || c == '_' || c == '~':
			mark := string(c)
			if i+1 < len(s) && s[i+1] == c {
				mark += string(c)
			}
			if c == '~' && len(mark) == 1 || c == '_' && len(mark) == 1 {
				continue // sub, and Djot's own _x_
			}
			open := i + len(mark)
			if open >= len(s) || s[open] == ' ' || s[open] == '\n' || s[open] == c || i > 0 && s[i-1] == c {
				i = open - 1
				continue
			}
			if end := closer(s, open, mark); end > 0 {
				out = append(out, mark)
				i = end + len(mark) - 1
				continue
			}
			i = open - 1
		}
	}
	return out
}

// closer is where mark closes after from, in the same paragraph (-1:
// nowhere): right after a non-space, not part of a longer run.
func closer(s string, from int, mark string) int {
	for j := from; j+len(mark) <= len(s); j++ {
		if s[j] == '\n' && j+1 < len(s) && s[j+1] == '\n' {
			return -1
		}
		if s[j] == '\\' {
			j++
			continue
		}
		if !strings.HasPrefix(s[j:], mark) || s[j-1] == ' ' || s[j-1] == '\n' {
			continue
		}
		after := j + len(mark)
		if after < len(s) && s[after] == mark[0] || mark == "~~" && after < len(s) && s[after] == '}' {
			j = after
			continue
		}
		return j
	}
	return -1
}

// renumbered finds, in a .dj, ordered items whose written number Djot
// does not read: a list goes on across a blank line, so "4." after
// "1. 2." and a blank line is item 3, and a document written from it
// says 3 (list_number).
func renumbered(b *bundle.Bundle, addrs []string) []Problem {
	if b.Dialect != bundle.Djot {
		return nil
	}
	var ps []Problem
	for i, bl := range b.Doc.Blocks {
		for _, r := range djot.Renumbered(b.Content, bl) {
			ps = append(ps, Problem{Warning, "list_number", addrs[i], fmt.Sprintf("the item written %q reads as %q: "+
				"a Djot list goes on across a blank line; to start a list of its own there, "+
				"put {%% a new list %%} (or a paragraph) before it", r[0], r[1])})
			break
		}
	}
	return ps
}
