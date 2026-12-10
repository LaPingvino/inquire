// Package xliff writes a document's text as XLIFF 2.1 for translation
// and reads it back: one unit a paragraph or heading (a table's cells
// each a unit), the containers (lists, quotes, divs, notes, tables) as
// groups, inline formatting as protected placeholders. A unit's id is
// the block's own id, else its place under the nearest container with
// one, so the translation goes back into the document it came from by
// id (Apply), its look kept there.
package xliff

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/LaPingvino/inquire/model"
)

// node is one place of the document a unit or a group stands for.
type node struct {
	id    string
	block *model.Block
	// row, col: a table cell's (from 0), when block is a table and cell
	row, col int
	cell     bool
	// source: the quote's source attribute, not its text
	source bool
}

// walker gives the document's blocks their ids, the same each time
// for the same document.
type walker struct {
	used map[string]int
	ids  map[*model.Block]string
}

func newWalker() *walker {
	return &walker{used: map[string]int{}, ids: map[*model.Block]string{}}
}

// id is bl's unit or group id: its own id, else its place under
// parent (1-based), made an NMTOKEN and unique.
func (w *walker) id(bl *model.Block, parent string, i int) string {
	if id, ok := w.ids[bl]; ok {
		return id
	}
	id := token(bl.Attr.ID)
	if id == "" {
		if parent == "" {
			id = "b" + strconv.Itoa(i+1)
		} else {
			id = parent + "." + strconv.Itoa(i+1)
		}
	}
	if n := w.used[id]; n > 0 {
		w.used[id]++
		id += "_" + strconv.Itoa(n+1)
	} else {
		w.used[id] = 1
	}
	w.ids[bl] = id
	return id
}

// token makes s an XML NMTOKEN: letters, digits, . - _ : kept, the rest
// as _.
func token(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(".-_:", r) {
			return r
		}
		return '_'
	}, s)
}

// cellID is a table cell's unit id.
func cellID(table string, r, c int) string {
	return table + ".r" + strconv.Itoa(r+1) + "c" + strconv.Itoa(c+1)
}

// visitor is what visit calls for each place of the document.
type visitor struct {
	enter  func(id string, bl *model.Block) // a container, before its children
	leave  func(id string, bl *model.Block) // after them
	unit   func(n node)                     // a translatable place
	opaque func(id string, bl *model.Block) // code, raw, a break: kept, not translated
}

// visit walks the document in order, giving every block its id.
func visit(d *model.Doc, v visitor) {
	w := newWalker()
	var walk func(bs []*model.Block, parent string)
	walk = func(bs []*model.Block, parent string) {
		for i, bl := range bs {
			id := w.id(bl, parent, i)
			switch bl.Kind {
			case model.Para, model.Heading:
				v.unit(node{id: id, block: bl})
			case model.Table:
				v.enter(id, bl)
				for r, row := range bl.Rows {
					for c := range row {
						v.unit(node{id: cellID(id, r, c), block: bl, row: r, col: c, cell: true})
					}
				}
				v.leave(id, bl)
			case model.Quote, model.List, model.Item, model.Div, model.Footnote:
				v.enter(id, bl)
				if bl.Kind == model.Quote && bl.Attr.Get("source") != "" {
					v.unit(node{id: id + ".source", block: bl, source: true})
				}
				walk(bl.Children, id)
				v.leave(id, bl)
			default:
				v.opaque(id, bl)
			}
		}
	}
	walk(d.Blocks, "")
}

// leaves calls f for every translatable place of the document, in order.
func leaves(d *model.Doc, f func(n node)) {
	nop := func(string, *model.Block) {}
	visit(d, visitor{enter: nop, leave: nop, unit: f, opaque: nop})
}

// sourced are the document's quotations from a published source: a
// quote with a source= attribute, or one followed by its attribution
// (a paragraph in an Attribution or Quote Source style, or starting
// with a dash: how office files and InQuire's writers set it).
func sourced(d *model.Doc) map[*model.Block]bool {
	m := map[*model.Block]bool{}
	var walk func(bs []*model.Block)
	walk = func(bs []*model.Block) {
		for i, bl := range bs {
			if bl.Kind == model.Quote && (bl.Attr.Get("source") != "" || i+1 < len(bs) && attribution(bs[i+1])) {
				m[bl] = true
			}
			walk(bl.Children)
		}
	}
	walk(d.Blocks)
	return m
}

// attribution reports whether a block is a quotation's source line.
func attribution(bl *model.Block) bool {
	if bl.Kind != model.Para {
		return false
	}
	switch strings.ToLower(strings.NewReplacer(" ", "", "-", "", "_", "").Replace(bl.Attr.Style())) {
	case "attribution", "quotesource", "source", "quoteattribution":
		return true
	}
	t := strings.TrimSpace(model.PlainText(bl.Inlines))
	return strings.HasPrefix(t, "—") || strings.HasPrefix(t, "– ") || strings.HasPrefix(t, "― ")
}
