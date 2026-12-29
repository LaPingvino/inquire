package rtf

import (
	"cmp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
)

// run is text in one look, or an inline of its own (a picture, a note
// reference, a link, a line break).
type run struct {
	c       chars
	text    string
	special *model.Inline
}

// emitter builds blocks from the text's paragraphs.
type emitter struct {
	rd *reader

	runs    []run
	pending []byte // bytes not yet decoded
	pendCP  int
	pendC   chars
	high    rune // a high surrogate waiting for its pair
	textC   chars
	text    strings.Builder

	blocks []*model.Block
	lists  []*model.Block // the open lists, outermost first
	listID int            // the open list's \ls (-1 for \pn)
	// lsTops are the top-level lists of each \ls, lsCount its top
	// items so far: a list of an \ls goes on from the one before it
	lsTops  map[int][]*model.Block
	lsOrder []int
	lsCount map[int]int

	table     *model.Block
	row       [][]model.Inline
	cell      []model.Inline
	cellOpen  bool
	rowHeader bool
}

func newEmitter(rd *reader) *emitter { return &emitter{rd: rd} }

// cpOf is the code page of text in a font.
func (em *emitter) cpOf(c chars) int {
	if f, ok := em.rd.fonts[c.font]; ok && f.cp != 0 {
		return f.cp
	}
	return em.rd.cp
}

// bytes adds text bytes in the current font's code page.
func (em *emitter) bytes(b []byte, st *state) {
	if len(b) == 0 || st.c.hidden {
		return
	}
	cp := em.cpOf(st.c)
	if len(em.pending) > 0 && (cp != em.pendCP || st.c != em.pendC) {
		em.decodePending()
	}
	em.pending = append(em.pending, b...)
	em.pendCP, em.pendC = cp, st.c
}

func (em *emitter) decodePending() {
	if len(em.pending) == 0 {
		return
	}
	em.addText(decode(em.pending, em.pendCP), em.pendC)
	em.pending = em.pending[:0]
}

// unicode adds a \uN character, pairing surrogates.
func (em *emitter) unicode(r rune, st *state) {
	if st.c.hidden {
		return
	}
	em.decodePending()
	switch {
	case utf16.IsSurrogate(r) && r < 0xDC00:
		em.high = r
		return
	case utf16.IsSurrogate(r) && em.high != 0:
		r = utf16.DecodeRune(em.high, r)
	case utf16.IsSurrogate(r):
		r = unicode.ReplacementChar
	}
	em.high = 0
	em.addText(string(r), st.c)
}

func (em *emitter) unicodeText(s string, st *state) {
	if st.c.hidden {
		return
	}
	em.decodePending()
	em.addText(s, st.c)
}

func (em *emitter) addText(s string, c chars) {
	if s == "" {
		return
	}
	if em.text.Len() > 0 && c != em.textC {
		em.flushText()
	}
	em.textC = c
	em.text.WriteString(s)
}

func (em *emitter) flushText() {
	if em.text.Len() > 0 {
		em.runs = append(em.runs, run{c: em.textC, text: em.text.String()})
		em.text.Reset()
	}
}

// flush ends the text so far as runs.
func (em *emitter) flush() {
	em.decodePending()
	em.flushText()
}

// special adds an inline of its own.
func (em *emitter) special(in model.Inline, st *state) {
	em.flush()
	em.runs = append(em.runs, run{c: st.c, special: &in})
}

// paraStyle is a paragraph's style (nil for none or an unknown one).
func (em *emitter) paraStyle(st *state) *styleDef { return em.rd.styles[st.p.style] }

// endPara ends a paragraph: into a table cell, a list, or the blocks.
//
//nolint:gocyclo // one decision a kind of paragraph
func (em *emitter) endPara(st *state) {
	em.flush()
	runs := em.runs
	em.runs = nil
	sd := em.paraStyle(st)
	name, class := "", ""
	if sd != nil {
		name, class = sd.name, className(sd.name)
	}
	level := headingLevel(name)
	if level == 0 && st.p.outline >= 0 && st.p.outline < 9 {
		level = min(st.p.outline+1, 6)
	}
	if level == 0 && sd != nil && sd.outline >= 0 && sd.outline < 9 {
		level = min(sd.outline+1, 6)
	}
	if st.p.intbl {
		ins := em.inlines(runs, st, false)
		if len(em.cell) > 0 && len(ins) > 0 {
			em.cell = append(em.cell, model.Inline{Kind: model.HardBreak})
		}
		em.cell = append(em.cell, ins...)
		em.cellOpen = true
		return
	}
	em.closeTable()
	if isCode(name) || allMono(runs, em) && !em.base(st, false).mono {
		em.code(runs)
		return
	}
	// A list with no list structure — pandoc's RTF writer makes these:
	// a hanging indent and the marker as literal text before a tab.
	fake, fakeDepth, fakeOK := listLevel{}, 0, false
	if level == 0 && st.p.ls == 0 && !st.p.pn && (class == "" || isListStyle(name)) {
		fake, fakeDepth, runs, fakeOK = fakeList(runs, st)
	}
	ins := em.inlines(runs, st, level > 0)
	if len(ins) == 0 {
		return
	}
	bl := &model.Block{Kind: model.Para, Inlines: ins}
	if level > 0 {
		bl.Kind, bl.Level = model.Heading, level
	} else if class != "" && !isListStyle(name) && !fakeOK {
		bl.Attr.Classes = []string{class}
		em.rd.used[style.Paragraph+"/"+class] = sd
	}
	if bl.Kind == model.Para && isBreak(ins) {
		bl = &model.Block{Kind: model.Break}
	}
	switch {
	case bl.Kind == model.Para && st.p.ls > 0:
		lv := em.rd.level(st.p.ls, st.p.ilvl)
		em.item(bl, st.p.ls, st.p.ilvl, lv)
	case bl.Kind == model.Para && st.p.pn:
		em.item(bl, -1, st.p.pnLevel, listLevel{ordered: st.p.pnOrd, start: st.p.pnStart})
	case bl.Kind == model.Para && fakeOK:
		em.item(bl, -2, fakeDepth, fake)
	default:
		em.add(bl)
	}
}

// level is a list's level: numbered or not, its first number.
func (rd *reader) level(ls, ilvl int) listLevel {
	levels := rd.lists[rd.overrides[ls]]
	if ilvl >= 0 && ilvl < len(levels) {
		return levels[ilvl]
	}
	return listLevel{start: 1}
}

func isCode(name string) bool {
	switch strings.ToLower(strings.ReplaceAll(name, " ", "")) {
	case "code", "sourcecode", "preformattedtext", "htmlpreformatted", "plaintext", "codeblock":
		return true
	}
	return false
}

func isListStyle(name string) bool {
	l := strings.ToLower(name)
	return strings.HasPrefix(l, "list ") || l == "list paragraph" || l == "compact"
}

// allMono reports whether a paragraph's text is all in a fixed-width
// font.
func allMono(runs []run, em *emitter) bool {
	seen := false
	for _, r := range runs {
		if r.special != nil {
			if r.special.Kind != model.HardBreak {
				return false
			}
			continue
		}
		if strings.TrimSpace(r.text) == "" {
			continue
		}
		if !em.mono(r.c) {
			return false
		}
		seen = true
	}
	return seen
}

// mono reports whether text is in a fixed-width font that stands out:
// not when the whole document is in one.
func (em *emitter) mono(c chars) bool {
	if f, ok := em.rd.fonts[em.rd.deff]; ok && f.mono {
		return false
	}
	if f, ok := em.rd.fonts[c.font]; ok && f.mono {
		return true
	}
	if cs := em.rd.styles[c.cs]; cs != nil && c.cs != 0 && cs.c.mono {
		return true
	}
	return false
}

// isBreak reports whether a paragraph is a thematic break: * * * alone.
func isBreak(ins []model.Inline) bool {
	if len(ins) != 1 || ins[0].Kind != model.Text {
		return false
	}
	t := strings.ReplaceAll(strings.TrimSpace(ins[0].Text), " ", "")
	return t == "***" || t == "---" || t == "___"
}

// code adds a paragraph of code: lines of a code block, joined to the
// code block before it.
func (em *emitter) code(runs []run) {
	var sb strings.Builder
	for _, r := range runs {
		switch {
		case r.special != nil && r.special.Kind == model.HardBreak:
			sb.WriteString("\n")
		case r.special == nil:
			sb.WriteString(r.text)
		}
	}
	line := sb.String() + "\n"
	if n := len(em.blocks); len(em.lists) == 0 && n > 0 && em.blocks[n-1].Kind == model.Code {
		em.blocks[n-1].Text += line
		return
	}
	em.add(&model.Block{Kind: model.Code, Text: line})
}

// add adds a block after the open lists.
func (em *emitter) add(bl *model.Block) {
	em.lists = nil
	if bl.Kind == model.Para && bl.Attr.Style() != "" && isQuote(bl.Attr.Style()) {
		bl.Attr.Classes = bl.Attr.Unstyled()
		if n := len(em.blocks); n > 0 && em.blocks[n-1].Kind == model.Quote {
			q := em.blocks[n-1]
			q.Children = append(q.Children, bl)
			return
		}
		em.blocks = append(em.blocks, &model.Block{Kind: model.Quote, Children: []*model.Block{bl}})
		return
	}
	em.blocks = append(em.blocks, bl)
}

func isQuote(class string) bool {
	switch class {
	case "Quote", "Quotations", "BlockText", "BlockQuotation", "BlockQuote", "IntenseQuote":
		return true
	}
	return false
}

// item adds a list item at a depth, opening and closing lists to get
// there.
func (em *emitter) item(bl *model.Block, id, depth int, lv listLevel) {
	depth = min(max(depth, 0), 8)
	if len(em.lists) == 0 || depth == 0 && (em.listID != id || em.lists[0].Ordered != lv.ordered) {
		em.lists = nil
		em.listID = id
		top := newList(lv)
		if em.lsTops == nil {
			em.lsTops, em.lsCount = map[int][]*model.Block{}, map[int]int{}
		}
		if id > 0 {
			if top.Ordered {
				top.Start += em.lsCount[id] // it goes on from the last list of its \ls
			}
			if em.lsTops[id] == nil {
				em.lsOrder = append(em.lsOrder, id)
			}
			em.lsTops[id] = append(em.lsTops[id], top)
		}
		em.blocks = append(em.blocks, top)
		em.lists = []*model.Block{top}
	}
	if depth == 0 && id > 0 {
		em.lsCount[id]++
	}
	if len(em.lists) > depth+1 {
		em.lists = em.lists[:depth+1]
	}
	for len(em.lists) < depth+1 {
		parent := em.lists[len(em.lists)-1]
		if len(parent.Children) == 0 {
			parent.Children = append(parent.Children, &model.Block{Kind: model.Item})
		}
		last := parent.Children[len(parent.Children)-1]
		l := newList(lv)
		last.Children = append(last.Children, l)
		em.lists = append(em.lists, l)
	}
	l := em.lists[len(em.lists)-1]
	l.Children = append(l.Children, &model.Block{Kind: model.Item, Children: []*model.Block{bl}})
}

// nameLists names the numbered lists of one \ls, which go on from each
// other: by its \listname, else list-1, list-2 … (docs/DESIGN.md §3.9).
func (em *emitter) nameLists() {
	n := 0
	for _, id := range em.lsOrder {
		ls := em.lsTops[id]
		if !ls[0].Ordered {
			continue
		}
		name := em.rd.listNames[em.rd.overrides[id]]
		if len(ls) < 2 && name == "" {
			continue
		}
		if name == "" {
			n++
			name = "list-" + strconv.Itoa(n)
		}
		for _, l := range ls {
			l.Attr.Set("list", name)
		}
	}
}

func newList(lv listLevel) *model.Block {
	l := &model.Block{Kind: model.List, Ordered: lv.ordered, Marker: "-"}
	if lv.ordered {
		l.Marker, l.Start, l.Number = cmp.Or(lv.marker, "."), max(lv.start, 1), lv.number
	}
	return l
}

// fakeList recognises a list item with no list structure: a hanging
// indent (\li with a negative \fi) and a literal marker — a bullet
// glyph or a number — before a tab, as pandoc's RTF writer emits.
// The level is the indent in 360-twip steps. The marker and tab are
// stripped from the runs it returns.
func fakeList(runs []run, st *state) (listLevel, int, []run, bool) {
	if st.p.li <= 0 || st.p.fi >= 0 || len(runs) == 0 || runs[0].special != nil {
		return listLevel{}, 0, runs, false
	}
	text := runs[0].text
	tab := strings.IndexByte(text, '\t')
	if tab < 0 {
		return listLevel{}, 0, runs, false
	}
	marker := strings.TrimSpace(text[:tab])
	lv := listLevel{start: 1}
	switch {
	case len([]rune(marker)) == 1 && strings.ContainsRune("•◦▪·–—-*+", []rune(marker)[0]):
	case len(marker) > 1 && (strings.HasSuffix(marker, ".") || strings.HasSuffix(marker, ")")):
		n, err := strconv.Atoi(marker[:len(marker)-1])
		if err != nil {
			return listLevel{}, 0, runs, false
		}
		lv = listLevel{ordered: true, start: n, marker: marker[len(marker)-1:]}
	default:
		return listLevel{}, 0, runs, false
	}
	rest := text[tab+1:]
	out := runs
	if rest == "" {
		out = runs[1:]
	} else {
		out = append([]run{{c: runs[0].c, text: rest}}, runs[1:]...)
	}
	if len(out) == 0 {
		return listLevel{}, 0, runs, false
	}
	return lv, max(st.p.li/360-1, 0), out, true
}

// endCell ends a table cell.
func (em *emitter) endCell(st *state) {
	em.flush()
	if len(em.runs) > 0 {
		inner := *st
		inner.p.intbl = true
		em.endPara(&inner)
	}
	em.row = append(em.row, em.cell)
	em.cell, em.cellOpen = nil, false
}

// endRow ends a table row.
func (em *emitter) endRow() {
	em.flush()
	if em.cellOpen || len(em.runs) > 0 {
		em.endCell(&state{p: paras{intbl: true, outline: -1}})
	}
	if em.table == nil {
		em.lists = nil
		em.table = &model.Block{Kind: model.Table, Header: em.rowHeader}
	}
	em.table.Rows = append(em.table.Rows, em.row)
	em.row = nil
}

// closeTable adds the table being read to the blocks.
func (em *emitter) closeTable() {
	if len(em.row) > 0 {
		em.endRow()
	}
	t := em.table
	if t == nil {
		return
	}
	em.table = nil
	cols := 0
	for _, r := range t.Rows {
		cols = max(cols, len(r))
	}
	for i, r := range t.Rows {
		for len(r) < cols {
			r = append(r, nil)
		}
		t.Rows[i] = r
	}
	t.Align = make([]string, cols)
	em.add(t)
}

// finish ends the last paragraph and gives the blocks.
func (em *emitter) finish() []*model.Block {
	em.flush()
	if len(em.runs) > 0 {
		st := state{}
		st.p.reset()
		em.endPara(&st)
	}
	em.closeTable()
	return em.blocks
}
