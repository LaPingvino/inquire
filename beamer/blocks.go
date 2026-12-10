package beamer

import (
	"regexp"
	"strings"

	"github.com/LaPingvino/inquire/model"
)

// inlineCommands are the commands that stay inside a paragraph.
var inlineCommands = map[string]bool{
	"textbf": true, "emph": true, "textit": true, "texttt": true, "href": true, "hyperref": true, "url": true, "footnote": true,
	"includegraphics": true, "alert": true, "textsuperscript": true, "textsubscript": true, "sout": true,
	"ldots": true, "dots": true, "\\": true, "textcolor": true, "structure": true, "underline": true, "uline": true,
	"LaTeX": true, "TeX": true, "today": true, "cite": true, "ref": true, "label": true, "hyperlink": true, "hypertarget": true,
	"textsc": true, "textrm": true, "textsf": true, "mbox": true, "bf": true, "it": true, "em": true, "tt": true,
	"S": true, "P": true, "&": true, "%": true, "$": true, "#": true, "_": true, "{": true, "}": true, " ": true,
	"LR": true, "RL": true, "textLR": true, "textRL": true,
	"textbackslash": true, "textasciitilde": true, "textasciicircum": true, ",": true, "-": true, "quad": true,
}

// blocks reads a frame's (or an item's, a note's) body.
//
//nolint:gocyclo,funlen // one case a block construct
func (r *reader) blocks(s string) []*model.Block {
	var out []*model.Block
	var para strings.Builder
	flush := func() {
		if t := strings.TrimSpace(para.String()); t != "" {
			out = append(out, &model.Block{Kind: model.Para, Inlines: inlines(t, r)})
		}
		para.Reset()
	}
	raw := func(text string) {
		flush()
		if n := len(out); n > 0 && out[n-1].Kind == model.Code && out[n-1].Lang == "=latex" && out[n-1].Attr.Empty() {
			out[n-1].Text += strings.TrimSpace(text) + "\n"
			return
		}
		out = append(out, &model.Block{Kind: model.Code, Lang: "=latex", Text: strings.TrimSpace(text) + "\n"})
	}
	atLineStart := func() bool { return strings.TrimSpace(para.String()) == "" }
	i := 0
	for i < len(s) {
		c := s[i]
		switch {
		case blankAt(s, i):
			flush()
			i++
			continue
		case c == '%' && atLineStart():
			end := lineEnd(s, i)
			raw(s[i:end])
			i = end
			continue
		case c == '%':
			i = lineEnd(s, i) + 1 // a comment inside a paragraph is dropped
			continue
		case c == '$':
			// math is the paragraph's, whatever environments it holds
			end := mathEnd(s, i)
			para.WriteString(s[i:end])
			i = end
			continue
		case c != '\\':
			para.WriteByte(c)
			i++
			continue
		}
		if env, n, ok := beginAt(s, i); ok {
			end, next, ok := envEnd(s, n, env)
			if !ok {
				para.WriteString(s[i:n])
				i = n
				continue
			}
			flush()
			out = append(out, r.env(env, s[n:end], s[i:next])...)
			i = next
			continue
		}
		name, n := command(s, i)
		switch name {
		case "pause":
			flush()
			out = append(out, &model.Block{Kind: model.Pause})
			_, i, _ = bracket(s, n, '[')
			continue
		case "frametitle":
			if t, next, ok := group(s, n); ok {
				flush()
				h := &model.Block{Kind: model.Heading, Inlines: inlines(t, r)}
				h.Attr.Set("frametitle", "true")
				out = append(out, h)
				i = next
				continue
			}
		case "note":
			_, m, _ := bracket(s, n, '[')
			if t, next, ok := group(s, m); ok {
				flush()
				out = append(out, &model.Block{Kind: model.Div, Attr: model.Attr{Classes: []string{"notes"}}, Children: r.blocks(t)})
				i = next
				continue
			}
		case "item":
			// an \item outside a list: text
		default:
			if !inlineCommands[name] && atLineStart() {
				next := args(s, n)
				raw(s[i:next])
				i = next
				continue
			}
		}
		next := args(s, n)
		if name == "\\" {
			next = n
			if _, m, ok := bracket(s, n, '['); ok {
				next = m
			}
		}
		para.WriteString(s[i:next])
		i = next
	}
	flush()
	return out
}

var listOverlay = regexp.MustCompile(`^<[^>]*->`)

// env reads an environment in a frame; whole is its text from \begin to
// \end, kept when it is not known.
//
//nolint:gocyclo,funlen // one case an environment
func (r *reader) env(name, body, whole string) []*model.Block {
	switch name {
	case "itemize", "enumerate", "description":
		return []*model.Block{r.list(name, body)}
	case "columns":
		_, i, _ := bracket(body, 0, '[')
		return []*model.Block{r.columns(body[i:])}
	case "column":
		w, i, _ := group(body, 0)
		d := &model.Block{Kind: model.Div, Attr: model.Attr{Classes: []string{"column"}}, Children: r.blocks(body[i:])}
		if w != "" {
			d.Attr.Set("width", strings.TrimSpace(w))
		}
		return []*model.Block{d}
	case "block", "alertblock", "exampleblock":
		_, i, _ := bracket(body, 0, '<')
		t, j, _ := group(body, i)
		d := &model.Block{Kind: model.Div, Attr: model.Attr{Classes: []string{name}}, Children: r.blocks(body[j:])}
		if title := plain(t); title != "" {
			d.Attr.Set("title", title)
		}
		return []*model.Block{d}
	case "center":
		return []*model.Block{{Kind: model.Div, Attr: model.Attr{Classes: []string{"center"}}, Children: r.blocks(body)}}
	case "quote", "quotation":
		return []*model.Block{{Kind: model.Quote, Children: r.blocks(body)}}
	case "verbatim":
		return []*model.Block{{Kind: model.Code, Text: codeText(body)}}
	case "lstlisting":
		opts, i, _ := bracket(body, 0, '[')
		lang := ""
		for _, o := range strings.Split(opts, ",") {
			if k, v, ok := strings.Cut(strings.TrimSpace(o), "="); ok && strings.TrimSpace(k) == "language" {
				lang = strings.ToLower(strings.Trim(strings.TrimSpace(v), "{}"))
			}
		}
		return []*model.Block{{Kind: model.Code, Lang: lang, Text: codeText(body[i:])}}
	case "minted":
		lang, i, _ := group(body, 0)
		return []*model.Block{{Kind: model.Code, Lang: strings.TrimSpace(lang), Text: codeText(body[i:])}}
	case "tabular":
		if t := table(body, r); t != nil {
			return []*model.Block{t}
		}
	}
	return []*model.Block{{Kind: model.Code, Lang: "=latex", Text: strings.TrimSpace(whole) + "\n"}}
}

// codeText is a verbatim body without its first newline.
func codeText(s string) string {
	s = strings.TrimPrefix(strings.TrimPrefix(s, "\r"), "\n")
	if s != "" && !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	return s
}

func (r *reader) list(name, body string) *model.Block {
	b := &model.Block{Kind: model.List, Ordered: name == "enumerate", Marker: "-"}
	if b.Ordered {
		b.Start, b.Marker = 1, "."
	}
	opts, i, _ := bracket(body, 0, '[')
	if listOverlay.MatchString(strings.TrimSpace(opts)) {
		b.Attr.Classes = append(b.Attr.Classes, "incremental")
	}
	items := splitTop(body[i:], `\item`)
	for _, it := range items[1:] {
		j := 0
		ov, j2, hasOv := bracket(it, j, '<')
		if hasOv {
			j = j2
			if strings.HasSuffix(ov, "-") && !b.Attr.HasClass("incremental") {
				b.Attr.Classes = append(b.Attr.Classes, "incremental")
			}
		}
		label, j3, hasLabel := bracket(it, j, '[')
		if hasLabel {
			j = j3
		}
		kids := r.blocks(it[j:])
		if hasLabel && name == "description" {
			term := model.Inline{Kind: model.Strong, Children: inlines(label, r)}
			if len(kids) > 0 && kids[0].Kind == model.Para {
				kids[0].Inlines = append([]model.Inline{term, model.T(" ")}, kids[0].Inlines...)
			} else {
				kids = append([]*model.Block{{Kind: model.Para, Inlines: []model.Inline{term}}}, kids...)
			}
		}
		b.Children = append(b.Children, &model.Block{Kind: model.Item, Children: kids})
	}
	return b
}

// columns reads a columns environment: column environments, or \column
// commands between parts.
func (r *reader) columns(body string) *model.Block {
	d := &model.Block{Kind: model.Div, Attr: model.Attr{Classes: []string{"columns"}}}
	if strings.Contains(body, `\begin{column}`) {
		for _, b := range r.blocks(body) {
			if b.Kind == model.Div && b.Attr.HasClass("column") {
				d.Children = append(d.Children, b)
			}
		}
		return d
	}
	parts := splitTop(body, `\column`)
	for _, p := range parts[1:] {
		w, i, _ := group(p, 0)
		col := &model.Block{Kind: model.Div, Attr: model.Attr{Classes: []string{"column"}}, Children: r.blocks(p[i:])}
		if w != "" {
			col.Attr.Set("width", strings.TrimSpace(w))
		}
		d.Children = append(d.Children, col)
	}
	return d
}

// table reads a simple tabular: l/c/r columns, rows ending in \\, cells
// split at &, \hline rules; nil for anything else.
func table(body string, r *reader) *model.Block {
	spec, i, ok := group(body, 0)
	if !ok {
		return nil
	}
	t := &model.Block{Kind: model.Table}
	for _, c := range spec {
		switch c {
		case 'l':
			t.Align = append(t.Align, "")
		case 'c':
			t.Align = append(t.Align, "center")
		case 'r':
			t.Align = append(t.Align, "right")
		case '|', ' ':
		default:
			return nil
		}
	}
	rows := splitTop(body[i:], `\\`)
	for n, row := range rows {
		row = strings.TrimSpace(row)
		hline := false
		for strings.HasPrefix(row, `\hline`) {
			row = strings.TrimSpace(strings.TrimPrefix(row, `\hline`))
			hline = true
		}
		if hline && n == 1 {
			t.Header = true
		}
		if row == "" {
			continue
		}
		var cells [][]model.Inline
		for _, c := range splitTop(row, "&") {
			cells = append(cells, inlines(strings.TrimSpace(c), r))
		}
		if len(cells) != len(t.Align) {
			return nil
		}
		t.Rows = append(t.Rows, cells)
	}
	if len(t.Rows) == 0 {
		return nil
	}
	return t
}

// mathEnd is the index after the math that starts with $ (or $$) at
// s[i], or after that $ when it is not closed.
func mathEnd(s string, i int) int {
	delim := "$"
	if strings.HasPrefix(s[i:], "$$") {
		delim = "$$"
	}
	for k := i + len(delim); k < len(s); k++ {
		switch {
		case s[k] == '\\':
			k++
		case strings.HasPrefix(s[k:], delim):
			return k + len(delim)
		}
	}
	return i + 1
}
