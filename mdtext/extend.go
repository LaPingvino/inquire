package mdtext

import (
	"bytes"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"

	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/model"
)

// pandoc's ~sub~ and ^super^: one mark, no unescaped space inside, on
// one line. (~~x~~ stays GFM's strikethrough.)

var kindSubSup = ast.NewNodeKind("SubSup")

type subSupNode struct {
	ast.BaseInline
	sup  bool
	text string
}

func (n *subSupNode) Kind() ast.NodeKind { return kindSubSup }

func (n *subSupNode) Dump(src []byte, level int) { ast.DumpHelper(n, src, level, nil, nil) }

type subSupParser struct{}

func (subSupParser) Trigger() []byte { return []byte{'~', '^'} }

func (subSupParser) Parse(_ ast.Node, block text.Reader, _ parser.Context) ast.Node {
	line, _ := block.PeekLine()
	if len(line) < 3 {
		return nil
	}
	mark := line[0]
	if line[1] == mark || line[1] == ' ' || block.PrecendingCharacter() == rune(mark) {
		return nil
	}
	var sb strings.Builder
	for i := 1; i < len(line); i++ {
		switch c := line[i]; {
		case c == '\\' && i+1 < len(line) && line[i+1] != '\n':
			i++
			sb.WriteByte(line[i])
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			return nil
		case c == mark:
			if i+1 < len(line) && line[i+1] == mark {
				return nil
			}
			block.Advance(i + 1)
			return &subSupNode{sup: mark == '^', text: sb.String()}
		default:
			sb.WriteByte(c)
		}
	}
	return nil
}

func (subSupParser) CloseBlock(ast.Node, parser.Context) {}

// The escaped brackets and brace stand in as private-use characters
// until the spans are found, so that \[x\]{.a} stays text.
const (
	escOpen  = '\uE000'
	escClose = '\uE001'
	escBrace = '\uE002'
	escAmp   = '\uE003' // \&amp; is no entity
)

var (
	hideEscapes = strings.NewReplacer(`\\`, `\\`, `\[`, string(escOpen), `\]`, string(escClose), `\{`, string(escBrace), `\&`, string(escAmp))
	showEscapes = strings.NewReplacer(string(escOpen), "[", string(escClose), "]", string(escBrace), "{", string(escAmp), "&")
)

// finish finds pandoc's bracketed spans ([text]{.Style}) in the blocks'
// inlines and puts the escaped brackets back.
func finish(bs []*model.Block) {
	model.Walk(bs, func(b, _ *model.Block) bool {
		b.Inlines = noteRefs(spans(b.Inlines))
		for _, r := range b.Rows {
			for i := range r {
				r[i] = noteRefs(spans(r[i]))
			}
		}
		return true
	})
	model.WalkInlines(bs, func(in *model.Inline) {
		in.Text = showEscapes.Replace(in.Text)
	})
}

// spans turns [text]{attrs} into Span inlines, inner ones first.
func spans(ins []model.Inline) []model.Inline {
	for i := range ins {
		if len(ins[i].Children) > 0 {
			ins[i].Children = spans(ins[i].Children)
		}
	}
	from := 0
	for {
		j, k, a, n, ok := spanClose(ins, from)
		if !ok {
			return ins
		}
		oi, ok2 := spanOpen(ins, j, k)
		if !ok2 {
			from = j + 1
			continue
		}
		ins = splice(ins, oi, j, k, a, n)
		from = 0
	}
}

// spanClose finds "]{attrs}" in a text inline from index from on: the
// inline, the ] in it, the attributes and their length.
func spanClose(ins []model.Inline, from int) (j, k int, a model.Attr, n int, ok bool) {
	for j = from; j < len(ins); j++ {
		if ins[j].Kind != model.Text {
			continue
		}
		t := ins[j].Text
		for off := 0; ; {
			k = strings.Index(t[off:], "]{")
			if k < 0 {
				break
			}
			k += off
			if a, format, n, ok := djot.ParseAttr(t[k+1:]); ok && format == "" {
				return j, k, a, n, true
			}
			off = k + 1
		}
	}
	return 0, 0, model.Attr{}, 0, false
}

// spanOpen finds the [ that the ] at ins[j].Text[k] closes.
func spanOpen(ins []model.Inline, j, k int) (spanAt, bool) {
	depth := 0
	for i := j; i >= 0; i-- {
		if ins[i].Kind != model.Text {
			continue
		}
		t := ins[i].Text
		end := len(t)
		if i == j {
			end = k
		}
		for p := end - 1; p >= 0; p-- {
			switch t[p] {
			case ']':
				depth++
			case '[':
				if depth == 0 {
					return spanAt{i, p}, true
				}
				depth--
			}
		}
	}
	return spanAt{}, false
}

type spanAt struct{ inline, at int }

// splice makes the span from the [ at o to the ] at ins[j].Text[k],
// its attributes n bytes after the ].
func splice(ins []model.Inline, o spanAt, j, k int, a model.Attr, n int) []model.Inline {
	var out []model.Inline
	out = append(out, ins[:o.inline]...)
	if pre := ins[o.inline].Text[:o.at]; pre != "" {
		out = append(out, model.T(pre))
	}
	var inner []model.Inline
	if o.inline == j {
		if s := ins[j].Text[o.at+1 : k]; s != "" {
			inner = append(inner, model.T(s))
		}
	} else {
		if s := ins[o.inline].Text[o.at+1:]; s != "" {
			inner = append(inner, model.T(s))
		}
		inner = append(inner, ins[o.inline+1:j]...)
		if s := ins[j].Text[:k]; s != "" {
			inner = append(inner, model.T(s))
		}
	}
	out = append(out, model.Inline{Kind: model.Span, Attr: a, Children: inner})
	if rest := ins[j].Text[k+1+n:]; rest != "" {
		out = append(out, model.T(rest))
	}
	return append(out, ins[j+1:]...)
}

// braceNode is what braceParser reads: CriticMarkup ({++ ++} {-- --}
// {~~ ~> ~~} {== ==} {>> <<}), a {{field}}, or Djot's {-strike-}; its
// inside as written, read later.
type braceNode struct {
	ast.BaseInline
	open, inner string
}

var kindBrace = ast.NewNodeKind("Brace")

func (n *braceNode) Kind() ast.NodeKind { return kindBrace }

func (n *braceNode) Dump(src []byte, level int) { ast.DumpHelper(n, src, level, nil, nil) }

var braceClose = map[string]string{
	"{{": "}}", "{++": "++}", "{--": "--}", "{~~": "~~}", "{==": "==}", "{>>": "<<}",
	"{-": "-}", "{_": "_}", "{*": "*}",
}

// braceParser reads the brace openers; one runs on within its paragraph
// across lines (a field stays on one line), before emphasis and GFM's
// ~~strike~~ see its marks.
type braceParser struct{}

func (braceParser) Trigger() []byte { return []byte{'{'} }

func (braceParser) Parse(_ ast.Node, block text.Reader, _ parser.Context) ast.Node {
	line, _ := block.PeekLine()
	open := ""
	for _, o := range []string{"{{", "{++", "{--", "{~~", "{==", "{>>", "{-", "{_", "{*"} {
		if bytes.HasPrefix(line, []byte(o)) {
			open = o
			break
		}
	}
	if open == "" {
		// an attribute block, read from the source as it is, so that
		// goldmark does not undo the escapes in its quoted values
		if _, _, n, ok := djot.ParseAttr(string(line)); ok {
			block.Advance(n)
			return &attrNode{text: string(line[:n])}
		}
		return nil
	}
	cl := []byte(braceClose[open])
	l0, s0 := block.Position()
	var inner []byte
	cur := line[len(open):]
	for first := true; ; first = false {
		if i := bytes.Index(cur, cl); i >= 0 {
			inner = append(inner, cur[:i]...)
			if first {
				block.Advance(len(open) + i + len(cl))
			} else {
				block.Advance(i + len(cl))
			}
			return &braceNode{open: open, inner: string(inner)}
		}
		if open == "{{" {
			return nil
		}
		inner = append(inner, cur...)
		block.AdvanceLine()
		next, _ := block.PeekLine()
		if next == nil {
			block.SetPosition(l0, s0)
			return nil
		}
		cur = next
	}
}

func (braceParser) CloseBlock(ast.Node, parser.Context) {}

// spanOpenParser takes the [ that opens a [span]{attrs} (its ] later on
// the line followed by attributes) and that ] as text, before goldmark's link
// parser sees it: spans are made from text afterwards, and goldmark
// measures its 999-byte link label limit from the oldest open [, so a
// long span would turn the links and pictures in it back into text.
type spanOpenParser struct{}

func (spanOpenParser) Trigger() []byte { return []byte{'[', ']'} }

func (spanOpenParser) Parse(_ ast.Node, block text.Reader, _ parser.Context) ast.Node {
	line, seg := block.PeekLine()
	if line[0] == '[' && !opensSpan(line) || line[0] == ']' && !attrsAt(line[1:]) {
		return nil
	}
	block.Advance(1)
	return ast.NewTextSegment(text.NewSegment(seg.Start, seg.Start+1))
}

// opensSpan tells whether the [ at line[0] closes later on the line
// with ]{attributes}.
func opensSpan(line []byte) bool {
	depth := 0
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '\\':
			i++
		case '`':
			n := 1
			for i+n < len(line) && line[i+n] == '`' {
				n++
			}
			if end := bytes.Index(line[i+n:], line[i:i+n]); end >= 0 {
				i += n + end + n - 1
			} else {
				i += n - 1
			}
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return attrsAt(line[i+1:])
			}
		}
	}
	return false
}

// attrsAt tells whether s starts with {attributes} (not {=format}).
func attrsAt(s []byte) bool {
	if len(s) == 0 || s[0] != '{' {
		return false
	}
	_, format, _, ok := djot.ParseAttr(string(s))
	return ok && format == ""
}

func (spanOpenParser) CloseBlock(ast.Node, parser.Context) {}

// attrNode is {attributes} as written; conversion puts it on the inline
// before it or makes a span of [text] before it, as in Djot.
type attrNode struct {
	ast.BaseInline
	text string
}

var kindAttr = ast.NewNodeKind("Attr")

func (n *attrNode) Kind() ast.NodeKind { return kindAttr }

func (n *attrNode) Dump(src []byte, level int) {
	ast.DumpHelper(n, src, level, map[string]string{"text": n.text}, nil)
}

// mathNode is pandoc's $math$ or $$display math$$, kept with its
// dollars as raw LaTeX (as the office readers keep an equation).
type mathNode struct {
	ast.BaseInline
	text string
}

var kindMath = ast.NewNodeKind("Math")

func (n *mathNode) Kind() ast.NodeKind { return kindMath }

func (n *mathNode) Dump(src []byte, level int) { ast.DumpHelper(n, src, level, nil, nil) }

// mathParser reads pandoc's tex_math_dollars: $ right before a
// non-space, its closing $ right after a non-space and not before a
// digit; $$…$$ may run across lines.
type mathParser struct{}

func (mathParser) Trigger() []byte { return []byte{'$'} }

func (mathParser) Parse(_ ast.Node, block text.Reader, _ parser.Context) ast.Node {
	line, _ := block.PeekLine()
	if bytes.HasPrefix(line, []byte("$$")) {
		return displayMath(block, line)
	}
	if len(line) < 3 || line[1] == ' ' || line[1] == '\t' || line[1] == '\n' || line[1] == '$' {
		return nil
	}
	for i := 1; i < len(line); i++ {
		switch line[i] {
		case '\\':
			i++
		case '\n':
			return nil
		case '$':
			if line[i-1] == ' ' || line[i-1] == '\t' || i+1 < len(line) && line[i+1] >= '0' && line[i+1] <= '9' {
				continue
			}
			block.Advance(i + 1)
			return &mathNode{text: string(line[:i+1])}
		}
	}
	return nil
}

// displayMath is $$…$$, across lines if need be.
func displayMath(block text.Reader, line []byte) ast.Node {
	l0, s0 := block.Position()
	var inner []byte
	cur := line[2:]
	for first := true; ; first = false {
		if i := bytes.Index(cur, []byte("$$")); i >= 0 {
			inner = append(inner, cur[:i]...)
			if strings.TrimSpace(string(inner)) == "" {
				block.SetPosition(l0, s0)
				return nil
			}
			if first {
				block.Advance(2 + i + 2)
			} else {
				block.Advance(i + 2)
			}
			return &mathNode{text: "$$" + string(inner) + "$$"}
		}
		inner = append(inner, cur...)
		block.AdvanceLine()
		next, _ := block.PeekLine()
		if next == nil {
			block.SetPosition(l0, s0)
			return nil
		}
		cur = next
	}
}

func (mathParser) CloseBlock(ast.Node, parser.Context) {}

var noteRefRE = regexp.MustCompile(`\[\^([^\]\s\[^]+)\]`)

// noteRefs makes [^label] in text a note reference, as Djot reads it,
// when goldmark did not (the note has no definition).
func noteRefs(ins []model.Inline) []model.Inline {
	var out []model.Inline
	for _, in := range ins {
		if len(in.Children) > 0 {
			in.Children = noteRefs(in.Children)
		}
		if in.Kind != model.Text || !strings.Contains(in.Text, "[^") {
			out = append(out, in)
			continue
		}
		t := in.Text
		for {
			m := noteRefRE.FindStringSubmatchIndex(t)
			if m == nil {
				break
			}
			if m[0] > 0 {
				out = append(out, model.T(t[:m[0]]))
			}
			out = append(out, model.Inline{Kind: model.NoteRef, Text: t[m[2]:m[3]]})
			t = t[m[1]:]
		}
		if t != "" {
			out = append(out, model.T(t))
		}
	}
	return out
}
