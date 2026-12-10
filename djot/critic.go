package djot

import (
	"strings"

	"github.com/LaPingvino/inquire/model"
)

// Critic is one CriticMarkup change as it stands in source text: where
// its bytes are (with the attribute block after it, and for a comment
// on a range the {==…==} it is on) and what those bytes become when the
// change is accepted or rejected.
type Critic struct {
	Kind       string // insert, delete, subst, comment
	Start, End int    // the change's bytes, s[Start:End]
	Old, New   string // a deletion's (or substitution's) old text, an insertion's new text
	Marked     string // a comment's range ("" for a comment at a point)
	Comment    string
	Attr       model.Attr
	Accept     string // what s[Start:End] becomes when the change is accepted
	Reject     string // … when rejected
}

// Critics finds the CriticMarkup changes in a block's source text, in
// order, the way the inline parser reads them: not in code spans, fenced
// code or after a backslash, an opener closed within its paragraph.
// Changes nested in another change are part of it.
//
//nolint:gocyclo,funlen // one case an opener
func Critics(s string) []Critic {
	var out []Critic
	inFence := false
	fence := ""
	for i := 0; i < len(s); {
		if i == 0 || s[i-1] == '\n' { // a line start: fenced code is skipped whole
			eol := strings.IndexByte(s[i:], '\n')
			if eol < 0 {
				eol = len(s)
			} else {
				eol += i
			}
			line := lineContent(s[i:eol])
			switch {
			case inFence:
				if strings.HasPrefix(line, fence) && strings.TrimLeft(line, fence[:1]) == "" {
					inFence = false
				}
				i = eol + 1
				continue
			case strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~"):
				inFence = true
				fence = line[:run(line, line[0])]
				i = eol + 1
				continue
			}
		}
		switch s[i] {
		case '\\':
			i += 2
			continue
		case '`':
			n := run(s[i:], '`')
			end := paraEnd(s, i)
			if e := closingRun(s[:end], i+n, '`', n); e >= 0 {
				i = e + n
				continue
			}
			i += n
			continue
		case '{':
			o := critic(s[i:])
			if o == "" {
				break
			}
			end := strings.Index(s[i+len(o):paraEnd(s, i)], criticClose[o])
			if end < 0 {
				break
			}
			inner := s[i+len(o) : i+len(o)+end]
			next := i + len(o) + end + len(criticClose[o])
			ch := Critic{Start: i}
			switch o {
			case "{{":
				i = next
				continue
			case "{++":
				ch.Kind, ch.New, ch.Accept = "insert", inner, inner
			case "{--":
				ch.Kind, ch.Old, ch.Reject = "delete", inner, inner
			case "{~~":
				ch.Kind = "subst"
				ch.Old, ch.New, _ = strings.Cut(inner, "~>")
				ch.Accept, ch.Reject = ch.New, ch.Old
			case "{>>":
				ch.Kind, ch.Comment = "comment", inner
			case "{==":
				// a range a comment is on: one change with the comment
				after := next
				if _, n := attrAfter(s, after); n > 0 {
					after += n
				}
				if !strings.HasPrefix(s[after:], "{>>") {
					i += len(o) // a highlight alone is not a change; look inside it
					continue
				}
				cend := strings.Index(s[after+3:paraEnd(s, after)], "<<}")
				if cend < 0 {
					i += len(o)
					continue
				}
				ch.Kind, ch.Marked, ch.Comment = "comment", inner, s[after+3:after+3+cend]
				ch.Accept, ch.Reject = inner, inner
				next = after + 3 + cend + 3
			}
			if a, n := attrAfter(s, next); n > 0 {
				ch.Attr = a
				next += n
			}
			ch.End = next
			out = append(out, ch)
			i = next
			continue
		}
		i++
	}
	return out
}

// attrAfter is an attribute block at s[i:] that the parser gives to the
// inline before it (n 0 if none).
func attrAfter(s string, i int) (model.Attr, int) {
	if i >= len(s) || s[i] != '{' || critic(s[i:]) != "" {
		return model.Attr{}, 0
	}
	a, format, n, ok := ParseAttr(s[i:])
	if !ok || format != "" {
		return model.Attr{}, 0
	}
	return a, n
}

// lineContent is a source line without the indentation, quote marks and
// list marker before its text.
func lineContent(l string) string {
	l = strings.TrimLeft(l, " \t>")
	if m := listRE.FindStringSubmatch(l); m != nil {
		l = l[len(m[0]):]
	}
	return strings.TrimLeft(l, " \t")
}

// paraEnd is where the paragraph holding s[i] ends: at the next blank
// line (one with only spaces and quote marks), else the end of s.
func paraEnd(s string, i int) int {
	for j := strings.IndexByte(s[i:], '\n'); j >= 0; {
		j += i
		k := strings.IndexByte(s[j+1:], '\n')
		if k < 0 {
			k = len(s)
		} else {
			k += j + 1
		}
		if strings.Trim(s[j+1:k], " \t>") == "" {
			return j
		}
		i = j + 1
		j = strings.IndexByte(s[i:], '\n')
	}
	return len(s)
}
