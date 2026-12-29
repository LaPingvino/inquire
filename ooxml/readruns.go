package ooxml

import (
	"fmt"
	"math"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/images"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
)

// pstate is one paragraph being read.
type pstate struct {
	r       *reader
	base    style.Props // the paragraph's style's look: runs' direct formatting is over it
	runs    []office.Run
	active  []office.Mark // bookmark spans and comment ranges open
	bm      string        // the paragraph's own bookmark
	bmID    string
	opaque  []string
	carried []string // the pieces carried as opaque inlines (their labels)
	// fldBuf is a field's runs before its result (begin, instruction,
	// separate), kept while the field is read: an unknown field's are
	// carried as one opaque inline; fldName is its label once known.
	fldBuf   []*office.Node
	fldName  string
	fldWhole bool // the field has no separate: it is carried as one piece
	// carriedBM are the bookmark ids whose start was carried (their
	// end is carried too, under the same name).
	carriedBM map[string]string
	content   bool // something that does not map holds content (a chart, a text box)
	nested    int  // the paragraphs read inside this one (an inline content control's)
	sawText   bool

	fldDepth  int
	fldInstr  strings.Builder
	fldResult bool
	fldKnown  string          // the field being read, when InQuire knows it
	fldShown  strings.Builder // a mail merge field's result: the value it shows
	// bib: the paragraph is (in) Word's bibliography, which the document's
	// own, made from the same sources, stands for; bibStart: it starts it
	bib, bibStart bool

	field      string // a named field's bookmark is open: its name
	fieldID    string
	fieldMarks []office.Mark
	fieldText  strings.Builder
}

func (r *reader) inlinesOf(p *office.Node) *pstate {
	ps := &pstate{r: r, base: r.paraBase(r.paraStyle(p.Child(W, "pPr")))}
	if r.inBib { // a paragraph of Word's bibliography (its field's result)
		ps.fldDepth, ps.fldResult, ps.fldKnown, ps.bib = 1, true, "bibliography", true
	}
	ps.walk(p, nil)
	r.inBib = ps.bib && ps.fldDepth > 0
	return ps
}

// inlines are the paragraph's inlines.
func (ps *pstate) inlines() []model.Inline {
	return office.Tidy(office.Inlines(ps.runs))
}

func (ps *pstate) leaf(in model.Inline, marks []office.Mark) {
	if ps.field != "" {
		if in.Kind == model.Text || in.Kind == model.CodeSpan {
			ps.fieldText.WriteString(in.Text)
		}
		return
	}
	if ps.fldDepth > 0 && (!ps.fldResult || ps.fldKnown != "") {
		if ps.fldDepth == 1 && ps.fldResult && strings.HasPrefix(ps.fldKnown, "data.") && in.Kind == model.Text {
			ps.fldShown.WriteString(in.Text)
		}
		return
	}
	all := append(append([]office.Mark{}, marks...), ps.active...)
	ps.runs = append(ps.runs, office.Run{Marks: all, Leaf: in})
	ps.sawText = true
}

func (ps *pstate) skip(what string) { ps.opaque = append(ps.opaque, what) }

// fragPrefixes are the namespace prefixes a carried fragment is
// written with (the source part's root declares them; a piece in a
// namespace outside this table is named, not carried).
var fragPrefixes = map[string]string{
	W: "w", R: "r", WP: "wp", A: "a", PIC: "pic", MC: "mc",
	office.NSMath: "m",
	W10:           "w10", WPS: "wps",
	"urn:schemas-microsoft-com:vml":                                       "v",
	"urn:schemas-microsoft-com:office:office":                             "o",
	"http://schemas.microsoft.com/office/word/2010/wordprocessingGroup":   "wpg",
	"http://schemas.microsoft.com/office/word/2010/wordprocessingDrawing": "wp14",
	"http://schemas.microsoft.com/Office/2007/Bibliography":               "b",
	"http://schemas.openxmlformats.org/drawingml/2006/chart":              "c",
	"http://schemas.openxmlformats.org/drawingml/2006/diagram":            "dgm",
	"http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing": "xdr",
	"http://schemas.openxmlformats.org/presentationml/2006/main":          "p",
	"http://schemas.openxmlformats.org/spreadsheetml/2006/main":           "x",
}

// carry keeps a piece of the source (a field's runs, a bookmark's
// marks, a drawing) as an opaque inline at this place in the
// paragraph: the piece is in the model, an export to this format
// writes it back where it stood, and check names it if an edit drops
// it. False when a piece uses a namespace with no prefix here: the
// caller names it instead, as before.
func (ps *pstate) carry(name string, marks []office.Mark, nodes ...*office.Node) bool {
	var sb strings.Builder
	for _, n := range nodes {
		s, ok := office.WriteNode(n, fragPrefixes)
		if !ok {
			return false
		}
		sb.WriteString(s)
	}
	return ps.carryText(name, marks, sb.String())
}

// carryText is carry for a fragment already written (a field's open
// tag, its close).
func (ps *pstate) carryText(name string, marks []office.Mark, fragment string) bool {
	ps.carried = append(ps.carried, office.PieceLabel(name))
	in := model.Inline{Kind: model.RawInline, URL: "openxml", Text: office.PieceFragment(name, fragment)}
	all := append(append([]office.Mark{}, marks...), ps.active...)
	ps.runs = append(ps.runs, office.Run{Marks: all, Leaf: in})
	return true
}

//nolint:gocyclo // one case an element
func (ps *pstate) walk(n *office.Node, marks []office.Mark) {
	for _, k := range n.Elements() {
		if k.Is(office.NSMath, "oMath") || k.Is(office.NSMath, "oMathPara") {
			// Office Math: LaTeX for other formats; its bytes stay
			ps.skip("m:" + k.Name.Local)
			ps.content = true
			if tex := office.OMML(k); tex != "" {
				ps.leaf(model.Inline{Kind: model.RawInline, URL: "latex", Text: "$" + tex + "$"}, marks)
			}
			continue
		}
		if k.Name.Space != W {
			ps.skip(k.Name.Local)
			ps.content = true
			continue
		}
		switch k.Name.Local {
		case "pPr", "proofErr", "permStart", "permEnd", "rPr":
		case "r":
			ps.run(k, marks)
		case "hyperlink":
			ps.walk(k, append(marks, ps.r.linkMark(k)))
		case "ins", "moveTo":
			ps.walk(k, append(marks, changeMark(model.Insert, k)))
		case "del", "moveFrom":
			ps.walk(k, append(marks, changeMark(model.Delete, k)))
		case "smartTag", "customXml":
			ps.walk(k, marks)
		case "sdt":
			ps.skip("w:sdt")
			saved := ps.nested
			ps.nested = 0 // its paragraphs: a line break between them, none before
			ps.walk(k.Child(W, "sdtContent"), marks)
			ps.nested = saved
		case "p": // a paragraph in an inline content control (Word's citations): its runs in the line
			if ps.nested > 0 {
				ps.leaf(model.Inline{Kind: model.HardBreak}, marks)
			}
			ps.nested++
			ps.walk(k, marks)
		case "fldSimple":
			if name := knownField(k.Get(W, "instr")); name != "" {
				ps.leaf(model.Inline{Kind: model.Field, Text: name}, marks)
			} else if c := ps.r.citation(k.Get(W, "instr")); c != "" {
				ps.leaf(model.Inline{Kind: model.Text, Text: c}, marks) // the citation, its result the style's
			} else if url, _ := fieldTarget(k.Get(W, "instr")); url != "" && !hasLink(marks) && (url[0] != '#' || ps.r.isTarget(url[1:])) {
				ps.skip("field:" + strings.TrimSpace(k.Get(W, "instr")))
				ps.walk(k, append(marks, office.Mark{Kind: model.Link, URL: url, Key: fmt.Sprint("fld", k.Start)}))
			} else if url, _ := fieldTarget(k.Get(W, "instr")); strings.HasPrefix(url, "#") && !ps.r.isTarget(url[1:]) {
				ps.skip("field:" + strings.TrimSpace(k.Get(W, "instr"))) // a dead reference: its result as text
				ps.walk(k, marks)
			} else if end, ok := ps.carryFieldStart(k, marks); ok {
				ps.walk(k, marks) // its result, as text between the field's marks
				if end != "" {
					ps.carryText("field:"+strings.TrimSpace(k.Get(W, "instr"))+" (end)", marks, end)
				}
			} else {
				ps.skip("field:" + strings.TrimSpace(k.Get(W, "instr")))
				ps.walk(k, marks)
			}
		case "bookmarkStart":
			ps.bookmarkStart(k, marks)
		case "bookmarkEnd":
			ps.bookmarkEnd(k)
		case "commentRangeStart":
			ps.active = append(ps.active, office.Mark{Kind: model.Mark, Key: "c" + k.Get(W, "id")})
		case "commentRangeEnd":
			ps.end("c" + k.Get(W, "id"))
		default:
			ps.skip("w:" + k.Name.Local)
		}
	}
}

func (ps *pstate) end(key string) {
	for i, m := range ps.active {
		if m.Key == key {
			ps.active = append(ps.active[:i], ps.active[i+1:]...)
			return
		}
	}
}

func (r *reader) linkMark(k *office.Node) office.Mark {
	m := office.Mark{Kind: model.Link}
	if id := k.Get(R, "id"); id != "" {
		m.URL, _ = r.rels.target(id)
	}
	if a := k.Get(W, "anchor"); a != "" {
		m.URL += "#" + a
	}
	if t := k.Get(W, "tooltip"); t != "" {
		m.Attr.Set("title", t)
	}
	m.Key = m.URL + "\x00" + k.Get(R, "id") + "\x00" + fmt.Sprint(k.Start)
	return m
}

func changeMark(kind model.InlineKind, k *office.Node) office.Mark {
	m := office.Mark{Kind: kind}
	if a := k.Get(W, "author"); a != "" && a != "InQuire" {
		m.Attr.Set("author", a)
	}
	if d := k.Get(W, "date"); d != "" {
		m.Attr.Set("date", plainDate(d))
	}
	m.Key = fmt.Sprintf("%d|%s|%s", kind, k.Get(W, "author"), k.Get(W, "date"))
	return m
}

// knownField is the InQuire field a field instruction is ("" if none):
// a mail merge's MERGEFIELD name is data.name.
func knownField(instr string) string {
	f := strings.Fields(instr)
	if len(f) == 0 {
		return ""
	}
	if strings.EqualFold(f[0], "MERGEFIELD") && len(f) > 1 {
		name := strings.Trim(f[1], `"`)
		if strings.HasPrefix(f[1], `"`) { // a quoted name may hold spaces
			if q := strings.Index(instr, `"`); q >= 0 {
				name, _, _ = strings.Cut(instr[q+1:], `"`)
			}
		}
		if name != "" && !strings.HasPrefix(name, `\`) {
			return "data." + name
		}
	}
	if strings.EqualFold(f[0], "SEQ") && len(f) > 1 && !strings.HasPrefix(f[1], `\`) {
		return seqField + f[1] // a caption's number: its counter's
	}
	if strings.EqualFold(f[0], "STYLEREF") && len(f) > 1 { // the heading in force: a section's
		ref := f[1]
		if q := strings.Index(instr, `"`); q >= 0 {
			ref, _, _ = strings.Cut(instr[q+1:], `"`)
		}
		switch strings.ToLower(strings.ReplaceAll(ref, " ", "")) {
		case "heading1", "1":
			return "section"
		case "heading2", "2":
			return "subsection"
		}
	}
	return map[string]string{"PAGE": "page", "NUMPAGES": "pages", "TITLE": "title", "AUTHOR": "author"}[strings.ToUpper(f[0])]
}

func (ps *pstate) bookmarkStart(k *office.Node, marks []office.Mark) {
	name, id := k.Get(W, "name"), k.Get(W, "id")
	switch {
	case strings.HasPrefix(name, fieldPrefix):
		rest := strings.TrimPrefix(name, fieldPrefix)
		if _, f, ok := strings.Cut(rest, "_"); ok && f != "" {
			ps.field, ps.fieldID, ps.fieldMarks = f, id, append(append([]office.Mark{}, marks...), ps.active...)
			ps.fieldText.Reset()
			return
		}
	case !ps.sawText && ps.bm == "" && ps.r.validID(name):
		ps.bm, ps.bmID = name, id
		return
	case ps.r.validID(name):
		ps.active = append(ps.active, office.Mark{Kind: model.Span, Key: "b" + id, Attr: model.Attr{ID: name}})
		return
	}
	// a bookmark InQuire cannot name (a descriptive name, with
	// spaces: Djot cannot spell it as an id): carried as two opaque
	// inlines, at its start and end. Word's own hidden ones (_GoBack,
	// an unreferenced _Ref) are its machinery, not the document's,
	// and a word of another alphabet stays a name here (a heading's
	// own id is made from its text): both named, as before.
	if strings.Contains(name, " ") && ps.carry("bookmark:"+name+" (start)", marks, k) {
		if ps.carriedBM == nil {
			ps.carriedBM = map[string]string{}
		}
		ps.carriedBM[id] = name
		return
	}
	ps.skip("bookmark:" + name)
}

func (ps *pstate) bookmarkEnd(k *office.Node) {
	id := k.Get(W, "id")
	switch {
	case ps.field != "" && id == ps.fieldID:
		name := ps.field
		ps.field = ""
		ps.r.data[name] = ps.fieldText.String()
		ps.leaf(model.Inline{Kind: model.Field, Text: name}, ps.fieldMarks)
	case id == ps.bmID:
	case ps.carriedBM[id] != "":
		name := ps.carriedBM[id]
		delete(ps.carriedBM, id)
		if !ps.carry("bookmark:"+name+" (end)", nil, k) {
			ps.skip("bookmark:" + name + " (end)")
		}
	default:
		ps.end("b" + id)
	}
}

// runMarks are the marks a run's properties give; code reports a code
// character style.
func runMarks(rPr *office.Node) ([]office.Mark, bool) {
	var ms []office.Mark
	code := false
	if s := office.StyleName(rPr.Child(W, "rStyle").Get(W, "val")); s != "" {
		switch s {
		case "CodeChar", "VerbatimChar", "SourceText":
			code = true
		case "Hyperlink", "FootnoteReference", "CommentReference", "DefaultParagraphFont":
		default:
			ms = append(ms, office.Mark{Kind: model.Span, Key: "s" + s, Attr: model.Attr{Classes: []string{s}}})
		}
	}
	on := func(local string) bool { b := onOff(rPr.Child(W, local)); return b != nil && *b }
	if on("b") {
		ms = append(ms, office.Mark{Kind: model.Strong})
	}
	if on("i") {
		ms = append(ms, office.Mark{Kind: model.Emph})
	}
	if on("strike") || on("dstrike") {
		ms = append(ms, office.Mark{Kind: model.Strike})
	}
	switch rPr.Child(W, "vertAlign").Get(W, "val") {
	case "superscript":
		ms = append(ms, office.Mark{Kind: model.Sup})
	case "subscript":
		ms = append(ms, office.Mark{Kind: model.Sub})
	}
	return ms, code
}

//nolint:gocyclo // one case a run element
func (ps *pstate) run(k *office.Node, marks []office.Mark) {
	rm, code := runMarks(k.Child(W, "rPr"))
	rm = append(rm, ps.runDirect(k.Child(W, "rPr"))...)
	marks = append(append([]office.Mark{}, marks...), rm...)
	text := func(s string) {
		kind := model.Text
		if code {
			kind = model.CodeSpan
		}
		ps.leaf(model.Inline{Kind: kind, Text: s}, marks)
	}
	for _, c := range k.Elements() {
		if ps.r.hosted[c] {
			continue // a frame: a block of its own, before the paragraph's
		}
		if c.Name.Space != W {
			ps.skip(c.Name.Local)
			ps.content = true
			continue
		}
		switch c.Name.Local {
		case "rPr", "footnoteRef", "separator", "continuationSeparator", "annotationRef", "lastRenderedPageBreak", "softHyphen":
		case "t", "delText":
			text(c.InnerText())
		case "tab":
			text("\t")
		case "noBreakHyphen":
			text("-")
		case "br", "cr":
			if t := c.Get(W, "type"); t == "page" || t == "column" {
				ps.skip("w:br " + t)
				continue
			}
			ps.leaf(model.Inline{Kind: model.HardBreak}, marks)
		case "drawing":
			ps.drawing(c, marks)
		case "object": // an embedded object: its picture, the object kept for passthrough
			ps.skip("w:object")
			ps.content = true
			if in, ok := ps.r.objectPicture(c); ok {
				ps.leaf(in, marks)
			}
		case "ruby":
			// the base text, the reading as the span's ruby attribute
			ps.skip("w:ruby")
			m := office.Mark{Kind: model.Span, Key: fmt.Sprint("ruby", c.Start)}
			m.Attr.Set("ruby", strings.TrimSpace(wText(c.Child(W, "rt"))))
			if base := c.Child(W, "rubyBase"); base != nil {
				ps.walk(base, append(marks, m))
			}
		case "footnoteReference":
			ps.leaf(model.Inline{Kind: model.NoteRef, Text: ps.r.noteLabel(c.Get(W, "id"))}, marks)
		case "commentReference":
			ps.comment(c.Get(W, "id"), marks)
		case "fldChar":
			ps.fldChar(k, c.Get(W, "fldCharType"), marks)
		case "instrText":
			if ps.fldDepth == 1 && !ps.fldResult {
				ps.fldInstr.WriteString(c.InnerText())
				ps.fldBuf = append(ps.fldBuf, k)
			}
		default:
			ps.skip("w:" + c.Name.Local)
			if c.Name.Local == "pict" || c.Name.Local == "object" {
				ps.content = true
			}
		}
	}
}

func (ps *pstate) fldChar(k *office.Node, typ string, marks []office.Mark) {
	switch typ {
	case "begin":
		ps.fldDepth++
		if ps.fldDepth == 1 {
			ps.fldInstr.Reset()
			ps.fldResult, ps.fldKnown = false, ""
			ps.fldBuf, ps.fldName, ps.fldWhole = []*office.Node{k}, "", false
		}
	case "separate":
		if ps.fldDepth == 1 {
			ps.fldBuf = append(ps.fldBuf, k)
			ps.separate(marks)
		}
	case "end":
		if ps.fldDepth == 1 && !ps.fldResult {
			ps.fldBuf = append(ps.fldBuf, k)
			ps.fldWhole = true // no result to keep as text: one piece, whole
			ps.separate(marks)
		}
		if ps.fldDepth == 1 {
			ps.end(fieldLinkKey)
			ps.keepShown()
			if ps.fldName != "" { // an unknown field's end, carried like its start
				if !ps.carry(ps.fldName+" (end)", marks, k) {
					ps.skip(ps.fldName + " (end)")
				}
				ps.fldName = ""
			}
		}
		ps.fldDepth = max(ps.fldDepth-1, 0)
	}
}

// keepShown keeps the value a mail merge field shows (merged once
// already) as its data, so the text loses nothing; Word's «name»
// stand-in is no value.
func (ps *pstate) keepShown() {
	v := ps.fldShown.String()
	ps.fldShown.Reset()
	if !strings.HasPrefix(ps.fldKnown, "data.") || v == "" || strings.HasPrefix(v, "«") && strings.HasSuffix(v, "»") {
		return
	}
	if _, ok := ps.r.data[ps.fldKnown]; !ok {
		ps.r.data[ps.fldKnown] = v
	}
}

// separate ends a field's instruction: a known field becomes a field
// inline (its result skipped), another keeps its result as text.
func (ps *pstate) separate(marks []office.Mark) {
	instr := strings.TrimSpace(ps.fldInstr.String())
	ps.fldKnown = knownField(instr)
	if ps.r.bibliography(instr) {
		ps.fldKnown, ps.bib, ps.bibStart = "bibliography", true, true
	} else if c := ps.r.citation(instr); c != "" { // the citation, its result the style's
		ps.fldKnown = "citation"
		ps.fldDepth = 0
		ps.leaf(model.Inline{Kind: model.Text, Text: c}, marks)
		ps.fldDepth = 1
	} else if ps.fldKnown != "" {
		ps.fldDepth = 0
		ps.leaf(model.Inline{Kind: model.Field, Text: ps.fldKnown}, marks)
		ps.fldDepth = 1
	} else if url, _ := fieldTarget(instr); url != "" && !hasLink(marks) && (url[0] != '#' || ps.r.isTarget(url[1:])) {
		// a field that points somewhere is the link it makes; its
		// instruction is named, as before
		ps.skip("field:" + instr)
		ps.active = append(ps.active, office.Mark{Kind: model.Link, URL: url, Key: fieldLinkKey})
	} else if url, _ := fieldTarget(instr); strings.HasPrefix(url, "#") && !ps.r.isTarget(url[1:]) {
		// a reference to a bookmark that is not there: the field is
		// dead, its result stands as text
		ps.skip("field:" + instr)
	} else if f := strings.Fields(instr); len(f) > 0 && (strings.EqualFold(f[0], "CITATION") || strings.EqualFold(f[0], "BIBLIOGRAPHY")) {
		// a citation the bibliography cannot resolve: its result
		// stands as text (a resolved one is the bibliography's own)
		ps.skip("field:" + instr)
	} else if ps.fldWhole {
		if !ps.carry("field:"+instr, marks, ps.fldBuf...) {
			ps.skip("field:" + instr)
		}
	} else {
		// an unknown field: its runs before the result are carried as
		// one opaque inline, its end at the field's end (fldChar)
		if ps.carry("field:"+instr+" (start)", marks, ps.fldBuf...) {
			ps.fldName = "field:" + instr
		} else {
			ps.skip("field:" + instr)
		}
	}
	ps.fldResult = true
}

// carryFieldStart carries a simple field's open tag as an opaque
// inline before its result, and returns its close tag (the caller
// carries that after the result): the result stays text between the
// field's two marks. An empty field is carried whole, and the close
// is "". False when the field cannot be written back.
func (ps *pstate) carryFieldStart(k *office.Node, marks []office.Mark) (string, bool) {
	name := "field:" + strings.TrimSpace(k.Get(W, "instr"))
	if len(k.Kids) == 0 {
		return "", ps.carry(name, marks, k)
	}
	shallow := *k
	shallow.Kids = nil
	open, ok := office.WriteNode(&shallow, fragPrefixes)
	if !ok || !strings.HasSuffix(open, "/>") {
		return "", false
	}
	if !ps.carryText(name+" (start)", marks, strings.TrimSuffix(open, "/>")+">") {
		return "", false
	}
	tag, _ := prefixedName(k)
	return "</" + tag + ">", true
}

// prefixedName is an element's name as fragPrefixes writes it.
func prefixedName(k *office.Node) (string, bool) {
	p, ok := fragPrefixes[k.Name.Space]
	if !ok {
		return k.Name.Local, k.Name.Space == ""
	}
	return p + ":" + k.Name.Local, true
}

// fieldLinkKey marks the link a HYPERLINK or REF \h field's result is.
const fieldLinkKey = "fieldlink"

func hasLink(marks []office.Mark) bool {
	for _, m := range marks {
		if m.Kind == model.Link {
			return true
		}
	}
	return false
}

// fieldTarget reads a field instruction that points somewhere: the link
// its result is ("" when it is not one) and the bookmark it names.
// HYPERLINK "url", HYPERLINK \l "name" and REF/PAGEREF/NOTEREF name (a
// link with \h).
func fieldTarget(instr string) (url, anchor string) {
	args := fieldArgs(instr)
	if len(args) < 2 {
		return "", ""
	}
	switch strings.ToUpper(args[0]) {
	case "HYPERLINK":
		for i := 1; i < len(args); i++ {
			switch {
			case args[i] == `\l` && i+1 < len(args):
				anchor = args[i+1]
				i++
			case strings.HasPrefix(args[i], `\`):
				if i+1 < len(args) && !strings.HasPrefix(args[i+1], `\`) && args[i] != `\n` && args[i] != `\h` {
					i++ // a switch with a value: \o "tip", \t "frame"
				}
			case url == "":
				url = args[i]
			}
		}
		if anchor != "" {
			url += "#" + anchor
		}
		return url, anchor
	case "REF", "PAGEREF", "NOTEREF":
		anchor = args[1]
		for _, a := range args[2:] {
			if a == `\h` {
				return "#" + anchor, anchor
			}
		}
		return "", anchor
	}
	return "", ""
}

// fieldArgs splits a field instruction into words, a quoted one as one.
func fieldArgs(instr string) []string {
	var out []string
	s := strings.TrimSpace(instr)
	for s != "" {
		if s[0] == '"' {
			end := strings.IndexByte(s[1:], '"')
			if end < 0 {
				out = append(out, s[1:])
				break
			}
			out = append(out, s[1:1+end])
			s = strings.TrimSpace(s[end+2:])
			continue
		}
		end := strings.IndexAny(s, " \t")
		if end < 0 {
			out = append(out, s)
			break
		}
		out = append(out, s[:end])
		s = strings.TrimSpace(s[end:])
	}
	return out
}

func (ps *pstate) comment(id string, marks []office.Mark) {
	n := ps.r.comments[id]
	in := model.Inline{Kind: model.Comment}
	if n != nil {
		var paras []string
		for _, p := range n.Children(W, "p") {
			paras = append(paras, wText(p))
		}
		in.Text = strings.Join(paras, "\n")
		if a := n.Get(W, "author"); a != "" && a != "InQuire" {
			in.Attr.Set("author", a)
		}
		if d := n.Get(W, "date"); d != "" {
			in.Attr.Set("date", plainDate(d))
		}
		ps.r.noteComment(id, in)
	}
	var keep []office.Mark
	for _, m := range marks {
		if m.Kind != model.Mark {
			keep = append(keep, m)
		}
	}
	saved := ps.active
	ps.active = nil
	for _, m := range saved {
		if m.Key != "c"+id {
			ps.active = append(ps.active, m)
		}
	}
	ps.leaf(in, keep)
	ps.active = saved
}

// noteLabel is a footnote's label: its number in the order the notes are
// first referred to.
func (r *reader) noteLabel(id string) string {
	if l, ok := r.noteLbl[id]; ok {
		return l
	}
	l := strconv.Itoa(len(r.noteIDs) + 1)
	r.noteLbl[id] = l
	r.noteIDs = append(r.noteIDs, id)
	return l
}

// noteComment records an original comment for passthrough.
func (r *reader) noteComment(id string, in model.Inline) {
	r.idx.Comments = append(r.idx.Comments, office.Note{ID: id, Hash: commentHash(&in)})
}

func commentHash(in *model.Inline) string {
	return office.Key(in.Attr.Get("author"), in.Attr.Get("date"), in.Text)
}

// drawing reads a picture; anything else drawn is kept opaque.
func (ps *pstate) drawing(d *office.Node, marks []office.Mark) {
	if isMasterDrawing(d) { // a layout master's background: the master has it
		ps.skip("w:drawing")
		return
	}
	in, ok := ps.r.pictureOf(d)
	if !ok {
		// a drawing that is no picture (a chart, a diagram): carried
		// whole, where it stood
		if ps.carry("w:drawing", marks, d) {
			return
		}
		ps.skip("w:drawing")
		ps.content = true
		return
	}
	if d.Find(WP, "anchor") != nil {
		ps.skip("wp:anchor")
	}
	ps.leaf(in, marks)
}

// pictureOf is a drawing's picture as an inline, its width when it is
// not the picture's own.
func (r *reader) pictureOf(d *office.Node) (model.Inline, bool) {
	blip := d.Find(A, "blip")
	pic := d.Find(PIC, "pic")
	if blip == nil || pic == nil || blip.Get(R, "embed") == "" && blip.Get(R, "link") == "" {
		return model.Inline{}, false
	}
	asset, ok := "", false
	if id := blip.Get(R, "embed"); id != "" {
		target, _ := r.rels.target(id)
		asset, ok = r.asset(target)
	} else if target, external := r.rels.target(blip.Get(R, "link")); external && target != "" {
		asset, ok = linkedPicture(target), true // linked, not embedded: by its address or a file's
	}
	if !ok {
		return model.Inline{}, false
	}
	in := model.Inline{Kind: model.Image, URL: asset}
	if blip.Get(R, "embed") == "" && !images.IsRemote(asset) {
		in.Attr.Set("linked", "true") // a file beside the document: kept a link
	}
	if dp := d.Find(WP, "docPr"); dp != nil {
		in.Text, in.Title = dp.Get("", "descr"), dp.Get("", "title")
	}
	if ext := d.Find(WP, "extent"); ext != nil {
		cx, _ := strconv.ParseInt(ext.Get("", "cx"), 10, 64)
		nx, _ := naturalSize(r.files[asset])
		if cx > 0 && math.Abs(float64(cx-nx)) > float64(nx)/100 {
			in.Attr.Set("width", strconv.FormatFloat(math.Round(float64(cx)/emuPerPt/72*2.54*100)/100, 'f', -1, 64)+"cm")
		}
	}
	return in, true
}

// linkedPicture is the address of a picture linked from a drawing: a web
// address as it is, a file relative to the document with slashes and
// unescaped (as ODT's beside-the-document pictures are kept), anything
// else (a file: URL) as written.
func linkedPicture(target string) string {
	if images.IsRemote(target) || strings.Contains(target, ":") {
		return target
	}
	t := strings.ReplaceAll(target, `\`, "/")
	if u, err := url.PathUnescape(t); err == nil {
		t = u
	}
	return path.Clean(t)
}

// noteBlocks are a footnote's paragraphs as blocks.
func (r *reader) noteBlocks(n *office.Node) []*model.Block {
	var out []*model.Block
	for _, p := range n.Children(W, "p") {
		ps := r.inlinesOf(p)
		ins := trimLead(ps.inlines())
		if len(ins) == 0 {
			continue
		}
		out = append(out, &model.Block{Kind: model.Para, Inlines: ins})
	}
	return out
}

// trimLead drops the space after a footnote's mark.
func trimLead(ins []model.Inline) []model.Inline {
	if len(ins) > 0 && ins[0].Kind == model.Text {
		ins[0].Text = strings.TrimLeft(ins[0].Text, " \t")
		if ins[0].Text == "" {
			ins = ins[1:]
		}
	}
	return ins
}

// wText is the text of an element's runs: their w:t, tabs and breaks,
// not the white space between the elements of pretty-printed XML.
func wText(n *office.Node) string {
	var sb strings.Builder
	var walk func(n *office.Node)
	walk = func(n *office.Node) {
		for _, k := range n.Elements() {
			switch {
			case k.Is(W, "t"):
				sb.WriteString(k.InnerText())
			case k.Is(W, "tab"):
				sb.WriteByte('\t')
			case k.Is(W, "br"), k.Is(W, "cr"):
				sb.WriteByte('\n')
			case k.Is(W, "del"), k.Is(W, "rPr"), k.Is(W, "pPr"), k.Is(W, "instrText"):
			default:
				walk(k)
			}
		}
	}
	if n != nil {
		walk(n)
	}
	return sb.String()
}
