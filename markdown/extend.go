package markdown

import (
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
		b.Inlines = spans(b.Inlines)
		for _, r := range b.Rows {
			for i := range r {
				r[i] = spans(r[i])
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
