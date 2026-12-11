package djot

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LaPingvino/inquire/model"
)

// ParseInlines reads a paragraph's text into inlines.
func ParseInlines(s string) []model.Inline { return parseInlines(s) }

type inlineParser struct {
	s   string
	out []model.Inline
	buf strings.Builder
}

func parseInlines(s string) []model.Inline {
	p := &inlineParser{s: s}
	p.run()
	return p.out
}

func (p *inlineParser) flush() {
	if p.buf.Len() > 0 {
		p.out = append(p.out, model.T(p.buf.String()))
		p.buf.Reset()
	}
}

func (p *inlineParser) emit(in model.Inline) {
	p.flush()
	p.out = append(p.out, in)
}

// attrsAfter reads an attribute block at s[i:] for the inline just read;
// it returns where the text goes on.
func (p *inlineParser) attrsAfter(i int) int {
	if i >= len(p.s) || p.s[i] != '{' || len(p.out) == 0 || critic(p.s[i:]) != "" {
		return i
	}
	a, format, n, ok := ParseAttr(p.s[i:])
	if !ok {
		return i
	}
	last := &p.out[len(p.out)-1]
	if format != "" {
		if last.Kind != model.CodeSpan {
			return i
		}
		last.Kind, last.URL = model.RawInline, format
		return i + n
	}
	last.Attr = mergeAttr(last.Attr, a)
	return i + n
}

// critic is the CriticMarkup or field opener at the start of s ("" none).
func critic(s string) string {
	for _, o := range []string{"{{", "{++", "{--", "{~~", "{==", "{>>"} {
		if strings.HasPrefix(s, o) {
			return o
		}
	}
	return ""
}

var criticClose = map[string]string{"{{": "}}", "{++": "++}", "{--": "--}", "{~~": "~~}", "{==": "==}", "{>>": "<<}"}

// closeOf is where the closer of a CriticMarkup opener is in s (the
// text after the opener), -1 none: an insertion, deletion or mark may
// hold one of its own kind ({=={==x==}==}: a comment and its reply on
// the same words), so those count their nesting.
func closeOf(s, o, cl string) int {
	if o != "{++" && o != "{--" && o != "{==" {
		return strings.Index(s, cl)
	}
	depth := 1
	for j := 0; j < len(s); {
		switch {
		case s[j] == '\\' && j+1 < len(s):
			j += 2
		case strings.HasPrefix(s[j:], o):
			depth++
			j += len(o)
		case strings.HasPrefix(s[j:], cl):
			if depth--; depth == 0 {
				return j
			}
			j += len(cl)
		default:
			j++
		}
	}
	return -1
}

//nolint:gocyclo,funlen // one case an opener
func (p *inlineParser) run() {
	s := p.s
	i := 0
	for i < len(s) {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s):
			if s[i+1] == '\n' {
				p.emit(model.Inline{Kind: model.HardBreak})
				i += 2
				continue
			}
			if isPunct(s[i+1]) {
				p.buf.WriteByte(s[i+1])
				i += 2
				continue
			}
		case c == '\n':
			p.emit(model.Inline{Kind: model.SoftBreak})
			i++
			continue
		case c == '`':
			n := run(s[i:], '`')
			if end := closingRun(s, i+n, '`', n); end >= 0 {
				code := s[i+n : end]
				if len(code) >= 2 && code[0] == ' ' && code[len(code)-1] == ' ' && strings.Trim(code, " ") != "" {
					code = code[1 : len(code)-1]
				}
				p.emit(model.Inline{Kind: model.CodeSpan, Text: code})
				i = p.attrsAfter(end + n)
				continue
			}
			p.buf.WriteString(s[i : i+n])
			i += n
			continue
		case c == '{':
			if o := critic(s[i:]); o != "" {
				cl := criticClose[o]
				end := closeOf(s[i+len(o):], o, cl)
				if end >= 0 {
					inner := s[i+len(o) : i+len(o)+end]
					next := i + len(o) + end + len(cl)
					switch o {
					case "{{":
						p.emit(model.Inline{Kind: model.Field, Text: strings.TrimSpace(inner)})
					case "{++":
						p.emit(model.Inline{Kind: model.Insert, Children: parseInlines(inner)})
					case "{--":
						p.emit(model.Inline{Kind: model.Delete, Children: parseInlines(inner)})
					case "{==":
						p.emit(model.Inline{Kind: model.Mark, Children: parseInlines(inner)})
					case "{>>":
						p.emit(model.Inline{Kind: model.Comment, Text: inner})
					case "{~~":
						oldText, newText, _ := strings.Cut(inner, "~>")
						p.emit(model.Inline{Kind: model.Delete, Subst: true, Children: parseInlines(oldText)})
						p.emit(model.Inline{Kind: model.Insert, Children: parseInlines(newText)})
					}
					i = p.attrsAfter(next)
					if o == "{~~" && len(p.out) >= 2 { // the attributes go on both halves
						p.out[len(p.out)-2].Attr = p.out[len(p.out)-1].Attr
					}
					continue
				}
			}
			if strings.HasPrefix(s[i:], "{_") { // Djot's {_x_}: emphasis inside a word, or with spaces at its edges
				if end := strings.Index(s[i+2:], "_}"); end > 0 {
					p.emit(model.Inline{Kind: model.Emph, Children: parseInlines(s[i+2 : i+2+end])})
					i = p.attrsAfter(i + 2 + end + 2)
					continue
				}
			}
			if strings.HasPrefix(s[i:], "{*") { // {*x*}: the same for strong
				if end := strings.Index(s[i+2:], "*}"); end > 0 {
					p.emit(model.Inline{Kind: model.Strong, Children: parseInlines(s[i+2 : i+2+end])})
					i = p.attrsAfter(i + 2 + end + 2)
					continue
				}
			}
			if strings.HasPrefix(s[i:], "{-") {
				if end := strings.Index(s[i+2:], "-}"); end >= 0 {
					p.emit(model.Inline{Kind: model.Strike, Children: parseInlines(s[i+2 : i+2+end])})
					i = p.attrsAfter(i + 2 + end + 2)
					continue
				}
			}
		case c == '!' && strings.HasPrefix(s[i:], "!["):
			if end := matchBracket(s, i+1); end > 0 && end+1 < len(s) && s[end+1] == '(' {
				if url, title, n, ok := linkDest(s[end+1:]); ok {
					p.emit(model.Inline{Kind: model.Image, Text: unescape(s[i+2 : end]), URL: url, Title: title})
					i = p.attrsAfter(end + 1 + n)
					continue
				}
			}
		case c == '[':
			if strings.HasPrefix(s[i:], "[^") {
				// a label holds no ^: [^x^]{.Style} is a span that starts
				// with a superscript
				if end := strings.IndexByte(s[i:], ']'); end > 2 && !strings.ContainsAny(s[i+2:i+end], " \n[^") {
					p.emit(model.Inline{Kind: model.NoteRef, Text: s[i+2 : i+end]})
					i = i + end + 1
					continue
				}
			}
			if end := matchBracket(s, i); end > 0 {
				inner := s[i+1 : end]
				if end+1 < len(s) && s[end+1] == '(' {
					if url, title, n, ok := linkDest(s[end+1:]); ok {
						p.emit(model.Inline{Kind: model.Link, Children: parseInlines(inner), URL: url, Title: title})
						i = p.attrsAfter(end + 1 + n)
						continue
					}
				}
				if end+1 < len(s) && s[end+1] == '{' && critic(s[end+1:]) == "" {
					if a, format, n, ok := ParseAttr(s[end+1:]); ok && format == "" {
						p.emit(model.Inline{Kind: model.Span, Children: parseInlines(inner), Attr: a})
						i = end + 1 + n
						continue
					}
				}
			}
		case c == '*' || c == '_' || c == '~' || c == '^':
			if n, ok := p.delimited(i); ok {
				i = n
				continue
			}
		}
		p.buf.WriteByte(c)
		i++
	}
	p.flush()
}

// delimited reads emphasis (_x_), strong (*x* or **x**), strike (~~x~~),
// sub (~x~) or sup (^x^) at s[i]; n is where the text goes on.
//
//nolint:gocyclo // the openers' and closers' rules
func (p *inlineParser) delimited(i int) (int, bool) {
	s := p.s
	c := s[i]
	width := 1
	if (c == '*' || c == '~') && strings.HasPrefix(s[i:], string([]byte{c, c})) {
		width = 2
	}
	open := i + width
	if open >= len(s) || s[open] == ' ' || s[open] == '\n' || s[open] == c {
		return 0, false
	}
	if c == '_' && i > 0 && wordByte(s, i-1) {
		return 0, false // snake_case
	}
	for j := open; j+width <= len(s); j++ { // from open: an escape there (*\**) is the text's
		switch s[j] {
		case '\\':
			j++
			continue
		case '`':
			n := run(s[j:], '`')
			if e := closingRun(s, j+n, '`', n); e >= 0 {
				j = e + n - 1
			}
			continue
		case '[':
			if e := matchBracket(s, j); e > 0 {
				j = e // a link's text, and its destination or attributes: no closer in them
				if e+1 < len(s) && s[e+1] == '(' {
					if _, _, n, ok := linkDest(s[e+1:]); ok {
						j = e + n
					}
				} else if e+1 < len(s) && s[e+1] == '{' {
					if _, _, n, ok := ParseAttr(s[e+1:]); ok {
						j = e + n
					}
				}
				continue
			}
		}
		if j == open || s[j] != c || s[j-1] == ' ' || s[j-1] == '\n' {
			continue
		}
		if width == 2 && (j+1 >= len(s) || s[j+1] != c) {
			continue
		}
		if width == 1 && j+1 < len(s) && s[j+1] == c {
			j++
			continue
		}
		if c == '_' && j+1 < len(s) && wordByte(s, j+1) {
			continue
		}
		kind := map[byte]model.InlineKind{'_': model.Emph, '*': model.Strong, '~': model.Sub, '^': model.Sup}[c]
		if c == '~' && width == 2 {
			kind = model.Strike
		}
		p.emit(model.Inline{Kind: kind, Children: parseInlines(s[open:j])})
		return p.attrsAfter(j + width), true
	}
	return 0, false
}

func wordByte(s string, i int) bool {
	r, _ := utf8.DecodeRuneInString(s[i:])
	if s[i] >= 0x80 {
		r, _ = utf8.DecodeLastRuneInString(s[:i+1])
		if r == utf8.RuneError {
			r, _ = utf8.DecodeRuneInString(s[i:])
		}
	}
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

func run(s string, c byte) int {
	n := 0
	for n < len(s) && s[n] == c {
		n++
	}
	return n
}

// closingRun is where a run of exactly n c's starts at or after from (-1
// if none).
func closingRun(s string, from int, c byte, n int) int {
	for j := from; j < len(s); {
		if s[j] != c {
			j++
			continue
		}
		m := run(s[j:], c)
		if m == n {
			return j
		}
		j += m
	}
	return -1
}

// matchBracket is the ] that closes the [ at s[i] (-1 if none), past
// escapes and code.
func matchBracket(s string, i int) int {
	depth := 0
	for j := i; j < len(s); j++ {
		switch s[j] {
		case '\\':
			j++
		case '`':
			n := run(s[j:], '`')
			if e := closingRun(s, j+n, '`', n); e >= 0 {
				j = e + n - 1
			}
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return j
			}
		}
	}
	return -1
}

// linkDest reads (url "title") at s's start.
func linkDest(s string) (url, title string, n int, ok bool) {
	depth := 0
	for j := 0; j < len(s); j++ {
		switch s[j] {
		case '\\':
			j++
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				inner := strings.TrimSpace(s[1:j])
				if k := strings.Index(inner, ` "`); k >= 0 && strings.HasSuffix(inner, `"`) {
					title = unescape(inner[k+2 : len(inner)-1])
					inner = strings.TrimSpace(inner[:k])
				}
				inner = strings.TrimSuffix(strings.TrimPrefix(inner, "<"), ">")
				return unescape(strings.ReplaceAll(inner, "\n", "")), title, j + 1, true
			}
		case '\n':
			if depth == 1 && strings.TrimSpace(s[1:j]) == "" {
				return "", "", 0, false
			}
		}
	}
	return "", "", 0, false
}

func isPunct(c byte) bool { return strings.IndexByte("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", c) >= 0 }

func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && isPunct(s[i+1]) {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
