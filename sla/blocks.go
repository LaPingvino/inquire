package sla

import (
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
)

// djotInlines writes inlines as Djot text (a fixed frame's text).
func djotInlines(ins []model.Inline) string { return djot.WriteInlines(ins) }

// story reads a text frame's story into blocks.
func (rd *reader) story(o *obj) []*model.Block {
	return rd.blocks(rd.paras(o.story))
}

// listInfo is what makes a paragraph a list item: its style's or its
// own bullet or number, and level.
type listInfo struct {
	ok, ordered bool
	level       int
	format      string
	start       int
	name        string // Scribus's numbering it counts in
	own         int    // the number the paragraph says it has (0: none)
}

// listOf reads a paragraph's list: Bullet or Numeration on it or its
// style (or the styles it is based on), or a style named as InQuire's
// list styles.
//
//nolint:gocyclo // one look a place the list can be said
func (rd *reader) listOf(p *para) listInfo {
	var li listInfo
	look := func(n *office.Node) bool {
		if n == nil {
			return false
		}
		found := false
		if v := attr(n, "Bullet"); v != "" {
			li.ok, li.ordered, found = v == "1", false, true
		}
		if v := attr(n, "Numeration"); v != "" && v == "1" {
			li.ok, li.ordered, found = true, true, true
		}
		if n.Has("", "NumerationLevel") {
			li.level = in(n, "NumerationLevel", 0)
		}
		if n.Has("", "NumerationFormat") && li.format == "" {
			li.format = map[string]string{"1": "i", "2": "I", "3": "a", "4": "A"}[attr(n, "NumerationFormat")]
		}
		if n.Has("", "NumerationName") && li.name == "" {
			li.name = attr(n, "NumerationName")
		}
		if n.Has("", "NumerationStart") && li.start == 0 {
			li.start = in(n, "NumerationStart", 1)
		}
		return found
	}
	if p.node != nil && p.node.Has("", "NumerationStart") {
		li.own = in(p.node, "NumerationStart", 0)
	}
	if look(p.node) {
		return li
	}
	name := p.style
	for range 10 {
		var sn *office.Node
		for k, n := range rd.d.pstyles {
			if styleIn(k) == name {
				sn = n
			}
		}
		if sn == nil {
			break
		}
		if look(sn) {
			if lvl, err := strconv.Atoi(listLevel(p.style)); err == nil { // InQuire's list styles: the level in the name
				li.level = lvl - 1
			} else if listLevel(p.style) == "" {
				li.level = 0
			}
			return li
		}
		name = styleIn(attr(sn, "PARENT"))
		if name == "Normal" {
			break
		}
	}
	return li
}

// blocks groups a story's paragraphs into blocks: headings by their
// style's name, lists by Scribus's bullets and numbers, code, quotes,
// tables and items set in the text.
//
//nolint:gocyclo,funlen // one case a kind of paragraph
func (rd *reader) blocks(ps []*para) []*model.Block {
	var out []*model.Block
	var lists []*model.Block // the open lists, outermost first
	closeLists := func() { lists = nil }
	for i := 0; i < len(ps); i++ {
		p := ps[i]
		// items set in the text: a table, a text frame
		var lead []*model.Block
		for _, o := range p.objs {
			switch o.ptype {
			case ptTable:
				lead = append(lead, rd.table(o))
			case ptText:
				lead = append(lead, rd.inlineFrame(o)...)
			}
		}
		if len(lead) > 0 {
			closeLists()
			out = append(out, lead...)
		}
		if !p.text || model.PlainText(p.inlines) == "" && !hasLeaf(p.inlines) {
			if len(p.objs) == 0 && p.node != nil { // an empty paragraph: a line of space in its style
				closeLists()
				e := &model.Block{Kind: model.Raw, Lang: "raw", Attr: rd.direct(p)}
				e.Attr.Set("kind", "para")
				if p.style != "Normal" {
					e.Attr.Classes = []string{p.style}
				}
				out = append(out, e)
			}
			continue
		}
		attrs := rd.direct(p)
		switch {
		case p.style == "Code":
			closeLists()
			var lines []string
			for ; i < len(ps) && ps[i].style == "Code" && ps[i].text; i++ {
				lines = append(lines, codeText(ps[i].inlines))
			}
			i--
			out = append(out, &model.Block{Kind: model.Code, Text: strings.Join(lines, "\n") + "\n"})
			continue
		case p.style == "HorizontalRule" && strings.TrimSpace(model.PlainText(p.inlines)) == "* * *":
			closeLists()
			out = append(out, &model.Block{Kind: model.Break})
			continue
		}
		if lvl := headingLevel(p.style); lvl > 0 {
			closeLists()
			h := &model.Block{Kind: model.Heading, Level: lvl, Inlines: trimmed(p.inlines), Attr: attrs}
			if p.style != "Heading"+strconv.Itoa(lvl) {
				h.Attr.Classes = []string{p.style}
			}
			out = append(out, h)
			continue
		}
		para := &model.Block{Kind: model.Para, Inlines: trimmed(p.inlines), Attr: attrs}
		if li := rd.listOf(p); li.ok {
			level := min(li.level, len(lists)) // a level skipped is the next one
			var list *model.Block
			if level < len(lists) {
				list = lists[level]
				lists = lists[:level+1]
			}
			again := li.own > 0 && list != nil && li.own != list.Start+len(list.Children) // numbered anew
			if list == nil || list.Ordered != li.ordered || li.ordered && (list.Attr.Get("numbering") != li.name || again) {
				list = &model.Block{Kind: model.List, Ordered: li.ordered, Marker: "-", Number: li.format}
				if li.ordered {
					list.Marker = "."
					list.Start = max(li.start, 1)
					if li.own > 0 {
						list.Start = li.own
					}
					list.Attr.Set("numbering", li.name) // until the list is done
				}
				if level == 0 {
					out = append(out, list)
				} else {
					parent := lists[level-1]
					last := parent.Children[len(parent.Children)-1]
					last.Children = append(last.Children, list)
				}
				lists = append(lists[:level], list)
			}
			list.Children = append(list.Children, &model.Block{Kind: model.Item, Children: []*model.Block{para}})
			continue
		}
		if len(lists) > 0 && rd.indented(p) {
			list := lists[len(lists)-1]
			last := list.Children[len(list.Children)-1]
			last.Children = append(last.Children, para)
			continue
		}
		closeLists()
		switch p.style {
		case "Normal", "TableContents":
		case "Quote":
			if n := len(out); n > 0 && out[n-1].Kind == model.Quote {
				out[n-1].Children = append(out[n-1].Children, para)
			} else {
				out = append(out, &model.Block{Kind: model.Quote, Children: []*model.Block{para}})
			}
			continue
		default:
			para.Attr.Classes = []string{p.style}
		}
		out = append(out, para)
	}
	return out
}

// dropNumbering takes off the numbering names lists were grouped by.
func dropNumbering(bs []*model.Block) {
	model.Walk(bs, func(b, _ *model.Block) bool {
		if b.Kind == model.List {
			b.Attr.Delete("numbering")
		}
		return true
	})
}

// indented reports whether a paragraph goes on a list item: set at an
// indent of its own.
func (rd *reader) indented(p *para) bool {
	return p.node != nil && p.node.Has("", "INDENT") && fl(p.node, "INDENT") > 0 && p.style == "Normal"
}

func hasLeaf(ins []model.Inline) bool {
	found := false
	model.WalkInlines([]*model.Block{{Kind: model.Para, Inlines: ins}}, func(in *model.Inline) {
		switch in.Kind {
		case model.Image, model.NoteRef, model.Field:
			found = true
		}
	})
	return found
}

// trimmed is a paragraph's inlines without the spaces at its ends.
func trimmed(ins []model.Inline) []model.Inline {
	if n := len(ins); n > 0 && ins[n-1].Kind == model.Text {
		ins[n-1].Text = strings.TrimRight(ins[n-1].Text, " ")
		if ins[n-1].Text == "" {
			ins = ins[:n-1]
		}
	}
	if len(ins) > 0 && ins[0].Kind == model.Text {
		ins[0].Text = strings.TrimLeft(ins[0].Text, " ")
		if ins[0].Text == "" {
			ins = ins[1:]
		}
	}
	return ins
}

// codeText is a code paragraph's text, its line breaks as new lines.
func codeText(ins []model.Inline) string {
	var b strings.Builder
	for _, in := range ins {
		switch in.Kind {
		case model.HardBreak:
			b.WriteString("\n")
		default:
			b.WriteString(model.PlainText([]model.Inline{in}))
		}
	}
	return b.String()
}

// direct is what a paragraph sets over its style, as attributes.
func (rd *reader) direct(p *para) model.Attr {
	a := p.lifted
	if p.node == nil {
		return a
	}
	own := rd.props(p.node)
	own.Font, own.Bold, own.Italic = nil, nil, nil // the runs say those
	if strings.HasPrefix(p.style, "List") {
		own.IndentLeft, own.IndentFirst = nil, nil // the list's own indents
	}
	style.SetDirect(&a, own, false)
	return a
}

// tcell is a table cell as read.
type tcell struct {
	blocks []*model.Block
	node   *office.Node
}

// table reads a table item: a pipe table when its cells hold one line
// of text each, its first row headings, and none spans; else a grid
// table.
func (rd *reader) table(o *obj) *model.Block {
	grid, simple, header := rd.cells(o)
	areas := strings.Fields(attr(o.n, "CellAreas"))
	if simple && header && len(areas) == 0 {
		t := &model.Block{Kind: model.Table, Header: true}
		for _, row := range grid {
			var cells [][]model.Inline
			for _, c := range row {
				var ins []model.Inline
				if c != nil && len(c.blocks) == 1 {
					ins = c.blocks[0].Inlines
				}
				cells = append(cells, ins)
			}
			t.Rows = append(t.Rows, cells)
		}
		return t
	}
	return rd.gridTable(o, grid, areas, header)
}

// cells are a table item's cells by row and column, whether each holds
// one paragraph, and whether the first row's are headings.
func (rd *reader) cells(o *obj) (grid [][]*tcell, simple, header bool) {
	rows, cols := in(o.n, "Rows", 1), in(o.n, "Columns", 1)
	grid = make([][]*tcell, rows)
	for i := range grid {
		grid[i] = make([]*tcell, cols)
	}
	simple, header = true, true
	td := o.n.Child("", "TableData")
	if td == nil {
		return grid, simple, false
	}
	for _, c := range td.Children("", "Cell") {
		r, k := in(c, "Row", 0), in(c, "Column", 0)
		if r < 0 || r >= rows || k < 0 || k >= cols {
			continue
		}
		ps := rd.paras(c.Child("", "StoryText"))
		x := &tcell{blocks: rd.blocks(ps), node: c}
		if len(x.blocks) > 1 || len(x.blocks) == 1 && x.blocks[0].Kind != model.Para {
			simple = false
		}
		if r == 0 {
			header = header && len(ps) > 0 && ps[0].style == "TableHeading"
		}
		grid[r][k] = x
	}
	return grid, simple, header
}

// gridTable is a table item as a grid table: its spans (CellAreas: row,
// column, rows, columns), widths and cell fills.
func (rd *reader) gridTable(o *obj, grid [][]*tcell, areas []string, header bool) *model.Block {
	spans := map[[2]int][2]int{}
	covered := map[[2]int]bool{}
	for i := 0; i+3 < len(areas); i += 4 {
		r, _ := strconv.Atoi(areas[i])
		k, _ := strconv.Atoi(areas[i+1])
		h, _ := strconv.Atoi(areas[i+2])
		w, _ := strconv.Atoi(areas[i+3])
		spans[[2]int{r, k}] = [2]int{h, w}
		for dr := range h {
			for dc := range w {
				if dr > 0 || dc > 0 {
					covered[[2]int{r + dr, k + dc}] = true
				}
			}
		}
	}
	g := &model.Block{Kind: model.Div, Attr: model.Attr{KV: []model.KV{{Key: "table", Value: "grid"}}}}
	var ws []string
	for _, v := range strings.Fields(attr(o.n, "ColumnWidths")) {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			ws = append(ws, office.Pt(f))
		}
	}
	if len(grid) > 0 && len(ws) == len(grid[0]) {
		g.Attr.Set("columns", strings.Join(ws, " "))
	}
	if header {
		g.Attr.Set("header-rows", "1")
	}
	for r, row := range grid {
		rb := &model.Block{Kind: model.Div, Attr: model.Attr{KV: []model.KV{{Key: "table", Value: "row"}}}}
		for k, c := range row {
			if covered[[2]int{r, k}] {
				continue
			}
			cb := &model.Block{Kind: model.Div, Attr: model.Attr{KV: []model.KV{{Key: "table", Value: "cell"}}}}
			if sp, ok := spans[[2]int{r, k}]; ok {
				if sp[1] > 1 {
					cb.Attr.Set("colspan", strconv.Itoa(sp[1]))
				}
				if sp[0] > 1 {
					cb.Attr.Set("rowspan", strconv.Itoa(sp[0]))
				}
			}
			if c != nil {
				rd.fillCell(cb, c)
			}
			rb.Children = append(rb.Children, cb)
		}
		g.Children = append(g.Children, rb)
	}
	return g
}

// fillCell puts a cell's fill and blocks in its div; the table styles
// InQuire writes its cells in are its own, not said again.
func (rd *reader) fillCell(cb *model.Block, c *tcell) {
	if bg := rd.colorOf(attr(c.node, "FillColor"), attr(c.node, "FillShade")); bg != "" {
		cb.Attr.Set("background", bg)
	}
	for _, b := range c.blocks {
		if b.Kind == model.Para && len(b.Attr.Classes) == 1 && (b.Attr.Classes[0] == "TableHeading" || b.Attr.Classes[0] == "TableContents") {
			b.Attr.Classes = nil
		}
	}
	cb.Children = c.blocks
}

// inlineFrame is a text frame set in the text: its blocks in a div (a
// frame InQuire would anchor to the paragraph).
func (rd *reader) inlineFrame(o *obj) []*model.Block {
	bs := rd.story(o)
	if len(bs) == 0 {
		return nil
	}
	return []*model.Block{{Kind: model.Div, Children: bs}}
}

// listLevel is the level in a list style's name (ListBullet2: "2").
func listLevel(name string) string {
	name = strings.TrimSuffix(name, "Again")
	for _, p := range []string{"ListBullet", "ListNumber"} {
		if rest, ok := strings.CutPrefix(name, p); ok {
			return rest
		}
	}
	return name
}
