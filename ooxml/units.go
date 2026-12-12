package ooxml

import (
	"fmt"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
)

// unit is what one body element holds: a paragraph (a heading, a code
// block, a list item, a quoted paragraph), a table, a break, or a raw
// passthrough block. A top-level block is one unit or more (a list one
// per item paragraph, a quote one per paragraph).
type unit struct {
	b       *model.Block
	top     *model.Block
	level   int // list level; -1 outside lists
	ordered bool
	cont    bool // a list item's second or later paragraph
	quote   bool
	qstyle  string       // a quote's own style (its class), for its paragraphs
	list    *model.Block // the top-level list the item is in
	own     *model.Block // the list the item is an item of (list or a sublist in it)
	id      string       // the bookmark the element carries
	keep    string       // the keep of the div it is in (office.DivKeep)
}

// unitsOf lays a top-level block out as body elements.
func unitsOf(top *model.Block) []unit {
	var out []unit
	var walk func(b *model.Block, u unit)
	walk = func(b *model.Block, u unit) {
		if isFrame(b) || isGrid(b) || model.IsTOC(b) { // a frame (its drawing), a grid (its table), a table of contents: one unit
			u.b = b
			out = append(out, u)
			return
		}
		switch b.Kind {
		case model.Para, model.Heading, model.Code, model.Table, model.Break, model.Raw:
			u.b = b
			out = append(out, u)
		case model.List:
			for _, it := range b.Children {
				listItem(it, b, u, &out, walk)
			}
		case model.Quote, model.Div:
			q := u
			q.quote = q.quote || b.Kind == model.Quote
			if b.Kind == model.Quote && b.Attr.Style() != "" {
				q.qstyle = b.Attr.Style()
			}
			start := len(out)
			for _, c := range b.Children {
				walk(c, q)
			}
			if k := office.DivKeep(b); k != "" && len(out) > start {
				for i := start; i < len(out)-1; i++ {
					out[i].keep = office.KeepInDiv
				}
				out[len(out)-1].keep = k
			}
		}
	}
	walk(top, unit{top: top, level: -1})
	if len(out) > 0 {
		if out[0].b.ID() == "" || out[0].b == top {
			out[0].id = top.ID()
		}
	}
	for i := range out {
		if out[i].id == "" && out[i].b != top && out[i].b.Attr.ID != "" {
			out[i].id = out[i].b.Attr.ID
		} else if out[i].id == "" && out[i].b != top && out[i].b.Kind == model.Heading {
			out[i].id = out[i].b.ID() // (a table of contents links to it)
		}
	}
	return out
}

func listItem(it, l *model.Block, u unit, out *[]unit, walk func(*model.Block, unit)) {
	iu := u
	iu.level = u.level + 1
	iu.ordered = l.Ordered
	if iu.list == nil {
		iu.list = l
	}
	iu.own = l
	first := true
	for _, c := range it.Children {
		switch {
		case c.Kind == model.List:
			walk(c, iu)
		case first && c.Kind == model.Para:
			x := iu
			x.b = c
			*out = append(*out, x)
		default:
			x := iu
			x.cont = !first
			walk(c, x)
		}
		first = false
	}
	if len(it.Children) == 0 {
		x := iu
		x.b = &model.Block{Kind: model.Para}
		*out = append(*out, x)
	}
}

// key is the hash a unit's text is known by: its canonical text, where it
// stands, and the values its fields show.
func key(u unit, b *bundle.Bundle) string {
	ctx := fmt.Sprintf("%s|%d|%v|%v|%v", u.b.Kind, u.level, u.ordered, u.cont, u.quote)
	text := djot.WriteBlock(u.b)
	if u.b.Kind == model.Raw {
		text = u.b.Attr.ID
	}
	return office.Key(ctx, text, fieldValues(u.b, b))
}

// fieldValues are the values of the fields a block shows.
func fieldValues(bl *model.Block, b *bundle.Bundle) string {
	var vals []string
	model.WalkInlines([]*model.Block{bl}, func(in *model.Inline) {
		if in.Kind == model.Field {
			v, _ := b.Field(in.Text)
			vals = append(vals, in.Text+"="+v)
		}
	})
	return strings.Join(vals, "\x01")
}
