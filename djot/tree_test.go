package djot

import (
	"testing"

	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/sexpr"
)

// Trees the corpus's identity check found read back wrong from their
// Djot (docs/DESIGN.md §3.8): written and parsed, each is the same tree
// (as sexpr.Normalize compares them).
func TestTreesReadBack(t *testing.T) {
	T := model.T
	hard := model.Inline{Kind: model.HardBreak}
	soft := model.Inline{Kind: model.SoftBreak}
	emph := func(c ...model.Inline) model.Inline { return model.Inline{Kind: model.Emph, Children: c} }
	strong := func(c ...model.Inline) model.Inline { return model.Inline{Kind: model.Strong, Children: c} }
	para := func(ins ...model.Inline) *model.Block { return &model.Block{Kind: model.Para, Inlines: ins} }
	for name, bs := range map[string][]*model.Block{
		// LaTeX's \\ at a line's end: the soft break after it ended the paragraph
		"hard then soft": {para(T("a"), hard, soft, T("b"))},
		// a break at a paragraph's end was written \ and read as text
		"break at the end": {para(T("a"), hard), para(T("b"))},
		// <i><i>x</i></i> was written __x__, which is text
		"emph in emph":     {para(emph(emph(T("The Inferno"))))},
		"strong in strong": {para(T("a "), strong(strong(T("b")), T(" c")))},
		// a cell of a no-break space was read empty
		"no-break space in a cell": {{Kind: model.Table, Rows: [][][]model.Inline{{{T("\u00a0")}, {T("a\u00a0")}}}}},
		// alignment without a header row was left out
		"aligned, no header": {{Kind: model.Table, Align: []string{"", "center"}, Rows: [][][]model.Inline{{{T("a")}, {T("b")}}, {{T("c")}, {T("d")}}}}},
		"aligned, header":    {{Kind: model.Table, Header: true, Align: []string{"right", ""}, Rows: [][][]model.Inline{{{T("a")}, {T("b")}}, {{T("c")}, {T("d")}}}}},
		// strong text starting with an escaped star ended there: *\**
		"escape first in strong": {para(strong(T("* Nukta is optional.")), T(" b "), emph(T("_x")))},
		// a comment and its reply on the same words: a mark in a mark
		"mark in mark": {para(model.Inline{Kind: model.Mark, Children: []model.Inline{{Kind: model.Mark, Children: []model.Inline{T("x")}}}},
			model.Inline{Kind: model.Comment, Text: "c"}, model.Inline{Kind: model.Comment, Text: "reply"})},
	} {
		if d := sexpr.TreeDiff(bs, Parse(Write(bs)).Blocks); d != "" {
			t.Errorf("%s: %q: %s", name, Write(bs), d)
		}
	}
}
