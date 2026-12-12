// Package rtf reads and writes the Rich Text Format (docs/DESIGN.md
// §14): the common control words of Word, WordPad, LibreOffice, TextEdit
// and pandoc. Read keeps paragraph and character styles (by name, as
// classes), headings (heading styles, \outlinelevel), emphasis, lists
// (\listtable and the older \pn), tables, footnotes, hyperlinks and PNG
// and JPEG pictures; it decodes \'hh through the document's and fonts'
// code pages and \uN with its \uc fallback skipped. Write gives the same
// back, every character outside ASCII as \uN.
package rtf

import (
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// font is a \fonttbl entry.
type font struct {
	name string
	cp   int // 0: the document's
	mono bool
}

// styleDef is a \stylesheet entry.
type styleDef struct {
	name    string
	char    bool // \cs: a character style
	table   bool // \ts
	basedOn int
	c       chars
	outline int // -1: none
	props   style.Props
}

// listLevel is a \listlevel: numbered or not, and its first number.
type listLevel struct {
	ordered bool
	start   int
	number  string // model.Block.Number
	marker  string // ".", ")" or "()"
}

// levelMarker is the mark of a \leveltext: its text after the length
// byte up to the ;, a hex byte after the length a placeholder for the
// number ("(\'00)" is "()").
func levelMarker(g *node) string {
	var t []byte
	length := false
	for _, k := range g.kids {
		switch {
		case k.kind == hexByte && !length:
			length = true
		case k.kind == hexByte:
			t = append(t, 0)
		case k.kind == text:
			t = append(t, k.data...)
		}
	}
	s, _, _ := strings.Cut(string(t), ";")
	switch {
	case strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")"):
		return "()"
	case strings.HasSuffix(s, ")"):
		return ")"
	}
	return "."
}

// reader is the state of one read.
type reader struct {
	cp        int // \ansicpg
	deff      int
	fonts     map[int]font
	styles    map[int]*styleDef
	lists     map[int][]listLevel // by \listid
	listNames map[int]string      // \listname by \listid
	overrides map[int]int         // \ls → \listid
	meta      bundle.Meta
	files     map[string][]byte
	pictures  int
	notes     []*model.Block
	used      map[string]*styleDef // classes the text uses, by family/name
}

// Read reads an RTF document.
func Read(r io.ReaderAt, size int64) (*bundle.Bundle, error) {
	src, err := io.ReadAll(io.NewSectionReader(r, 0, size))
	if err != nil {
		return nil, err
	}
	root, err := parse(src)
	if err != nil {
		return nil, err
	}
	rd := &reader{cp: 1252, fonts: map[int]font{}, styles: map[int]*styleDef{}, lists: map[int][]listLevel{},
		overrides: map[int]int{}, files: map[string][]byte{}, used: map[string]*styleDef{}}
	rd.header(root)
	em := newEmitter(rd)
	st := rd.initial()
	em.walk(root, &st)
	blocks := em.finish()
	em.nameLists()
	blocks = append(blocks, rd.notes...)

	b := bundle.New("document")
	b.Meta = rd.meta
	b.Meta.Kind = "document"
	b.Files = rd.files
	b.SetBlocks(blocks)
	if len(rd.used) > 0 {
		rd.addStyles(b.Styles)
		if b.StylesTOML, err = b.Styles.Encode(); err != nil {
			return nil, err
		}
	}
	return b, nil
}

// initial is the state at the document's start.
func (rd *reader) initial() state {
	st := state{uc: 1}
	st.c.font = rd.deff
	st.p.reset()
	return st
}

// header reads the document's tables: \ansicpg, \deff, the font table,
// the style sheet, the list tables and \info.
func (rd *reader) header(root *node) {
	for _, k := range root.kids {
		switch {
		case k.kind == word && k.name == "ansicpg" && k.hasParam:
			rd.cp = k.param
		case k.kind == word && k.name == "mac":
			rd.cp = 10000
		case k.kind == word && k.name == "pc":
			rd.cp = 437
		case k.kind == word && k.name == "pca":
			rd.cp = 850
		case k.kind == word && k.name == "deff" && k.hasParam:
			rd.deff = k.param
		case k.kind == group:
			switch name, _ := k.destination(); name {
			case "fonttbl":
				rd.fontTable(k)
			case "stylesheet":
				rd.styleSheet(k)
			case "listtable":
				rd.listTable(k)
			case "listoverridetable":
				rd.overrideTable(k)
			case "info":
				rd.info(k)
			}
		}
	}
}

// fontTable reads fonts grouped ({\f0 Arial;}) or not (\f0 Arial;\f1 …).
func (rd *reader) fontTable(g *node) {
	cur, have := 0, false
	var f font
	var name []byte
	done := func() {
		if have {
			f.name = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(decode(name, rd.cp)), ";"))
			lower := strings.ToLower(f.name)
			f.mono = f.mono || strings.Contains(lower, "courier") || strings.Contains(lower, "mono") || strings.Contains(lower, "consolas")
			rd.fonts[cur] = f
		}
		f, name, have = font{}, nil, false
	}
	var walk func(g *node)
	walk = func(g *node) {
		for _, k := range g.kids {
			switch k.kind {
			case word:
				switch k.name {
				case "f":
					done()
					cur, have = k.param, true
				case "fcharset":
					f.cp = charsetPages[k.param]
				case "cpg":
					f.cp = k.param
				case "fmodern":
					f.mono = true
				}
			case text, hexByte:
				name = append(name, k.data...)
				if len(name) > 0 && name[len(name)-1] == ';' {
					done()
				}
			case group:
				if _, starred := k.destination(); !starred {
					walk(k)
					done()
				}
			}
		}
	}
	walk(g)
	done()
}

// styleSheet reads the styles: {\s1\sbasedon0\b\fs28 heading 1;}.
func (rd *reader) styleSheet(g *node) {
	for _, k := range g.kids {
		if k.kind != group {
			continue
		}
		d := &styleDef{outline: -1}
		var name []byte
		num := 0
		for _, w := range k.kids {
			switch w.kind {
			case word:
				switch w.name {
				case "s":
					num = w.param
				case "cs":
					num, d.char = w.param, true
				case "ts", "ds":
					num, d.table = w.param, true
				case "sbasedon":
					d.basedOn = w.param
				default:
					rd.styleWord(d, w)
				}
			case text, hexByte:
				name = append(name, w.data...)
			}
		}
		d.name = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(decode(name, rd.cp)), ";"))
		if d.name == "" || d.table {
			continue
		}
		if d.basedOn == num {
			d.basedOn = -1
		}
		rd.styles[styleKey(num, d.char)] = d
	}
}

// styleKey keeps character styles apart from paragraph styles of the
// same number.
func styleKey(n int, char bool) int {
	if char {
		return -1 - n
	}
	return n
}

// styleWord sets one property of a style from its control word.
func (rd *reader) styleWord(d *styleDef, w *node) {
	on := !w.hasParam || w.param != 0
	twips := func() *units.Length { v := units.Length(float64(w.param) / 20); return &v }
	p := &d.props
	switch w.name {
	case "b":
		d.c.bold, p.Bold = on, &on
	case "i":
		d.c.italic, p.Italic = on, &on
	case "ul":
		d.c.ul, p.Underline = on, &on
	case "ulnone":
		off := false
		d.c.ul, p.Underline = false, &off
	case "strike":
		d.c.strike, p.Strike = on, &on
	case "fs":
		v := units.Length(float64(w.param) / 2)
		p.Size = &v
	case "f":
		if f, ok := rd.fonts[w.param]; ok && f.name != "" {
			name := f.name
			p.Font = &name
			d.c.mono = f.mono
		}
	case "outlinelevel":
		d.outline = w.param
	case "qc", "qr", "qj", "ql":
		a := map[string]string{"qc": "center", "qr": "right", "qj": "justify", "ql": "left"}[w.name]
		p.Align = &a
	case "sb":
		p.SpaceBefore = twips()
	case "sa":
		p.SpaceAfter = twips()
	case "li":
		p.IndentLeft = twips()
	case "ri":
		p.IndentRight = twips()
	case "fi":
		p.IndentFirst = twips()
	case "keepn":
		p.KeepWithNext = &on
	case "pagebb":
		p.PageBreakBefore = style.BreakOf(on)
	}
}

// listTable reads \list entries: each level numbered or not.
func (rd *reader) listTable(g *node) {
	for _, l := range g.kids {
		if l.kind != group {
			continue
		}
		if name, _ := l.destination(); name != "list" {
			continue
		}
		id := 0
		var levels []listLevel
		names := map[*[]listLevel]string{}
		for _, k := range l.kids {
			switch {
			case k.kind == word && k.name == "listid":
				id = k.param
			case k.kind == group:
				switch name, _ := k.destination(); name {
				case "listlevel":
					levels = append(levels, listLevelOf(k))
				case "listname":
					var t []byte
					for _, x := range k.kids {
						if x.kind == text {
							t = append(t, x.data...)
						}
					}
					if n := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(string(t)), ";")); n != "" {
						names[&levels] = n
					}
				}
			}
		}
		rd.lists[id] = levels
		if n, ok := names[&levels]; ok {
			if rd.listNames == nil {
				rd.listNames = map[int]string{}
			}
			rd.listNames[id] = n
		}
	}
}

func listLevelOf(g *node) listLevel {
	lv := listLevel{ordered: true, start: 1, marker: "."}
	for _, k := range g.kids {
		if k.kind == group {
			if name, _ := k.destination(); name == "leveltext" {
				lv.marker = levelMarker(k)
			}
		}
		if k.kind != word {
			continue
		}
		switch k.name {
		case "levelnfc", "levelnfcn":
			lv.ordered = k.param != 23 && k.param != 255
			lv.number = []string{1: model.UpperRoman, 2: model.LowerRoman, 3: model.UpperAlpha, 4: model.LowerAlpha, 5: ""}[min(max(k.param, 0), 5)]
		case "levelstartat":
			lv.start = k.param
		}
	}
	return lv
}

// overrideTable maps each \ls to its \listid.
func (rd *reader) overrideTable(g *node) {
	for _, o := range g.kids {
		if o.kind != group {
			continue
		}
		id, ls := 0, 0
		for _, k := range o.kids {
			if k.kind == word {
				switch k.name {
				case "listid":
					id = k.param
				case "ls":
					ls = k.param
				}
			}
		}
		rd.overrides[ls] = id
	}
}

// info reads the title and the author.
func (rd *reader) info(g *node) {
	for _, k := range g.kids {
		if k.kind != group {
			continue
		}
		name, _ := k.destination()
		switch name {
		case "title":
			rd.meta.Title = rd.plain(k)
		case "author":
			rd.meta.Author = rd.plain(k)
		}
	}
}

// plain is a group's text, control words left out (\uN kept).
func (rd *reader) plain(g *node) string {
	var sb strings.Builder
	var raw []byte
	flush := func() { sb.WriteString(decode(raw, rd.cp)); raw = raw[:0] }
	var walk func(g *node)
	walk = func(g *node) {
		skip := 0
		for _, k := range g.kids {
			switch k.kind {
			case text:
				d := k.data
				n := min(skip, len(d))
				skip -= n
				raw = append(raw, d[n:]...)
			case hexByte:
				if skip > 0 {
					skip--
					continue
				}
				raw = append(raw, k.data...)
			case word:
				if k.name == "u" && k.hasParam {
					flush()
					sb.WriteRune(uRune(k.param))
					skip = 1
				}
			case group:
				if _, starred := k.destination(); !starred {
					walk(k)
				}
			}
		}
	}
	walk(g)
	flush()
	return strings.TrimSpace(sb.String())
}

// uRune is \uN's character (N a signed 16-bit number).
func uRune(n int) rune {
	if n < 0 {
		n += 65536
	}
	return rune(n)
}

// addStyles puts the styles the text uses into the sheet.
func (rd *reader) addStyles(sheet *style.Sheet) {
	for key, d := range rd.used {
		fam, name, _ := strings.Cut(key, "/")
		p := d.props
		if parent := rd.styles[styleKey(d.basedOn, d.char)]; parent != nil && d.basedOn >= 0 {
			if c := className(parent.name); c != "" && (rd.used[fam+"/"+c] != nil || sheet.Has(fam, c)) {
				p.BasedOn = c
			}
		}
		if fam == style.Paragraph && p.BasedOn == "" {
			p.BasedOn = "Normal"
		}
		sheet.Set(fam, name, &p)
	}
}

// className is a style's name as a class: words joined, each started in
// capitals ("Body Text" → BodyText); "" for the default styles.
func className(name string) string {
	switch strings.ToLower(name) {
	case "normal", "default paragraph font", "default", "standard", "":
		return ""
	}
	var sb strings.Builder
	for _, w := range strings.FieldsFunc(name, func(r rune) bool { return r == ' ' || r == '_' || r == '-' || r == '.' }) {
		r, n := utf8.DecodeRuneInString(w)
		sb.WriteRune(unicode.ToUpper(r))
		sb.WriteString(w[n:])
	}
	out := []byte(sb.String())
	for i, c := range out {
		if (c < '0' || c > '9') && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && c < 0x80 {
			out[i] = '_'
		}
	}
	return string(out)
}

// headingLevel is the level a style name gives ("heading 2": 2), 0 if
// none.
func headingLevel(name string) int {
	l := strings.ToLower(strings.TrimSpace(name))
	for _, p := range []string{"heading ", "heading", "überschrift ", "titre ", "kop "} {
		if rest, ok := strings.CutPrefix(l, p); ok {
			if n, err := strconv.Atoi(rest); err == nil && n >= 1 && n <= 9 {
				return min(n, 6)
			}
		}
	}
	return 0
}
