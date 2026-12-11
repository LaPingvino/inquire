package sexpr

import (
	"strings"

	"github.com/LaPingvino/inquire/model"
)

// Normalize is a copy of a tree with what no writer can see, or what
// Djot cannot say, made one form, for comparing a reader's tree with
// the one its Djot text parses to (docs/DESIGN.md §3.8). Each rule is a
// place a difference is let through, so there are few, and each is
// listed here:
//
//  1. text runs side by side with nothing set but their text are one
//     run, and an empty one is none (Djot writes them as one string);
//  2. a soft break right after a hard break is none (the hard break
//     ends the line already);
//  3. line breaks at the end of a block's text are none, and spaces at
//     its start and end, and a paragraph left with nothing in it (Djot
//     has no way to say them: "\" there is text, a paragraph's edges
//     are trimmed, an empty one is no paragraph);
//  4. a table's alignment that leaves every column as it is, is none;
//  5. a list with an item of more than one block is loose (Djot's
//     definition: the blocks are apart, so the list is), and a list of
//     one item of one block is tight (no blank line can say otherwise);
//  6. a line break in a heading or a table cell is a space (they are one
//     line in Djot);
//  7. a list with no items is none (Djot has no empty list);
//  8. a code or raw block's text ends with one line end, its trailing
//     blank lines none (a fence closes on its own line);
//  9. adjacent emphasis, strong, sub, superscript or code of one kind
//     without attributes are one (model.Joined).
//
// The source range (Src) and a heading's automatic id (AutoID) are
// derived, not written, so they need no rule.
func Normalize(bs []*model.Block) []*model.Block {
	out := dropEmpty(model.CloneBlocks(bs))
	model.Walk(out, func(b, _ *model.Block) bool {
		if b.Kind == model.Heading {
			b.Inlines = oneLine(b.Inlines)
		}
		b.Inlines = edges(mergeText(b.Inlines))
		for _, r := range b.Rows {
			for i := range r {
				r[i] = edges(mergeText(oneLine(r[i])))
			}
		}
		if b.Kind == model.Code || b.Kind == model.Raw {
			if b.Text = strings.TrimRight(b.Text, " \t\r\n"); b.Text != "" {
				b.Text += "\n"
			}
		}
		if strings.Join(b.Align, "") == "" {
			b.Align = nil
		}
		if b.Kind == model.List {
			for _, it := range b.Children {
				if len(it.Children) > 1 {
					b.Loose = true
				}
			}
			if len(b.Children) == 1 && len(b.Children[0].Children) <= 1 {
				b.Loose = false // no blank line can make it loose
			}
		}
		return true
	})
	return out
}

// dropEmpty leaves out paragraphs with nothing in them, at any depth.
func dropEmpty(bs []*model.Block) []*model.Block {
	var out []*model.Block
	for _, b := range bs {
		if b.Kind == model.Para && b.Attr.Empty() && len(edges(mergeText(b.Inlines))) == 0 ||
			b.Kind == model.List && len(b.Children) == 0 {
			continue
		}
		b.Children = dropEmpty(b.Children)
		out = append(out, b)
	}
	return out
}

// oneLine makes line breaks spaces, at any depth.
func oneLine(ins []model.Inline) []model.Inline {
	for i := range ins {
		if ins[i].Kind == model.HardBreak || ins[i].Kind == model.SoftBreak {
			ins[i] = model.T(" ")
		}
		ins[i].Children = oneLine(ins[i].Children)
	}
	return ins
}

func plain(in model.Inline) bool {
	return in.Kind == model.Text && in.Attr.Empty() && len(in.Children) == 0 && in.URL == "" && in.Title == "" && !in.Subst
}

func mergeText(ins []model.Inline) []model.Inline {
	var out []model.Inline
	for _, in := range model.Joined(ins) {
		in.Children = mergeText(in.Children)
		switch n := len(out); {
		case plain(in) && in.Text == "":
			continue
		case plain(in) && n > 0 && plain(out[n-1]):
			out[n-1].Text += in.Text
			continue
		case in.Kind == model.SoftBreak && n > 0 && out[n-1].Kind == model.HardBreak:
			continue
		}
		out = append(out, in)
	}
	return out
}

// edges drops a block's trailing line breaks and the spaces at its
// text's start and end.
func edges(ins []model.Inline) []model.Inline {
	for len(ins) > 0 {
		last := ins[len(ins)-1]
		switch {
		case last.Kind == model.HardBreak || last.Kind == model.SoftBreak:
			ins = ins[:len(ins)-1]
			continue
		case plain(last) && strings.TrimRight(last.Text, " ") != last.Text:
			ins[len(ins)-1].Text = strings.TrimRight(last.Text, " ")
			if ins[len(ins)-1].Text == "" {
				ins = ins[:len(ins)-1]
			}
			continue
		}
		break
	}
	for len(ins) > 0 && plain(ins[0]) && strings.TrimLeft(ins[0].Text, " ") != ins[0].Text {
		ins[0].Text = strings.TrimLeft(ins[0].Text, " ")
		if ins[0].Text == "" {
			ins = ins[1:]
		}
	}
	return ins
}

// TreeDiff is the first difference of two trees as Normalize compares
// them, as one structural path ("" when they are the same).
func TreeDiff(a, b []*model.Block) string {
	return Diff(DocNode(Normalize(a)), DocNode(Normalize(b)))
}

// DocNode is blocks as (doc …).
func DocNode(bs []*model.Block) Node {
	return L(append([]Node{Sym("doc")}, Blocks(bs)...)...)
}
