package djot

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/syntax"
)

// Write is blocks as content text in the canonical form: a blank line
// between blocks, attributes on the line over a block (a heading's at its
// end), Djot's inline marks.
func Write(bs []*model.Block) string {
	var b strings.Builder
	writeBlocks(&b, bs, "", "", false)
	out := strings.TrimRight(b.String(), "\n")
	if out == "" {
		return ""
	}
	return out + "\n"
}

// WriteBlock is one block as text, without a final newline.
func WriteBlock(bl *model.Block) string {
	return strings.TrimRight(Write([]*model.Block{bl}), "\n")
}

// writeBlocks writes blocks, each line after the first prefixed by
// indent, the first by first (a list mark) if not "".
func writeBlocks(b *strings.Builder, bs []*model.Block, indent, first string, tight bool) {
	for i, bl := range bs {
		lead := indent
		if i == 0 && first != "" {
			lead = first
		} else if b.Len() > 0 && (!tight || i == 0 || bl.Kind != model.List) {
			b.WriteString(strings.TrimRight(indent, " ") + "\n")
		}
		if bl.Kind != model.Heading && bl.Kind != model.Raw && !bl.Attr.Empty() && bl.Kind != model.Div {
			b.WriteString(lead + bl.Attr.String() + "\n")
			lead = indent
		}
		writeBlock(b, bl, indent, lead)
	}
}

//nolint:gocyclo,funlen // one case a kind of block
func writeBlock(b *strings.Builder, bl *model.Block, indent, lead string) {
	line := func(s string) { b.WriteString(strings.TrimRight(s, " ") + "\n") }
	switch bl.Kind {
	case model.Para:
		text := WriteInlines(bl.Inlines)
		for i, l := range strings.Split(text, "\n") {
			if i == 0 {
				line(lead + escapeStart(l))
			} else if startsBlock(l) || isAttrLine(l) { // it would end the paragraph
				line(indent + escapeStart(l))
			} else {
				line(indent + l)
			}
		}
	case model.Heading:
		text := strings.ReplaceAll(WriteInlines(bl.Inlines), "\n", " ")
		h := lead + strings.Repeat("#", min(max(bl.Level, 1), 6)) + " " + text
		if !bl.Attr.Empty() {
			h += " " + bl.Attr.String()
		}
		line(h)
	case model.Quote:
		writeBlocks(b, bl.Children, indent+"> ", lead+"> ", false)
	case model.List:
		n := bl.Start
		if n == 0 {
			n = 1
		}
		for i, it := range bl.Children {
			mark := bl.Marker
			if mark == "" {
				mark = "-"
			}
			if bl.Ordered {
				d := bl.Marker
				if d == "" {
					d = "."
				}
				mark = strconv.Itoa(n+i) + d
			}
			mark += " "
			l := indent
			if i == 0 {
				l = lead
			} else if bl.Loose {
				line(indent)
			}
			if len(it.Children) == 0 {
				line(l + mark)
				continue
			}
			if !it.Attr.Empty() {
				line(l + mark + it.Attr.String())
				l = indent + strings.Repeat(" ", len(mark))
				writeBlocks(b, it.Children, indent+strings.Repeat(" ", len(mark)), l, !bl.Loose)
				continue
			}
			writeBlocks(b, it.Children, indent+strings.Repeat(" ", len(mark)), l+mark, !bl.Loose)
		}
	case model.Code:
		fence := "```"
		for strings.Contains(bl.Text, fence) {
			fence += "`"
		}
		line(lead + fence + bl.Lang)
		for _, l := range strings.Split(strings.TrimSuffix(bl.Text, "\n"), "\n") {
			if l == "" {
				line(indent)
			} else {
				b.WriteString(indent + l + "\n") // code keeps its spaces
			}
		}
		line(indent + fence)
	case model.Break:
		line(lead + "* * *")
	case model.Pause:
		line(lead + ". . .")
	case model.Div:
		name := bl.Attr.Style()
		rest := bl.Attr
		rest.Classes = append([]string{}, bl.Attr.Classes...)
		if name != "" {
			rest.Classes = rest.Classes[1:]
		}
		h := lead + ":::"
		if name != "" {
			h += " " + name
		}
		if !rest.Empty() {
			h += " " + rest.String()
		}
		line(h)
		var inner strings.Builder
		writeBlocks(&inner, bl.Children, indent, indent, false)
		b.WriteString(inner.String())
		line(indent + ":::")
	case model.Raw:
		a := bl.Attr
		a.KV = append([]model.KV{}, a.KV...)
		if bl.Text != "" {
			a.Set("text", bl.Text)
		}
		s := a.String()
		if s == "" {
			s = "{}"
		}
		line(lead + "{=" + bl.Lang + " " + strings.TrimPrefix(s, "{"))
	case model.Footnote:
		writeBlocks(b, bl.Children, indent+"  ", lead+"[^"+bl.Label+"]: ", false)
	case model.Table:
		for r, row := range bl.Rows {
			l := indent
			if r == 0 {
				l = lead
			}
			var cells []string
			for _, c := range row {
				t := strings.ReplaceAll(WriteInlines(c), "\n", " ")
				cells = append(cells, escapeCell(t))
			}
			line(l + "| " + strings.Join(cells, " | ") + " |")
			if r == 0 && bl.Header {
				var seps []string
				for c := range row {
					a := ""
					if c < len(bl.Align) {
						a = bl.Align[c]
					}
					seps = append(seps, map[string]string{"": "---", "left": ":--", "right": "--:", "center": ":-:"}[a])
				}
				line(indent + "|" + strings.Join(seps, "|") + "|")
			}
		}
	}
}

// WriteInlines is inlines as Djot text.
//
//nolint:gocyclo,funlen // one case a kind of inline
func WriteInlines(ins []model.Inline) string {
	var b strings.Builder
	for i := 0; i < len(ins); i++ {
		in := ins[i]
		attr := in.Attr.String()
		switch in.Kind {
		case model.Text:
			b.WriteString(escapeText(in.Text))
			continue
		case model.SoftBreak:
			b.WriteString("\n")
			continue
		case model.HardBreak:
			b.WriteString("\\\n")
			continue
		case model.CodeSpan, model.RawInline:
			fence := "`"
			for strings.Contains(in.Text, fence) {
				fence += "`"
			}
			t := in.Text
			if strings.HasPrefix(t, "`") || strings.HasSuffix(t, "`") {
				t = " " + t + " "
			}
			b.WriteString(fence + t + fence)
			if in.Kind == model.RawInline {
				b.WriteString("{=" + in.URL + "}")
			}
		case model.Emph:
			if inWord(b.String(), ins[i+1:]) || spaceAtEdge(in.Children) {
				// _x_ does not open or close inside a word, nor beside a space
				b.WriteString("{_" + WriteInlines(in.Children) + "_}")
			} else {
				b.WriteString("_" + WriteInlines(in.Children) + "_")
			}
		case model.Strong:
			if spaceAtEdge(in.Children) {
				b.WriteString("{*" + WriteInlines(in.Children) + "*}") // (as {_x_})
			} else {
				b.WriteString("*" + WriteInlines(in.Children) + "*")
			}
		case model.Strike:
			b.WriteString("{-" + WriteInlines(in.Children) + "-}")
		case model.Sub:
			b.WriteString("~" + WriteInlines(in.Children) + "~")
		case model.Sup:
			b.WriteString("^" + WriteInlines(in.Children) + "^")
		case model.Link:
			b.WriteString("[" + WriteInlines(in.Children) + "](" + dest(in.URL, in.Title) + ")")
		case model.Image:
			b.WriteString("![" + escapeText(in.Text) + "](" + dest(in.URL, in.Title) + ")")
		case model.Span:
			b.WriteString("[" + WriteInlines(in.Children) + "]")
			if attr == "" {
				attr = "{}"
			}
		case model.NoteRef:
			b.WriteString("[^" + in.Text + "]")
		case model.Field:
			b.WriteString("{{" + in.Text + "}}")
		case model.Insert:
			b.WriteString("{++" + WriteInlines(in.Children) + "++}")
		case model.Delete:
			if in.Subst && i+1 < len(ins) && ins[i+1].Kind == model.Insert {
				b.WriteString("{~~" + WriteInlines(in.Children) + "~>" + WriteInlines(ins[i+1].Children) + "~~}")
				attr = ins[i+1].Attr.String()
				i++
				break
			}
			b.WriteString("{--" + WriteInlines(in.Children) + "--}")
		case model.Mark:
			b.WriteString("{==" + WriteInlines(in.Children) + "==}")
		case model.Comment:
			b.WriteString("{>>" + in.Text + "<<}")
		}
		b.WriteString(attr)
	}
	return b.String()
}

func dest(url, title string) string {
	u := strings.NewReplacer(`\`, `\\`, `)`, `\)`, `(`, `\(`).Replace(url)
	if strings.ContainsAny(u, " ") {
		u = "<" + url + ">"
	}
	if title != "" {
		u += ` "` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(title) + `"`
	}
	return u
}

var textEscaper = strings.NewReplacer(`\`, `\\`, `*`, `\*`, `_`, `\_`, "`", "\\`", `[`, `\[`, `]`, `\]`,
	`{`, `\{`, `~`, `\~`, `^`, `\^`)

// escapeText escapes what Djot would read as markup; a citation's
// brackets ([@key, p. 12]) are left as they are, the citation's form.
func escapeText(s string) string {
	if !strings.Contains(s, "[@") && !strings.Contains(s, "[-@") && !strings.Contains(s, "[see") {
		return textEscaper.Replace(s)
	}
	r := []rune(s)
	var b strings.Builder
	at := 0
	for _, c := range syntax.Citations(s) {
		span := string(r[c.Start:c.End])
		if c.InText || textEscaper.Replace(span[1:len(span)-1]) != span[1:len(span)-1] ||
			c.End < len(r) && strings.ContainsRune("([{", r[c.End]) {
			continue
		}
		b.WriteString(textEscaper.Replace(string(r[at:c.Start])))
		b.WriteString(span)
		at = c.End
	}
	b.WriteString(textEscaper.Replace(string(r[at:])))
	return b.String()
}

// escapeStart escapes what would make a paragraph another block.
func escapeStart(s string) string {
	first, _, _ := strings.Cut(s, "\n")
	opens := startsBlock(first) || listRE.MatchString(first) || strings.HasPrefix(first, "|") // any number starts a list here
	if !opens && !footnoteRE.MatchString(first) && !isAttrLine(first) {
		return s
	}
	if m := listRE.FindStringSubmatch(first); m != nil && isDigit(m[2][0]) {
		k := len(m[1]) + len(m[2]) - 1
		return s[:k] + `\` + s[k:]
	}
	if strings.HasPrefix(first, "{") { // already escaped by escapeText
		return s
	}
	return `\` + s
}

// escapeCell escapes a cell's pipes outside code spans, as splitCells
// reads them (a pipe in code does not split the row).
func escapeCell(t string) string {
	var b strings.Builder
	code := false
	for i := 0; i < len(t); i++ {
		switch c := t[i]; {
		case c == '\\' && i+1 < len(t) && t[i+1] == '|':
			b.WriteByte(c)
			i++
			b.WriteByte(t[i])
		case c == '`':
			code = !code
			b.WriteByte(c)
		case c == '|' && !code:
			b.WriteString(`\|`)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// inWord reports whether emphasis written after before, with rest after
// it, would touch a letter or digit.
func inWord(before string, rest []model.Inline) bool {
	if r, _ := utf8.DecodeLastRuneInString(before); before != "" && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
		return true
	}
	if len(rest) > 0 && rest[0].Kind == model.Text && rest[0].Text != "" {
		r, _ := utf8.DecodeRuneInString(rest[0].Text)
		return unicode.IsLetter(r) || unicode.IsDigit(r)
	}
	return false
}

// spaceAtEdge reports whether inlines start or end with a space (Word
// often makes a word's space bold with it): emphasis around them must be
// written {_x_}, {*x*}, as _x _ does not close.
func spaceAtEdge(ins []model.Inline) bool {
	if len(ins) == 0 {
		return false
	}
	edge := func(in model.Inline, last bool) bool {
		switch in.Kind {
		case model.SoftBreak, model.HardBreak:
			return true
		case model.Text:
			if in.Text == "" {
				return false
			}
			r := in.Text[0]
			if last {
				r = in.Text[len(in.Text)-1]
			}
			return r == ' ' || r == '\t' || r == '\n'
		}
		return false
	}
	return edge(ins[0], false) || edge(ins[len(ins)-1], true)
}
