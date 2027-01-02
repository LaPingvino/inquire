package ooxml

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
)

// tmpl is the original element a changed unit is written over: its
// paragraph properties (and table and row properties) are kept.
type tmpl struct {
	n     *office.Node
	src   []byte
	kind  model.Kind // what the import made of it
	level int        // a heading's level
	depth int        // a list item's depth
	class string     // the style class the import gave it
	item  bool       // a numbered list paragraph
	// direct is the paragraph's direct formatting as imported (directKey)
	direct string
	// rows are a table's rows as imported (their cells' text), to keep
	// the rows that did not change.
	rows [][]string
}

func (t *tmpl) bytes(n *office.Node) string {
	if n == nil {
		return ""
	}
	return string(t.src[n.Start:n.End])
}

// unitXML is one body element.
//
//nolint:gocyclo // one case a kind of unit
func (w *writer) unitXML(u unit, t *tmpl) string {
	if isFrame(u.b) {
		if w.hostedNames[layout.FrameOf(u.b)] {
			return "" // its host paragraph has it
		}
		if f := w.frameOf(u.b); f.Region != "" && f.Anchor == layout.AnchorPage {
			if w.regions != nil { // a header or footer: its own part (regionParts)
				w.regions = append(w.regions, u.b)
				return ""
			}
			if w.existing != nil {
				return "" // patched: the package keeps its own as they were
			}
		}
		hold, waiting := w.holdFrames, w.pending
		w.holdFrames, w.pending = false, nil // a frame in a frame stands in a paragraph of its own;
		x := w.freshFrame(u.b)               // those waiting wait for a paragraph after it
		w.holdFrames, w.pending = hold, waiting
		if hold {
			w.pending = append(w.pending, x)
			return ""
		}
		if x == "" {
			return ""
		}
		return "<w:p><w:r>" + x + "</w:r></w:p>"
	}
	if isGrid(u.b) {
		return w.gridXML(u.b)
	}
	if model.IsTOC(u.b) {
		return w.tocXML(u.b)
	}
	switch u.b.Kind {
	case model.Table:
		return w.table(u, t)
	case model.Raw:
		return w.emptyPara(u, t)
	case model.Code:
		if f, ok := strings.CutPrefix(u.b.Lang, "="); ok {
			if f == "openxml" || f == "docx" {
				return u.b.Text // WordprocessingML the document asked for, as it is
			}
			return "" // raw content for another format: never shown as text
		}
	}
	saved, savedLang := w.tmplRun, w.lang
	defer func() { w.tmplRun, w.lang = saved, savedLang }()
	if l := u.b.Attr.Get("lang"); l != "" {
		w.lang = l
	}
	pPr := ""
	if t != nil && t.n.Is(W, "p") && t.item == (u.level >= 0 && !u.cont) {
		pPr = w.keptPPr(u, t)
		w.tmplRun = runLook(t)
	} else {
		pPr = w.freshPPr(u)
		w.tmplRun = paraRunLook(u.b.Attr)
	}
	return w.para(u, pPr, "")
}

// emptyPara is an empty paragraph the import kept, written anew (with
// its look: its line's height) where there is no source element for it;
// other raw blocks are their source's or nothing.
func (w *writer) emptyPara(u unit, t *tmpl) string {
	if k := u.b.Attr.Get("kind"); (k == "w:p" || k == "text:p") && u.b.Attr.Get("text") == "" && t == nil {
		return "<w:p>" + w.freshPPr(u) + "</w:p>"
	}
	return ""
}

// para is a w:p with its properties, the unit's bookmark and content.
func (w *writer) para(u unit, pPr, lead string) string {
	var b strings.Builder
	b.WriteString("<w:p>" + pPr + w.withPending())
	bm := w.bookmark(u.id)
	b.WriteString(bm[0] + lead)
	switch u.b.Kind {
	case model.Code:
		b.WriteString(w.codeRuns(u.b.Text))
	case model.Para, model.Heading:
		b.WriteString(w.inlines(w.captioned(u.b)))
	}
	b.WriteString(bm[1] + "</w:p>")
	return b.String()
}

// bookmark is the start and end of a bookmark named id ("" when none).
func (w *writer) bookmark(id string) [2]string {
	if id == "" || w.quietIDs[id] {
		return [2]string{}
	}
	n := w.nextID
	w.nextID++
	return [2]string{fmt.Sprintf(`<w:bookmarkStart w:id="%d" w:name="%s"/>`, n, office.Attr(id)),
		fmt.Sprintf(`<w:bookmarkEnd w:id="%d"/>`, n)}
}

// styleOf is the paragraph style a unit is written with.
func styleOf(u unit) string {
	if s := u.b.Attr.Style(); s != "" {
		return s
	}
	switch {
	case u.b.Kind == model.Heading:
		return fmt.Sprintf("Heading%d", min(max(u.b.Level, 1), 6))
	case u.b.Kind == model.Code:
		return "Code"
	case u.level >= 0 && !u.cont && u.ordered:
		return "ListNumber"
	case u.level >= 0 && !u.cont:
		return "ListBullet"
	case u.quote && u.qstyle != "":
		return u.qstyle
	case u.quote:
		return "Quote"
	}
	return ""
}

func (w *writer) freshPPr(u unit) string {
	a := office.KeepAttr(office.LeadingAttr(w.sheet, styleOf(u), u.b, office.AsChar(w.pending)), u.keep)
	els := directElements(a)
	if s := styleOf(u); s != "" {
		w.useStyle(style.Paragraph, s)
		els["pStyle"] = `<w:pStyle w:val="` + office.Attr(s) + `"/>`
	}
	if a.Get("keep-with-next") == "true" {
		els["keepNext"] = "<w:keepNext/>"
	}
	if br, ok := style.ParseBreak(u.b.Attr.Get("page-break-before")); ok && br.On() { // (a side: a section's start)
		els["pageBreakBefore"] = "<w:pageBreakBefore/>"
	}
	if w.sectStart { // a section's first paragraph: its section break is its page's
		els["pageBreakBefore"] = `<w:pageBreakBefore w:val="0"/>`
		w.sectStart = false
	}
	if u.level >= 0 && !u.cont {
		id := w.numOf(u.list, u.own)
		els["numPr"] = fmt.Sprintf(`<w:numPr><w:ilvl w:val="%d"/><w:numId w:val="%d"/></w:numPr>`, min(u.level, 8), id)
	} else if id, lvl, ok := w.headingNum(u.b); ok {
		els["numPr"] = fmt.Sprintf(`<w:numPr><w:ilvl w:val="%d"/><w:numId w:val="%d"/></w:numPr>`, lvl, id)
	}
	if u.b.Kind == model.Break {
		els["pBdr"] = `<w:pBdr><w:bottom w:val="single" w:sz="6" w:space="1" w:color="auto"/></w:pBdr>`
	}
	if u.cont && els["ind"] == "" {
		els["ind"] = fmt.Sprintf(`<w:ind w:left="%d"/>`, 720*(min(u.level, 8)+1))
	}
	return sortedPPr(els)
}

var ilvlRE = regexp.MustCompile(`(<w:ilvl w:val=")\d+(")`)

// keptPPr is the template's paragraph properties, with the style (and
// list level) changed if the unit's changed.
func (w *writer) keptPPr(u unit, t *tmpl) string {
	pPr := t.n.Child(W, "pPr")
	s := t.bytes(pPr)
	same := t.kind == u.b.Kind && t.class == u.b.Attr.Style() && (u.b.Kind != model.Heading || t.level == u.b.Level)
	if !same {
		st := styleOf(u)
		w.useStyle(style.Paragraph, st)
		el := ""
		if st != "" {
			el = `<w:pStyle w:val="` + office.Attr(st) + `"/>`
		}
		switch {
		case pPr == nil:
			if el != "" {
				s = "<w:pPr>" + el + "</w:pPr>"
			}
		case pPr.Child(W, "pStyle") != nil:
			old := t.bytes(pPr.Child(W, "pStyle"))
			s = strings.Replace(s, old, el, 1)
		case strings.HasSuffix(s, "/>"):
			s = "<w:pPr>" + el + "</w:pPr>"
		default:
			i := strings.IndexByte(s, '>')
			s = s[:i+1] + el + s[i+1:]
		}
	}
	if t.item && t.depth != u.level {
		s = ilvlRE.ReplaceAllString(s, fmt.Sprintf("${1}%d${2}", min(u.level, 8)))
	}
	if directKey(u.b.Attr) != t.direct { // its direct formatting changed: those properties anew
		els := pPrElements(s)
		for n := range directPPr {
			delete(els, n)
		}
		for n, x := range directElements(u.b.Attr) {
			els[n] = x
		}
		s = sortedPPr(els)
	}
	return s
}

// runLook is the look of the template's first run: its run properties
// without those the text's own markup gives (bold, italic, a character
// style, …).
func runLook(t *tmpl) string {
	r := t.n.Find(W, "r")
	if r == nil {
		return ""
	}
	rPr := r.Child(W, "rPr")
	if rPr == nil {
		return ""
	}
	var b strings.Builder
	for _, k := range rPr.Elements() {
		if k.Name.Space == W && markupProps[k.Name.Local] {
			continue
		}
		b.WriteString(t.bytes(k))
	}
	return b.String()
}

// run properties the content's markup expresses
var markupProps = map[string]bool{"rStyle": true, "b": true, "bCs": true, "i": true, "iCs": true, "strike": true,
	"dstrike": true, "vertAlign": true, "u": true, "rPrChange": true}

func (w *writer) codeRuns(text string) string {
	var b strings.Builder
	for i, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		if i > 0 {
			b.WriteString("<w:r><w:br/></w:r>")
		}
		if line == "" {
			continue
		}
		b.WriteString("<w:r>" + w.rPr(nil, false, false) + textXML(line, false) + "</w:r>")
	}
	return b.String()
}

// textXML is text as w:t (or w:delText) elements, tabs as w:tab.
func textXML(s string, deleted bool) string {
	tag := "w:t"
	if deleted {
		tag = "w:delText"
	}
	var b strings.Builder
	for i, part := range strings.Split(s, "\t") {
		if i > 0 {
			b.WriteString("<w:tab/>")
		}
		if part != "" {
			b.WriteString("<" + tag + ` xml:space="preserve">` + office.Esc(clean(part)) + "</" + tag + ">")
		}
	}
	return b.String()
}

// clean drops characters XML cannot hold.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\t' && r != '\n' && r != '\r' || r == 0xFFFE || r == 0xFFFF {
			return -1
		}
		return r
	}, s)
}

// table is a w:tbl; over a template its table properties, grid and the
// rows that did not change are kept.
func (w *writer) table(u unit, t *tmpl) string {
	tb := u.b
	cols := 0
	for _, r := range tb.Rows {
		cols = max(cols, len(r))
	}
	if t != nil && t.n.Is(W, "tbl") && len(t.rows) == len(tb.Rows) && len(t.n.Children(W, "tr")) == len(tb.Rows) {
		repl := map[*office.Node]string{}
		trs := t.n.Children(W, "tr")
		for r, row := range tb.Rows {
			if !sameRow(t.rows[r], row) {
				repl[trs[r]] = w.row(tb, r, row, cols, trs[r], t, "", "")
			}
		}
		return office.Splice(t.src, t.n, repl)
	}
	var b strings.Builder
	b.WriteString("<w:tbl>")
	var trs []*office.Node
	if t != nil && t.n.Is(W, "tbl") {
		b.WriteString(t.bytes(t.n.Child(W, "tblPr")) + t.bytes(t.n.Child(W, "tblGrid")))
		trs = t.n.Children(W, "tr")
	} else {
		st := tb.Attr.Style()
		if st == "" {
			st = "Table"
		}
		w.useStyle(style.Table, st)
		layout := ""
		if tb.Attr.Get("columns") != "" { // its columns as asked: Word does not fit them to the text
			layout = `<w:tblLayout w:type="fixed"/>`
		}
		fmt.Fprintf(&b, `<w:tblPr><w:tblStyle w:val="%s"/><w:tblW w:w="0" w:type="auto"/>%s`+
			`<w:tblLook w:val="04A0" w:firstRow="1" w:lastRow="0" w:firstColumn="0" w:lastColumn="0" w:noHBand="0" w:noVBand="1"/>`+
			`</w:tblPr><w:tblGrid>`, office.Attr(st), layout)
		for c := range cols {
			fmt.Fprintf(&b, `<w:gridCol w:w="%d"/>`, w.colTwips(tb, cols, c))
		}
		b.WriteString("</w:tblGrid>")
	}
	bm := w.bookmark(u.id)
	for r, row := range tb.Rows {
		var tr *office.Node
		if r < len(trs) {
			tr = trs[r]
			if r < len(t.rows) && sameRow(t.rows[r], row) {
				b.WriteString(t.bytes(tr))
				continue
			}
		}
		lead := ""
		if r == 0 {
			lead = bm[0]
		}
		b.WriteString(w.row(tb, r, row, cols, tr, t, lead, bm[1]))
	}
	b.WriteString("</w:tbl>")
	return b.String()
}

// colTwips is a simple table's column c's width in twips: as its
// columns= asks, else an even share of 9000.
func (w *writer) colTwips(tb *model.Block, cols, c int) int {
	if ws := office.ColumnWidths(w.b, w.sheet, tb, cols); c < len(ws) {
		return int(ws[c]*20 + 0.5)
	}
	return 9000 / max(cols, 1)
}

// keeps are a table's keeps: its rows on one page, it with what follows.
type keeps struct{ together, next bool }

// tableKeeps are a table's keeps: its own attributes' over its table
// style's.
func (w *writer) tableKeeps(tb *model.Block) keeps {
	st := tb.Attr.Style()
	if st == "" {
		st = "Table"
	}
	p := w.sheet.Resolve(style.Table, st)
	if d, ok := style.Direct(tb.Attr, false); ok {
		p = style.Over(p, d)
	}
	return keeps{p.KeepTogether != nil && *p.KeepTogether, p.KeepWithNext != nil && *p.KeepWithNext}
}

// rowPr is a fresh row's w:trPr children: a header row repeated on each
// page, a row that does not break (a table kept together).
func rowPr(head, cantSplit bool) string {
	s := ""
	if cantSplit {
		s += "<w:cantSplit/>"
	}
	if head {
		s += "<w:tblHeader/>"
	}
	return s
}

// cellBackground is a simple table cell's fill: its own background,
// else the header row's header-background, else its table style's
// background ("" none).
func (w *writer) cellBackground(tb *model.Block, r, c int) string {
	if bg := tb.CellBackgroundAt(r, c); bg != "" {
		return bg
	}
	st := tb.Attr.Style()
	if st == "" || !w.sheet.Has(style.Table, st) {
		st = "Table"
	}
	p := w.sheet.Resolve(style.Table, st)
	if r == 0 && tb.Header && p.HeaderBackground != nil {
		return *p.HeaderBackground
	}
	if p.Background != nil {
		return *p.Background
	}
	return ""
}

func sameRow(old []string, row [][]model.Inline) bool {
	if len(old) != len(row) {
		return false
	}
	for i, c := range row {
		if djot.WriteInlines(c) != old[i] {
			return false
		}
	}
	return true
}

func (w *writer) row(tb *model.Block, r int, row [][]model.Inline, cols int, tr *office.Node, t *tmpl, lead, end string) string {
	var b strings.Builder
	b.WriteString("<w:tr>")
	var tcs []*office.Node
	if tr != nil {
		b.WriteString(t.bytes(tr.Child(W, "trPr")))
		tcs = tr.Children(W, "tc")
	} else if pr := rowPr(r == 0 && tb.Header, w.tableKeeps(tb).together); pr != "" {
		b.WriteString("<w:trPr>" + pr + "</w:trPr>")
	}
	for c := range cols {
		var cell []model.Inline
		if c < len(row) {
			cell = row[c]
		}
		if tb.Covered(r, c) {
			if or, _ := tb.Origin(r, c); or == r {
				continue // covered by a colspan to its left: no cell of its own
			}
			// covered by a rowspan from above: a vMerge cell, empty
			fmt.Fprintf(&b, `<w:tc><w:tcPr><w:tcW w:w="%d" w:type="dxa"/><w:vMerge/></w:tcPr><w:p/></w:tc>`, w.colTwips(tb, cols, c))
			continue
		}
		sp := tb.CellSpanAt(r, c)
		b.WriteString("<w:tc>")
		var p *office.Node
		if c < len(tcs) && !tb.HasSpans() {
			b.WriteString(t.bytes(tcs[c].Child(W, "tcPr")))
			p = tcs[c].Child(W, "p")
		} else {
			wid := 0
			for k := 0; k < sp.Cols && c+k < cols; k++ {
				wid += w.colTwips(tb, cols, c+k)
			}
			fmt.Fprintf(&b, `<w:tcPr><w:tcW w:w="%d" w:type="dxa"/>`, wid)
			if sp.Cols > 1 {
				fmt.Fprintf(&b, `<w:gridSpan w:val="%d"/>`, sp.Cols)
			}
			if sp.Rows > 1 {
				b.WriteString(`<w:vMerge w:val="restart"/>`)
			}
			if bg := w.cellBackground(tb, r, c); bg != "" {
				b.WriteString(shd(&bg))
			}
			b.WriteString(`</w:tcPr>`)
		}
		b.WriteString("<w:p>")
		if p != nil {
			b.WriteString(t.bytes(p.Child(W, "pPr")))
		} else {
			// kept together: every row's paragraphs with the next but the
			// last row's, kept with what follows: those too (Word keeps a
			// table so)
			k := w.tableKeeps(tb)
			pPr := ""
			if k.together && r < len(tb.Rows)-1 || k.next && (r == len(tb.Rows)-1 || k.together) {
				pPr += "<w:keepNext/>"
			}
			if c < len(tb.Align) && jcOut[tb.Align[c]] != "" {
				pPr += `<w:jc w:val="` + jcOut[tb.Align[c]] + `"/>`
			}
			if pPr != "" {
				b.WriteString("<w:pPr>" + pPr + "</w:pPr>")
			}
		}
		if c == 0 {
			b.WriteString(lead)
		}
		b.WriteString(w.inlines(cell))
		if c == 0 {
			b.WriteString(end)
		}
		b.WriteString("</w:p></w:tc>")
	}
	b.WriteString("</w:tr>")
	return b.String()
}
