package doc

import (
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
)

// para is a paragraph of the text with what its properties say.
type para struct {
	runs       []office.Run
	istd       int
	inTable    bool
	ttp        bool // a table row's end mark
	innerTtp   bool // a nested table row's end mark
	header     bool // the row repeats as a header
	cellEnd    bool // ended by a cell mark
	ilfo, ilvl int
}

// chp are a character's properties as far as InQuire shows them.
type chp struct {
	bold, italic, underline, strike, sup, sub, vanish, spec bool
	istd                                                    int
	pic                                                     int // a picture's place in the Data stream + 1 (sprmCPicLocation; 0 none)
}

// field is an open field: its code until the separator, then its result.
type field struct {
	code   strings.Builder
	result bool
	link   string
	// kind is a field read as something other than its result: "page",
	// "pages" (the page number and count), "picture" (INCLUDEPICTURE of
	// target; alt its result's text, pictured when it holds a picture)
	kind, target string
	alt          strings.Builder
	pictured     bool
}

// fieldKind is what a field's code makes it ("" its result as text).
func fieldKind(code string) (kind, target string) {
	fs := strings.Fields(code)
	if len(fs) == 0 {
		return "", ""
	}
	switch strings.ToUpper(fs[0]) {
	case "PAGE":
		return "page", ""
	case "NUMPAGES":
		return "pages", ""
	case "INCLUDEPICTURE":
		rest := strings.TrimSpace(code[strings.Index(strings.ToUpper(code), "INCLUDEPICTURE")+len("INCLUDEPICTURE"):])
		for rest != "" {
			var tok string
			tok, rest = nextToken(rest)
			if !strings.HasPrefix(tok, `\`) {
				return "picture", tok
			}
		}
	}
	return "", ""
}

// shown is the innermost field in whose result the text stands for
// something else (nil: none).
func (bl *builder) shown() *field {
	for i := len(bl.fields) - 1; i >= 0; i-- {
		if f := bl.fields[i]; f.result && f.kind != "" {
			return f
		}
	}
	return nil
}

// builder collects one stretch of text into paragraphs.
type builder struct {
	d      *reader
	main   bool
	paras  []para
	cur    para
	fields []*field
	text   []uint16
	marks  []office.Mark
	key    string
}

// The special characters ([MS-DOC] 2.4.3, 2.8.25).
const (
	chNoteRef   = 0x02
	chCell      = 0x07
	chTab       = 0x09
	chLineBreak = 0x0B
	chPageBreak = 0x0C
	chPara      = 0x0D
	chColBreak  = 0x0E
	chFieldBeg  = 0x13
	chFieldSep  = 0x14
	chFieldEnd  = 0x15
	chNBHyphen  = 0x1E
)

// paragraphs splits CPs [start, end) into paragraphs; main is the main
// text (where 0x02 is a note reference).
func (d *reader) paragraphs(start, end int, main bool) []para {
	bl := &builder{d: d, main: main}
	for cp := start; cp < end; cp++ {
		bl.char(cp, d.chars[cp])
	}
	if len(bl.cur.runs) > 0 || len(bl.text) > 0 {
		bl.endPara(d.chars[end-1])
	}
	return bl.paras
}

//nolint:gocyclo // one case a special character
func (bl *builder) char(cp int, c char) {
	switch c.u {
	case chFieldBeg:
		bl.fields = append(bl.fields, &field{})
		return
	case chFieldSep:
		if n := len(bl.fields); n > 0 {
			f := bl.fields[n-1]
			f.result = true
			f.link = hyperlink(f.code.String())
			f.kind, f.target = fieldKind(f.code.String())
			if f.kind == "page" || f.kind == "pages" {
				bl.leaf(model.Inline{Kind: model.Field, Text: f.kind}, bl.d.chp(c))
			}
		}
		return
	case chFieldEnd:
		if n := len(bl.fields); n > 0 {
			f := bl.fields[n-1]
			bl.fields = bl.fields[:n-1]
			if f.kind == "picture" && !f.pictured {
				bl.leaf(model.Inline{Kind: model.Image, URL: f.target, Text: strings.TrimSpace(f.alt.String())}, chp{})
			}
		}
		return
	}
	if bl.inCode(c.u) {
		return
	}
	ch := bl.d.chp(c)
	if f := bl.shown(); f != nil { // a field result standing for something else
		if c.u == chPicture && ch.spec {
			f.pictured = true
		} else {
			if c.u >= 0x20 {
				f.alt.WriteString(string(utf16.Decode([]uint16{c.u})))
			}
			return
		}
	}
	switch {
	case c.u == chPara || c.u == chCell || c.u == chPageBreak || c.u == chColBreak:
		bl.endPara(c)
	case ch.vanish:
	case c.u == chNoteRef:
		if label, ok := bl.d.notes[cp]; ok && bl.main {
			bl.leaf(model.Inline{Kind: model.NoteRef, Text: label}, chp{}) // its look is the reference's
		}
	case c.u == chLineBreak:
		bl.leaf(model.Inline{Kind: model.HardBreak}, ch)
	case c.u == chNBHyphen:
		bl.add(0x2011, ch)
	case c.u == chTab:
		bl.add(' ', ch)
	case c.u == chPicture && ch.spec && ch.pic > 0:
		if in, ok := bl.d.picture(ch.pic - 1); ok {
			bl.leaf(in, ch)
		}
	case c.u < 0x20:
		// objects, drawings, annotation marks: left out
	default:
		bl.add(c.u, ch)
	}
}

// inCode reports whether the character is in a field's code (and adds
// it to the innermost field's code).
func (bl *builder) inCode(u uint16) bool {
	for _, f := range bl.fields {
		if !f.result {
			top := bl.fields[len(bl.fields)-1]
			if !top.result {
				top.code.WriteString(string(utf16.Decode([]uint16{u})))
			}
			return true
		}
	}
	return false
}

// hyperlink is a HYPERLINK field's target ("" for another field).
func hyperlink(code string) string {
	fs := strings.Fields(code)
	if len(fs) < 2 || !strings.EqualFold(fs[0], "HYPERLINK") {
		return ""
	}
	url, anchor := "", ""
	rest := strings.TrimSpace(code[strings.Index(strings.ToUpper(code), "HYPERLINK")+len("HYPERLINK"):])
	for rest != "" {
		var tok string
		tok, rest = nextToken(rest)
		switch {
		case tok == `\l`:
			anchor, rest = nextToken(rest)
		case strings.HasPrefix(tok, `\`):
			if tok == `\o` || tok == `\t` {
				_, rest = nextToken(rest)
			}
		case url == "":
			url = tok
		}
	}
	if anchor != "" {
		url += "#" + anchor
	}
	return url
}

// nextToken is a field code's next argument, quoted or not.
func nextToken(s string) (string, string) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, `"`) {
		if i := strings.IndexByte(s[1:], '"'); i >= 0 {
			return s[1 : i+1], s[i+2:]
		}
		return s[1:], ""
	}
	if i := strings.IndexAny(s, " \t"); i >= 0 {
		return s[:i], s[i:]
	}
	return s, ""
}

// marksOf are the marks a character's properties and the open
// hyperlink give it.
func (bl *builder) marksOf(ch chp) ([]office.Mark, string) {
	var ms []office.Mark
	var key strings.Builder
	add := func(m office.Mark) {
		ms = append(ms, m)
		key.WriteString(strconv.Itoa(int(m.Kind)) + m.Key + ";")
	}
	for i := len(bl.fields) - 1; i >= 0; i-- {
		if f := bl.fields[i]; f.result && f.link != "" {
			add(office.Mark{Kind: model.Link, Key: f.link, URL: f.link})
			break
		}
	}
	if s := bl.d.ss.get(ch.istd); s != nil && s.stk == stkChar && s.sti != stiDefPF && (s.sti != stiHyperlink || len(ms) == 0) {
		id := s.id()
		bl.d.styles["character/"+id] = s
		add(office.Mark{Kind: model.Span, Key: "s" + id, Attr: model.Attr{Classes: []string{id}}})
	}
	if ch.underline {
		bl.d.underline = true
		add(office.Mark{Kind: model.Span, Key: "u", Attr: model.Attr{Classes: []string{underlineStyle}}})
	}
	flags := []struct {
		on   bool
		kind model.InlineKind
	}{{ch.bold, model.Strong}, {ch.italic, model.Emph}, {ch.strike, model.Strike}, {ch.sup, model.Sup}, {ch.sub, model.Sub}}
	for _, f := range flags {
		if f.on {
			add(office.Mark{Kind: f.kind})
		}
	}
	return ms, key.String()
}

// underlineStyle is the character style underlined text gets.
const underlineStyle = "Underline"

// add adds a character of text.
func (bl *builder) add(u uint16, ch chp) {
	ms, key := bl.marksOf(ch)
	if key != bl.key {
		bl.flush()
		bl.marks, bl.key = ms, key
	}
	bl.text = append(bl.text, u)
}

// leaf adds an inline that is no text.
func (bl *builder) leaf(in model.Inline, ch chp) {
	bl.flush()
	ms, _ := bl.marksOf(ch)
	bl.cur.runs = append(bl.cur.runs, office.Run{Marks: ms, Leaf: in})
}

func (bl *builder) flush() {
	if len(bl.text) > 0 {
		bl.cur.runs = append(bl.cur.runs, office.Run{Marks: bl.marks, Leaf: model.T(string(utf16.Decode(bl.text)))})
		bl.text = bl.text[:0]
	}
	bl.key = "\x00"
}

// endPara ends the paragraph at its mark c, with the paragraph's
// properties.
func (bl *builder) endPara(c char) {
	bl.flush()
	p := bl.cur
	bl.d.pap(c, &p)
	p.cellEnd = c.u == chCell
	bl.paras = append(bl.paras, p)
	bl.cur = para{}
}
