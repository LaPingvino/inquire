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
		// a link whose address has a _ in emphasis: the _ closed it
		"link in emphasis": {para(emph(T("Press. "), model.Inline{Kind: model.Link, URL: "./ISBN_(identifier)", Title: "ISBN (identifier)",
			Attr: model.Attr{ID: "mw_1"}, Children: []model.Inline{T("ISBN")}}, T(" x")))},
		// a paragraph of a no-break space was read as a blank line
		"no-break space alone": {para(T("\u00a0")), para(T("b"))},
		// code in a footnote lost its own indentation
		"code in a note": {para(T("a"), model.Inline{Kind: model.NoteRef, Text: "1"}),
			{Kind: model.Footnote, Label: "1", Children: []*model.Block{para(T("x")), {Kind: model.Code, Text: "  { <code> }\n  y\n"}}}},
		"code in an item": {{Kind: model.List, Marker: "-", Children: []*model.Block{{Kind: model.Item, Children: []*model.Block{{Kind: model.Code, Text: "  indented\nnot\n"}}}}}},
		// a line break in a heading or a cell was written "\ ", read as text
		"break in a heading": {{Kind: model.Heading, Level: 1, Inlines: []model.Inline{T("THE KING"), hard, T("OR")}}},
		"break in a cell":    {{Kind: model.Table, Rows: [][][]model.Inline{{{T("Hydrogen &"), hard, T("alkali")}, {strong(T("x"), hard)}}}}},
		// CSS in a class attribute, an id that is no name: written as values
		"odd class and id": {{Kind: model.Para, Attr: model.Attr{Classes: []string{"Lead", "font-family:'Comic", "Sans"}, ID: "a b"}, Inlines: []model.Inline{T("x")}}},
		// a Windows path with a space as a link's address lost its backslashes
		"backslashes in an address": {para(model.Inline{Kind: model.Link, URL: `..\..\SAUCES\Dip, Caesar (1).doc`, Children: []model.Inline{T("dip")}})},
		// a line of a no-break space inside a paragraph is text, not a blank line
		"no-break space line": {para(T("a"), soft, T("\u00a0"), soft, T("b"))},
		// a ] in an address closed the span around the link
		"bracket in an address": {para(model.Inline{Kind: model.Span, Attr: model.Attr{ID: "r"}, Children: []model.Inline{{Kind: model.Link, URL: "#note-]x-1", Children: []model.Inline{T("1")}}}})},
		// emphasis inside emphasis, not at its edge: _a _b_ c_ closed early
		"emph mid emph": {para(emph(T("Stipp (2017). "), emph(T("A Most Elegant Equation")), T(". Basic.")))},
		// two superscripts side by side: ^\[^^x^ read as one with "[^"
		"sup beside sup": {para(T("a"), model.Inline{Kind: model.Sup, Children: []model.Inline{T("[")}}, model.Inline{Kind: model.Sup, Children: []model.Inline{T("1]")}})},
		// code with a space at both edges lost them: the parser takes one off each
		"code with spaces": {para(T("a "), model.Inline{Kind: model.CodeSpan, Text: " + "}, T(" b"))},
		// an escaped backtick in a cell opened a code span over the next |
		"backtick in a cell": {{Kind: model.Table, Rows: [][][]model.Inline{{{T("` U+0060")}, {T("block")}, {model.Inline{Kind: model.CodeSpan, Text: "0"}}}}}},
		// two code spans side by side: `a``b` read as one span "a``b"
		"code beside code": {para(model.Inline{Kind: model.CodeSpan, Text: "f"}, model.Inline{Kind: model.CodeSpan, Text: "()"})},
		// a comment and its reply on the same words: a mark in a mark
		"mark in mark": {para(model.Inline{Kind: model.Mark, Children: []model.Inline{{Kind: model.Mark, Children: []model.Inline{T("x")}}}},
			model.Inline{Kind: model.Comment, Text: "c"}, model.Inline{Kind: model.Comment, Text: "reply"})},
	} {
		if d := sexpr.TreeDiff(bs, Parse(Write(bs)).Blocks); d != "" {
			t.Errorf("%s: %q: %s", name, Write(bs), d)
		}
	}
}
