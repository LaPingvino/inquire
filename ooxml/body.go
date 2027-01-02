package ooxml

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// item is one body element as read.
type item struct {
	el      *office.Node // the body element
	kind    string       // p, h, li, quote, code, table, break, raw
	block   *model.Block
	level   int       // a list item's depth
	ordered bool      // a list item's: numbered
	start   int       // its number
	num     numFormat // its level's look
	bm      string    // the element's own bookmark: its id
	opaque  []string
	carried []string // the pieces it carries as opaque inlines
	slot    int
	frames  []item // the frames a paragraph anchors: blocks before its own
	// indented: a plain paragraph indented from the left, which after a
	// list item is the item's next paragraph
	indented bool
}

// entry is a top-level block read and the body elements it came from.
type entry struct {
	block   *model.Block
	slots   []int
	opaque  []string
	carried []string
	made    bool // its id was made up (p12)
}

// body elements that are not blocks: they stay with the element after
// them (or the body's end)
var minor = map[string]bool{"bookmarkStart": true, "bookmarkEnd": true, "proofErr": true, "permStart": true,
	"permEnd": true, "commentRangeStart": true, "commentRangeEnd": true, "moveFromRangeStart": true,
	"moveFromRangeEnd": true, "moveToRangeStart": true, "moveToRangeEnd": true}

// majors are the body's block elements, without the minor ones and the
// final section properties.
func majors(body *office.Node) []*office.Node {
	els := body.Elements()
	if n := len(els); n > 0 && els[n-1].Is(W, "sectPr") {
		els = els[:n-1]
	}
	var out []*office.Node
	for _, e := range els {
		if e.Name.Space == W && minor[e.Name.Local] {
			continue
		}
		out = append(out, e)
	}
	if body.Is(W, "body") {
		if c := mainChain(out); c != nil { // the text in a chain of text boxes: its first box's, the rest glue
			var flow []*office.Node
			for _, e := range out {
				switch {
				case e == c.first:
					flow = append(flow, majors(c.head)...)
				case !c.hosts[e]:
					flow = append(flow, e)
				}
			}
			return flow
		}
	}
	return out
}

// unwrapped are the elements with each content control (w:sdt: a
// cover page, a form's field) replaced by what it holds: without
// passthrough its text is read as the document's own, not kept whole as
// raw XML and then left out. A table of contents stays out: Word made it
// from the headings, its page numbers Word's pages'.
func unwrapped(els []*office.Node) []*office.Node {
	var out []*office.Node
	for _, e := range els {
		if e.Is(W, "sdt") && !isTOC(e) {
			if c := e.Child(W, "sdtContent"); c != nil {
				out = append(out, unwrapped(majors(c))...)
			}
			continue
		}
		out = append(out, e)
	}
	return out
}

// isTOC reports whether a content control is Word's table of contents.
func isTOC(sdt *office.Node) bool {
	g := sdt.Path(W, "sdtPr", "docPartObj", "docPartGallery")
	return g != nil && g.Get(W, "val") == "Table of Contents"
}

func (r *reader) body(body *office.Node) []*model.Block {
	if s := body.Elements(); len(s) > 0 && s[len(s)-1].Is(W, "sectPr") {
		r.readPage(s[len(s)-1])
	}
	r.collectBookmarks(body)
	els := majors(body)
	if !r.opt.Passthrough {
		els = unwrapped(els)
	}
	r.idx.Elements = len(els)
	items := make([]item, len(els))
	glueBM := r.glueBookmarks(body)
	for i, e := range els {
		if e.Is(W, "p") {
			items[i] = r.hostParagraph(e, i)
		} else {
			items[i] = r.element(e)
		}
		items[i].slot, items[i].el = i, e
		if items[i].bm == "" {
			items[i].bm = glueBM[e]
		}
	}
	if c := mainChain(slices.DeleteFunc(body.Elements(), func(e *office.Node) bool {
		return e.Is(W, "sectPr") || e.Name.Space == W && minor[e.Name.Local]
	})); c != nil {
		r.layout.SetFlow(c.flowPages()) // its boxes: the masters' flow frames
	}
	return r.group(items)
}

// glueBookmarks are the bookmarks that stand at body level right before
// an element (as pandoc writes a heading's id): the element's id when it
// has none of its own.
func (r *reader) glueBookmarks(body *office.Node) map[*office.Node]string {
	out := map[*office.Node]string{}
	pending := ""
	for _, e := range body.Elements() {
		switch {
		case e.Is(W, "bookmarkStart"):
			if pending == "" && r.validID(e.Get(W, "name")) {
				pending = e.Get(W, "name")
			}
		case e.Name.Space == W && minor[e.Name.Local]:
		default:
			if pending != "" {
				out[e] = pending
				r.glueNames = append(r.glueNames, pending)
			}
			pending = ""
		}
	}
	return out
}

// collectBookmarks notes every bookmark name, so a made-up id never
// takes one, and the names links and reference fields point to.
func (r *reader) collectBookmarks(body *office.Node) {
	depth := 0
	var instr strings.Builder
	var walk func(n *office.Node)
	walk = func(n *office.Node) {
		switch {
		case n.Is(W, "bookmarkStart"):
			r.used[n.Get(W, "name")] = true
		case n.Is(W, "hyperlink"):
			if a := n.Get(W, "anchor"); a != "" {
				r.linked[a] = true
			}
		case n.Is(W, "fldChar"): // a field's instruction may be split over runs
			switch n.Get(W, "fldCharType") {
			case "begin":
				depth++
				if depth == 1 {
					instr.Reset()
				}
			case "separate", "end":
				if depth == 1 {
					if _, a := fieldTarget(instr.String()); a != "" {
						r.linked[a] = true
					}
					instr.Reset()
				}
				if n.Get(W, "fldCharType") == "end" {
					depth = max(depth-1, 0)
				}
			}
		case n.Is(W, "instrText"):
			if depth == 1 {
				instr.WriteString(n.InnerText())
			}
		case n.Is(W, "fldSimple"):
			if _, a := fieldTarget(n.Get(W, "instr")); a != "" {
				r.linked[a] = true
			}
		}
		for _, k := range n.Kids {
			walk(k)
		}
	}
	walk(body)
}

// isTarget reports whether a link to #name will find an id: a bookmark
// of that name that becomes one.
func (r *reader) isTarget(name string) bool { return r.used[name] && r.validID(name) }

func (r *reader) element(e *office.Node) item {
	switch {
	case e.Is(W, "p"):
		return r.paragraph(e)
	case e.Is(W, "tbl"):
		if it, ok := r.table(e); ok {
			return it
		}
		if it, ok := r.gridTable(e); ok {
			return it
		}
	}
	return rawItem(e)
}

// rawItem is an element kept as it is: a {=raw} block with a preview.
func rawItem(e *office.Node) item {
	kind := e.Name.Local
	if e.Name.Space == W {
		kind = "w:" + kind
	}
	b := &model.Block{Kind: model.Raw, Lang: "raw", Text: preview(wText(e))}
	b.Attr.Set("kind", kind)
	return item{kind: "raw", block: b}
}

func preview(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > 60 {
		s = string([]rune(s)[:60]) + "…"
	}
	return s
}

// paraStyle is a paragraph's style id (the default one when it names
// none).
func (r *reader) paraStyle(pPr *office.Node) string {
	if s := office.StyleName(pPr.Child(W, "pStyle").Get(W, "val")); s != "" {
		return s
	}
	return r.defPara
}

// chain is a style and those it is based on.
func (r *reader) chain(id string) []*styleInfo {
	var out []*styleInfo
	for i := 0; i < 12 && id != ""; i++ {
		si := r.styles[id]
		if si == nil {
			break
		}
		out = append(out, si)
		id = si.basedOn
	}
	return out
}

// quoteOf is a quote block in a style ("": the default Quote).
func quoteOf(cls string) *model.Block {
	b := &model.Block{Kind: model.Quote}
	b.Attr.Classes = classes(cls)
	return b
}

// dropClass is classes without c.
func dropClass(cs []string, c string) []string {
	if c == "" {
		return cs
	}
	var out []string
	for _, x := range cs {
		if x != c {
			out = append(out, x)
		}
	}
	return out
}

// quoteLike reports whether a style is based on a quote style: its
// paragraphs are a quote in that style. A quote's source (Attribution,
// "Quote Source") is not one: it stands under its quote.
func (r *reader) quoteLike(sid string) bool {
	if office.SourceStyle(sid) {
		return false
	}
	for _, si := range r.chain(sid)[min(1, len(r.chain(sid))):] {
		if quoteStyles[office.StyleName(si.id)] {
			return true
		}
	}
	return false
}

func (r *reader) headingOf(sid string) int {
	for _, si := range r.chain(sid) {
		if o := si.n.Path(W, "pPr", "outlineLvl"); o != nil {
			if v := atoi(o.Get(W, "val")); v < 9 {
				return min(v+1, 6)
			}
			return 0
		}
		if l := headingLevel(si); l > 0 {
			return min(l, 6)
		}
	}
	if m := headingName.FindStringSubmatch(sid); m != nil {
		return min(int(m[1][0]-'0'), 6)
	}
	return 0
}

// numPr is a paragraph's list: numId and level (directly or from its
// style); "" when none.
func (r *reader) numPr(pPr *office.Node, sid string) (string, int) {
	if n := pPr.Child(W, "numPr"); n != nil {
		return n.Child(W, "numId").Get(W, "val"), atoi(n.Child(W, "ilvl").Get(W, "val"))
	}
	for _, si := range r.chain(sid) {
		if n := si.n.Path(W, "pPr", "numPr"); n != nil {
			return n.Child(W, "numId").Get(W, "val"), atoi(n.Child(W, "ilvl").Get(W, "val"))
		}
	}
	return "", 0
}

var (
	codeStyles  = map[string]bool{"Code": true, "SourceCode": true, "HTMLPreformatted": true}
	quoteStyles = map[string]bool{"Quote": true, "BlockText": true, "IntenseQuote": true}
	plainStyles = map[string]bool{"Normal": true, "BodyText": true, "FirstParagraph": true, "Compact": true}
	itemStyles  = map[string]bool{"ListBullet": true, "ListNumber": true, "ListParagraph": true, "Compact": true}
)

// class is the style class a paragraph gets: none for the style its kind
// is written with anyway.
func (r *reader) class(sid, kind string, level int) string {
	switch {
	case sid == "" || sid == r.defPara || plainStyles[sid]:
		return ""
	case kind == "h" && sid == fmt.Sprintf("Heading%d", level):
		return ""
	case kind == "code" && codeStyles[sid], kind == "quote" && quoteStyles[sid], kind == "li" && itemStyles[sid]:
		return ""
	}
	return sid
}

func (r *reader) paragraph(e *office.Node) item {
	pPr := e.Child(W, "pPr")
	sid := r.paraStyle(pPr)
	if codeStyles[sid] {
		b := &model.Block{Kind: model.Code, Text: codeText(e)}
		b.Attr.Classes = classes(r.class(sid, "code", 0))
		ps := r.inlinesOf(e)
		return item{kind: "code", block: b, bm: ps.bm}
	}
	ps := r.inlinesOf(e)
	if ps.bib { // Word's bibliography: the document's own in its place
		if ps.bibStart {
			return item{kind: "p", block: &model.Block{Kind: model.Div, Attr: model.Attr{ID: "refs"}}}
		}
		return item{kind: "drop", block: &model.Block{Kind: model.Para}}
	}
	ins := ps.inlines()
	if len(ins) == 0 {
		if pPr.Path(W, "pBdr", "bottom") != nil && !ps.content {
			return item{kind: "break", block: &model.Block{Kind: model.Break}, bm: ps.bm, opaque: ps.opaque, carried: ps.carried}
		}
		it := rawItem(e)
		if pPr.Child(W, "sectPr") != nil {
			it.block.Attr.Set("kind", "w:sectPr")
		} else if it.block.Text == "" { // an empty paragraph: its look gives its line's height
			it.block.Attr.Classes = classes(r.class(sid, "p", 0))
			r.direct(it.block, pPr, sid, true)
		}
		return it
	}
	it := item{block: &model.Block{Kind: model.Para, Inlines: ins}, bm: ps.bm, opaque: ps.opaque, carried: ps.carried}
	numID, lvl := r.numPr(pPr, sid)
	switch {
	case r.isNumberedHeading(numID, lvl, sid):
		r.numberedHeading(&it, numID, sid)
	case numID != "" && numID != "0":
		f := r.nums[numID][lvl]
		it.kind, it.level, it.ordered, it.start, it.num = "li", lvl, f.ordered, r.listNumber(e, f, lvl), f
	case r.headingOf(sid) > 0:
		it.kind = "h"
		it.block.Kind, it.block.Level = model.Heading, r.headingOf(sid)
	case quoteStyles[sid] || r.quoteLike(sid):
		it.kind = "quote"
	default:
		it.kind = "p"
		r.caption(it.block)
		if ind := pPr.Child(W, "ind"); ind != nil {
			it.indented = atoi(cmp.Or(ind.Get(W, "left"), ind.Get(W, "start"))) > 0
		}
	}
	it.block.Attr.Classes = classes(r.class(sid, it.kind, it.block.Level))
	r.direct(it.block, pPr, sid, false)
	liftDirect(it.block)
	return it
}

func classes(c string) []string {
	if c == "" {
		return nil
	}
	return []string{c}
}

// codeText is a code paragraph's text: breaks as newlines.
func codeText(e *office.Node) string {
	var b strings.Builder
	var walk func(n *office.Node)
	walk = func(n *office.Node) {
		for _, k := range n.Kids {
			switch {
			case k.Is(W, "t"):
				b.WriteString(k.InnerText())
			case k.Is(W, "tab"):
				b.WriteString("\t")
			case k.Is(W, "br"), k.Is(W, "cr"):
				b.WriteString("\n")
			case k.Is(W, "pPr"), k.Is(W, "rPr"), k.Is(W, "del"), k.Is(W, "instrText"):
			default:
				walk(k)
			}
		}
	}
	walk(e)
	return b.String()
}

// table reads a table that maps: one paragraph a cell; spans and
// cell shading are the model's own now (a cell's background).
func (r *reader) table(e *office.Node) (item, bool) {
	tb := &model.Block{Kind: model.Table}
	if s := office.StyleName(e.Path(W, "tblPr", "tblStyle").Get(W, "val")); s != "" && s != "Table" && s != "TableGrid" {
		tb.Attr.Classes = []string{s}
	}
	var opaque, carried []string
	bm := ""
	marked := false // the header row is marked in the source (w:tblHeader)
	// spans are the table's cell spans as read (gridSpan, and a vMerge
	// restart with the continues under it), vm the cells a vMerge
	// continues (they hold nothing)
	var spans [][]model.CellSpan
	var backgrounds [][]string
	var vm [][]bool
	type restart struct{ r, c, cols int }
	var restarts []restart
	for ri, tr := range e.Children(W, "tr") {
		if tr.Path(W, "trPr", "tblHeader") != nil {
			if ri > 0 {
				return item{}, false // more header rows than a pipe table has: a grid's
			}
			tb.Header = true
			marked = true
		}
		var row [][]model.Inline
		var vmRow []bool
		var bgs []string
		place := func(in []model.Inline, cont bool, bg string) {
			row = append(row, in)
			vmRow = append(vmRow, cont)
			bgs = append(bgs, bg)
		}
		for ci, tc := range tr.Elements() {
			if tc.Is(W, "trPr") || tc.Is(W, "tblPrEx") || tc.Name.Space == W && minor[tc.Name.Local] {
				continue
			}
			ps, ok := r.cell(tc)
			if !ok {
				return item{}, false
			}
			if ri == 0 && ci == 0 || ri == 0 && bm == "" {
				bm = ps.bm
			}
			opaque = append(opaque, ps.opaque...)
			carried = append(carried, ps.carried...)
			pr := tc.Child(W, "tcPr")
			gs := 1
			if pr != nil {
				gs = max(atoiW(pr.Child(W, "gridSpan").Get(W, "val")), 1)
			}
			col := len(row)
			switch merge := pr.Child(W, "vMerge"); {
			case merge != nil && merge.Get(W, "val") != "restart":
				place(nil, true, "") // a vMerge continued: the cell above stands for it
				for k := 1; k < gs; k++ {
					place(nil, true, "")
				}
			default:
				if merge != nil {
					restarts = append(restarts, restart{ri, col, gs})
				}
				bg := ""
				if shd := getShd(pr); shd != nil {
					bg = *shd
				}
				place(ps.inlines(), false, bg)
				r.cellAlign(tb, len(row)-1, tc)
				for k := 1; k < gs; k++ {
					place(nil, false, "")
				}
				if gs > 1 {
					for len(spans) <= ri {
						spans = append(spans, nil)
					}
					for len(spans[ri]) <= col {
						spans[ri] = append(spans[ri], model.CellSpan{})
					}
					spans[ri][col].Cols = gs
				}
			}
		}
		tb.Rows = append(tb.Rows, row)
		backgrounds = append(backgrounds, bgs)
		vm = append(vm, vmRow)
	}
	for _, rs := range restarts { // a restart's rows: the continues under it
		n := 1
		for r := rs.r + 1; r < len(vm) && rs.c < len(vm[r]) && vm[r][rs.c]; r++ {
			n++
		}
		if n > 1 {
			for len(spans) <= rs.r {
				spans = append(spans, nil)
			}
			for len(spans[rs.r]) <= rs.c {
				spans[rs.r] = append(spans[rs.r], model.CellSpan{})
			}
			spans[rs.r][rs.c].Rows = n
		}
	}
	for _, row := range spans {
		for _, s := range row {
			if s.Cols > 1 || s.Rows > 1 {
				tb.Spans = spans
			}
		}
	}
	tb.CellBackgrounds = backgrounds
	if !tb.HasCellBackgrounds() {
		tb.CellBackgrounds = nil
	}
	if len(tb.Rows) == 0 {
		return item{}, false
	}
	if tb.HasSpans() {
		// a spanned table is a simple table only when its header row
		// is marked in the source (a pipe table has one; a merged
		// table without one is a layout grid, read as one), its rows
		// all fill the grid (a row that does not is a grid's, whose
		// cells are placed by the grid's own reading), and its style
		// is not the file's own Table Grid (its borders are a grid's,
		// as gridTable reads them)
		if !marked {
			return item{}, false
		}
		cols := len(e.Path(W, "tblGrid").Children(W, "gridCol"))
		if cols == 0 {
			cols = len(tb.Rows[0])
		}
		for _, row := range tb.Rows {
			if len(row) != cols {
				return item{}, false
			}
		}
		if e.Path(W, "tblPr", "tblStyle").Get(W, "val") == "TableGrid" &&
			r.styles["TableGrid"] != nil && r.styles["TableGrid"].typ == "table" {
			return item{}, false
		}
	}
	if !tb.Header {
		tb.Header = true // djot tables have a header row
		opaque = append(opaque, "table without header row")
	}
	r.tableKeeps(tb, e)
	if cols := tableColumns(e); cols != "" {
		tb.Attr.Set("columns", cols)
	}
	return item{kind: "table", block: tb, bm: bm, opaque: opaque, carried: carried}, true
}

// tableKeeps reads a table's keeps as Word keeps a table: every row
// w:cantSplit and the paragraphs of all rows but the last w:keepNext is
// kept together; the last row's kept with the next too, kept with what
// follows (cantSplit alone, common in any file, is not a keep). Keeps its
// table style has are not said again on it.
func (r *reader) tableKeeps(tb *model.Block, e *office.Node) {
	trs := e.Children(W, "tr")
	if len(trs) == 0 {
		return
	}
	kept := func(tr *office.Node) bool { // every paragraph of the row kept with the next
		n := 0
		for _, tc := range tr.Children(W, "tc") {
			for _, p := range tc.Children(W, "p") {
				if b := onOff(p.Path(W, "pPr", "keepNext")); b == nil || !*b {
					return false
				}
				n++
			}
		}
		return n > 0
	}
	together := len(trs) > 1
	for i, tr := range trs {
		if tr.Path(W, "trPr", "cantSplit") == nil || i < len(trs)-1 && !kept(tr) {
			together = false
		}
	}
	next := kept(trs[len(trs)-1]) && (together || len(trs) == 1 || kept(trs[0]))
	st := "Table"
	if s := tb.Attr.Style(); s != "" {
		st = s
	}
	sp := r.sheet.Resolve(style.Table, st)
	if together && (sp.KeepTogether == nil || !*sp.KeepTogether) {
		tb.Attr.Set("keep-together", "true")
	}
	if next && (sp.KeepWithNext == nil || !*sp.KeepWithNext) {
		tb.Attr.Set("keep-with-next", "true")
	}
}

// tableColumns are a simple table's columns' widths when they are not
// even (as a fresh table's, or any word processor's by default) unless
// its layout is fixed ("3cm 2.5cm"; "" then).
func tableColumns(e *office.Node) string {
	var ws []float64
	for _, g := range e.Path(W, "tblGrid").Children(W, "gridCol") {
		f, ok := twipsPt(g.Get(W, "w"))
		if !ok || f <= 0 {
			return ""
		}
		ws = append(ws, f)
	}
	if len(ws) == 0 {
		return ""
	}
	even := true
	for _, w := range ws {
		even = even && math.Abs(w-ws[0]) < 0.1
	}
	if even && e.Path(W, "tblPr", "tblLayout").Get(W, "type") != "fixed" { // even columns: a table as wide as its text, as any
		return ""
	}
	var out []string
	for _, w := range ws {
		out = append(out, units.Readable(w))
	}
	return strings.Join(out, " ")
}

// cell reads a cell that maps.
func (r *reader) cell(tc *office.Node) (*pstate, bool) {
	if !tc.Is(W, "tc") {
		return nil, false
	}
	if pr := tc.Child(W, "tcPr"); pr != nil && pr.Child(W, "hMerge") != nil {
		return nil, false // merged the old way: a grid's cell (gridSpan and vMerge are a simple table's spans; shading is its background)
	}
	var ps []*office.Node
	for _, k := range tc.Elements() {
		switch {
		case k.Is(W, "tcPr"), k.Name.Space == W && minor[k.Name.Local]:
		case k.Is(W, "p"):
			ps = append(ps, k)
		default:
			return nil, false
		}
	}
	if len(ps) != 1 {
		return nil, false
	}
	st := r.inlinesOf(ps[0])
	return st, !st.content
}

func (r *reader) cellAlign(tb *model.Block, c int, tc *office.Node) {
	for len(tb.Align) <= c {
		tb.Align = append(tb.Align, "")
	}
	if tb.Align[c] != "" {
		return
	}
	if j := tc.Path(W, "p", "pPr", "jc"); j != nil {
		if a := jcIn[j.Get(W, "val")]; a != "" && a != "justify" {
			tb.Align[c] = a
		}
	}
}

// group makes top-level blocks of the items: neighbouring list items one
// list, neighbouring quoted paragraphs one quote.
func (r *reader) group(items []item) []*model.Block {
	var out []*model.Block
	for i := 0; i < len(items); {
		j := i + 1
		switch items[i].kind {
		case "li":
			for j < len(items) && (items[j].kind == "li" && (items[j].level > 0 || sameList(items[j], items[i])) ||
				items[j].kind == "p" && items[j].indented) {
				j++
			}
		case "quote": // a quote a style
			for j < len(items) && items[j].kind == "quote" && items[j].block.Attr.Style() == items[i].block.Attr.Style() {
				j++
			}
		}
		for _, it := range items[i:j] {
			for _, f := range it.frames {
				f.slot = -1
				out = append(out, r.top([]item{f}))
			}
		}
		if items[i].kind == "drop" {
			i = j
			continue
		}
		if items[i].kind == "raw" && !r.opt.Passthrough {
			if sb := r.standIn(items[i]); sb != nil {
				out = append(out, sb)
			}
			i = j
			continue
		}
		out = append(out, r.tops(items[i:j])...)
		i = j
	}
	return out
}

// standIn is what a raw element becomes without passthrough: its text
// as a plain paragraph, or nothing; what is lost is noted.
func (r *reader) standIn(it item) *model.Block {
	kind, e := it.block.Attr.Get("kind"), it.el
	switch {
	case e == nil || kind == "w:sectPr":
		return nil
	case office.BreakStandIn(it.block) != nil:
		return office.BreakStandIn(it.block)
	case e.Is(W, "sdt") && isTOC(e):
		return r.tocBlock(e) // (its entries made again from the headings)
	}
	if len(it.frames) > 0 { // its text is its frames'
		return nil
	}
	if sb := office.StandIn(kind, wText(e)); sb != nil {
		r.losses = append(r.losses, fmt.Sprintf("a %s InQuire does not model kept as plain text: %q", kind, preview(model.PlainText(sb.Inlines))))
		return sb
	}
	if what := unmodelled(e); what != "" {
		r.losses = append(r.losses, what+" left out")
	}
	return nil
}

// unmodelled names what a paragraph without text holds that InQuire
// does not model ("" for nothing: an empty paragraph).
func unmodelled(e *office.Node) string {
	switch {
	case e.Find(W, "object") != nil:
		return "an embedded object (w:object)"
	case e.Find(A, "graphicData") != nil:
		return "a drawing (" + e.Find(A, "graphicData").Get("", "uri") + ")"
	case e.Find(W, "pict") != nil:
		return "a VML drawing (w:pict)"
	case e.Find(MC, "AlternateContent") != nil:
		return "a drawing (mc:AlternateContent)"
	}
	return ""
}

// top is the top-level block of a group of items, with its id.
func (r *reader) top(items []item) *model.Block {
	var b *model.Block
	e := entry{}
	for _, it := range items {
		e.slots = append(e.slots, it.slot)
		e.opaque = append(e.opaque, it.opaque...)
		e.carried = append(e.carried, it.carried...)
	}
	switch items[0].kind {
	case "li":
		b = listOf(items)
		if it := items[0]; it.ordered && it.level == 0 {
			if r.listsBy == nil {
				r.listsBy = map[string][]*model.Block{}
			}
			if r.listsBy[it.num.counter] == nil {
				r.countersInOrder = append(r.countersInOrder, it.num.counter)
				if it.num.name != "" {
					b.Attr.Set("list", it.num.name) // its own name, kept on the first; nameLists names the rest
				}
			}
			r.listsBy[it.num.counter] = append(r.listsBy[it.num.counter], b)
		}
		for _, it := range items[1:] {
			if it.bm != "" && r.validID(it.bm) {
				it.block.Attr.ID = it.bm
			}
		}
	case "quote":
		b = quoteOf(items[0].block.Attr.Style())
		for k, it := range items {
			it.block.Attr.Classes = dropClass(it.block.Attr.Classes, b.Attr.Style())
			if k > 0 && it.bm != "" && r.validID(it.bm) {
				it.block.Attr.ID = it.bm
			}
			b.Children = append(b.Children, it.block)
		}
	default:
		b = items[0].block
	}
	e.block = b
	if items[0].kind == "frame" {
		e.made = true // its name, never written as a bookmark
		if id := r.props[office.FrameIDProp(b.Attr.Get("frame"))]; id != "" && r.validID(id) {
			b.Attr.ID = id // the id the document gave it
		} else if !r.opt.Passthrough {
			b.Attr.ID = ""
		}
	} else {
		e.made = r.setID(b, items[0].bm, items[0].slot)
	}
	r.entries = append(r.entries, e)
	return b
}

// setID gives a block its id: its bookmark's name, else (passthrough) one
// made from its place in the body, p1, p2, …; made reports the latter.
func (r *reader) setID(b *model.Block, bm string, slot int) bool {
	if bm != "" && r.validID(bm) {
		if b.Kind == model.Heading && !r.opt.Passthrough && bm == model.Slug(model.PlainText(b.Inlines)) {
			return false // the id it gets anyway
		}
		b.Attr.ID = bm
		return false
	}
	if !r.opt.Passthrough {
		return false
	}
	id := fmt.Sprintf("%sp%d", r.prefix, slot+1)
	for r.used[id] {
		id += "x"
	}
	r.used[id] = true
	b.Attr.ID = id
	return true
}

// validID reports whether a bookmark name can be a block id: of id
// characters, and visible (no leading _) or the target of a link.
func (r *reader) validID(s string) bool {
	if s == "" || s[0] == '_' && !r.linked[s] {
		return false
	}
	for _, c := range []byte(s) {
		ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.'
		if !ok {
			return false
		}
	}
	return true
}

// listNumber is a list paragraph's number: its level's count so far in
// the document (lists of one numbering continue each other across what
// stands between them), from the level's start; a higher level's item
// restarts the levels under it.
func (r *reader) listNumber(e *office.Node, f numFormat, lvl int) int {
	if n, ok := r.listNo[e]; ok {
		return n
	}
	if r.counts == nil {
		r.counts = map[string]*[9]int{}
	}
	c := r.counts[f.counter]
	if c == nil {
		c = &[9]int{}
		r.counts[f.counter] = c
	}
	lvl = min(max(lvl, 0), 8)
	c[lvl]++
	for d := lvl + 1; d < len(c); d++ {
		c[d] = 0
	}
	n := max(f.start, 1) + c[lvl] - 1
	if r.listNo == nil {
		r.listNo = map[*office.Node]int{}
	}
	r.listNo[e] = n
	return n
}

// isNumberedHeading reports whether a paragraph of a heading style in
// a numbered numbering is a numbered heading.
func (r *reader) isNumberedHeading(numID string, lvl int, sid string) bool {
	return numID != "" && numID != "0" && r.headingOf(sid) > 0 && r.nums[numID][lvl].ordered
}

// caption reads a label around a SEQ field back as the paragraph's
// counter (model.ReadCaption), its format the counter's unless the
// default.
func (r *reader) caption(b *model.Block) {
	if name, f, ok := model.ReadCaption(b); ok {
		if d := model.DefaultCounter(name); len(d.Format) == 0 || d.Format[0] != f {
			r.setCounter(name, model.Counter{Format: []string{f}})
		}
	}
}

// numberedHeading makes a numbered heading's item: Word's outline
// numbering, a counter's (docs/DESIGN.md §3.9).
func (r *reader) numberedHeading(it *item, numID, sid string) {
	it.kind = "h"
	it.block.Kind, it.block.Level = model.Heading, r.headingOf(sid)
	name, c := counterOf(r.nums[numID])
	r.setCounter(name, c)
	it.block.Attr.Set("numbering", name)
}

// setCounter defines a counter the document uses, as styles.toml's
// [numbering.NAME].
func (r *reader) setCounter(name string, c model.Counter) {
	if r.sheet.Numbering == nil {
		r.sheet.Numbering = map[string]model.Counter{}
	}
	r.sheet.Numbering[name] = c
}

// nameLists names the lists that go on from each other, counting in
// one numbering with other content between them: by their numbering's
// w:name, else list-1, list-2 … in the order the first of each stands
// (docs/DESIGN.md §3.9). A numbering of one list keeps a name only if
// it has one of its own.
func (r *reader) nameLists() {
	n := 0
	for _, c := range r.countersInOrder {
		ls := r.listsBy[c]
		name := model.ListName(ls[0])
		if len(ls) < 2 {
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

// sameList reports whether a top-level list item goes on the list
// another started: both numbered or not, numbered alike, counted
// together.
func sameList(a, b item) bool {
	return a.ordered == b.ordered && a.num.number == b.num.number && a.num.marker == b.num.marker &&
		a.num.bullet == b.num.bullet && (!a.ordered || a.num.counter == b.num.counter)
}

// setBullet gives a bullet list the bullet its level has, if not a usual
// one: bullet="➢" (and bullet-font= when the glyph is only the font's).
func setBullet(l *model.Block, f numFormat) {
	if f.bullet != "" {
		l.Attr.Set("bullet", f.bullet)
		if f.font != "" {
			l.Attr.Set("bullet-font", f.font)
		}
	}
}

// listOf nests list items by their level.
func listOf(items []item) *model.Block {
	newList := func(it item) *model.Block {
		l := &model.Block{Kind: model.List, Ordered: it.ordered, Marker: "-"}
		if it.ordered {
			l.Start, l.Marker, l.Number = it.start, it.num.marker, it.num.number
		} else {
			setBullet(l, it.num)
		}
		return l
	}
	root := newList(items[0])
	stack := []*model.Block{root}
	heads := []item{items[0]} // the item each list on the stack began with
	for _, it := range items {
		if it.kind == "p" { // the last item's next paragraph, indented as the item's text is
			l := stack[len(stack)-1]
			last := l.Children[len(l.Children)-1]
			it.block.Attr.Delete("indent-left")
			last.Children = append(last.Children, it.block)
			continue
		}
		d := min(it.level, len(stack))
		if d > 0 && d < len(stack) && !sameList(heads[d], it) {
			// a sublist numbered otherwise than the one before it in
			// the item: a list of its own (alpha, then roman)
			stack, heads = stack[:d], heads[:d]
		}
		if d < len(stack) {
			stack, heads = stack[:d+1], heads[:d+1]
		} else {
			parent := stack[len(stack)-1]
			if len(parent.Children) == 0 {
				parent.Children = append(parent.Children, &model.Block{Kind: model.Item})
			}
			last := parent.Children[len(parent.Children)-1]
			nl := newList(it)
			last.Children = append(last.Children, nl)
			stack, heads = append(stack, nl), append(heads, it)
		}
		l := stack[d]
		l.Children = append(l.Children, &model.Block{Kind: model.Item, Children: []*model.Block{it.block}})
	}
	return root
}

// tops is a group's top-level block, or, in passthrough, when its djot
// would not read back as that block, its elements as raw blocks.
func (r *reader) tops(items []item) []*model.Block {
	b := r.top(items)
	if !r.opt.Passthrough || b.Kind == model.Raw || readsBack(b, len(items)) {
		return []*model.Block{b}
	}
	if r.entries[len(r.entries)-1].made {
		delete(r.used, b.Attr.ID) // the raw block takes it again
	}
	r.entries = r.entries[:len(r.entries)-1]
	var out []*model.Block
	for _, it := range items {
		raw := rawItem(it.el)
		raw.slot, raw.el, raw.bm = it.slot, it.el, it.bm
		out = append(out, r.top([]item{raw}))
	}
	return out
}

// readsBack reports whether a block's djot reads back as one block with
// as many units.
func readsBack(b *model.Block, slots int) bool {
	doc := djot.Parse(djot.WriteBlock(b))
	var tops []*model.Block
	for _, x := range doc.Blocks {
		if x.Kind != model.Footnote {
			tops = append(tops, x)
		}
	}
	return len(tops) == 1 && tops[0].Kind == b.Kind && len(unitsOf(tops[0])) == slots
}
