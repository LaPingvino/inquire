package odf

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
)

// item is one body element as read.
type item struct {
	el      *office.Node // the body element
	kind    string       // p, h, quote, code, list, table, break, raw
	block   *model.Block
	bm      string
	opaque  []string
	carried []string
	slot    int
	paras   int    // a list's paragraphs read so far
	frames  []item // the frames a paragraph anchors: blocks before its own
}

// office:text children that are not blocks: declarations at its start,
// soft page breaks between paragraphs
var minor = map[string]bool{"sequence-decls": true, "tracked-changes": true, "user-field-decls": true,
	"variable-decls": true, "dde-connection-decls": true, "alphabetical-index-auto-mark-file": true, "forms": true,
	"calculation-settings": true, "content-validations": true, "label-ranges": true, "soft-page-break": true}

// majors are office:text's block elements. A text:section's blocks
// count as the body's own: its start and end tags stay in the glue
// between them.
//
// A chain of text boxes holding the document's text (mainChain) counts
// as the body: its first box's blocks are the body's own, its other
// boxes the room the text flows on in (glue, as the section's tags).
func majors(text *office.Node) []*office.Node {
	var chain []*office.Node
	if text.Is(Office, "text") {
		chain = mainChain(slices.DeleteFunc(text.Elements(), func(e *office.Node) bool { return minor[e.Name.Local] }))
	}
	var out []*office.Node
	for _, e := range text.Elements() {
		switch {
		case len(chain) > 0 && e == chain[0]:
			out = append(out, majors(textBoxOf(e))...)
		case slices.Contains(chain, e):
		case minor[e.Name.Local]:
		case e.Is(Text, "section"):
			out = append(out, majors(e)...)
		default:
			out = append(out, e)
		}
	}
	return out
}

func (r *reader) body(text *office.Node) []*model.Block {
	r.collectBookmarks(text)
	els := majors(text)
	r.idx.Elements = len(els)
	items := make([]item, len(els))
	for i, e := range els {
		items[i] = r.element(e)
		items[i].slot, items[i].el = i, e
		if items[i].kind == "frame" {
			r.idx.Frames[len(r.idx.Frames)-1].Host = -1
		}
		for k := range items[i].frames {
			r.idx.Frames[len(r.idx.Frames)-len(items[i].frames)+k].Host = i
		}
	}
	blocks := r.group(items)
	if chain := mainChain(slices.DeleteFunc(text.Elements(), func(e *office.Node) bool { return minor[e.Name.Local] })); chain != nil {
		r.layout.SetFlow(flowPages(chain)) // its boxes: the masters' flow frames
	}
	return append(blocks, r.masterFrames(text)...) // headers and footers after the body
}

// hostParagraph reads a body paragraph and the frames it anchors (each a
// block before it); a paragraph that holds nothing else is kept raw.
func (r *reader) hostParagraph(e *office.Node) item {
	var frames []item
	hosted := hostedFrames(e)
	lifted := false
	if k := e.Elements(); len(k) == 1 && len(e.Kids) == 1 && k[0].Is(Draw, "frame") &&
		office.Lifted(r.props, k[0].Get(Draw, "name")) {
		hosted, lifted = k, true // a paragraph frame written as a character (liftedFrame): the paragraph only its holder
	}
	for _, f := range hosted {
		if r.inFrame && frameKind(f) != "text" {
			continue // a picture in a frame's text stays in its line
		}
		if it, ok := r.frameItem(f, -1, 0, len(frames)); ok {
			it.el = f
			r.hosted[f] = layout.FrameOf(it.block)
			frames = append(frames, it)
		}
	}
	it := r.paragraph(e)
	if lifted {
		it = rawItem(e) // dropped, its frame a block (kept in a patch)
	}
	it.frames = frames
	return it
}

func (r *reader) collectBookmarks(n *office.Node) {
	if n.Is(Text, "bookmark") || n.Is(Text, "bookmark-start") {
		r.used[n.Get(Text, "name")] = true
	}
	for _, k := range n.Kids {
		r.collectBookmarks(k)
	}
}

func (r *reader) element(e *office.Node) item {
	switch {
	case e.Is(Text, "p"), e.Is(Text, "h"):
		return r.hostParagraph(e)
	case (e.Is(Draw, "frame") || isShapeFrame(e)) && !r.inFrame:
		if it, ok := r.frameItem(e, 0, -1, 0); ok {
			return it
		}
	case e.Is(Text, "list"):
		if it, ok := r.list(e); ok {
			return it
		}
	case e.Is(Text, "table-of-content") && !r.opt.Passthrough:
		return r.tocItem(e)
	case e.Is(Table, "table"):
		if it, ok := r.table(e); ok {
			return it
		}
		if it, ok := r.gridTable(e); ok {
			return it
		}
	}
	return rawItem(e)
}

var prefixes = map[string]string{Text: "text:", Table: "table:", Draw: "draw:", Office: "office:"}

func rawItem(e *office.Node) item {
	b := &model.Block{Kind: model.Raw, Lang: "raw", Text: preview(e.InnerText())}
	b.Attr.Set("kind", prefixes[e.Name.Space]+e.Name.Local)
	return item{kind: "raw", block: b}
}

func preview(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > 60 {
		s = string([]rune(s)[:60]) + "…"
	}
	return s
}

// paraStyle is the named style a paragraph's style is (an automatic
// style stands for its parent).
func (r *reader) paraStyle(name string) string {
	if a := r.auto("paragraph/" + name); a != nil {
		name = a.Get(Style, "parent-style-name")
	}
	return r.styleName(style.Paragraph, name)
}

// direct is the direct formatting a paragraph's automatic style sets
// over its named style, as the block's attributes (docs/DESIGN.md §4.2).
func (r *reader) direct(b *model.Block, styleName string) {
	a := r.auto("paragraph/" + styleName)
	if a == nil {
		return
	}
	var p style.Props
	readProps(a, &p)
	r.family(&p)
	named := r.paraStyle(styleName)
	if named == "" {
		named = "Normal"
	}
	base := r.sheet.Resolve(style.Paragraph, named)
	style.SetDirect(&b.Attr, style.DirectOnly(p, base), false)
	if p.PageBreakBefore.On() {
		b.Attr.Set("page-break-before", "true")
	}
	if p.KeepWithNext != nil && *p.KeepWithNext && (base.KeepWithNext == nil || !*base.KeepWithNext) {
		b.Attr.Set("keep-with-next", "true")
	}
}

var (
	codeStyles  = map[string]bool{"Code": true, "Preformatted_20_Text": true, "Source_20_Code": true}
	quoteStyles = map[string]bool{"Quote": true, "Quotations": true}
	plainStyles = map[string]bool{"Normal": true, "Default_20_Paragraph_20_Style": true, "": true}
	breakStyles = map[string]bool{"HorizontalLine": true, "Horizontal_20_Line": true}
)

// class is the style class a paragraph gets: none for the style its kind
// is written with anyway.
func class(sid, kind string, level int) string {
	switch {
	case plainStyles[sid] && kind != "h":
		return ""
	case kind == "h" && (sid == fmt.Sprintf("Heading%d", level) || sid == fmt.Sprintf("Heading_20_%d", level) || sid == ""):
		return ""
	case kind == "code" && codeStyles[sid], kind == "quote" && quoteStyles[sid], kind == "li" && strings.HasPrefix(sid, "List"):
		return ""
	}
	return office.StyleName(sid)
}

// quoteLike reports whether a style is based on a quote style: its
// paragraphs are a quote in that style. A quote's source (Attribution,
// "Quote Source") is not one: it stands under its quote.
func (r *reader) quoteLike(sid string) bool {
	if office.SourceStyle(sid) {
		return false
	}
	chain := r.sheet.Chain(style.Paragraph, sid)
	for _, n := range chain[min(1, len(chain)):] {
		if quoteStyles[n] {
			return true
		}
	}
	return false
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

func classes(c string) []string {
	if c == "" {
		return nil
	}
	return []string{c}
}

func (r *reader) paragraph(e *office.Node) item {
	sn := e.Get(Text, "style-name")
	sid := r.paraStyle(sn)
	ps := r.inlinesOf(e)
	if codeStyles[sid] && e.Is(Text, "p") {
		b := &model.Block{Kind: model.Code, Text: codeText(e)}
		b.Attr.Classes = classes(class(sid, "code", 0))
		return item{kind: "code", block: b, bm: ps.bm, opaque: ps.opaque, carried: ps.carried}
	}
	ins := ps.inlines()
	if len(ins) == 0 {
		if breakStyles[sid] && !ps.content {
			return item{kind: "break", block: &model.Block{Kind: model.Break}}
		}
		it := rawItem(e)
		if e.Is(Text, "p") || e.Is(Text, "h") { // an empty paragraph: a line in its style
			it.block.Attr.Classes = classes(class(sid, "p", 0))
			r.direct(it.block, sn)
			r.emptySpans(it.block, e)
		}
		return it
	}
	it := item{kind: "p", block: &model.Block{Kind: model.Para, Inlines: ins}, bm: ps.bm, opaque: ps.opaque, carried: ps.carried}
	switch {
	case e.Is(Text, "h"):
		lvl := atoi(e.Get(Text, "outline-level"))
		if lvl < 1 {
			lvl = 1
		}
		it.kind, it.block.Kind, it.block.Level = "h", model.Heading, min(lvl, 6)
		r.caption(it.block)
		if r.outline != "" && e.Get(Text, "is-list-header") == "true" && model.CounterName(it.block) == "" {
			it.block.Attr.Set("numbering", "none") // a heading the chapter numbering leaves out
		}
	case quoteStyles[sid] || r.quoteLike(sid):
		it.kind = "quote"
	default:
		r.caption(it.block)
	}
	it.block.Attr.Classes = classes(class(sid, it.kind, it.block.Level))
	r.direct(it.block, sn)
	return it
}

// emptySpans sets on an empty paragraph the font of the empty spans in
// it: the line it takes is as high as their letters would be (an office
// suite keeps the font chosen there for what is typed next).
func (r *reader) emptySpans(b *model.Block, e *office.Node) {
	var walk func(n *office.Node)
	walk = func(n *office.Node) {
		for _, k := range n.Elements() {
			if k.Is(Text, "span") {
				if a := r.auto("text/" + k.Get(Text, "style-name")); a != nil {
					var p style.Props
					readProps(a, &p)
					r.family(&p)
					style.SetDirect(&b.Attr, p, true)
				}
			}
			if k.Is(Text, "span") || k.Is(Text, "a") {
				walk(k)
			}
		}
	}
	walk(e)
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return n
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// codeText is a code paragraph's text: line breaks as newlines. White
// space in the XML collapses and is dropped at the ends, as ODF has it;
// text:s, text:tab and text:line-break stand (kept apart as private-use
// characters until then).
func codeText(e *office.Node) string {
	var b strings.Builder
	var walk func(n *office.Node)
	walk = func(n *office.Node) {
		for _, k := range n.Kids {
			switch {
			case k.IsText():
				b.WriteString(spaceRE.ReplaceAllString(k.Text, " "))
			case k.Is(Text, "s"):
				b.WriteString(strings.Repeat("\uE000", max(atoi(k.Get(Text, "c")), 1)))
			case k.Is(Text, "tab"):
				b.WriteString("\uE001")
			case k.Is(Text, "line-break"):
				b.WriteString("\uE002")
			case k.Is(Text, "note"), k.Is(Office, "annotation"), k.Is(Text, "change"):
			default:
				walk(k)
			}
		}
	}
	walk(e)
	s := spaceRE.ReplaceAllString(strings.Trim(b.String(), " "), " ")
	return strings.NewReplacer("\uE000", " ", "\uE001", "\t", "\uE002", "\n").Replace(s)
}

// listLevel is what a list style says of a level: numbered or not, its
// first number, numbering and marker, its bullet if not a usual one.
func (r *reader) listLevel(styleName string, depth int) listLevel {
	plain := listLevel{start: 1}
	ls := r.lists[styleName]
	if ls == nil {
		return plain
	}
	for _, l := range ls.Elements() {
		if atoi(l.Get(Text, "level")) != depth+1 {
			continue
		}
		if l.Is(Text, "list-level-style-number") {
			f := l.Get(Style, "num-format")
			lv := listLevel{ordered: f != "", start: max(atoi(l.Get(Text, "start-value")), 1), number: odfNumbers[f], marker: "."}
			switch suffix := l.Get(Style, "num-suffix"); {
			case l.Get(Style, "num-prefix") == "(" && suffix == ")":
				lv.marker = "()"
			case suffix == ")":
				lv.marker = ")"
			}
			return lv
		}
		if l.Is(Text, "list-level-style-bullet") {
			tp := l.Child(Style, "text-properties")
			font := tp.Get(FO, "font-family")
			if n := tp.Get(Style, "font-name"); n != "" {
				font = cmp.Or(r.fonts[n], n)
			}
			if b, plain := office.BulletChar(strings.Trim(font, "'\""), l.Get(Text, "bullet-char")); !plainBullets[b] {
				lv := listLevel{start: 1, bullet: b}
				if !plain {
					lv.font = strings.Trim(font, "'\"")
				}
				return lv
			}
		}
		return plain
	}
	return plain
}

// odfNumbers are style:num-format's values as a list's numbering; other
// values (none, other scripts' numbers) read as decimal.
var odfNumbers = map[string]string{"a": model.LowerAlpha, "A": model.UpperAlpha, "i": model.LowerRoman, "I": model.UpperRoman}

// plainBullets are the bullets lists get anyway (Word's three among them).
var plainBullets = map[string]bool{"•": true, "◦": true, "▪": true, "o": true, "\uf0a7": true, "": true}

// list reads a text:list that maps: items of paragraphs and lists. Its
// numbers go on from the list it continues (text:continue-list, or
// text:continue-numbering: the last list of its style), else start anew.
func (r *reader) list(e *office.Node) (item, bool) {
	it := item{kind: "list"}
	st := e.Get(Text, "style-name")
	if r.listCounts == nil {
		r.listCounts, r.listIDs, r.listNo = map[string]*[10]int{}, map[string]*[10]int{}, map[*office.Node]int{}
	}
	c := r.listIDs[e.Get(Text, "continue-list")]
	if c == nil && e.Get(Text, "continue-numbering") == "true" {
		c = r.listCounts[st]
	}
	if c == nil {
		c = &[10]int{}
	}
	r.listCounts[st] = c
	if id := cmp.Or(e.Get(xmlNS, "id"), e.Get("xml", "id")); id != "" {
		r.listIDs[id] = c
	}
	l, ok := r.listOf(e, st, 0, &it, c)
	if !ok {
		return item{}, false
	}
	if l.Ordered {
		if r.listsBy == nil {
			r.listsBy = map[*[10]int][]*model.Block{}
		}
		if r.listsBy[c] == nil {
			r.listOrder = append(r.listOrder, c)
			if id := cmp.Or(e.Get(xmlNS, "id"), e.Get("xml", "id")); listNameOf(id) != id {
				l.Attr.Set("list", listNameOf(id)) // the name InQuire wrote it with (NAME-N)
			}
		}
		r.listsBy[c] = append(r.listsBy[c], l)
	}
	it.block = l
	return it, true
}

// nameLists names the lists that go on from each other
// (text:continue-list, text:continue-numbering): list-1, list-2 … in
// the order the first of each stands (docs/DESIGN.md §3.9).
func (r *reader) nameLists() {
	n := 0
	for _, c := range r.listOrder {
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

// listNameOf is a list's name from its xml:id: InQuire writes NAME-N
// (another id is its own).
func listNameOf(id string) string {
	if i := strings.LastIndexByte(id, '-'); i > 0 {
		if _, err := strconv.Atoi(id[i+1:]); err == nil {
			return id[:i]
		}
	}
	return id
}

const xmlNS = "http://www.w3.org/XML/1998/namespace"

// newList is an empty list of a level's look.
func newList(lv listLevel) *model.Block {
	l := &model.Block{Kind: model.List, Ordered: lv.ordered, Marker: "-"}
	if lv.ordered {
		l.Marker, l.Number = lv.marker, lv.number
	} else if lv.bullet != "" {
		l.Attr.Set("bullet", lv.bullet)
		if lv.font != "" {
			l.Attr.Set("bullet-font", lv.font)
		}
	}
	return l
}

func (r *reader) listOf(e *office.Node, styleName string, depth int, it *item, count *[10]int) (*model.Block, bool) {
	if s := e.Get(Text, "style-name"); s != "" {
		styleName = s
	}
	lv := r.listLevel(styleName, depth)
	l := newList(lv)
	d := min(depth, len(count)-1)
	if depth > 0 && e.Get(Text, "continue-numbering") != "true" && e.Get(Text, "continue-list") == "" {
		count[d] = 0 // a sublist after another in its item counts anew (as LibreOffice numbers it)
	}
	for _, li := range e.Elements() {
		if !li.Is(Text, "list-item") && !li.Is(Text, "list-header") {
			if li.Is(Text, "soft-page-break") {
				continue
			}
			return nil, false
		}
		if n := r.itemNumber(li, d, lv.start, count); len(l.Children) == 0 && lv.ordered {
			l.Start = n
		}
		bi := &model.Block{Kind: model.Item}
		for _, c := range li.Elements() {
			switch {
			case c.Is(Text, "p"), c.Is(Text, "h"):
				p := r.paragraph(c)
				if p.kind == "raw" || p.kind == "break" {
					return nil, false
				}
				if it.paras == 0 {
					it.bm = p.bm
				} else if validID(p.bm) {
					p.block.Attr.ID = p.bm
				}
				it.paras++
				it.opaque = append(it.opaque, p.opaque...)
				it.carried = append(it.carried, p.carried...)
				p.block.Attr.Classes = classes(class(r.paraStyle(c.Get(Text, "style-name")), "li", 0))
				bi.Children = append(bi.Children, p.block)
			case c.Is(Text, "list"):
				nl, ok := r.listOf(c, styleName, depth+1, it, count)
				if !ok {
					return nil, false
				}
				bi.Children = append(bi.Children, nl)
			case c.Is(Text, "soft-page-break"):
			default:
				return nil, false
			}
		}
		l.Children = append(l.Children, bi)
	}
	return l, len(l.Children) > 0
}

// itemNumber is a list item's number at depth d (a list level starting
// at start): its level's count goes on (from the item's start-value, if
// it has one), the levels under it start anew.
func (r *reader) itemNumber(li *office.Node, d, start int, count *[10]int) int {
	if n, seen := r.listNo[li]; seen {
		return n
	}
	if v := li.Get(Text, "start-value"); v != "" {
		count[d] = max(atoi(v), 1) - start
	}
	count[d]++
	for k := d + 1; k < len(count); k++ {
		count[k] = 0
	}
	n := start + count[d] - 1
	r.listNo[li] = n
	return n
}

// rowsOf are a table's rows in order, header rows first; ok false when
// the table holds anything else than columns and rows.
func rowsOf(e *office.Node) (rows []*office.Node, header bool, ok bool) {
	for _, k := range e.Elements() {
		switch {
		case strings.HasPrefix(k.Name.Local, "table-column"), k.Is(Text, "soft-page-break"):
		case k.Is(Table, "table-header-rows"):
			header = true
			rows = append(rows, k.Children(Table, "table-row")...)
		case k.Is(Table, "table-rows"):
			rows = append(rows, k.Children(Table, "table-row")...)
		case k.Is(Table, "table-row"):
			rows = append(rows, k)
		default:
			return nil, false, false
		}
	}
	return rows, header, len(rows) > 0
}

// table reads a table that maps: one paragraph a cell, nothing spanned.
func (r *reader) table(e *office.Node) (item, bool) {
	rows, header, ok := rowsOf(e)
	if !ok || !header { // a table with no header row is a grid: a pipe table has one
		return item{}, false
	}
	for _, k := range e.Elements() {
		if k.Is(Table, "table-header-rows") && len(k.Children(Table, "table-row")) > 1 {
			return item{}, false // more header rows than a pipe table has: a grid's
		}
	}
	tb := &model.Block{Kind: model.Table, Header: true}
	s := e.Get(Table, "style-name")
	if a := r.auto("table/" + s); a != nil { // its own keeps, under its named style
		var own style.Props
		readTableKeeps(a.Child(Style, "table-properties"), &own)
		if own.KeepTogether != nil {
			tb.Attr.Set("keep-together", strconv.FormatBool(*own.KeepTogether))
		}
		if own.KeepWithNext != nil {
			tb.Attr.Set("keep-with-next", strconv.FormatBool(*own.KeepWithNext))
		}
		s = a.Get(Style, "parent-style-name")
	}
	if s != "" && s != "Table" && r.named["table/"+s] != nil {
		tb.Attr.Classes = []string{office.StyleName(s)}
	}
	if cols := r.columnWidths(e); cols != "" && !evenColumns(cols) {
		tb.Attr.Set("columns", cols) // (even columns: a table as wide as its text, as any)
	}
	it := item{kind: "table", block: tb}
	var spans [][]model.CellSpan
	var backgrounds [][]string
	for _, tr := range rows {
		var row [][]model.Inline
		var bgs []string
		ri := len(tb.Rows)
		for _, tc := range tr.Elements() {
			if tc.Is(Table, "covered-table-cell") {
				n := max(atoi(tc.Get(Table, "number-columns-repeated")), 1)
				for k := 0; k < n; k++ {
					row = append(row, nil) // a cell a span covers: empty
					bgs = append(bgs, "")
				}
				continue
			}
			ps, ok := r.cell(tc)
			if !ok {
				return item{}, false
			}
			if it.bm == "" && len(tb.Rows) == 0 && len(row) == 0 {
				it.bm = ps.bm
			}
			it.opaque = append(it.opaque, ps.opaque...)
			it.carried = append(it.carried, ps.carried...)
			col := len(row)
			row = append(row, ps.inlines())
			bg := ""
			if cp := r.auto("table-cell/"+tc.Get(Table, "style-name")).Child(Style, "table-cell-properties"); cp != nil {
				if v := cp.Get(FO, "background-color"); v != "transparent" {
					bg = v
				}
			}
			bgs = append(bgs, bg)
			r.cellAlign(tb, col, tc)
			cs := max(atoi(tc.Get(Table, "number-columns-spanned")), 1)
			rs := max(atoi(tc.Get(Table, "number-rows-spanned")), 1)
			for k := 1; k < cs; k++ {
				row = append(row, nil)
				bgs = append(bgs, "")
			}
			if cs > 1 || rs > 1 {
				for len(spans) <= ri {
					spans = append(spans, nil)
				}
				for len(spans[ri]) <= col {
					spans[ri] = append(spans[ri], model.CellSpan{})
				}
				spans[ri][col] = model.CellSpan{Cols: cs, Rows: rs}
			}
		}
		tb.Rows = append(tb.Rows, row)
		backgrounds = append(backgrounds, bgs)
	}
	tb.CellBackgrounds = backgrounds
	if !tb.HasCellBackgrounds() {
		tb.CellBackgrounds = nil
	}
	for _, row := range spans {
		for _, s := range row {
			if s.Cols > 1 || s.Rows > 1 {
				tb.Spans = spans
			}
		}
	}
	return it, true
}

// evenColumns reports whether a table's columns' widths are all one.
func evenColumns(cols string) bool {
	ws := strings.Fields(cols)
	for _, w := range ws {
		if w != ws[0] {
			return false
		}
	}
	return true
}

func (r *reader) cell(tc *office.Node) (*pstate, bool) {
	if !tc.Is(Table, "table-cell") || tc.Has(Table, "number-columns-repeated") {
		return nil, false // spanned cells are the table's spans (its caller reads them)
	}
	els := tc.Elements()
	if len(els) != 1 || !els[0].Is(Text, "p") {
		return nil, false
	}
	ps := r.inlinesOf(els[0])
	return ps, !ps.content
}

func (r *reader) cellAlign(tb *model.Block, c int, tc *office.Node) {
	for len(tb.Align) <= c {
		tb.Align = append(tb.Align, "")
	}
	if tb.Align[c] != "" {
		return
	}
	p := tc.Child(Text, "p")
	for _, fam := range []string{"paragraph/"} {
		s := r.auto(fam + p.Get(Text, "style-name"))
		if s == nil {
			continue
		}
		if a := alignIn[s.Child(Style, "paragraph-properties").Get(FO, "text-align")]; a != "" && a != "justify" {
			tb.Align[c] = a
		}
	}
}

// group makes top-level blocks of the items: neighbouring quoted
// paragraphs one quote.
func (r *reader) group(items []item) []*model.Block {
	var out []*model.Block
	for i := 0; i < len(items); {
		j := i + 1
		if k := items[i].kind; k == "quote" || k == "code" { // a quote a style
			for j < len(items) && items[j].kind == k && (k != "quote" || items[j].block.Attr.Style() == items[i].block.Attr.Style()) {
				j++
			}
		}
		for _, it := range items[i:j] {
			for _, f := range it.frames {
				out = append(out, r.top([]item{f}))
			}
		}
		if items[i].kind == "raw" && !r.opt.Passthrough {
			if e := items[i].el; len(items[i].frames) == 0 && e != nil {
				if e.Is(Text, "table-of-content") {
					r.losses = append(r.losses, "the table of contents (made from the headings) left out")
				} else if br := office.BreakStandIn(items[i].block); br != nil {
					out = append(out, br)
				} else if sb := office.StandIn(items[i].block.Attr.Get("kind"), e.InnerText()); sb != nil {
					r.losses = append(r.losses, fmt.Sprintf("a %s InQuire does not model kept as plain text: %q",
						items[i].block.Attr.Get("kind"), preview(model.PlainText(sb.Inlines))))
					out = append(out, sb)
				}
			}
			i = j
			continue
		}
		out = append(out, r.tops(items[i:j])...)
		i = j
	}
	return out
}

func (r *reader) top(items []item) *model.Block {
	e := entry{}
	for _, it := range items {
		e.slots = append(e.slots, it.slot)
		e.opaque = append(e.opaque, it.opaque...)
		e.carried = append(e.carried, it.carried...)
	}
	b := items[0].block
	if items[0].kind == "code" && len(items) > 1 { // a paragraph a line
		var lines []string
		for _, it := range items {
			lines = append(lines, it.block.Text)
		}
		b.Text = strings.Join(lines, "\n")
	}
	if items[0].kind == "quote" {
		b = &model.Block{Kind: model.Quote}
		cls := items[0].block.Attr.Style()
		b.Attr.Classes = classes(cls)
		for k, it := range items {
			it.block.Attr.Classes = dropClass(it.block.Attr.Classes, cls)
			if k > 0 && validID(it.bm) {
				it.block.Attr.ID = it.bm
			}
			b.Children = append(b.Children, it.block)
		}
	}
	if items[0].kind == "frame" {
		e.made = true // its name, never written as a bookmark
		if id := r.props[office.FrameIDProp(b.Attr.Get("frame"))]; id != "" && validID(id) {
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
// made from its place in the body; made reports the latter.
func (r *reader) setID(b *model.Block, bm string, slot int) bool {
	if validID(bm) {
		if b.Kind == model.Heading && !r.opt.Passthrough && bm == model.Slug(model.PlainText(b.Inlines)) {
			return false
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

func validID(s string) bool {
	if s == "" || s[0] == '_' {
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
