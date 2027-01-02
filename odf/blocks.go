package odf

import (
	"cmp"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// tmpl is the original element a changed unit is written over: its
// start tag (style, attributes) is kept, and for lists and tables those
// of their paragraphs and rows.
type tmpl struct {
	n      *office.Node
	src    []byte
	kind   model.Kind
	level  int
	class  string
	direct string         // its direct formatting as the import read it (directKey)
	paras  []*office.Node // a list's paragraphs, in order
	rows   []*office.Node // a table's rows, in order
	cells  [][]string     // their cells' text as imported
}

func (t *tmpl) bytes(n *office.Node) string {
	if n == nil {
		return ""
	}
	return string(t.src[n.Start:n.End])
}

// startTag is an element's start tag (an empty element opened).
func (t *tmpl) startTag(n *office.Node) string {
	s := t.bytes(n)
	i := strings.IndexByte(s, '>')
	if i < 0 {
		return s
	}
	if s[i-1] == '/' {
		return s[:i-1] + ">"
	}
	return s[:i+1]
}

var styleNameRE = regexp.MustCompile(`text:style-name="[^"]*"`)
var outlineRE = regexp.MustCompile(`text:outline-level="[^"]*"`)

// restyle sets a start tag's style (and outline level).
func restyle(tag, name string, level int) string {
	attr := `text:style-name="` + office.Attr(name) + `"`
	if styleNameRE.MatchString(tag) {
		tag = styleNameRE.ReplaceAllLiteralString(tag, attr)
	} else {
		i := strings.IndexAny(tag, " >")
		tag = tag[:i] + " " + attr + tag[i:]
	}
	if level > 0 {
		lv := fmt.Sprintf(`text:outline-level="%d"`, level)
		if outlineRE.MatchString(tag) {
			tag = outlineRE.ReplaceAllLiteralString(tag, lv)
		} else {
			tag = strings.TrimSuffix(tag, ">") + " " + lv + ">"
		}
	}
	return tag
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
	case u.quote && u.qstyle != "":
		return u.qstyle
	case u.quote:
		return "Quote"
	}
	return "Normal"
}

//nolint:gocyclo // one case a kind of unit
func (w *writer) unitXML(u unit, t *tmpl) string {
	if isFrame(u.b) {
		switch name := layout.FrameOf(u.b); {
		case w.hostedNames[name], w.inLine[name] != nil:
			return "" // its host paragraph has it
		case w.keepRegions && w.frameOf(u.b).Region != "":
			return "" // a header or footer: styles.xml keeps it as it was
		case w.regions != nil && w.frameOf(u.b).Region != "" && w.frameOf(u.b).Anchor == layout.AnchorPage:
			w.regions = append(w.regions, u.b) // the master page's
			return ""
		case t != nil && (t.n.Is(Draw, "frame") || t.n.Is(Draw, "custom-shape")) && w.frameOver != nil:
			return w.frameOver(u.b, t.n)
		}
		return w.frameUnit(u.b)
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
	case model.List:
		return w.list(u, t)
	case model.Raw, model.Pause:
		if emptyPara(u.b) && t == nil {
			return w.para(u, nil) // an empty paragraph: its line of space
		}
		return ""
	case model.Code:
		if f, ok := strings.CutPrefix(u.b.Lang, "="); ok {
			if f == "odt" || f == "opendocument" {
				return u.b.Text // ODF the document asked for, as it is
			}
			return "" // raw content for another format: never shown as text
		}
	case model.Break:
		w.useStyle(style.Paragraph, "HorizontalLine")
		return `<text:p text:style-name="HorizontalLine"/>`
	}
	return w.para(u, t)
}

// emptyPara reports whether a block is an empty paragraph the import
// kept (raw, its text none).
func emptyPara(b *model.Block) bool {
	return b.Kind == model.Raw && b.Attr.Get("kind") == "text:p" && b.Attr.Get("text") == ""
}

func (w *writer) para(u unit, t *tmpl) string {
	tag, level := "text:p", 0
	if u.b.Kind == model.Heading {
		tag, level = "text:h", min(max(u.b.Level, 1), 6)
	}
	st := styleOf(u)
	open := ""
	if t != nil && (t.n.Is(Text, "p") || t.n.Is(Text, "h")) && "text:"+t.n.Name.Local == tag {
		open = t.startTag(t.n)
		if t.kind != u.b.Kind || t.class != u.b.Attr.Style() || t.level != u.b.Level || t.direct != directKey(u.b.Attr) {
			w.useStyle(style.Paragraph, st)
			open = restyle(open, w.paraStyleName(st, office.KeepAttr(office.LeadingAttr(w.sheet, st, u.b, office.AsChar(w.pending)), u.keep)), level)
		}
	} else {
		w.useStyle(style.Paragraph, st)
		a := office.KeepAttr(office.LeadingAttr(w.sheet, st, u.b, office.AsChar(w.pending)), u.keep)
		open = `<` + tag + ` text:style-name="` + office.Attr(w.paraStyleName(st, a)) + `"`
		if level > 0 {
			open += fmt.Sprintf(` text:outline-level="%d"`, level)
		}
		if w.listHeader(u.b) {
			open += ` text:is-list-header="true"` // not numbered by the chapter numbering
		}
		open += ">"
	}
	open = w.withPending(open)
	if t != nil && w.picOf != nil {
		w.keepPics = map[string][]string{}
		for _, f := range picFrames(t.n) {
			if in, ok := w.picOf(f); ok {
				k := in.URL + "\x00" + in.Attr.String()
				w.keepPics[k] = append(w.keepPics[k], t.bytes(f))
			}
		}
		defer func() { w.keepPics = nil }()
	}
	if u.code != nil {
		bm := w.bookmark(u.id)
		return open + bm[0] + textXML(*u.code, true) + bm[1] + "</" + tag + ">"
	}
	return open + w.content(u.b, u.id) + "</" + tag + ">"
}

// paraStyleName is the style a paragraph is written in: its named
// style, or an automatic style over it with its direct formatting and
// its language.
func (w *writer) paraStyleName(st string, a model.Attr) string {
	d, direct := style.Direct(a, false)
	lang := a.Get("lang")
	if !direct && lang == "" {
		return w.xname(style.Paragraph, st)
	}
	inner := paraPropsXML(&d)
	text := propsAttrs(&d, true)
	if lang != "" {
		text += langAttrs(lang)
	}
	if text != "" {
		inner += "<style:text-properties" + text + "/>"
	}
	return w.autoStyle("paragraph", ` style:parent-style-name="`+office.Attr(w.xname(style.Paragraph, cmp.Or(st, "Normal")))+`"`, inner)
}

// directKey is a block's direct formatting, to tell whether an edit
// changed it.
func directKey(a model.Attr) string {
	var b strings.Builder
	for _, k := range style.DirectKeys(false) {
		if v := a.Get(k); v != "" {
			b.WriteString(k + "=" + v + "\x00")
		}
	}
	return b.String()
}

// content is a paragraph's or heading's content, inside its bookmark.
func (w *writer) content(b *model.Block, id string) string {
	bm := w.bookmark(id)
	if b.Kind == model.Code {
		var s strings.Builder
		for i, line := range strings.Split(strings.TrimSuffix(b.Text, "\n"), "\n") {
			if i > 0 {
				s.WriteString("<text:line-break/>")
			}
			s.WriteString(textXML(line, true))
		}
		return bm[0] + s.String() + bm[1]
	}
	return bm[0] + w.inlines(w.labelled(b)) + bm[1]
}

func (w *writer) bookmark(id string) [2]string {
	if id == "" || w.quietIDs[id] {
		return [2]string{}
	}
	n := office.Attr(id)
	return [2]string{`<text:bookmark-start text:name="` + n + `"/>`, `<text:bookmark-end text:name="` + n + `"/>`}
}

// textXML is text with ODF's white space: runs of spaces as text:s
// (all of them at a line's start, where ODF drops spaces), tabs as
// text:tab.
func textXML(s string, atStart bool) string {
	var b strings.Builder
	rs := []rune(s)
	for i := 0; i < len(rs); {
		switch rs[i] {
		case ' ':
			j := i
			for j < len(rs) && rs[j] == ' ' {
				j++
			}
			n := j - i
			if atStart && i == 0 {
				fmt.Fprintf(&b, `<text:s text:c="%d"/>`, n)
			} else {
				b.WriteString(" ")
				if n > 1 {
					fmt.Fprintf(&b, `<text:s text:c="%d"/>`, n-1)
				}
			}
			i = j
			continue
		case '\t':
			b.WriteString("<text:tab/>")
		default:
			b.WriteString(office.Esc(string(clean(rs[i]))))
		}
		i++
	}
	return b.String()
}

func clean(r rune) rune {
	if r < 0x20 && r != '\t' && r != '\n' && r != '\r' || r == 0xFFFE || r == 0xFFFF {
		return ' '
	}
	return r
}

// list is a text:list; over a template its start tag and its paragraphs'
// are kept.
func (w *writer) list(u unit, t *tmpl) string {
	var paras []*office.Node
	open := ""
	lv := levelsOf(u.b)
	if t != nil && t.n.Is(Text, "list") {
		open, paras = t.startTag(t.n), t.paras
	} else {
		open = w.listOpen(u.b, &lv)
	}
	w.openLists = append(w.openLists, &openList{reopen: continued(open)})
	defer func() { w.openLists = w.openLists[:len(w.openLists)-1] }()
	i := 0
	return open + w.items(u.b, lv, 0, &i, paras, t, u.id) + "</text:list>"
}

// listOpen is a fresh list's start tag. A named list has an xml:id,
// and one that goes on from an earlier list of its name says so
// (text:continue-list), in that list's style, so the numbering goes on
// there (docs/DESIGN.md §3.9).
func (w *writer) listOpen(l *model.Block, lv *[10]listLevel) string {
	name := model.ListName(l)
	if name == "" || !l.Ordered {
		return `<text:list text:style-name="` + w.listStyle(*lv) + `">`
	}
	if w.listXMLIDs == nil {
		w.listXMLIDs, w.listLevels = map[*model.Block]string{}, map[*model.Block][10]listLevel{}
	}
	cont := ""
	if prev := w.numbers().Continues[l]; prev != nil && l.Start == w.numbers().Expected[l] && w.listXMLIDs[prev] != "" {
		cont = ` text:continue-list="` + w.listXMLIDs[prev] + `"`
		*lv = w.listLevels[prev]
	}
	n := 1
	for _, x := range w.listXMLIDs {
		if strings.HasPrefix(x, ncName(name)+"-") {
			n++
		}
	}
	id := ncName(name) + "-" + strconv.Itoa(n) // the name, for a reader to take it back
	w.listXMLIDs[l], w.listLevels[l] = id, *lv
	return `<text:list xml:id="` + id + `" text:style-name="` + w.listStyle(*lv) + `"` + cont + `>`
}

// ncName is a name as an XML name: what is not a letter, digit, - _ or
// . as _, and a leading _ when it does not start with a letter.
func ncName(s string) string {
	letter := func(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' }
	b := []byte(s)
	for i, c := range b {
		if !letter(c) && (c < '0' || c > '9') && c != '-' && c != '.' {
			b[i] = '_'
		}
	}
	if len(b) == 0 || !letter(b[0]) {
		return "_" + string(b)
	}
	return string(b)
}

// foreignOnly reports whether a list item holds only raw text meant for
// another format, which ODT leaves out.
func foreignOnly(it *model.Block) bool {
	if len(it.Children) == 0 {
		return false
	}
	for _, c := range it.Children {
		switch c.Kind {
		case model.Code:
			f, ok := strings.CutPrefix(c.Lang, "=")
			if !ok || f == "odt" || f == "opendocument" {
				return false
			}
		case model.Para:
			if !foreignInlines(c.Inlines) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// foreignInlines reports whether inlines are only raw text for another
// format, perhaps inside emphasis or spans.
func foreignInlines(ins []model.Inline) bool {
	if len(ins) == 0 {
		return false
	}
	for _, in := range ins {
		switch in.Kind {
		case model.RawInline:
			if in.URL == "odt" || in.URL == "opendocument" {
				return false
			}
		case model.Emph, model.Strong, model.Span, model.Sup, model.Sub, model.Strike:
			if !foreignInlines(in.Children) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// openList is a text:list being written: how to open it again after a
// table, and whether its current item is a list-item or the list-header
// that continues one.
type openList struct {
	reopen string
	item   string
}

// continued is a list's start tag to go on with it after a break: its
// style, numbering continued.
func continued(open string) string {
	if st := styleNameRE.FindString(open); st != "" {
		return "<text:list " + st + ` text:continue-numbering="true">`
	}
	return `<text:list text:continue-numbering="true">`
}

// items writes a list's items; lv are the levels of the list style in
// force, depth the list's level in it. A sublist whose look or first
// number differs from its level's there (a second sublist "5. 6." after
// an "e) f)" one) gets a list style of its own, so each keeps its
// numbering.
func (w *writer) items(l *model.Block, lv [10]listLevel, depth int, i *int, paras []*office.Node, t *tmpl, id string) string {
	var s strings.Builder
	top := w.openLists[len(w.openLists)-1]
	for _, it := range l.Children {
		if foreignOnly(it) {
			continue // nothing of it shows in ODT: no empty item
		}
		top.item = "text:list-item"
		s.WriteString("<text:list-item>")
		for _, c := range it.Children {
			switch c.Kind {
			case model.List:
				open, sub := "<text:list>", lv
				if own := levelsOf(c); depth+1 < len(lv) && own[0] != lv[depth+1] {
					copy(sub[depth+1:], own[:])
					open = `<text:list text:style-name="` + w.listStyle(sub) + `">`
				}
				w.openLists = append(w.openLists, &openList{reopen: continued(open)})
				s.WriteString(open + w.items(c, sub, depth+1, i, paras, t, "") + "</text:list>")
				w.openLists = w.openLists[:len(w.openLists)-1]
			case model.Para, model.Heading:
				if foreignInlines(c.Inlines) {
					continue // raw text for another format: no empty paragraph
				}
				s.WriteString(w.itemPara(l, c, i, paras, t, id))
				id = ""
			default: // a quote, div, table, code block in the item: its units
				for _, u := range unitsOf(c) {
					if u.b.Kind == model.Table {
						s.WriteString(w.tableInList(u))
					} else {
						s.WriteString(w.unitXML(u, nil))
					}
				}
			}
		}
		s.WriteString("</" + top.item + ">")
	}
	return s.String()
}

// tableInList writes a table that stands in a list item: ODF has no
// table in a list item, so the lists open around it close, the table
// follows, and they open again (list-headers, numbering continued) for
// the rest of the item, as LibreOffice does.
func (w *writer) tableInList(u unit) string {
	var s strings.Builder
	for k := len(w.openLists) - 1; k >= 0; k-- {
		s.WriteString("</" + w.openLists[k].item + "></text:list>")
	}
	s.WriteString(w.table(u, nil))
	for _, l := range w.openLists {
		l.item = "text:list-header"
		s.WriteString(l.reopen + "<text:list-header>")
	}
	return s.String()
}

func (w *writer) itemPara(l, c *model.Block, i *int, paras []*office.Node, t *tmpl, id string) string {
	tag := "text:p"
	if c.Kind == model.Heading {
		tag = "text:h"
	}
	open := ""
	if *i < len(paras) && "text:"+paras[*i].Name.Local == tag {
		open = t.startTag(paras[*i])
	} else {
		st := c.Attr.Style()
		if st == "" {
			st = map[bool]string{true: "ListNumber", false: "ListBullet"}[l.Ordered]
		}
		w.useStyle(style.Paragraph, st)
		a := office.LeadingAttr(w.sheet, st, c, office.AsChar(w.pending))
		open = `<` + tag + ` text:style-name="` + office.Attr(w.paraStyleName(st, a)) + `">`
	}
	*i++
	if id == "" {
		id = c.Attr.ID
	}
	return open + w.content(c, id) + "</" + tag + ">"
}

var bullets = []string{"•", "◦", "▪"}

// listStyle is an automatic list style for a list: its levels bullets
// or numbers as its nested lists are.
func (w *writer) listStyle(levels [10]listLevel) string {
	var b strings.Builder
	for d, lv := range levels {
		indent := fmt.Sprintf(`<style:list-level-properties text:list-level-position-and-space-mode="label-alignment">`+
			`<style:list-level-label-alignment text:label-followed-by="listtab" text:list-tab-stop-position="%.2fcm" `+
			`fo:text-indent="-0.635cm" fo:margin-left="%.2fcm"/></style:list-level-properties>`, 1.27*float64(d+1), 1.27*float64(d+1))
		if lv.ordered {
			prefix, suffix := "", "."
			switch lv.marker {
			case ")":
				suffix = ")"
			case "()":
				prefix, suffix = ` style:num-prefix="("`, ")"
			}
			fmt.Fprintf(&b, `<text:list-level-style-number text:level="%d"%s style:num-suffix="%s" style:num-format="%s" text:start-value="%d">%s`+
				`</text:list-level-style-number>`, d+1, prefix, suffix, cmp.Or(lv.number, "1"), lv.start, indent)
		} else {
			char, font := bullets[d%len(bullets)], ""
			if lv.bullet != "" {
				char = lv.bullet
				if lv.font != "" {
					font = `<style:text-properties fo:font-family="` + office.Attr(lv.font) + `"/>`
				}
			}
			fmt.Fprintf(&b, `<text:list-level-style-bullet text:level="%d" text:bullet-char="%s">%s%s</text:list-level-style-bullet>`,
				d+1, office.Attr(char), indent, font)
		}
	}
	return w.autoStyle("list", "", b.String())
}

// listLevel is a list level's look: numbered or not, first number,
// numbering (model.Block.Number) and marker, a bullet other than the usual
// ones and the font it needs.
type listLevel struct {
	ordered        bool
	start          int
	number, marker string
	bullet, font   string
}

func levelsOf(l *model.Block) [10]listLevel {
	var lv [10]listLevel
	seen := [10]bool{}
	var walk func(b *model.Block, d int)
	walk = func(b *model.Block, d int) {
		if d > 9 {
			return
		}
		if !seen[d] {
			seen[d] = true
			lv[d] = listLevel{ordered: b.Ordered, start: max(b.Start, 1), number: b.Number, marker: b.Marker,
				bullet: b.Attr.Get("bullet"), font: b.Attr.Get("bullet-font")}
		}
		for _, it := range b.Children {
			for _, c := range it.Children {
				if c.Kind == model.List {
					walk(c, d+1)
				}
			}
		}
	}
	walk(l, 0)
	for d := range lv {
		if !seen[d] {
			lv[d] = listLevel{start: 1}
		}
	}
	return lv
}

// table is a table:table; over a template its start tag, columns and the
// rows that did not change are kept.
func (w *writer) table(u unit, t *tmpl) string {
	tb := u.b
	cols := 0
	for _, r := range tb.Rows {
		cols = max(cols, len(r))
	}
	if t != nil && t.n.Is(Table, "table") && len(t.rows) == len(tb.Rows) && len(t.cells) == len(tb.Rows) {
		return w.spliceTable(tb, cols, t)
	}
	var s strings.Builder
	if t != nil && t.n.Is(Table, "table") {
		s.WriteString(t.startTag(t.n) + columnsOf(t))
	} else {
		s.WriteString(w.tableStart(tb, cols))
		t = nil
	}
	bm := w.bookmark(u.id)
	for r, row := range tb.Rows {
		if r == 0 && tb.Header {
			s.WriteString("<table:table-header-rows>")
		}
		var orig *office.Node
		if t != nil && r < len(t.rows) {
			orig = t.rows[r]
		}
		if orig != nil && r < len(t.cells) && sameRow(t.cells[r], row) {
			s.WriteString(t.bytes(orig))
		} else {
			lead := [2]string{}
			if r == 0 {
				lead = bm
			}
			s.WriteString(w.row(tb, r, row, cols, orig, t, lead))
		}
		if r == 0 && tb.Header {
			s.WriteString("</table:table-header-rows>")
		}
	}
	s.WriteString("</table:table>")
	return s.String()
}

// columnsOf are a template table's column elements.
func columnsOf(t *tmpl) string {
	var s strings.Builder
	for _, k := range t.n.Elements() {
		if strings.HasPrefix(k.Name.Local, "table-column") {
			s.WriteString(t.bytes(k))
		}
	}
	return s.String()
}

// spliceTable is the original table with the rows that changed
// rewritten in place.
func (w *writer) spliceTable(tb *model.Block, cols int, t *tmpl) string {
	repl := map[*office.Node]string{}
	for r, row := range tb.Rows {
		if !sameRow(t.cells[r], row) {
			repl[t.rows[r]] = w.row(tb, r, row, cols, t.rows[r], t, [2]string{})
		}
	}
	return office.Splice(t.src, t.n, repl)
}

func (w *writer) tableStart(tb *model.Block, cols int) string {
	w.tableN++
	st := tb.Attr.Style()
	if st == "" {
		st = "Table"
	}
	w.useStyle(style.Table, st)
	name := w.xname(style.Table, st)
	// its own keeps over its style's: an automatic table style under it
	if d, ok := style.Direct(tb.Attr, false); ok && (d.KeepTogether != nil || d.KeepWithNext != nil) {
		name = w.autoStyle("table", ` style:parent-style-name="`+office.Attr(name)+`"`,
			`<style:table-properties`+tableKeepAttrs(&d)+`/>`)
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<table:table table:name="%sTable%d" table:style-name="%s">`, w.prefix, w.tableN, office.Attr(name))
	ws := office.ColumnWidths(w.b, w.sheet, tb, cols)
	if ws == nil {
		fmt.Fprintf(&b, `<table:table-column table:number-columns-repeated="%d"/>`, max(cols, 1))
	}
	for _, cw := range ws { // the columns' widths as columns= asks them
		fmt.Fprintf(&b, `<table:table-column table:style-name="%s"/>`,
			w.autoStyle("table-column", "", `<style:table-column-properties style:column-width="`+ptf(cw)+`"/>`))
	}
	return b.String()
}

// ptf is a length in points as ODF writes it.
func ptf(pt float64) string { l := units.Length(pt); return ptLen(&l) }

// tableKeepAttrs are a table's keeps as style:table-properties'
// attributes: kept together, its rows may not break between pages; kept
// with the next block.
func tableKeepAttrs(p *style.Props) string {
	a := ""
	if p.KeepTogether != nil {
		a += ` style:may-break-between-rows="` + strconv.FormatBool(!*p.KeepTogether) + `"`
	}
	if p.KeepWithNext != nil {
		a += ` fo:keep-with-next="` + map[bool]string{true: "always", false: "auto"}[*p.KeepWithNext] + `"`
	}
	return a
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

func (w *writer) row(tb *model.Block, r int, row [][]model.Inline, cols int, orig *office.Node, t *tmpl, bm [2]string) string {
	var s strings.Builder
	var cells []*office.Node
	if orig != nil {
		s.WriteString(t.startTag(orig))
		cells = orig.Children(Table, "table-cell")
	} else {
		s.WriteString("<table:table-row>")
	}
	for c := range cols {
		var cell []model.Inline
		if c < len(row) {
			cell = row[c]
		}
		if tb.Covered(r, c) {
			if or, _ := tb.Origin(r, c); or == r {
				continue // covered by a span to its left: no cell of its own
			}
			s.WriteString("<table:covered-table-cell/>")
			continue
		}
		sp := tb.CellSpanAt(r, c)
		var p *office.Node
		if c < len(cells) && !tb.HasSpans() {
			s.WriteString(t.startTag(cells[c]))
			p = cells[c].Child(Text, "p")
		} else {
			tag := `<table:table-cell table:style-name="` + w.cellStyle(tb, r, c) + `" office:value-type="string"`
			if sp.Cols > 1 {
				tag += fmt.Sprintf(` table:number-columns-spanned="%d"`, sp.Cols)
			}
			if sp.Rows > 1 {
				tag += fmt.Sprintf(` table:number-rows-spanned="%d"`, sp.Rows)
			}
			s.WriteString(tag + ">")
		}
		if p != nil {
			s.WriteString(t.startTag(p))
		} else {
			s.WriteString(`<text:p text:style-name="` + w.cellPara(tb, r, c) + `">`)
		}
		if c == 0 {
			s.WriteString(bm[0])
		}
		s.WriteString(w.inlines(cell))
		if c == 0 {
			s.WriteString(bm[1])
		}
		s.WriteString("</text:p></table:table-cell>")
	}
	s.WriteString("</table:table-row>")
	return s.String()
}

// cellStyle is the automatic cell style with the table style's border
// and the cell's fill: its own background, else the header row's
// header-background, else the table style's background.
func (w *writer) cellStyle(tb *model.Block, r, c int) string {
	st := tb.Attr.Style()
	if st == "" {
		st = "Table"
	}
	border, pad := "none", "0.1cm"
	p := w.sheet.Resolve(style.Table, st)
	if p.Border != nil {
		border = borderSpec(*p.Border)
	}
	bg := tb.CellBackgroundAt(r, c)
	if bg == "" && r == 0 && tb.Header && p.HeaderBackground != nil {
		bg = *p.HeaderBackground
	}
	if bg == "" && p.Background != nil {
		bg = *p.Background
	}
	fill := ""
	if bg != "" {
		fill = ` fo:background-color="` + office.Attr(bg) + `"`
	}
	if p.Padding != nil { // the table style's padding, on each cell (an ODT table style has none of its cells')
		box := p.Padding.Box()
		pad = ptf(box[0]) + `" fo:padding-right="` + ptf(box[1]) + `" fo:padding-bottom="` + ptf(box[2]) +
			`" fo:padding-left="` + ptf(box[3])
		return w.autoStyle("table-cell", "", `<style:table-cell-properties fo:border="`+border+`" fo:padding-top="`+pad+`"`+fill+`/>`)
	}
	return w.autoStyle("table-cell", "", `<style:table-cell-properties fo:border="`+border+`" fo:padding="`+pad+`"`+fill+`/>`)
}

// borderSpec is "0.5pt #888888" as an ODF border.
func borderSpec(s string) string {
	width, color := "0.5pt", "#000000"
	for _, f := range strings.Fields(s) {
		if strings.HasPrefix(f, "#") {
			color = f
		} else if l := readLen(f); l != nil {
			width = ptLen(l)
		}
	}
	return width + " solid " + color
}

// cellPara is a cell paragraph's style: its column's alignment, bold in a
// header row when the table style says so.
func (w *writer) cellPara(tb *model.Block, r, c int) string {
	inner := ""
	if c < len(tb.Align) && alignOut[tb.Align[c]] != "" {
		inner = `<style:paragraph-properties fo:text-align="` + alignOut[tb.Align[c]] + `"/>`
	}
	st := tb.Attr.Style()
	if st == "" {
		st = "Table"
	}
	p := w.sheet.Resolve(style.Table, st)
	text := style.TableText(p) // the table style's text (Word's table styles carry it; ODF's do not)
	if r == 0 && tb.Header && p.HeaderIsBold() {
		t := true
		text.Bold = &t
	}
	if a := propsAttrs(&text, true); a != "" {
		inner += `<style:text-properties` + a + `/>`
	}
	w.useStyle(style.Paragraph, "Normal")
	normal := w.xname(style.Paragraph, "Normal")
	if inner == "" {
		return normal
	}
	return w.autoStyle("paragraph", ` style:parent-style-name="`+office.Attr(normal)+`"`, inner)
}

// langProps are text properties in a language (a BCP 47 tag: "pt-PT"
// is fo:language pt, fo:country PT; a script subtag is style:script).
func langProps(lang string) string {
	return "<style:text-properties" + langAttrs(lang) + "/>"
}

// langAttrs are langProps' attributes.
func langAttrs(lang string) string {
	parts := strings.Split(lang, "-")
	a := ` fo:language="` + office.Attr(strings.ToLower(parts[0])) + `"`
	for _, p := range parts[1:] {
		switch {
		case len(p) == 2 || len(p) == 3 && p[0] >= '0' && p[0] <= '9':
			a += ` fo:country="` + office.Attr(strings.ToUpper(p)) + `"`
		case len(p) == 4:
			a += ` fo:script="` + office.Attr(p) + `"`
		}
	}
	return a
}
