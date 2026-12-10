package beamer

import (
	"strings"
	"unicode/utf8"

	"github.com/LaPingvino/inquire/latex"
	"github.com/LaPingvino/inquire/model"
)

type inl struct {
	out []model.Inline
	r   *reader
}

func (p *inl) text(s string) {
	if s == "" {
		return
	}
	if n := len(p.out); n > 0 && p.out[n-1].Kind == model.Text {
		p.out[n-1].Text += s
		return
	}
	p.out = append(p.out, model.T(s))
}

func (p *inl) add(in model.Inline) { p.out = append(p.out, in) }

// endsInSpace reports whether the text so far ends in a space (or
// nothing is there yet).
func (p *inl) endsInSpace() bool {
	n := len(p.out)
	return n == 0 || p.out[n-1].Kind == model.Text && strings.HasSuffix(p.out[n-1].Text, " ")
}

func (p *inl) raw(s string) {
	if n := len(p.out); n > 0 && p.out[n-1].Kind == model.RawInline && p.out[n-1].URL == "latex" {
		p.out[n-1].Text += s
		return
	}
	p.add(model.Inline{Kind: model.RawInline, URL: "latex", Text: s})
}

var simpleText = map[string]string{
	"&": "&", "%": "%", "$": "$", "#": "#", "_": "_", "{": "{", "}": "}", " ": " ", ",": " ",
	"ldots": "…", "dots": "…", "textbackslash": `\`, "textasciitilde": "~", "textasciicircum": "^", "-": "",
	"S": "§", "P": "¶",
}

var wrapKinds = map[string]model.InlineKind{
	"textbf": model.Strong, "emph": model.Emph, "textit": model.Emph, "textsuperscript": model.Sup,
	"textsubscript": model.Sub, "sout": model.Strike,
}

// inlines reads LaTeX paragraph text; r collects footnotes (nil: their
// text is dropped).
//
//nolint:gocyclo,funlen // one case a construct
func inlines(s string, r *reader) []model.Inline {
	p := &inl{r: r}
	s = strings.TrimSpace(s)
	i := 0
	for i < len(s) {
		c := s[i]
		switch c {
		case '\n':
			j := i
			for j < len(s) && (s[j] == '\n' || s[j] == ' ' || s[j] == '\t') {
				j++
			}
			p.add(model.Inline{Kind: model.SoftBreak})
			i = j
			continue
		case ' ', '\t':
			j := i
			for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
				j++
			}
			if j < len(s) && s[j] == '\n' {
				i = j
				continue
			}
			p.text(" ")
			i = j
			continue
		case '~':
			p.text(" ")
			i++
			continue
		case '%':
			i = lineEnd(s, i) + 1
			continue
		case '$': // $math$ or $$display math$$, kept whole
			if end := mathEnd(s, i); end > i+1 {
				p.raw(s[i:end])
				i = end
				continue
			}
		case '{':
			if inner, next, ok := group(s, i); ok {
				p.group(inner)
				i = next
				continue
			}
		case '\\':
			i = p.command(s, i)
			continue
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		p.text(s[i : i+size])
		i += size
	}
	return p.out
}

// group is a bare {…}: its inside, or an old-style switch {\bf x}.
func (p *inl) group(inner string) {
	t := strings.TrimSpace(inner)
	for sw, k := range map[string]model.InlineKind{`\bf`: model.Strong, `\em`: model.Emph, `\it`: model.Emph} {
		if strings.HasPrefix(t, sw) && (len(t) == len(sw) || !isLetter(t[len(sw)])) {
			p.add(model.Inline{Kind: k, Children: inlines(t[len(sw):], p.r)})
			return
		}
	}
	if strings.HasPrefix(t, `\tt`) && (len(t) == 3 || !isLetter(t[3])) {
		p.add(model.Inline{Kind: model.CodeSpan, Text: model.PlainText(inlines(t[3:], p.r))})
		return
	}
	p.out = append(p.out, inlines(inner, p.r)...)
}

// command reads a control sequence at s[i] and its arguments.
//
//nolint:gocyclo,funlen // one case a command
func (p *inl) command(s string, i int) int {
	name, n := command(s, i)
	if t, ok := simpleText[name]; ok {
		p.text(t)
		if isLetter(name[0]) {
			if _, m, ok := group(s, n); ok && m == n+2 { // \ldots{}
				n = m
			} else if name == "textbackslash" { // \textbackslash name: TeX eats the space
				for n < len(s) && s[n] == ' ' {
					n++
				}
			}
		}
		return n
	}
	if name == "\\" {
		p.add(model.Inline{Kind: model.HardBreak})
		if _, m, ok := bracket(s, n, '['); ok {
			n = m
		}
		return n
	}
	if name == "(" {
		if end := strings.Index(s[n:], `\)`); end >= 0 {
			p.raw(s[i : n+end+2])
			return n + end + 2
		}
	}
	// an overlay spec (\textbf<2>{x}) makes it raw
	if _, _, ok := bracket(s, n, '<'); ok {
		next := args(s, n)
		p.raw(s[i:next])
		return next
	}
	if k, ok := wrapKinds[name]; ok {
		if arg, next, ok := group(s, n); ok {
			// space at the argument's edges is the text's: it stands outside
			if t := strings.TrimLeft(arg, " \t\n"); len(t) < len(arg) && !p.endsInSpace() {
				p.text(" ")
			}
			p.add(model.Inline{Kind: k, Children: inlines(arg, p.r)})
			if t := strings.TrimRight(arg, " \t\n"); len(t) < len(arg) && strings.TrimSpace(arg) != "" {
				p.text(" ")
			}
			return next
		}
	}
	switch name {
	case "ensuremath":
		if arg, next, ok := group(s, n); ok {
			for c, cmd := range latex.MathSymbols {
				if strings.TrimSpace(arg) == cmd {
					p.text(c)
					return next
				}
			}
		}
	case "texttt":
		if arg, next, ok := group(s, n); ok {
			p.add(model.Inline{Kind: model.CodeSpan, Text: model.PlainText(inlines(arg, p.r))})
			return next
		}
	case "LR", "RL", "textLR", "textRL":
		// bidi's direction commands: the text, with its direction
		if arg, next, ok := group(s, n); ok {
			sp := model.Inline{Kind: model.Span, Children: inlines(arg, p.r)}
			sp.Attr.Set("dir", map[bool]string{true: "ltr", false: "rtl"}[strings.HasSuffix(name, "LR")])
			p.add(sp)
			return next
		}
	case "alert":
		if arg, next, ok := group(s, n); ok {
			p.add(model.Inline{Kind: model.Span, Attr: model.Attr{Classes: []string{"alert"}}, Children: inlines(arg, p.r)})
			return next
		}
	case "href":
		if url, m, ok := group(s, n); ok {
			if arg, next, ok := group(s, m); ok {
				p.add(model.Inline{Kind: model.Link, URL: unescapeURL(url), Children: inlines(arg, p.r)})
				return next
			}
		}
	case "hyperref", "hyperlink":
		// \hyperref[label]{text}, \hyperlink{target}{text}: a link in the document
		target, m, ok := bracket(s, n, '[')
		if name == "hyperlink" {
			target, m, ok = group(s, n)
		}
		// a frame's target may name an overlay: algorithm<1>
		if k := strings.IndexByte(target, '<'); k > 0 && strings.HasSuffix(target, ">") {
			target = target[:k]
		}
		if arg, next, ok2 := group(s, m); ok && ok2 && strings.TrimSpace(target) != "" {
			p.add(model.Inline{Kind: model.Link, URL: "#" + strings.TrimSpace(target), Children: inlines(arg, p.r)})
			return next
		}
	case "hypertarget": // \hypertarget{name}{text}: a place links go to
		if name, m, ok := group(s, n); ok && strings.TrimSpace(name) != "" {
			if arg, next, ok := group(s, m); ok {
				p.add(model.Inline{Kind: model.Span, Attr: model.Attr{ID: strings.TrimSpace(name)}, Children: inlines(arg, p.r)})
				return next
			}
		}
	case "url":
		if url, next, ok := group(s, n); ok {
			u := unescapeURL(url)
			p.add(model.Inline{Kind: model.Link, URL: u, Children: []model.Inline{model.T(u)}})
			return next
		}
	case "footnote":
		_, m, _ := bracket(s, n, '[')
		if arg, next, ok := group(s, m); ok {
			if p.r != nil {
				p.add(model.Inline{Kind: model.NoteRef, Text: p.r.footnote(arg)})
			}
			return next
		}
	case "includegraphics":
		opts, m, _ := bracket(s, n, '[')
		if file, next, ok := group(s, m); ok {
			img := model.Inline{Kind: model.Image, URL: strings.TrimSpace(file)}
			var rest []string
			for _, o := range strings.Split(opts, ",") {
				if k, v, ok := strings.Cut(strings.TrimSpace(o), "="); ok && strings.TrimSpace(k) == "width" {
					img.Attr.Set("width", strings.TrimSpace(v))
				} else if strings.TrimSpace(o) != "" {
					rest = append(rest, strings.TrimSpace(o))
				}
			}
			if len(rest) > 0 {
				img.Attr.Set("options", strings.Join(rest, ","))
			}
			p.add(img)
			return next
		}
	}
	next := args(s, n)
	p.raw(s[i:next])
	return next
}

func unescapeURL(u string) string {
	return strings.NewReplacer(`\%`, `%`, `\#`, `#`, `\&`, `&`, `\_`, `_`, `\~`, `~`).Replace(strings.TrimSpace(u))
}
