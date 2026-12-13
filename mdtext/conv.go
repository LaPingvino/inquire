package mdtext

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"

	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/model"
)

// conv turns goldmark's tree into blocks and inlines.
type conv struct {
	src    []byte
	slides bool
	notes  map[int]string // footnote index → label
	md     goldmark.Markdown
	pc     parser.Context // the document's: its link references and footnotes
	// dashCols are the tables' widths their delimiter rows' dashes give
	// (dashWidths), set where no columns attribute says others
	dashCols map[*model.Block]string
}

func (c *conv) lines(n ast.Node) string {
	var b strings.Builder
	ls := n.Lines()
	for i := 0; i < ls.Len(); i++ {
		seg := ls.At(i)
		b.Write(seg.Value(c.src))
	}
	return b.String()
}

// rawLines are a leaf block's source lines, without their newlines.
func (c *conv) rawLines(n ast.Node) []string {
	var out []string
	ls := n.Lines()
	for i := 0; i < ls.Len(); i++ {
		seg := ls.At(i)
		out = append(out, strings.TrimRight(string(seg.Value(c.src)), "\r\n"))
	}
	return out
}

// blocks are a container's blocks; an attribute line's attributes go
// to the block after it.
func (c *conv) blocks(n ast.Node) []*model.Block {
	var out []*model.Block
	var pending *model.Attr
	for k := n.FirstChild(); k != nil; k = k.NextSibling() {
		for _, b := range c.block(k) {
			if b.Kind == pendingAttr {
				a := b.Attr
				if pending != nil {
					a = mergeAttr(*pending, a)
				}
				pending = &a
				continue
			}
			if pending != nil {
				b.Attr = mergeAttr(*pending, b.Attr)
				pending = nil
			}
			if b.Kind == model.List && b.Ordered {
				listLook(b)
			}
			out = append(out, b)
		}
	}
	return out
}

// listLook reads what CommonMark's marks cannot say from an ordered
// list's attributes: its numbering (number=a, A, i, I: its numbers are
// written as digits) and an enclosed marker (marker="()").
func listLook(b *model.Block) {
	switch n := b.Attr.Get("number"); n {
	case model.LowerAlpha, model.UpperAlpha, model.LowerRoman, model.UpperRoman:
		b.Number = n
		b.Attr.Delete("number")
	}
	if b.Attr.Get("marker") == "()" {
		b.Marker = "()"
		b.Attr.Delete("marker")
	}
}

// sentinel stands before and after a piece of text parsed alone (a
// change's inside, a heading's text), so that it reads as a paragraph's
// inside: not as a block, its spaces at the ends kept.
const sentinel = "\u2060"

// parseInlines reads text as the inside of a paragraph, with the
// document's references.
func (c *conv) parseInlines(s string) []model.Inline {
	src := []byte(sentinel + s + sentinel)
	doc := c.md.Parser().Parse(text.NewReader(src), parser.WithContext(c.pc))
	sub := &conv{src: src, slides: c.slides, notes: c.notes, md: c.md, pc: c.pc}
	para := doc.FirstChild()
	if para == nil {
		return nil
	}
	ins := sub.inlines(para)
	if len(ins) > 0 && ins[0].Kind == model.Text {
		ins[0].Text = strings.TrimPrefix(ins[0].Text, sentinel)
		if ins[0].Text == "" {
			ins = ins[1:]
		}
	}
	if n := len(ins); n > 0 && ins[n-1].Kind == model.Text {
		ins[n-1].Text = strings.TrimSuffix(ins[n-1].Text, sentinel)
		if ins[n-1].Text == "" {
			ins = ins[:n-1]
		}
	}
	return ins
}

var headingAttr = regexp.MustCompile(`[ \t]+(\{[^{}]*\})[ \t]*$`)

// paragraph is a paragraph's blocks: attribute lines over its text give
// it attributes (alone they are for the block after it, kind
// pendingAttr), a {=fmt …} line alone is a raw block.
func (c *conv) paragraph(n ast.Node) []*model.Block {
	lines := c.rawLines(n)
	var a model.Attr
	k := 0
	for k < len(lines) {
		t := strings.TrimSpace(lines[k])
		x, format, m, ok := djot.ParseAttr(t)
		if !ok || m != len(t) || !strings.HasPrefix(t, "{") {
			break
		}
		if format != "" {
			if k > 0 || len(lines) > 1 {
				break
			}
			x.Delete("text")
			b := &model.Block{Kind: model.Raw, Attr: x, Lang: format}
			if raw, _, _, _ := djot.ParseAttr(t); raw.Has("text") {
				b.Text = raw.Get("text")
			}
			return []*model.Block{b}
		}
		a = mergeAttr(a, x)
		k++
	}
	if k == len(lines) && k > 0 {
		return []*model.Block{{Kind: pendingAttr, Attr: a}}
	}
	ins := c.inlines(n)
	if k > 0 { // the attribute lines' text and line breaks
		for breaks := 0; len(ins) > 0 && breaks < k; ins = ins[1:] {
			if ins[0].Kind == model.SoftBreak || ins[0].Kind == model.HardBreak {
				breaks++
			}
		}
	}
	if len(ins) == 0 {
		return nil
	}
	return []*model.Block{{Kind: model.Para, Inlines: ins, Attr: a}}
}

// heading is a heading, its attributes ({#id .class}) at its end.
func (c *conv) heading(n *ast.Heading) *model.Block {
	b := &model.Block{Kind: model.Heading, Level: n.Level}
	lines := c.rawLines(n)
	var lead model.Attr // attribute lines over a setext heading's text
	for len(lines) > 1 {
		t := strings.TrimSpace(lines[0])
		x, format, m, ok := djot.ParseAttr(t)
		if !ok || format != "" || m != len(t) {
			break
		}
		lead = mergeAttr(lead, x)
		lines = lines[1:]
	}
	defer func() { b.Attr = mergeAttr(lead, b.Attr) }()
	raw := strings.Join(lines, "\n")
	if len(lines) != n.Lines().Len() {
		b.Inlines = oneLine(c.parseInlines(raw))
	}
	if am := headingAttr.FindStringSubmatchIndex(raw); am != nil {
		if a, format, k, ok := djot.ParseAttr(raw[am[2]:am[3]]); ok && format == "" && k == am[3]-am[2] {
			b.Attr = a
			b.Inlines = oneLine(c.parseInlines(raw[:am[0]]))
			return b
		}
	}
	if b.Inlines == nil {
		b.Inlines = oneLine(c.inlines(n))
	}
	return b
}

// oneLine is a heading's inlines on one line (a setext heading's lines
// joined by spaces).
func oneLine(ins []model.Inline) []model.Inline {
	var out []model.Inline
	for _, in := range ins {
		if in.Kind == model.SoftBreak {
			in = model.T(" ")
		}
		if n := len(out); n > 0 && in.Kind == model.Text && out[n-1].Kind == model.Text {
			out[n-1].Text += in.Text
			continue
		}
		out = append(out, in)
	}
	return out
}

//nolint:gocyclo // one case a kind of node
func (c *conv) block(n ast.Node) []*model.Block {
	switch n := n.(type) {
	case *ast.Heading:
		return []*model.Block{c.heading(n)}
	case *ast.Paragraph:
		return c.paragraph(n)
	case *ast.TextBlock: // a tight list item's text: attribute lines as in a paragraph
		return c.paragraph(n)
	case *ast.ThematicBreak:
		return []*model.Block{{Kind: model.Break}}
	case *ast.FencedCodeBlock:
		b := &model.Block{Kind: model.Code, Text: c.lines(n)}
		if n.Info != nil {
			b.Lang, b.Attr = codeInfo(string(n.Info.Segment.Value(c.src)))
		}
		model.LiftDiagram(b)
		return []*model.Block{b}
	case *ast.CodeBlock:
		return []*model.Block{{Kind: model.Code, Text: c.lines(n)}}
	case *ast.Blockquote:
		return []*model.Block{{Kind: model.Quote, Children: c.blocks(n)}}
	case *ast.List:
		b := &model.Block{Kind: model.List, Ordered: n.IsOrdered(), Loose: !n.IsTight, Marker: string(n.Marker)}
		if n.IsOrdered() {
			b.Start = n.Start
		}
		for it := n.FirstChild(); it != nil; it = it.NextSibling() {
			b.Children = append(b.Children, &model.Block{Kind: model.Item, Children: c.blocks(it)})
		}
		return []*model.Block{b}
	case *ast.HTMLBlock:
		return c.html(n)
	case *east.Table:
		return []*model.Block{c.table(n)}
	case *east.Footnote:
		return []*model.Block{{Kind: model.Footnote, Label: string(n.Ref), Children: c.blocks(n)}}
	case *east.FootnoteList:
		var out []*model.Block
		for f := n.FirstChild(); f != nil; f = f.NextSibling() {
			out = append(out, c.block(f)...)
		}
		return out
	}
	return c.blocks(n)
}

// codeInfo reads a fence's info string: `lang`, `{=fmt}` (raw) or
// `{.lang …}`.
func codeInfo(info string) (string, model.Attr) {
	info = strings.TrimSpace(info)
	if strings.HasPrefix(info, "{") {
		if a, format, _, ok := djot.ParseAttr(info); ok {
			if format != "" {
				return "=" + format, model.Attr{}
			}
			lang := a.Style()
			a.Classes = a.Unstyled()
			return lang, a
		}
	}
	if lang, a, ok := djot.DiagramInfo(info); ok { // ```dot {#deps}
		return lang, a
	}
	return info, model.Attr{}
}

// Marp's directives: a comment of these is not a note.
var directiveRE = regexp.MustCompile(`^_?(theme|style|headingDivider|lang|size|math|title|description|author|image|keywords|url|marp|` +
	`paginate|header|footer|class|backgroundColor|backgroundImage|backgroundPosition|backgroundRepeat|backgroundSize|color|transition|` +
	`inlineSVG|html)\s*:`)

// html is an HTML block: in slides a comment is speaker notes (a Marp
// directive excepted); anything else is kept as raw HTML.
func (c *conv) html(n *ast.HTMLBlock) []*model.Block {
	raw := c.lines(n)
	if n.HasClosure() {
		raw += string(n.ClosureLine.Value(c.src))
	}
	t := strings.TrimSpace(raw)
	if c.slides && n.HTMLBlockType == ast.HTMLBlockType2 && strings.HasPrefix(t, "<!--") && strings.HasSuffix(t, "-->") {
		inner := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(t, "<!--"), "-->"))
		if !isDirective(inner) {
			inner = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(inner, "notes:"), "Notes:"))
			if inner == "" {
				return nil
			}
			return []*model.Block{{Kind: model.Div, Attr: model.Attr{Classes: []string{"notes"}}, Children: nested(Parse(inner, Options{}).Blocks)}}
		}
	}
	if !strings.HasSuffix(raw, "\n") {
		raw += "\n"
	}
	return []*model.Block{{Kind: model.Code, Lang: "=html", Text: raw}}
}

func isDirective(s string) bool {
	any := false
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		if !directiveRE.MatchString(l) {
			return false
		}
		any = true
	}
	return any
}

func (c *conv) table(n *east.Table) *model.Block {
	b := &model.Block{Kind: model.Table}
	if w := dashWidths(c.src, firstPos(n)); w != "" {
		if c.dashCols == nil {
			c.dashCols = map[*model.Block]string{}
		}
		c.dashCols[b] = w
	}
	for _, a := range n.Alignments {
		b.Align = append(b.Align, map[east.Alignment]string{east.AlignLeft: "left", east.AlignRight: "right", east.AlignCenter: "center"}[a])
	}
	for r := n.FirstChild(); r != nil; r = r.NextSibling() {
		if _, ok := r.(*east.TableHeader); ok {
			b.Header = true
		}
		var row [][]model.Inline
		for cell := r.FirstChild(); cell != nil; cell = cell.NextSibling() {
			ins := c.inlines(cell)
			for i := range ins { // GFM: \| in a cell is a pipe, in code too
				if ins[i].Kind == model.CodeSpan {
					ins[i].Text = strings.ReplaceAll(ins[i].Text, `\|`, "|")
				}
				if ins[i].Kind == model.RawInline && ins[i].URL == "html" && brTag(ins[i].Text) {
					ins[i] = model.Inline{Kind: model.HardBreak} // a line break in a cell, as the writer spells it
				}
			}
			row = append(row, trimSpace(ins))
		}
		b.Rows = append(b.Rows, row)
	}
	// a table without a header row is written with an empty one
	if len(b.Rows) > 0 && b.Header && emptyRow(b.Rows[0]) {
		b.Rows, b.Header = b.Rows[1:], false
		if strings.Join(b.Align, "") == "" {
			b.Align = nil
		}
	}
	return b
}

// dashLine is the width past which a pipe table's delimiter row's dashes
// give its columns' widths (pandoc's --columns, 72).
const dashLine = 72

// dashWidths are the columns' widths a pipe table's delimiter row gives,
// as pandoc reads them: when a line of the table is longer than dashLine
// (its cells would wrap), each column's share of the dashes (colons
// counted) is its share of the width, written as weights ("10* 30*");
// "" otherwise, and when every column has the fewest dashes (---: no
// width said, the columns as wide as their text needs). start is where
// the table's header row starts in src.
func dashWidths(src []byte, start int) string {
	if start < 0 || start > len(src) {
		return ""
	}
	start = bytes.LastIndexByte(src[:start], '\n') + 1
	var lines []string
	for _, l := range strings.Split(string(src[start:]), "\n") {
		if strings.TrimSpace(l) == "" || !strings.Contains(l, "|") && len(lines) > 1 {
			break
		}
		lines = append(lines, strings.TrimRight(l, "\r"))
	}
	if len(lines) < 2 {
		return ""
	}
	long := false
	for _, l := range lines {
		long = long || utf8.RuneCountInString(l) > dashLine
	}
	d := strings.Trim(strings.TrimSpace(lines[1]), "|")
	var ws []string
	said := false
	for _, cell := range strings.Split(d, "|") {
		cell = strings.TrimSpace(cell)
		if cell == "" || strings.Trim(cell, ":-") != "" {
			return "" // not a delimiter row
		}
		said = said || len(cell) > 3
		ws = append(ws, strconv.Itoa(len(cell))+"*")
	}
	if !long || !said {
		return ""
	}
	return strings.Join(ws, " ")
}

// brTag reports whether raw HTML is a <br> tag.
func brTag(s string) bool {
	s = strings.ToLower(strings.Join(strings.Fields(s), ""))
	return s == "<br>" || s == "<br/>"
}

// trimSpace is inlines without the spaces at their ends (a cell's, as
// Djot reads them).
func trimSpace(ins []model.Inline) []model.Inline {
	if n := len(ins); n > 0 && ins[n-1].Kind == model.Text {
		ins[n-1].Text = strings.TrimRightFunc(ins[n-1].Text, unicode.IsSpace)
		if ins[n-1].Text == "" {
			ins = ins[:n-1]
		}
	}
	if len(ins) > 0 && ins[0].Kind == model.Text {
		ins[0].Text = strings.TrimLeftFunc(ins[0].Text, unicode.IsSpace)
		if ins[0].Text == "" {
			ins = ins[1:]
		}
	}
	return ins
}

func emptyRow(r [][]model.Inline) bool {
	for _, c := range r {
		if len(c) > 0 {
			return false
		}
	}
	return true
}

// nested are blocks inside another: no source ranges.
func nested(bs []*model.Block) []*model.Block {
	for _, b := range bs {
		b.Src = model.Range{}
	}
	return bs
}

func (c *conv) inlines(n ast.Node) []model.Inline {
	var out []model.Inline
	for k := n.FirstChild(); k != nil; k = k.NextSibling() {
		out = c.inline(out, k)
	}
	return htmlSubSup(out)
}

// htmlSubSup makes <sup>…</sup> and <sub>…</sub> around Markdown
// (what the writer writes for a superscript holding a link or emphasis)
// a superscript or subscript.
func htmlSubSup(ins []model.Inline) []model.Inline {
	tags := map[string]model.InlineKind{"sup": model.Sup, "sub": model.Sub}
	var out []model.Inline
	for i := 0; i < len(ins); i++ {
		in := ins[i]
		name := ""
		if in.Kind == model.RawInline && in.URL == "html" {
			name = strings.ToLower(strings.TrimSuffix(strings.TrimPrefix(in.Text, "<"), ">"))
		}
		kind, ok := tags[name]
		if !ok {
			out = append(out, in)
			continue
		}
		end := -1
		for j := i + 1; j < len(ins); j++ {
			if ins[j].Kind == model.RawInline && ins[j].URL == "html" && strings.EqualFold(ins[j].Text, "</"+name+">") {
				end = j
				break
			}
		}
		if end < 0 {
			out = append(out, in)
			continue
		}
		out = append(out, model.Inline{Kind: kind, Children: append([]model.Inline(nil), ins[i+1:end]...)})
		i = end
	}
	return out
}

// textOf unescapes a text segment (backslash escapes, entities).
func textOf(b []byte) string {
	b = util.UnescapePunctuations(b)
	b = util.ResolveNumericReferences(b)
	b = util.ResolveEntityNames(b)
	return string(b)
}

// plainOf is a node's text without markup (an image's alt text).
func (c *conv) plainOf(n ast.Node) string {
	return model.PlainText(c.inlines(n))
}

//nolint:gocyclo,funlen // one case a kind of node
func (c *conv) inline(out []model.Inline, n ast.Node) []model.Inline {
	switch n := n.(type) {
	case *ast.Text:
		s := string(n.Segment.Value(c.src))
		if !n.IsRaw() {
			s = textOf([]byte(hideEscapes.Replace(s)))
		}
		out = addText(out, s)
		switch {
		case n.HardLineBreak():
			out = append(out, model.Inline{Kind: model.HardBreak})
		case n.SoftLineBreak():
			out = append(out, model.Inline{Kind: model.SoftBreak})
		}
		return out
	case *ast.String:
		s := string(n.Value)
		if !n.IsRaw() && !n.IsCode() {
			s = textOf(n.Value)
		}
		return addText(out, s)
	case *ast.Emphasis:
		k := model.Emph
		if n.Level >= 2 {
			k = model.Strong
		}
		return append(out, model.Inline{Kind: k, Children: c.inlines(n)})
	case *ast.CodeSpan:
		var b strings.Builder
		for k := n.FirstChild(); k != nil; k = k.NextSibling() {
			switch t := k.(type) {
			case *ast.Text:
				b.Write(t.Segment.Value(c.src))
			case *ast.String:
				b.Write(t.Value)
			}
		}
		return append(out, model.Inline{Kind: model.CodeSpan, Text: b.String()})
	case *ast.Link:
		return append(out, model.Inline{Kind: model.Link, URL: string(n.Destination), Title: string(n.Title), Children: c.inlines(n)})
	case *ast.Image:
		return append(out, model.Inline{Kind: model.Image, URL: string(n.Destination), Title: string(n.Title), Text: c.plainOf(n)})
	case *ast.AutoLink:
		url := string(n.URL(c.src))
		label := string(n.Label(c.src))
		if n.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(url, "mailto:") {
			url = "mailto:" + url
		}
		return append(out, model.Inline{Kind: model.Link, URL: url, Children: []model.Inline{model.T(label)}})
	case *ast.RawHTML:
		var b strings.Builder
		for i := 0; i < n.Segments.Len(); i++ {
			seg := n.Segments.At(i)
			b.Write(seg.Value(c.src))
		}
		return append(out, model.Inline{Kind: model.RawInline, URL: "html", Text: b.String()})
	case *east.FootnoteLink:
		return append(out, model.Inline{Kind: model.NoteRef, Text: c.notes[n.Index]})
	case *subSupNode:
		k := model.Sub
		if n.sup {
			k = model.Sup
		}
		return append(out, model.Inline{Kind: k, Children: []model.Inline{model.T(n.text)}})
	case *east.Strikethrough:
		return append(out, model.Inline{Kind: model.Strike, Children: c.inlines(n)})
	case *mathNode:
		return append(out, model.Inline{Kind: model.RawInline, URL: "latex", Text: n.text})
	case *braceNode:
		return c.brace(out, n)
	case *attrNode:
		return addText(out, n.text)
	}
	for k := n.FirstChild(); k != nil; k = k.NextSibling() {
		out = c.inline(out, k)
	}
	return out
}

// brace is a CriticMarkup change, a field or a {-strike-}.
func (c *conv) brace(out []model.Inline, n *braceNode) []model.Inline {
	switch n.open {
	case "{{":
		return append(out, model.Inline{Kind: model.Field, Text: strings.TrimSpace(n.inner)})
	case "{++":
		return append(out, model.Inline{Kind: model.Insert, Children: c.parseInlines(n.inner)})
	case "{--":
		return append(out, model.Inline{Kind: model.Delete, Children: c.parseInlines(n.inner)})
	case "{==":
		return append(out, model.Inline{Kind: model.Mark, Children: c.parseInlines(n.inner)})
	case "{>>":
		return append(out, model.Inline{Kind: model.Comment, Text: n.inner})
	case "{~~":
		oldText, newText, _ := strings.Cut(n.inner, "~>")
		return append(out, model.Inline{Kind: model.Delete, Subst: true, Children: c.parseInlines(oldText)},
			model.Inline{Kind: model.Insert, Children: c.parseInlines(newText)})
	case "{-":
		return append(out, model.Inline{Kind: model.Strike, Children: c.parseInlines(n.inner)})
	case "{_":
		return append(out, model.Inline{Kind: model.Emph, Children: c.parseInlines(n.inner)})
	case "{*":
		return append(out, model.Inline{Kind: model.Strong, Children: c.parseInlines(n.inner)})
	}
	return out
}

// addText appends text, joining it to text before it; an attribute
// block right after an inline other than text ({width=50%} after a
// picture, {.Style} after emphasis, {#id} after a change, {=latex}
// after a code span) goes onto that inline, as in Djot.
func addText(out []model.Inline, s string) []model.Inline {
	if s == "" {
		return out
	}
	if len(out) > 0 && strings.HasPrefix(s, "{") {
		last := &out[len(out)-1]
		switch last.Kind {
		case model.Text, model.SoftBreak, model.HardBreak:
		default:
			if a, format, n, ok := djot.ParseAttr(s); ok {
				switch {
				case format != "" && last.Kind == model.CodeSpan:
					last.Kind, last.URL = model.RawInline, format
				case format == "":
					last.Attr = mergeAttr(last.Attr, a)
					if last.Kind == model.Insert && len(out) > 1 && out[len(out)-2].Subst {
						out[len(out)-2].Attr = last.Attr // a substitution's go on both halves
					}
				default:
					n = 0
				}
				s = s[n:]
				if s == "" {
					return out
				}
			}
		}
	}
	if len(out) > 0 && out[len(out)-1].Kind == model.Text {
		out[len(out)-1].Text += s
		return out
	}
	return append(out, model.T(s))
}
