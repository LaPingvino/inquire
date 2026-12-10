package markdown

import (
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/util"

	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/model"
)

// conv turns goldmark's tree into blocks and inlines.
type conv struct {
	src    []byte
	slides bool
	notes  map[int]string // footnote index → label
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

func (c *conv) blocks(n ast.Node) []*model.Block {
	var out []*model.Block
	for k := n.FirstChild(); k != nil; k = k.NextSibling() {
		out = append(out, c.block(k)...)
	}
	return out
}

//nolint:gocyclo // one case a kind of node
func (c *conv) block(n ast.Node) []*model.Block {
	switch n := n.(type) {
	case *ast.Heading:
		return []*model.Block{{Kind: model.Heading, Level: n.Level, Inlines: c.inlines(n), Attr: attrOf(n)}}
	case *ast.Paragraph, *ast.TextBlock:
		ins := c.inlines(n)
		if len(ins) == 0 {
			return nil
		}
		return []*model.Block{{Kind: model.Para, Inlines: ins}}
	case *ast.ThematicBreak:
		return []*model.Block{{Kind: model.Break}}
	case *ast.FencedCodeBlock:
		b := &model.Block{Kind: model.Code, Text: c.lines(n)}
		if n.Info != nil {
			b.Lang, b.Attr = codeInfo(string(n.Info.Segment.Value(c.src)))
		}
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
	case *east.FootnoteList:
		var out []*model.Block
		for f := n.FirstChild(); f != nil; f = f.NextSibling() {
			if fn, ok := f.(*east.Footnote); ok {
				out = append(out, &model.Block{Kind: model.Footnote, Label: string(fn.Ref), Children: c.blocks(fn)})
			}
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
			if len(a.Classes) > 0 {
				a.Classes = a.Classes[1:]
			}
			return lang, a
		}
	}
	lang, _, _ := strings.Cut(info, " ")
	return lang, model.Attr{}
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
			return []*model.Block{{Kind: model.Div, Attr: model.Attr{Classes: []string{"notes"}}, Children: Blocks(inner, false)}}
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
			}
			row = append(row, ins)
		}
		b.Rows = append(b.Rows, row)
	}
	return b
}

// attrOf is a node's attributes ({#id .class key=value} on a heading).
func attrOf(n ast.Node) model.Attr {
	var a model.Attr
	for _, at := range n.Attributes() {
		v := ""
		switch x := at.Value.(type) {
		case []byte:
			v = string(x)
		case string:
			v = x
		}
		switch string(at.Name) {
		case "id":
			a.ID = v
		case "class":
			a.Classes = append(a.Classes, strings.Fields(v)...)
		default:
			a.KV = append(a.KV, model.KV{Key: string(at.Name), Value: v})
		}
	}
	return a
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
	}
	for k := n.FirstChild(); k != nil; k = k.NextSibling() {
		out = c.inline(out, k)
	}
	return out
}

// addText appends text, joining it to text before it; an attribute
// block right after a picture, link or code span ({width=50%}, {=latex})
// goes onto that inline.
func addText(out []model.Inline, s string) []model.Inline {
	if s == "" {
		return out
	}
	if len(out) > 0 && strings.HasPrefix(s, "{") {
		last := &out[len(out)-1]
		if last.Kind == model.Image || last.Kind == model.Link || last.Kind == model.CodeSpan {
			if a, format, n, ok := djot.ParseAttr(s); ok {
				switch {
				case format != "" && last.Kind == model.CodeSpan:
					last.Kind, last.URL = model.RawInline, format
				case format == "":
					last.Attr = mergeAttr(last.Attr, a)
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
