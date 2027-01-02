package spec

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/edit"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/render"
)

// The addressing language of a test file is a small subset of CSS
// selectors (docs/CHECKS.md, "Selectors"): a block is named by what it
// is, and the same words name blocks in every assertion.
//
//   - a kind: para, heading, list, item, quote, code, table, break,
//     div, raw, footnote, pause, diagram — and picture, a block that
//     holds a picture;
//   - a style's name (Title, Lead, Warning): a block carrying it. A
//     word that is a kind names the kind; any other word names a
//     style;
//   - #id: the block with that id;
//   - .class: a block carrying the class;
//   - "text": a heading whose text is this (a heading is named by
//     what it says, as it is in the document);
//   - compounds: heading.chapter, .warning.reviewed, para#intro —
//     all of them on one block;
//   - a space: the descendant combinator — `div.chapter para` is a
//     paragraph inside a chapter div, `heading "Intro" para` the
//     paragraphs of the section the heading opens (a heading is the
//     ancestor of its section: everything up to the next heading of
//     its level or higher);
//   - a comma: any of the group.
//
// Nothing else: no pseudo-classes, no attributes, no other
// combinators.

// compound is one compound selector.
type compound struct {
	kind  string // a block kind (or picture), "" any
	style string // a style name, "" any
	id    string // "" any
	text  string // a heading's text, "" any
	class []string
}

func (c compound) String() string {
	var s strings.Builder
	s.WriteString(c.kind)
	s.WriteString(c.style)
	if c.id != "" {
		s.WriteString("#" + c.id)
	}
	for _, cl := range c.class {
		s.WriteString("." + cl)
	}
	if c.text != "" {
		s.WriteString(strconv.Quote(c.text))
	}
	return s.String()
}

// selector is a parsed selector: comma groups of descendant chains.
type selector struct {
	src    string
	groups [][]compound
}

var kindWords = map[string]bool{
	"para": true, "heading": true, "list": true, "item": true, "quote": true,
	"code": true, "table": true, "break": true, "div": true, "raw": true,
	"footnote": true, "pause": true, "diagram": true, "picture": true,
}

// parseSelector parses a selector; an error names it.
func parseSelector(src string) (selector, error) {
	sel := selector{src: src}
	rest := strings.TrimSpace(src)
	if rest == "" {
		return sel, fmt.Errorf("selector %q: empty", src)
	}
	for rest != "" {
		var chain []compound
		for {
			c, n, err := parseCompound(rest)
			if err != nil {
				return sel, fmt.Errorf("selector %q: %w", src, err)
			}
			if n == 0 {
				return sel, fmt.Errorf("selector %q: %q is no selector (a kind, a style, #id, .class or \"text\")", src, rest)
			}
			chain = append(chain, c)
			rest = strings.TrimSpace(rest[n:])
			if rest == "" || rest[0] == ',' {
				break
			}
		}
		sel.groups = append(sel.groups, chain)
		if strings.HasPrefix(rest, ",") {
			rest = strings.TrimSpace(rest[1:])
			if rest == "" {
				return sel, fmt.Errorf("selector %q: a group after the comma is missing", src)
			}
		}
	}
	return sel, nil
}

// parseCompound parses one compound from the start of s, and returns
// how much it took.
func parseCompound(s string) (compound, int, error) {
	var c compound
	i := 0
	word := func() string {
		j := i
		for j < len(s) && (s[j] == '-' || s[j] == '_' ||
			s[j] >= 'a' && s[j] <= 'z' || s[j] >= 'A' && s[j] <= 'Z' || s[j] >= '0' && s[j] <= '9' || s[j] >= 0x80) {
			j++
		}
		w := s[i:j]
		i = j
		return w
	}
	if i < len(s) && s[i] == '"' { // a heading's text
		j := strings.Index(s[i+1:], `"`)
		if j < 0 {
			return c, 0, fmt.Errorf("an unterminated \"text\"")
		}
		c.text = s[i+1 : i+1+j]
		i += j + 2
	} else if w := word(); w != "" {
		if kindWords[w] {
			c.kind = w
		} else {
			c.style = w
		}
	}
loop:
	for i < len(s) {
		switch s[i] {
		case '#':
			i++
			if c.id = word(); c.id == "" {
				return c, 0, fmt.Errorf("a # with no id after it")
			}
		case '.':
			i++
			w := word()
			if w == "" {
				return c, 0, fmt.Errorf("a . with no class after it")
			}
			c.class = append(c.class, w)
		default:
			break loop
		}
	}
	if c.kind == "" && c.style == "" && c.id == "" && c.text == "" && len(c.class) == 0 {
		return c, 0, fmt.Errorf("%q names nothing (a kind, a style, #id, .class or \"text\")", s)
	}
	return c, i, nil
}

// entry is a block of the document in order, with what stands over
// it: its parents in the tree and the headings whose sections it is
// in.
type entry struct {
	b       *model.Block
	parents []*model.Block
	section []*model.Block // the headings in force, outermost first
}

// index is a document flattened for the assertions: its blocks in
// order, the page each was laid out on, its sections' ranges.
type index struct {
	res     *render.Result
	entries []entry
	byBlock map[*model.Block]*entry
	pages   map[*model.Block][]int // the pages a block is drawn on
	first   map[*model.Block]int   // its first page (0: not laid out)
	words   map[*model.Block]int   // its own words (its text, its cells')
}

func buildIndex(blocks []*model.Block, res *render.Result) *index {
	ix := &index{res: res, byBlock: map[*model.Block]*entry{}, pages: map[*model.Block][]int{}, first: map[*model.Block]int{}, words: map[*model.Block]int{}}
	var walk func(bs []*model.Block, parents []*model.Block, section []*model.Block)
	walk = func(bs []*model.Block, parents []*model.Block, section []*model.Block) {
		for _, b := range bs {
			e := entry{b: b, parents: parents, section: append([]*model.Block{}, section...)}
			ix.entries = append(ix.entries, e)
			ix.byBlock[b] = &ix.entries[len(ix.entries)-1]
			ix.words[b] = blockWords(b)
			kids := append(append([]*model.Block{}, parents...), b)
			walk(b.Children, kids, section)
			if b.Kind == model.Heading && len(parents) == 0 {
				for len(section) > 0 && section[len(section)-1].Level >= b.Level {
					section = section[:len(section)-1]
				}
				section = append(append([]*model.Block{}, section...), b)
			}
		}
	}
	walk(blocks, nil, nil)
	if res != nil {
		byID := map[string]*model.Block{}
		for _, e := range ix.entries {
			if id := e.b.ID(); id != "" {
				byID[id] = e.b
			}
		}
		// a line's address names its top-level block even when the
		// block has no id of its own ("#feature/1"): without it a
		// section's pages are only its heading's, and a fill scope
		// over the section misses the pages its text fills
		byAddr := map[string]*model.Block{}
		addrs := edit.Addresses(&model.Doc{Blocks: blocks})
		for i, b := range blocks {
			byAddr[addrs[i]] = b
		}
		seen := map[*model.Block]map[int]bool{}
		for _, l := range res.Lines {
			b := byID[l.ID]
			if b == nil {
				b = byAddr[l.Address]
			}
			if b == nil || l.Page < 1 {
				continue
			}
			if seen[b] == nil {
				seen[b] = map[int]bool{}
			}
			if !seen[b][l.Page] {
				seen[b][l.Page] = true
				ix.pages[b] = append(ix.pages[b], l.Page)
			}
		}
		for b, ps := range ix.pages {
			m := ps[0]
			for _, p := range ps {
				m = min(m, p)
			}
			ix.first[b] = m
		}
	}
	return ix
}

// byID is the block with an id.
func (ix *index) byID(id string) *model.Block {
	for _, e := range ix.entries {
		if e.b.ID() == id {
			return e.b
		}
	}
	return nil
}

// blockWords are a block's own words: its inlines' text, its cells'
// (a child's are its own entry's).
func blockWords(b *model.Block) int {
	n := 0
	count := func(ins []model.Inline) {
		for _, in := range ins {
			if in.Kind == model.Text || in.Kind == model.CodeSpan {
				n += len(strings.Fields(in.Text))
			}
			countIn(in.Children, &n)
		}
	}
	count(b.Inlines)
	for _, row := range b.Rows {
		for _, cell := range row {
			count(cell)
		}
	}
	return n
}

func countIn(ins []model.Inline, n *int) {
	for _, in := range ins {
		if in.Kind == model.Text || in.Kind == model.CodeSpan {
			*n += len(strings.Fields(in.Text))
		}
		countIn(in.Children, n)
	}
}

// match reports whether a block matches a compound.
func (ix *index) match(b *model.Block, c compound) bool {
	if c.kind != "" {
		if c.kind == "picture" {
			if !holdsPicture(b) {
				return false
			}
		} else if b.Kind.String() != c.kind {
			return false
		}
	}
	if c.style != "" && b.Attr.Style() != c.style {
		return false
	}
	if c.id != "" && b.ID() != c.id {
		return false
	}
	if c.text != "" && (b.Kind != model.Heading || squeeze(model.PlainText(b.Inlines)) != squeeze(c.text)) {
		return false
	}
	for _, cl := range c.class {
		if !b.Attr.HasClass(cl) {
			return false
		}
	}
	return true
}

// holdsPicture reports whether a block holds a picture inline.
func holdsPicture(b *model.Block) bool {
	var has func(ins []model.Inline) bool
	has = func(ins []model.Inline) bool {
		for _, in := range ins {
			if in.Kind == model.Image || has(in.Children) {
				return true
			}
		}
		return false
	}
	if has(b.Inlines) {
		return true
	}
	for _, row := range b.Rows {
		for _, cell := range row {
			if has(cell) {
				return true
			}
		}
	}
	return false
}

// matches reports whether an entry matches a whole selector: the
// last compound on the block, the ones before on what stands over it
// (a parent in the tree, or a heading whose section it is in).
func (ix *index) matches(e *entry, sel selector) bool {
	for _, chain := range sel.groups {
		if ix.matchChain(e, chain) {
			return true
		}
	}
	return false
}

func (ix *index) matchChain(e *entry, chain []compound) bool {
	if !ix.match(e.b, chain[len(chain)-1]) {
		return false
	}
	over := append(append([]*model.Block{}, e.parents...), e.section...)
	for i := len(chain) - 2; i >= 0; i-- {
		at := -1
		for j, o := range over {
			if ix.match(o, chain[i]) {
				at = j
			}
		}
		if at < 0 {
			return false
		}
		over = over[:at]
	}
	return true
}

// selectAll are the entries a selector matches, in order.
func (ix *index) selectAll(sel selector) []*entry {
	var out []*entry
	for i := range ix.entries {
		if ix.matches(&ix.entries[i], sel) {
			out = append(out, &ix.entries[i])
		}
	}
	return out
}

// sectionOf is the section a heading opens: itself and the entries
// after it up to the next heading of its level or higher, at the top
// level. Only a heading has one.
func (ix *index) sectionOf(h *model.Block) []*entry {
	if h.Kind != model.Heading {
		return nil
	}
	var out []*entry
	on := false
	for i := range ix.entries {
		e := &ix.entries[i]
		if len(e.parents) > 0 {
			if on {
				out = append(out, e)
			}
			continue
		}
		if e.b == h {
			on = true
			out = append(out, e)
			continue
		}
		if on && e.b.Kind == model.Heading && e.b.Level <= h.Level {
			break
		}
		if on {
			out = append(out, e)
		}
	}
	return out
}

// resolveOne is the one entry a selector must name (an assertion's
// anchor): an error saying how many it names when it is not one.
func (ix *index) resolveOne(sel selector) (*entry, error) {
	got := ix.selectAll(sel)
	switch len(got) {
	case 1:
		return got[0], nil
	case 0:
		return nil, fmt.Errorf("%s matches nothing", sel.src)
	default:
		return nil, fmt.Errorf("%s matches %d blocks", sel.src, len(got))
	}
}
