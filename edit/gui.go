package edit

import (
	"fmt"
	"sort"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

// GUI node operations (docs/gui-design.md slice 1): the structured
// editor's whole vocabulary over top-level blocks, by index. Every
// operation splices the bytes of the block it touches and nothing
// else, so unedited blocks — and the front matter, link definitions
// and blank lines between blocks — stay byte-identical. That is the
// hard rule made mechanical: the GUI never invents a representation
// the source can't say, and it never reserialises what it didn't
// change. Retyping or restyling a block rewrites that one block in
// canonical form; its neighbours are untouched.

// GUIBlock is one top-level block as the editor shows it.
type GUIBlock struct {
	Index   int    `json:"index"`
	Address string `json:"address"`
	Kind    string `json:"kind"`
	Level   int    `json:"level,omitempty"`
	Style   string `json:"style,omitempty"`
	Label   string `json:"label,omitempty"` // a footnote's
	Depth   int    `json:"depth"`
	Text    string `json:"text"`   // plain text, for labels and outline
	Source  string `json:"source"` // the block's bytes as written
}

// GUIBlocks lists the top-level blocks with their exact source.
func GUIBlocks(b *bundle.Bundle) []GUIBlock {
	addrs := Addresses(b.Doc)
	out := make([]GUIBlock, 0, len(b.Doc.Blocks))
	depth := 0
	for i, bl := range b.Doc.Blocks {
		if bl.Kind == model.Heading {
			depth = bl.Level - 1
		}
		d := depth
		if bl.Kind != model.Heading {
			d = depth + 1
		}
		out = append(out, GUIBlock{
			Index: i, Address: addrs[i], Kind: bl.Kind.String(),
			Level: bl.Level, Style: bl.Attr.Style(), Label: bl.Label,
			Depth: d, Text: strings.Join(strings.Fields(model.BlockText(bl)), " "),
			Source: b.Content[bl.Src.Start:bl.Src.End],
		})
	}
	return out
}

// GUIStyles is the paragraph style names the document's sheet knows,
// for the style picker (the document's own and the defaults').
func GUIStyles(b *bundle.Bundle) []string {
	var out []string
	if b.Styles != nil {
		for name := range b.Styles.Paragraph {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

func guiBlock(b *bundle.Bundle, i int) (*model.Block, error) {
	if i < 0 || i >= len(b.Doc.Blocks) {
		return nil, fmt.Errorf("%w: block %d of %d", ErrNotFound, i, len(b.Doc.Blocks))
	}
	return b.Doc.Blocks[i], nil
}

// GUISet replaces block i's bytes with text (one block or more, as
// written — attributes included, so removing an attribute line in
// the editor removes it). Empty text deletes the block.
func GUISet(b *bundle.Bundle, i int, text string) error {
	if _, err := guiBlock(b, i); err != nil {
		return err
	}
	text = strings.Trim(text, "\n")
	if strings.TrimSpace(text) == "" {
		return GUIDelete(b, i)
	}
	splice(b, i, text)
	return nil
}

// GUIInsert adds text's blocks after block i (before it when after
// is false; at the end when i is -1, at the start when i is -2).
func GUIInsert(b *bundle.Bundle, i int, after bool, text string) error {
	text = strings.Trim(text, "\n")
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("nothing to insert")
	}
	switch i {
	case -1:
		Append(b, text)
		return nil
	case -2:
		if len(b.Doc.Blocks) == 0 {
			Append(b, text)
			return nil
		}
		i, after = 0, false
	}
	bl, err := guiBlock(b, i)
	if err != nil {
		return err
	}
	r := bl.Src
	if after {
		b.Content = b.Content[:r.End] + "\n\n" + text + b.Content[r.End:]
	} else {
		b.Content = b.Content[:r.Start] + text + "\n\n" + b.Content[r.Start:]
	}
	b.Reparse()
	return nil
}

// GUIDelete removes block i and the blank lines after it.
func GUIDelete(b *bundle.Bundle, i int) error {
	if _, err := guiBlock(b, i); err != nil {
		return err
	}
	return Delete(b, Addresses(b.Doc)[i])
}

// GUIMove swaps block i with its neighbour (dir -1 up, +1 down).
// Both blocks keep their exact bytes; the text between them (blank
// lines, a link definition) stays where it was.
func GUIMove(b *bundle.Bundle, i, dir int) error {
	j := i + dir
	if dir != -1 && dir != 1 {
		return fmt.Errorf("move direction %d: want -1 or 1", dir)
	}
	a, err := guiBlock(b, i)
	if err != nil {
		return err
	}
	c, err := guiBlock(b, j)
	if err != nil {
		return err
	}
	if j < i {
		a, c = c, a
	}
	b.Content = b.Content[:a.Src.Start] +
		b.Content[c.Src.Start:c.Src.End] +
		b.Content[a.Src.End:c.Src.Start] +
		b.Content[a.Src.Start:a.Src.End] +
		b.Content[c.Src.End:]
	b.Reparse()
	return nil
}

// GUIRetype changes block i's kind: "paragraph", "heading" (with
// level 1–6), "quote" or "list". Only conversions the source can
// say without losing text are offered; anything else is an error
// naming the way out (edit the block's source), and changes nothing.
// The block's attributes (id, style, keys) carry over.
func GUIRetype(b *bundle.Bundle, i int, kind string, level int) error {
	bl, err := guiBlock(b, i)
	if err != nil {
		return err
	}
	nb, err := retype(bl, kind, level)
	if err != nil {
		return err
	}
	if nb == bl {
		return nil
	}
	splice(b, i, b.WriteBlock(nb))
	return nil
}

func retype(bl *model.Block, kind string, level int) (*model.Block, error) {
	keep := func(nb *model.Block) *model.Block {
		nb.Attr = bl.Attr
		return nb
	}
	// inlinesOf is the block's own text where it has one directly,
	// or a single wrapped paragraph's (a one-paragraph quote, list
	// item or footnote unwraps; more structure than that stays).
	inlinesOf := func() ([]model.Inline, bool) {
		switch bl.Kind {
		case model.Para, model.Heading:
			return bl.Inlines, true
		case model.Quote, model.Footnote:
			if len(bl.Children) == 1 && bl.Children[0].Kind == model.Para {
				return bl.Children[0].Inlines, true
			}
		case model.List:
			if len(bl.Children) == 1 && len(bl.Children[0].Children) == 1 &&
				bl.Children[0].Children[0].Kind == model.Para {
				return bl.Children[0].Children[0].Inlines, true
			}
		}
		return nil, false
	}
	switch kind {
	case "paragraph":
		if bl.Kind == model.Para {
			return bl, nil
		}
		if ins, ok := inlinesOf(); ok {
			return keep(&model.Block{Kind: model.Para, Inlines: ins}), nil
		}
	case "heading":
		if level < 1 || level > 6 {
			return nil, fmt.Errorf("heading level %d: want 1–6", level)
		}
		if bl.Kind == model.Heading && bl.Level == level {
			return bl, nil
		}
		if ins, ok := inlinesOf(); ok {
			return keep(&model.Block{Kind: model.Heading, Level: level, Inlines: ins}), nil
		}
	case "quote":
		if bl.Kind == model.Quote {
			return bl, nil
		}
		if ins, ok := inlinesOf(); ok {
			return keep(&model.Block{Kind: model.Quote, Children: []*model.Block{
				{Kind: model.Para, Inlines: ins}}}), nil
		}
	case "list":
		if bl.Kind == model.List {
			return bl, nil
		}
		if ins, ok := inlinesOf(); ok {
			return keep(&model.Block{Kind: model.List, Marker: "-", Children: []*model.Block{
				{Kind: model.Item, Children: []*model.Block{
					{Kind: model.Para, Inlines: ins}}}}}), nil
		}
	default:
		return nil, fmt.Errorf("block type %q: want paragraph, heading, quote or list", kind)
	}
	return nil, fmt.Errorf("a %s with this much structure does not become a %s without losing text: edit its source instead",
		bl.Kind, kind)
}

// GUIStyle sets block i's paragraph style ("" clears it), keeping
// its other attributes. Only that block is rewritten.
func GUIStyle(b *bundle.Bundle, i int, style string) error {
	bl, err := guiBlock(b, i)
	if err != nil {
		return err
	}
	if bl.Attr.Style() == style {
		return nil
	}
	nb := *bl
	nb.Attr = bl.Attr
	nb.Attr.Classes = append([]string{}, bl.Attr.Classes...)
	nb.Attr.KV = append([]model.KV{}, bl.Attr.KV...)
	nb.Attr.SetStyle(style)
	splice(b, i, b.WriteBlock(&nb))
	return nil
}
