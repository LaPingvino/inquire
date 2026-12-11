package edit

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/sexpr"
)

// Structural paths (docs/DESIGN.md §3.4): segments into the tree, as a
// .inqs nests it. A segment is an index, counted from 1 as every index
// in an address is, into a block's children (a list's items, an item's
// blocks, a quote's, a div's), a table's rows and then a row's cells,
// or the id of a block under it:
//
//	steps/1/2   the list #steps, its first item, that item's second block
//	/3/1        the third top-level block's first child
//	prices/3/2  the table #prices, its third row's second cell
//
// The older positional forms mean what they did: #/N (the Nth top-level
// block) and #heading/N (the Nth block after a heading), which a path of
// one number after the top, or after a block without children, still
// means.

// structural reports whether an address (without its #) is a path into
// the tree rather than an id or an older positional address, and the
// block it starts from (nil: the top).
func structural(d *model.Doc, a string) (start *model.Block, segs []string, ok bool) {
	segs = strings.Split(a, "/")
	if len(segs) < 2 {
		return nil, nil, false
	}
	if segs[0] == "" { // from the top: /N is the older #/N
		return nil, segs[1:], len(segs) > 2
	}
	b := findID(d.Blocks, segs[0])
	if b == nil {
		return nil, nil, false
	}
	if len(segs) == 2 && len(b.Children) == 0 && b.Kind != model.Table {
		return nil, nil, false // #heading/N: the Nth block after it
	}
	return b, segs[1:], true
}

func findID(bs []*model.Block, id string) *model.Block {
	var found *model.Block
	model.Walk(bs, func(b, _ *model.Block) bool {
		if found == nil && b.ID() == id {
			found = b
		}
		return found == nil
	})
	return found
}

// resolvePath follows a structural path's segments.
func resolvePath(d *model.Doc, addr string, start *model.Block, segs []string) (Target, error) {
	cur := start
	kids := d.Blocks
	if cur != nil {
		kids = cur.Children
	}
	where := "the top"
	if cur != nil {
		where = "#" + cur.ID()
	}
	t := Target{Row: -1}
	for i, s := range segs {
		n, err := strconv.Atoi(s)
		isNum := err == nil
		switch {
		case cur != nil && cur.Kind == model.Table:
			if !isNum || i+2 < len(segs) {
				return Target{}, fmt.Errorf("%w: %s: a table's path is its row and cell, by number", ErrNotFound, addr)
			}
			if err := t.cellStep(cur, n, addr, where); err != nil {
				return Target{}, err
			}
			where += "/" + s
			continue
		case isNum:
			if n < 1 || n > len(kids) {
				return Target{}, fmt.Errorf("%w: %s: %s has %d blocks in it (counted from 1)", ErrNotFound, addr, where, len(kids))
			}
			cur = kids[n-1]
		default:
			if cur = findID(kids, s); cur == nil {
				return Target{}, fmt.Errorf("%w: %s: no #%s under %s", ErrNotFound, addr, s, where)
			}
		}
		kids = cur.Children
		where += "/" + s
	}
	if cur == nil {
		return Target{}, fmt.Errorf("%w: %s: a path names a block", ErrNotFound, addr)
	}
	if t.Row >= 0 && !t.Cell {
		return Target{}, fmt.Errorf("%w: %s: name a cell of the row (row/cell)", ErrNotFound, addr)
	}
	t.Block = cur
	for i, top := range d.Blocks {
		if top == cur || findIn(top, cur) {
			t.Top, t.Index = top, i
			return t, nil
		}
	}
	return Target{}, fmt.Errorf("%w: %s", ErrNotFound, addr)
}

// cellStep takes a table path's row, then its cell.
func (t *Target) cellStep(table *model.Block, n int, addr, where string) error {
	if t.Row < 0 {
		if n < 1 || n > len(table.Rows) {
			return fmt.Errorf("%w: %s: %s has %d rows (counted from 1)", ErrNotFound, addr, where, len(table.Rows))
		}
		t.Row = n - 1
		return nil
	}
	if n < 1 || n > len(table.Rows[t.Row]) {
		return fmt.Errorf("%w: %s: %s has %d cells (counted from 1)", ErrNotFound, addr, where, len(table.Rows[t.Row]))
	}
	t.Col, t.Cell = n-1, true
	return nil
}

func findIn(top, b *model.Block) bool {
	found := false
	model.Walk(top.Children, func(x, _ *model.Block) bool {
		if x == b {
			found = true
		}
		return !found
	})
	return found
}

// cellText is a cell's text in the bundle's dialect.
func cellText(b *bundle.Bundle, ins []model.Inline) string {
	return strings.TrimRight(b.WriteBlock(&model.Block{Kind: model.Para, Inlines: ins}), "\n")
}

// GetInqs is the block (or cell) an address names as an s-expression.
func GetInqs(d *model.Doc, addr string) (string, error) {
	t, err := Resolve(d, addr)
	if err != nil {
		return "", err
	}
	if t.Cell {
		cell := sexpr.L(append([]sexpr.Node{sexpr.Sym("cell")}, sexpr.Inlines(t.Block.Rows[t.Row][t.Col])...)...)
		return sexpr.Format(cell, sexpr.ModelLayout), nil
	}
	return sexpr.Format(sexpr.Block(t.Block), sexpr.ModelLayout), nil
}

// ReadInqs is an s-expression subtree as the bundle's text: block forms
// as Djot (or Markdown), a (cell …) as a cell's text. Set and Insert
// take it, so a whole list, table or frame is replaced as a tree.
func ReadInqs(b *bundle.Bundle, text string) (string, error) {
	ns, err := sexpr.Parse(text)
	if err != nil {
		return "", err
	}
	if len(ns) == 1 && ns[0].Head() == "cell" {
		ins, ierr := sexpr.ReadInlines(ns[0].Items[1:])
		if ierr != nil {
			return "", ierr
		}
		return cellText(b, ins), nil
	}
	if len(ns) == 1 && ns[0].Head() == "doc" {
		ns = ns[0].Items[1:]
	}
	bs, err := sexpr.ReadBlocks(ns)
	if err != nil {
		return "", err
	}
	if len(bs) > 0 && bs[0].Kind == model.Item {
		if len(bs) > 1 {
			return "", fmt.Errorf("an item's place takes one (item …): set the list for more")
		}
		return b.WriteBlocks(bs[0].Children), nil // an item's text is its blocks'
	}
	return b.WriteBlocks(bs), nil
}
