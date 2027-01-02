package djot

import (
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
	out := strings.TrimRight(syntax.ResolveBrackets(b.String()), "\n")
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
		a := bl.Attr
		if bl.Kind == model.List && listAmbiguous(bl) {
			a.KV = append(append([]model.KV{}, a.KV...), model.KV{Key: "number", Value: bl.Number})
		}
		if bl.Kind != model.Heading && bl.Kind != model.Raw && !a.Empty() && bl.Kind != model.Div && bl.Kind != model.Diagram {
			b.WriteString(lead + a.String() + "\n")
			lead = indent
		} else if bl.Kind == model.List && i > 0 && bs[i-1].Kind == model.List && listsJoin(bs[i-1], bl) {
			b.WriteString(lead + "{% a new list %}\n") // else the two would read as one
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
		text := writeInlines(bl.Inlines, true)
		if t := model.PlainText(bl.Inlines); len(bl.Inlines) == 1 && bl.Inlines[0].Kind == model.Text && writingLine(t) {
			text = t // a writing line reads back as it is: no underscore escaped
		}
		for i, l := range strings.Split(text, "\n") {
			if i == 0 {
				line(lead + escapeStart(l))
			} else if startsBlock(l) || isAttrLine(l) || listRE.MatchString(l) { // it would end the paragraph (in a list item, any mark does)
				line(indent + escapeStart(l))
			} else {
				line(indent + l)
			}
		}
	case model.Heading:
		text := writeLine(bl.Inlines)
		h := lead + strings.Repeat("#", min(max(bl.Level, 1), 6)) + " " + text
		if !bl.Attr.Empty() {
			h += " " + bl.Attr.String()
		}
		line(h)
	case model.Quote:
		writeBlocks(b, bl.Children, indent+"> ", lead+"> ", false)
	case model.List:
		for i, it := range bl.Children {
			mark := bl.Marker
			if mark == "" {
				mark = "-"
			}
			if bl.Ordered {
				mark = listMark(bl, i)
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
	case model.Diagram:
		if bl.DiagramFromFile() { // ::: diagram {spec="…"}
			div := *bl
			div.Kind = model.Div
			div.Attr.Classes = append([]string{model.DiagramClass}, bl.Attr.Classes...)
			writeBlock(b, &div, indent, lead)
			return
		}
		fence := "```"
		for strings.Contains(bl.Text, fence) {
			fence += "`"
		}
		h := lead + fence + " " + bl.Lang
		if !bl.Attr.Empty() {
			h += " " + bl.Attr.String()
		}
		line(h)
		if bl.Text != "" {
			for _, l := range strings.Split(strings.TrimSuffix(bl.Text, "\n"), "\n") {
				if l == "" {
					line(indent)
				} else {
					b.WriteString(indent + l + "\n")
				}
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
		rest.Classes = bl.Attr.Unstyled()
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
		seps := func(n int) string {
			var out []string
			for c := range n {
				a := ""
				if c < len(bl.Align) {
					a = bl.Align[c]
				}
				out = append(out, map[string]string{"": "---", "left": ":--", "right": "--:", "center": ":-:"}[a])
			}
			return "|" + strings.Join(out, "|") + "|"
		}
		if !bl.Header && strings.Join(bl.Align, "") != "" && len(bl.Rows) > 0 {
			line(lead + seps(len(bl.Rows[0]))) // alignment without a header: the separator first
			lead = indent
		}
		for r, row := range bl.Rows {
			l := indent
			if r == 0 {
				l = lead
			}
			var cells []string
			for ci, c := range row {
				if bl.Covered(r, ci) { // a cell a span covers: > from the left, ^ from above
					or, oc := bl.Origin(r, ci)
					mark := "^"
					if ci > 0 {
						if lor, loc := bl.Origin(r, ci-1); lor == or && loc == oc {
							mark = ">"
						}
					}
					cells = append(cells, mark)
					continue
				}
				t := writeLine(c)
				if t == ">" || t == "^" { // a cell that says only that is not a span's
					t = `\` + t
				}
				if bg := bl.CellBackgroundAt(r, ci); bg != "" {
					t = "{background=" + model.QuoteValue(bg) + "} " + t
				}
				cells = append(cells, escapeCell(t))
			}
			line(l + "| " + strings.Join(cells, " | ") + " |")
			if r == 0 && bl.Header {
				line(indent + seps(len(row)))
			}
		}
	}
}

// writeLine writes inlines that must stay on one line (a heading's, a
// table cell's): a line break there is a space, as Djot has no other.
func writeLine(ins []model.Inline) string {
	var flat func([]model.Inline) []model.Inline
	flat = func(ins []model.Inline) []model.Inline {
		out := make([]model.Inline, len(ins))
		for i, in := range ins {
			if in.Kind == model.HardBreak || in.Kind == model.SoftBreak {
				in = model.T(" ")
			}
			in.Children = flat(in.Children)
			out[i] = in
		}
		return out
	}
	return strings.ReplaceAll(writeInlines(flat(ins), true), "\n", " ")
}

// WriteInlines is inlines as Djot text.
func WriteInlines(ins []model.Inline) string {
	return syntax.ResolveBrackets(writeInlines(ins, false))
}

// writeInlines writes inlines; top: a block's whole text (where a break
// at the end says nothing Djot can say).
//
//nolint:gocyclo,funlen // one case a kind of inline
func writeInlines(ins []model.Inline, top bool) string {
	ins = model.Joined(ins)
	var b strings.Builder
	for i := 0; i < len(ins); i++ {
		in := ins[i]
		attr := in.Attr.String()
		switch in.Kind {
		case model.Text, model.SoftBreak:
			// text over line ends at once: a pair of brackets in it is one
			// text's (syntax.MarkBrackets)
			var t strings.Builder
			for ; i < len(ins) && (ins[i].Kind == model.Text || ins[i].Kind == model.SoftBreak); i++ {
				if ins[i].Kind == model.SoftBreak {
					t.WriteString("\n")
				} else {
					t.WriteString(ins[i].Text)
				}
			}
			i--
			b.WriteString(escapeText(t.String()))
			continue
		case model.HardBreak:
			if top && trailingBreaks(ins[i:]) {
				return b.String() // a break at the end says nothing Djot can say: "\\" there is text
			}
			b.WriteString("\\\n")
			if i+1 < len(ins) && ins[i+1].Kind == model.SoftBreak {
				i++ // the hard break ends the line: a second line end would end the paragraph
			}
			continue
		case model.CodeSpan, model.RawInline:
			fence := "`"
			for strings.Contains(in.Text, fence) {
				fence += "`"
			}
			t := in.Text
			if strings.HasPrefix(t, "`") || strings.HasSuffix(t, "`") ||
				strings.HasPrefix(t, " ") && strings.HasSuffix(t, " ") && strings.Trim(t, " ") != "" { // the parser takes one space off each side
				t = " " + t + " "
			}
			b.WriteString(fence + t + fence)
			if in.Kind == model.RawInline {
				b.WriteString("{=" + in.URL + "}")
			}
		case model.Emph:
			if inWord(b.String(), ins[i+1:]) || spaceAtEdge(in.Children) || kindAtEdge(in.Children, model.Emph) {
				// _x_ does not open or close inside a word, nor beside a space
				b.WriteString("{_" + writeInlines(in.Children, false) + "_}")
			} else {
				b.WriteString("_" + writeInlines(in.Children, false) + "_")
			}
		case model.Strong:
			if spaceAtEdge(in.Children) || kindAtEdge(in.Children, model.Strong) {
				b.WriteString("{*" + writeInlines(in.Children, false) + "*}") // (as {_x_})
			} else {
				b.WriteString("*" + writeInlines(in.Children, false) + "*")
			}
		case model.Strike:
			b.WriteString("{-" + writeInlines(in.Children, false) + "-}")
		case model.Sub:
			b.WriteString("~" + writeInlines(in.Children, false) + "~")
		case model.Sup:
			b.WriteString("^" + writeInlines(in.Children, false) + "^")
		case model.Link:
			b.WriteString("[" + writeInlines(in.Children, false) + "](" + dest(in.URL, in.Title) + ")")
		case model.Image:
			b.WriteString("![" + escapeText(in.Text) + "](" + dest(in.URL, in.Title) + ")")
		case model.Span:
			b.WriteString("[" + writeInlines(in.Children, false) + "]")
			if attr == "" {
				attr = "{}"
			}
		case model.NoteRef:
			b.WriteString("[^" + in.Text + "]")
		case model.Field:
			b.WriteString("{{" + in.Text + "}}")
		case model.Insert:
			b.WriteString("{++" + writeInlines(in.Children, false) + "++}")
		case model.Delete:
			if in.Subst && i+1 < len(ins) && ins[i+1].Kind == model.Insert {
				b.WriteString("{~~" + writeInlines(in.Children, false) + "~>" + writeInlines(ins[i+1].Children, false) + "~~}")
				attr = ins[i+1].Attr.String()
				i++
				break
			}
			b.WriteString("{--" + writeInlines(in.Children, false) + "--}")
		case model.Mark:
			b.WriteString("{==" + writeInlines(in.Children, false) + "==}")
		case model.Comment:
			b.WriteString("{>>" + in.Text + "<<}")
		}
		b.WriteString(attr)
	}
	return b.String()
}

func dest(url, title string) string {
	u := strings.NewReplacer(`\`, `\\`, `)`, `\)`, `(`, `\(`, `>`, `\>`, `[`, `\[`, `]`, `\]`).Replace(url)
	if strings.ContainsAny(u, " ") {
		u = "<" + u + ">" // escaped as well: the parser unescapes it (..\..\a b.doc)
	}
	if title != "" {
		u += ` "` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(title) + `"`
	}
	return u
}

var textEscaper = strings.NewReplacer(`\`, `\\`, `*`, `\*`, `_`, `\_`, "`", "\\`",
	`{`, `\{`, `~`, `\~`, `^`, `\^`)

// escapePlain escapes what Djot would read as markup, its brackets
// marked for syntax.ResolveBrackets: escaped where they would read as a
// link, a span, a note, a citation.
func escapePlain(s string) string { return syntax.MarkBrackets(textEscaper.Replace(s)) }

// writingLine reports whether a paragraph's text is underscores only,
// three or more: a line to write on, text (Djot's thematic breaks are
// asterisks and hyphens only), written without escapes.
func writingLine(t string) bool { return len(t) >= 3 && strings.Trim(t, "_") == "" }

// escapeText escapes what Djot would read as markup; a citation's
// brackets ([@key, p. 12]) are left as they are, the citation's form.
func escapeText(s string) string {
	if !strings.Contains(s, "[@") && !strings.Contains(s, "[-@") && !strings.Contains(s, "[see") {
		return escapePlain(s)
	}
	r := []rune(s)
	var b strings.Builder
	at := 0
	for _, c := range syntax.Citations(s) {
		span := string(r[c.Start:c.End])
		if inner := span[1 : len(span)-1]; c.InText || textEscaper.Replace(inner) != inner || strings.ContainsAny(inner, "[]") ||
			c.End < len(r) && strings.ContainsRune("([{", r[c.End]) {
			continue
		}
		b.WriteString(escapePlain(string(r[at:c.Start])))
		b.WriteString(span)
		at = c.End
	}
	b.WriteString(escapePlain(string(r[at:])))
	return b.String()
}

// listMark is an ordered list's mark for its item i.
func listMark(l *model.Block, i int) string {
	n := l.Start
	if n == 0 && l.Number == model.Decimal {
		n = 1
	}
	return model.ListMark(l, max(n, 0)+i)
}

// listAmbiguous reports whether a lettered list's marks would all read
// as roman numerals ("c. d.", "i."): it then says number=a.
func listAmbiguous(l *model.Block) bool {
	if !l.Ordered || l.Number != model.LowerAlpha && l.Number != model.UpperAlpha || len(l.Children) == 0 {
		return false
	}
	for i := range l.Children {
		if st := markStyles(listMark(l, i)); len(st) < 2 {
			return false
		}
	}
	return true
}

// listsJoin reports whether list b written right after list a would
// read as more items of a: a bullet list of the same mark, or an ordered
// one whose first mark goes on from a's last.
func listsJoin(a, b *model.Block) bool {
	if !a.Ordered || !b.Ordered {
		return !a.Ordered && !b.Ordered && orDash(a.Marker) == orDash(b.Marker)
	}
	if len(a.Children) == 0 || len(b.Children) == 0 {
		return false
	}
	var src strings.Builder
	for i := range a.Children {
		src.WriteString(listMark(a, i) + " x\n")
	}
	src.WriteString("\n" + listMark(b, 0) + " x\n")
	l, _ := parseList(splitLines(src.String()), 0)
	return len(l.Children) > len(a.Children)
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// escapeStart escapes what would make a paragraph another block.
func escapeStart(s string) string {
	first, _, _ := strings.Cut(s, "\n")
	opens := startsBlock(first) || listRE.MatchString(first) || strings.HasPrefix(first, "|") // any number starts a list here
	if !opens && !footnoteRE.MatchString(first) && !isAttrLine(first) {
		return s
	}
	if m := listRE.FindStringSubmatch(first); m != nil && isAlnum(m[2][0]) {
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

// kindAtEdge reports whether inlines hold one of kind (at their top):
// emphasis in emphasis is written {__x__}, as __x__ is text, and
// _a _b_ c_ closes at the first _ it can.
func kindAtEdge(ins []model.Inline, k model.InlineKind) bool {
	for _, in := range ins {
		if in.Kind == k {
			return true
		}
	}
	return false
}

// trailingBreaks reports whether inlines are only line breaks: what is
// left of a paragraph after its last hard break.
func trailingBreaks(ins []model.Inline) bool {
	for _, in := range ins {
		if in.Kind != model.HardBreak && in.Kind != model.SoftBreak {
			return false
		}
	}
	return true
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
