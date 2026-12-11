package doc

import (
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
)

// blocks groups paragraphs into blocks: tables, lists, headings and
// paragraphs.
func (d *reader) blocks(ps []para) []*model.Block {
	var out []*model.Block
	for i := 0; i < len(ps); {
		switch {
		case ps[i].inTable:
			j := i
			for j < len(ps) && ps[j].inTable {
				j++
			}
			if t := d.tableOf(ps[i:j]); t != nil {
				out = append(out, t)
			}
			i = j
		case d.listLevel(ps[i]) != nil:
			j, items, loose := d.listRun(ps, i)
			ls := d.list(items)
			for _, l := range ls {
				l.Loose = loose
			}
			out = append(out, ls...)
			i = j
		default:
			if b := d.paragraph(ps[i], d.plain); b != nil {
				out = append(out, b)
			}
			i++
		}
	}
	return out
}

// inlines are a paragraph's inlines, formatting on bare spaces
// dropped and spaces at its ends trimmed.
func inlines(p para) []model.Inline {
	ins := bareSpaces(office.Tidy(office.Inlines(p.runs)))
	for len(ins) > 0 {
		last := &ins[len(ins)-1]
		if last.Kind != model.Text {
			break
		}
		if last.Text = strings.TrimRight(last.Text, " "); last.Text != "" {
			break
		}
		ins = ins[:len(ins)-1]
	}
	for len(ins) > 0 {
		if ins[0].Kind != model.Text {
			break
		}
		if ins[0].Text = strings.TrimLeft(ins[0].Text, " "); ins[0].Text != "" {
			break
		}
		ins = ins[1:]
	}
	return ins
}

// bareSpaces lifts the text out of emphasis, spans and the like that
// hold only spaces (bold on a space shows nothing), joining neighbouring
// text.
func bareSpaces(ins []model.Inline) []model.Inline {
	var out []model.Inline
	for _, in := range ins {
		in.Children = bareSpaces(in.Children)
		switch in.Kind {
		case model.Strong, model.Emph, model.Span, model.Strike, model.Sub, model.Sup:
			if strings.TrimSpace(model.PlainText(in.Children)) == "" && onlyText(in.Children) {
				for _, c := range in.Children {
					out = appendText(out, c)
				}
				continue
			}
			lead, trail := edgeSpaces(&in)
			out = appendText(out, model.T(lead))
			out = appendText(out, in)
			out = appendText(out, model.T(trail))
			continue
		}
		out = appendText(out, in)
	}
	return out
}

// edgeSpaces takes the spaces at the ends of a formatting inline's text
// out of it (Djot's marks cannot open or close against a space).
func edgeSpaces(in *model.Inline) (lead, trail string) {
	cs := in.Children
	if len(cs) > 0 && cs[0].Kind == model.Text {
		t := strings.TrimLeft(cs[0].Text, " ")
		lead, cs[0].Text = cs[0].Text[:len(cs[0].Text)-len(t)], t
	}
	if n := len(cs); n > 0 && cs[n-1].Kind == model.Text {
		t := strings.TrimRight(cs[n-1].Text, " ")
		trail, cs[n-1].Text = cs[n-1].Text[len(t):], t
	}
	return lead, trail
}

func onlyText(ins []model.Inline) bool {
	for _, in := range ins {
		if in.Kind != model.Text {
			return false
		}
	}
	return true
}

func appendText(out []model.Inline, in model.Inline) []model.Inline {
	if in.Kind == model.Text && in.Text == "" {
		return out
	}
	if n := len(out); n > 0 && in.Kind == model.Text && out[n-1].Kind == model.Text {
		out[n-1].Text += in.Text
		return out
	}
	return append(out, in)
}

// paragraph is a paragraph or heading block (nil when empty); plain is
// a style that needs no class here (a list's).
func (d *reader) paragraph(p para, plain string) *model.Block {
	ins := inlines(p)
	if len(ins) == 0 {
		return nil
	}
	b := &model.Block{Kind: model.Para, Inlines: ins}
	s := d.ss.get(p.istd)
	if s == nil {
		return b
	}
	id := s.id()
	if s.sti >= 1 && s.sti <= 9 {
		b.Kind, b.Level = model.Heading, min(s.sti, 6)
		d.styles["paragraph/"+id] = s
		if s.sti <= 6 {
			return b
		}
	}
	if s.sti == stiNormal || id == plain || id == "" {
		return b
	}
	d.styles["paragraph/"+id] = s
	b.Attr.Classes = []string{id}
	return b
}

// unboldHeader: a header row all bold is bold as a header (as the
// writer writes it), its cells' text without the bold.
func unboldHeader(row [][]model.Inline) {
	for _, c := range row {
		if len(c) > 1 || len(c) == 1 && c[0].Kind != model.Strong {
			return
		}
	}
	for i, c := range row {
		if len(c) == 1 {
			row[i] = c[0].Children
		}
	}
}

// table makes the paragraphs of a table into one: cells end at a cell
// mark, rows at a row mark; a nested table's text joins its cell.
func (d *reader) tableOf(ps []para) *model.Block {
	t := &model.Block{Kind: model.Table}
	var row [][]model.Inline
	var cell []model.Inline
	for _, p := range ps {
		switch {
		case p.ttp:
			if len(t.Rows) == 0 && p.header {
				t.Header = true
			}
			t.Rows = append(t.Rows, row)
			row, cell = nil, nil
			continue
		case p.innerTtp:
			continue
		}
		if ins := inlines(p); len(ins) > 0 {
			if len(cell) > 0 {
				cell = append(cell, model.T(" "))
			}
			cell = append(cell, ins...)
		}
		if p.cellEnd {
			row = append(row, cell)
			cell = nil
		}
	}
	if len(row) > 0 {
		t.Rows = append(t.Rows, row)
	}
	cols := 0
	for _, r := range t.Rows {
		cols = max(cols, len(r))
	}
	if cols == 0 {
		return nil
	}
	if t.Header {
		unboldHeader(t.Rows[0])
	}
	for i := range t.Rows {
		for len(t.Rows[i]) < cols {
			t.Rows[i] = append(t.Rows[i], nil)
		}
	}
	return t
}

// listLevel is a paragraph's list level (nil: not in a list).
func (d *reader) listLevel(p para) *level {
	if lv, ok := d.lists.level(p.ilfo, p.ilvl); ok && lv.nfc != nfcNone {
		return &lv
	}
	return nil
}

// listRun are the list paragraphs from i on, past empty paragraphs
// between them (loose: there were some); j is where the run ends.
func (d *reader) listRun(ps []para, i int) (j int, items []para, loose bool) {
	j = i
	for j < len(ps) && !ps[j].inTable {
		if d.listLevel(ps[j]) != nil {
			items = append(items, ps[j])
			j++
			continue
		}
		k := j
		for k < len(ps) && !ps[k].inTable && d.listLevel(ps[k]) == nil && len(inlines(ps[k])) == 0 {
			k++
		}
		if k == j || k >= len(ps) || ps[k].inTable || d.listLevel(ps[k]) == nil {
			break
		}
		loose, j = true, k
	}
	return j, items, loose
}

// list nests list paragraphs by their level; a change of list at the
// top level starts a new one.
// nameLists names the lists of one ilfo, which go on from each other:
// list-1, list-2 … in the order the first of each stands
// (docs/DESIGN.md §3.9).
func (d *reader) nameLists() {
	n := 0
	for _, id := range d.lfoOrder {
		if ls := d.listsBy[id]; len(ls) > 1 {
			n++
			for _, l := range ls {
				l.Attr.Set("list", "list-"+strconv.Itoa(n))
			}
		}
	}
}

func (d *reader) list(ps []para) []*model.Block {
	var out []*model.Block
	type open struct {
		list *model.Block
		ilfo int
	}
	var stack []open
	for _, p := range ps {
		lv := d.listLevel(p)
		depth := min(max(p.ilvl, 0), 8)
		if len(stack) > 0 && depth == 0 && stack[0].ilfo != p.ilfo {
			stack = nil
		}
		if len(stack) > depth+1 {
			stack = stack[:depth+1]
		}
		for len(stack) < depth+1 {
			l := &model.Block{Kind: model.List, Ordered: lv.nfc != nfcBullet, Marker: "-"}
			if l.Ordered {
				l.Marker, l.Start, l.Number = lv.marker, max(lv.start, 1)+d.counts[[2]int{p.ilfo, len(stack)}], nfcNumbers[lv.nfc]
				if l.Marker == "" {
					l.Marker = "."
				}
			}
			if len(stack) == 0 {
				out = append(out, l)
				if l.Ordered {
					if d.listsBy == nil {
						d.listsBy = map[int][]*model.Block{}
					}
					if d.listsBy[p.ilfo] == nil {
						d.lfoOrder = append(d.lfoOrder, p.ilfo)
					}
					d.listsBy[p.ilfo] = append(d.listsBy[p.ilfo], l)
				}
			} else {
				parent := stack[len(stack)-1].list
				if len(parent.Children) == 0 {
					parent.Children = append(parent.Children, &model.Block{Kind: model.Item})
				}
				it := parent.Children[len(parent.Children)-1]
				it.Children = append(it.Children, l)
			}
			stack = append(stack, open{l, p.ilfo})
		}
		it := &model.Block{Kind: model.Item}
		if b := d.paragraph(p, "ListParagraph"); b != nil {
			it.Children = []*model.Block{b}
		}
		top := stack[len(stack)-1].list
		top.Children = append(top.Children, it)
		d.counts[[2]int{p.ilfo, depth}]++
		for k := depth + 1; k < 9; k++ { // a level restarts under a new item above it
			delete(d.counts, [2]int{p.ilfo, k})
		}
	}
	return out
}
