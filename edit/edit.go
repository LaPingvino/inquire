// Package edit reads and changes a document by address (docs/DESIGN.md
// §3.4, §11): #id, #heading/N (the Nth block after a heading) or #/N (the
// Nth block from the top). An edit replaces the bytes of the block it
// changes and nothing else.
package edit

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/model"
)

// ErrNotFound is an address that names no block.
var ErrNotFound = errors.New("not_found")

// Target is a block an address names: the block, its top-level ancestor
// (itself at the top) and that one's index; for a table's cell (a
// structural path's), Cell, the table and the cell's row and column.
type Target struct {
	Block    *model.Block
	Top      *model.Block
	Index    int
	Cell     bool
	Row, Col int
}

// Resolve finds the block an address names.
func Resolve(d *model.Doc, addr string) (Target, error) {
	a := strings.TrimPrefix(strings.TrimSpace(addr), "#")
	if a == "" {
		return Target{}, fmt.Errorf("%w: empty address", ErrNotFound)
	}
	if start, segs, ok := structural(d, a); ok {
		return resolvePath(d, addr, start, segs)
	}
	if head, pos, ok := strings.Cut(a, "/"); ok {
		n, err := strconv.Atoi(pos)
		if err != nil || n < 1 {
			return Target{}, fmt.Errorf("%w: %q: want #heading/N or #/N with N from 1", ErrNotFound, addr)
		}
		start := 0
		if head != "" {
			start = -1
			for i, b := range d.Blocks {
				if b.ID() == head {
					start = i + 1
					break
				}
			}
			if start < 0 {
				return Target{}, fmt.Errorf("%w: no top-level block #%s", ErrNotFound, head)
			}
		}
		i := start + n - 1
		if i >= len(d.Blocks) {
			return Target{}, fmt.Errorf("%w: %s: only %d blocks follow", ErrNotFound, addr, len(d.Blocks)-start)
		}
		return Target{Block: d.Blocks[i], Top: d.Blocks[i], Index: i}, nil
	}
	for i, top := range d.Blocks {
		var found *model.Block
		model.Walk([]*model.Block{top}, func(b, _ *model.Block) bool {
			if found == nil && b.ID() == a {
				found = b
			}
			return found == nil
		})
		if found != nil {
			return Target{Block: found, Top: top, Index: i}, nil
		}
	}
	return Target{}, fmt.Errorf("%w: no block #%s", ErrNotFound, a)
}

// Get is the source of the block an address names: as written for a
// top-level block, in canonical form for one inside another.
func Get(b *bundle.Bundle, addr string) (string, error) {
	t, err := Resolve(b.Doc, addr)
	if err != nil {
		return "", err
	}
	if t.Cell {
		return cellText(b, t.Block.Rows[t.Row][t.Col]), nil
	}
	if t.Block.Kind == model.Item { // an item's text is its blocks'
		return strings.TrimRight(b.WriteBlocks(t.Block.Children), "\n"), nil
	}
	if t.Block == t.Top {
		return b.Content[t.Top.Src.Start:t.Top.Src.End], nil
	}
	return b.WriteBlock(t.Block), nil
}

// splice replaces the top-level block i's bytes with text.
func splice(b *bundle.Bundle, i int, text string) {
	r := b.Doc.Blocks[i].Src
	b.Content = b.Content[:r.Start] + text + b.Content[r.End:]
	b.Reparse()
}

// keepID gives new text the attributes the block had when it gives
// none (its style and id stay), and the block's id when it gives
// attributes without one; an automatic heading id is pinned, so the
// address stays.
func keepID(b *bundle.Bundle, old *model.Block, text string) string {
	id := old.ID()
	nd := b.ParseText(text)
	if len(nd.Blocks) == 0 {
		return text
	}
	for _, nb := range nd.Blocks {
		if nb.Attr.ID != "" {
			return text
		}
	}
	first := nd.Blocks[0]
	keep := old.Attr
	keep.ID = id
	if first.Kind == model.Heading {
		if old.Attr.ID == "" && first.AutoID == id || keep.Empty() {
			return text // the same heading text: the same automatic id
		}
		r := first.Src
		if nl := strings.IndexByte(text[r.Start:r.End], '\n'); nl >= 0 {
			r.End = r.Start + nl // a Markdown setext heading: its text's line
		}
		line := text[r.Start:r.End]
		if !first.Attr.Empty() {
			keep = model.Attr{ID: id}
			line = strings.TrimSuffix(line, "}") + " #" + id + "}"
			return text[:r.Start] + line + text[r.End:]
		}
		return text[:r.Start] + line + " " + keep.String() + text[r.End:]
	}
	if first.Kind == model.Raw {
		return text
	}
	if first.Attr.Empty() {
		if keep.Empty() {
			return text
		}
		return text[:first.Src.Start] + keep.String() + "\n" + text[first.Src.Start:]
	}
	if id == "" {
		return text
	}
	// an attribute line is there: put the id into it
	nl := strings.IndexByte(text[first.Src.Start:], '\n')
	attrLine := text[first.Src.Start : first.Src.Start+nl]
	return text[:first.Src.Start] + strings.TrimSuffix(attrLine, "}") + " #" + id + "}" + text[first.Src.Start+nl:]
}

// Set replaces the block an address names with text (one block or
// more), keeping its id unless the text gives one.
func Set(b *bundle.Bundle, addr, text string) error {
	t, err := Resolve(b.Doc, addr)
	if err != nil {
		return err
	}
	text = strings.Trim(text, "\n")
	if t.Cell {
		return setCell(b, t, text)
	}
	if strings.TrimSpace(text) == "" {
		return Delete(b, addr)
	}
	text = keepID(b, t.Block, text)
	if t.Block == t.Top {
		splice(b, t.Index, text)
		return nil
	}
	nb := b.ParseText(text).Blocks
	if t.Block.Kind == model.Item {
		t.Block.Children = nb // an item's text is its blocks'
	} else {
		replaceIn(t.Top, t.Block, nb)
	}
	splice(b, t.Index, b.WriteBlock(t.Top))
	return nil
}

// setCell sets a table cell's text (one paragraph's, or none).
func setCell(b *bundle.Bundle, t Target, text string) error {
	var ins []model.Inline
	if strings.TrimSpace(text) != "" {
		nb := b.ParseText(text).Blocks
		if len(nb) != 1 || nb[0].Kind != model.Para {
			return fmt.Errorf("a cell holds a paragraph's text, not %d blocks", len(nb))
		}
		ins = nb[0].Inlines
	}
	t.Block.Rows[t.Row][t.Col] = ins
	splice(b, t.Index, b.WriteBlock(t.Top))
	return nil
}

// replaceIn replaces old, somewhere under top, with blocks.
func replaceIn(top, old *model.Block, blocks []*model.Block) bool {
	for i, c := range top.Children {
		if c == old {
			top.Children = append(append(append([]*model.Block{}, top.Children[:i]...), blocks...), top.Children[i+1:]...)
			return true
		}
		if replaceIn(c, old, blocks) {
			return true
		}
	}
	return false
}

// Insert adds text's blocks before or after the block an address names.
func Insert(b *bundle.Bundle, addr, text string, after bool) error {
	t, err := Resolve(b.Doc, addr)
	if err != nil {
		return err
	}
	text = strings.Trim(text, "\n")
	if t.Cell {
		return fmt.Errorf("%s is a table's cell: set it, or set the table", addr)
	}
	if t.Block == t.Top {
		r := t.Top.Src
		if after {
			b.Content = b.Content[:r.End] + "\n\n" + text + b.Content[r.End:]
		} else {
			b.Content = b.Content[:r.Start] + text + "\n\n" + b.Content[r.Start:]
		}
		b.Reparse()
		return nil
	}
	nb := b.ParseText(text).Blocks
	if t.Block.Kind == model.Item { // beside an item: a new item of these blocks
		nb = []*model.Block{{Kind: model.Item, Children: nb}}
	}
	if after {
		nb = append([]*model.Block{t.Block}, nb...)
	} else {
		nb = append(nb, t.Block)
	}
	replaceIn(t.Top, t.Block, nb)
	splice(b, t.Index, b.WriteBlock(t.Top))
	return nil
}

// Append adds text's blocks at the end of the document.
func Append(b *bundle.Bundle, text string) {
	text = strings.Trim(text, "\n")
	c := strings.TrimRight(b.Content, "\n")
	if c != "" {
		c += "\n\n"
	}
	b.Content = c + text + "\n"
	b.Reparse()
}

// Delete removes the block an address names (and the blank lines after
// it).
func Delete(b *bundle.Bundle, addr string) error {
	t, err := Resolve(b.Doc, addr)
	if err != nil {
		return err
	}
	if t.Cell {
		return setCell(b, t, "")
	}
	if t.Block == t.Top {
		r := t.Top.Src
		end := r.End // and the blank lines after it (not text a block does not hold: a link definition)
		for end < len(b.Content) {
			nl := strings.IndexByte(b.Content[end:], '\n')
			if nl < 0 {
				nl = len(b.Content) - end - 1
			}
			if strings.TrimSpace(b.Content[end:end+nl+1]) != "" && end > r.End {
				break
			}
			end += nl + 1
		}
		if t.Index+1 < len(b.Doc.Blocks) {
			end = min(end, b.Doc.Blocks[t.Index+1].Src.Start)
		} else if strings.TrimSpace(b.Content[end:]) == "" {
			end = len(b.Content)
			for r.Start > 0 && b.Content[r.Start-1] == '\n' { // the blank lines before the last block
				r.Start--
			}
			if r.Start > 0 {
				r.Start++
			}
		}
		b.Content = b.Content[:r.Start] + b.Content[end:]
		b.Reparse()
		return nil
	}
	replaceIn(t.Top, t.Block, nil)
	splice(b, t.Index, b.WriteBlock(t.Top))
	return nil
}

// Pin gives the block an address names the explicit id.
func Pin(b *bundle.Bundle, addr, id string) error {
	if _, err := Resolve(b.Doc, "#"+id); err == nil {
		return fmt.Errorf("%w: #%s is taken", ErrDuplicateID, id)
	}
	t, err := Resolve(b.Doc, addr)
	if err != nil {
		return err
	}
	t.Block.Attr.ID = id
	if t.Block == t.Top {
		src := b.Content[t.Top.Src.Start:t.Top.Src.End] // by place: addr may be the automatic id just replaced
		if !t.Block.Attr.Empty() && t.Block.Kind != model.Heading && strings.HasPrefix(src, "{") {
			nl := strings.IndexByte(src, '\n')
			if a, _, n, ok := djot.ParseAttr(src[:nl]); ok && n == nl && a.ID == "" {
				splice(b, t.Index, strings.TrimSuffix(src[:nl], "}")+" #"+id+"}"+src[nl:])
				return nil
			}
		}
		if t.Block.Kind == model.Heading {
			if nl := strings.IndexByte(src, '\n'); nl < 0 && !strings.HasSuffix(src, "}") {
				splice(b, t.Index, src+" {#"+id+"}")
				return nil
			} else if nl >= 0 && !strings.HasSuffix(src[:nl], "}") && !strings.HasPrefix(src, "{") { // a setext heading's text line
				splice(b, t.Index, src[:nl]+" {#"+id+"}"+src[nl:])
				return nil
			}
		}
		if !strings.HasPrefix(src, "{") {
			splice(b, t.Index, "{#"+id+"}\n"+src)
			return nil
		}
	}
	splice(b, t.Index, b.WriteBlock(t.Top))
	return nil
}
