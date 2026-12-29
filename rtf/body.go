package rtf

import (
	le "encoding/binary"
	"encoding/hex"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/model"
)

// chars are character properties.
type chars struct {
	bold, italic, ul, strike, sub, sup, hidden, mono bool
	deleted, revised                                 bool
	cs                                               int // a character style's key (styleKey), 0: none
	font                                             int
}

// paras are paragraph properties.
type paras struct {
	style   int
	ls      int // \ls: the list override; 0 none
	ilvl    int
	intbl   bool
	itap    int
	outline int // -1: none
	pn      bool
	pnOrd   bool
	pnLevel int
	pnStart int
	li      int // \li: left indent (twips)
	fi      int // \fi: first-line indent (twips, negative: hanging)
	align   string
}

func (p *paras) reset() { *p = paras{outline: -1} }

// state is what a group carries: it is copied into each group and
// dropped at its end.
type state struct {
	c  chars
	p  paras
	uc int // the characters after \uN to skip
}

// destinations that hold no text of the document.
var skipped = map[string]bool{
	"fonttbl": true, "colortbl": true, "stylesheet": true, "info": true, "listtable": true, "listoverridetable": true,
	"header": true, "headerl": true, "headerr": true, "headerf": true, "footer": true, "footerl": true, "footerr": true,
	"footerf": true, "pntext": true, "listtext": true, "nonshppict": true, "xe": true, "tc": true, "txe": true,
	"filetbl": true, "revtbl": true, "rsidtbl": true, "generator": true, "fldinst": true, "themedata": true,
	"colorschememapping": true, "latentstyles": true, "datastore": true, "pgdsctbl": true, "bkmkstart": true,
	"bkmkend": true, "annotation": true, "atnid": true, "atnauthor": true, "atrfstart": true, "atrfend": true,
	"shpinst": true, "objdata": true, "objclass": true, "template": true, "userprops": true, "docvar": true,
	"wgrffmtfilter": true, "mmathPr": true, "xmlnstbl": true, "falt": true, "panose": true, "ftnsep": true,
	"ftnsepc": true, "aftnsep": true, "aftnsepc": true, "ftncn": true, "aftncn": true, "pnseclvl": true,
}

// walk interprets a group's content.
//
//nolint:gocyclo // one case a kind of node
func (em *emitter) walk(g *node, st *state) {
	skip := 0
	for _, k := range g.kids {
		switch k.kind {
		case text:
			d := k.data
			n := min(skip, len(d))
			skip -= n
			em.bytes(d[n:], st)
		case hexByte:
			if skip > 0 {
				skip--
				continue
			}
			em.bytes(k.data, st)
		case binary:
			if skip > 0 {
				skip--
			}
		case word:
			if skip > 0 {
				skip--
				continue
			}
			if k.name == "u" && k.hasParam {
				em.unicode(uRune(k.param), st)
				skip = st.uc
				continue
			}
			em.word(k, st)
		case group:
			skip = 0
			if name, _ := k.destination(); name == "pn" {
				em.pn(k, st) // numbering of the paragraph it is in
				continue
			}
			inner := *st
			em.group(k, &inner)
		}
	}
}

// group interprets a group, by its destination.
func (em *emitter) group(g *node, st *state) {
	name, starred := g.destination()
	switch name {
	case "footnote":
		em.footnote(g, st)
		return
	case "field":
		em.field(g, st)
		return
	case "pict":
		em.picture(g)
		return
	case "shp", "object", "mmath", "do":
		em.embedded(name, g, st)
		return
	case "shppict", "fldrslt", "result", "shprslt", "upr", "ud":
	default:
		if skipped[name] || starred {
			return
		}
	}
	if name == "upr" { // {\upr {ansi version}{\*\ud {unicode version}}}: the Unicode one
		for _, k := range g.kids {
			if n, _ := k.destination(); k.kind == group && n == "ud" {
				em.walk(k, st)
				return
			}
		}
	}
	em.walk(g, st)
}

// embedded reads what stands for an embedded thing: a shape's or an
// object's result, Office Math, an old-style text box.
func (em *emitter) embedded(name string, g *node, st *state) {
	only := func(dest string) {
		for _, k := range g.kids {
			if n, _ := k.destination(); k.kind == group && n == dest {
				em.walk(k, st)
			}
		}
	}
	switch name {
	case "shp":
		only("shprslt")
	case "object":
		only("result")
	case "mmath": // Office Math: as LaTeX
		if tex := em.rd.math(g); tex != "" {
			em.special(model.Inline{Kind: model.RawInline, URL: "latex", Text: "$" + tex + "$"}, st)
		}
	case "do": // an old-style drawing object: a text box's text
		only("dptxbxtext")
	}
}

// wordFuncs are the control words of the text, by name.
var wordFuncs map[string]func(em *emitter, w *node, st *state)

func on(w *node) bool { return !w.hasParam || w.param != 0 }

func init() {
	flag := func(set func(c *chars, v bool)) func(em *emitter, w *node, st *state) {
		return func(_ *emitter, w *node, st *state) { set(&st.c, on(w)) }
	}
	insert := func(s string) func(em *emitter, w *node, st *state) {
		return func(em *emitter, _ *node, st *state) { em.unicodeText(s, st) }
	}
	wordFuncs = map[string]func(em *emitter, w *node, st *state){
		"b":       flag(func(c *chars, v bool) { c.bold = v }),
		"i":       flag(func(c *chars, v bool) { c.italic = v }),
		"ul":      flag(func(c *chars, v bool) { c.ul = v }),
		"uld":     flag(func(c *chars, v bool) { c.ul = v }),
		"uldb":    flag(func(c *chars, v bool) { c.ul = v }),
		"ulw":     flag(func(c *chars, v bool) { c.ul = v }),
		"ulnone":  flag(func(c *chars, _ bool) { c.ul = false }),
		"strike":  flag(func(c *chars, v bool) { c.strike = v }),
		"striked": flag(func(c *chars, v bool) { c.strike = v }),
		"v":       flag(func(c *chars, v bool) { c.hidden = v }),
		"deleted": flag(func(c *chars, v bool) { c.deleted = v }),
		"revised": flag(func(c *chars, v bool) { c.revised = v }),
		"sub":     flag(func(c *chars, v bool) { c.sub, c.sup = v, false }),
		"super":   flag(func(c *chars, v bool) { c.sup, c.sub = v, false }),
		"nosupersub": flag(func(c *chars, _ bool) {
			c.sub, c.sup = false, false
		}),
		"up":    func(_ *emitter, w *node, st *state) { st.c.sup, st.c.sub = w.param > 0, false },
		"dn":    func(_ *emitter, w *node, st *state) { st.c.sub, st.c.sup = w.param > 0, false },
		"plain": func(em *emitter, _ *node, st *state) { st.c = chars{font: em.rd.deff} },
		"f":     func(_ *emitter, w *node, st *state) { st.c.font = w.param },
		"cs":    func(_ *emitter, w *node, st *state) { st.c.cs = styleKey(w.param, true) },
		"uc":    func(_ *emitter, w *node, st *state) { st.uc = max(w.param, 0) },
		"pard": func(_ *emitter, _ *node, st *state) {
			st.p.reset()
		},
		"s":            func(_ *emitter, w *node, st *state) { st.p.style = w.param },
		"ls":           func(_ *emitter, w *node, st *state) { st.p.ls = w.param },
		"li":           func(_ *emitter, w *node, st *state) { st.p.li = w.param },
		"fi":           func(_ *emitter, w *node, st *state) { st.p.fi = w.param },
		"ilvl":         func(_ *emitter, w *node, st *state) { st.p.ilvl = w.param },
		"intbl":        func(_ *emitter, _ *node, st *state) { st.p.intbl = true },
		"itap":         func(_ *emitter, w *node, st *state) { st.p.itap = w.param; st.p.intbl = w.param > 0 },
		"outlinelevel": func(_ *emitter, w *node, st *state) { st.p.outline = w.param },
		"qc":           func(_ *emitter, _ *node, st *state) { st.p.align = "center" },
		"qr":           func(_ *emitter, _ *node, st *state) { st.p.align = "right" },
		"qj":           func(_ *emitter, _ *node, st *state) { st.p.align = "" },
		"ql":           func(_ *emitter, _ *node, st *state) { st.p.align = "" },
		"par":          func(em *emitter, _ *node, st *state) { em.endPara(st) },
		"sect":         func(em *emitter, _ *node, st *state) { em.endPara(st) },
		"line":         func(em *emitter, _ *node, st *state) { em.special(model.Inline{Kind: model.HardBreak}, st) },
		"cell":         func(em *emitter, _ *node, st *state) { em.endCell(st) },
		"nestcell":     insert(" "),
		"row":          func(em *emitter, _ *node, _ *state) { em.endRow() },
		"trowd":        func(em *emitter, _ *node, _ *state) { em.rowHeader = false },
		"trhdr":        func(em *emitter, _ *node, _ *state) { em.rowHeader = true },
		"tab":          insert("\t"),
		"emdash":       insert("—"),
		"endash":       insert("–"),
		"emspace":      insert("\u2003"),
		"enspace":      insert("\u2002"),
		"qmspace":      insert("\u2005"),
		"bullet":       insert("•"),
		"lquote":       insert("‘"),
		"rquote":       insert("’"),
		"ldblquote":    insert("“"),
		"rdblquote":    insert("”"),
		"~":            insert("\u00a0"),
		"_":            insert("\u2011"),
		"-":            insert("\u00ad"),
		"zwj":          insert("\u200d"),
		"zwnj":         insert("\u200c"),
		"ltrmark":      insert("\u200e"),
		"rtlmark":      insert("\u200f"),
	}
}

// word interprets a control word of the text.
func (em *emitter) word(w *node, st *state) {
	if f := wordFuncs[w.name]; f != nil {
		f(em, w, st)
	}
}

// footnote reads a note's text into its own blocks and leaves a
// reference to it here.
func (em *emitter) footnote(g *node, st *state) {
	rd := em.rd
	sub := newEmitter(rd)
	inner := state{uc: st.uc}
	inner.c.font = rd.deff
	inner.p.reset()
	sub.walk(g, &inner)
	sub.endPara(&inner)
	label := strconv.Itoa(len(rd.notes) + 1)
	rd.notes = append(rd.notes, &model.Block{Kind: model.Footnote, Label: label, Children: sub.finish()})
	em.special(model.Inline{Kind: model.NoteRef, Text: label}, st)
}

// field reads a field: a hyperlink becomes a link around its result,
// any other field its result.
func (em *emitter) field(g *node, st *state) {
	var inst string
	var result *node
	for _, k := range g.kids {
		if k.kind != group {
			continue
		}
		switch name, _ := k.destination(); name {
		case "fldinst":
			inst = em.rd.plain(k)
		case "fldrslt":
			result = k
		}
	}
	if result == nil {
		return
	}
	if src := includePicture(inst); src != "" { // a picture linked by its address
		em.special(model.Inline{Kind: model.Image, URL: src, Text: strings.TrimSpace(em.rd.plain(result))}, st)
		return
	}
	url := hyperlink(inst)
	if url == "" {
		inner := *st
		em.walk(result, &inner)
		return
	}
	em.flush()
	mark := len(em.runs)
	inner := *st
	em.walk(result, &inner)
	em.flush()
	look := em.base(st, false)
	look.ul = true // a link's underline is the link's
	kids := em.build(em.runs[mark:], look)
	em.runs = append(em.runs[:mark], run{special: &model.Inline{Kind: model.Link, URL: url, Children: kids}})
}

// includePicture is an INCLUDEPICTURE field's address ("" for another
// field).
func includePicture(inst string) string {
	args := fieldArgs(inst)
	if len(args) < 2 || !strings.EqualFold(args[0], "INCLUDEPICTURE") || strings.HasPrefix(args[1], `\`) {
		return ""
	}
	return args[1]
}

// hyperlink is a HYPERLINK field's target ("" for another field):
// HYPERLINK "url", or \l "anchor" for a place in the document.
func hyperlink(inst string) string {
	args := fieldArgs(inst)
	if len(args) < 2 || !strings.EqualFold(args[0], "HYPERLINK") {
		return ""
	}
	for i := 1; i < len(args); i++ {
		switch a := args[i]; {
		case a == `\l` && i+1 < len(args):
			return "#" + args[i+1]
		case a == `\o` || a == `\t` || a == `\m`:
			i++ // a switch with an argument
		case strings.HasPrefix(a, `\`):
		default:
			return a
		}
	}
	return ""
}

// fieldArgs splits a field instruction into its words, quoted ones
// whole.
func fieldArgs(s string) []string {
	var out []string
	s = strings.TrimSpace(s)
	for s != "" {
		if s[0] == '"' {
			end := strings.IndexByte(s[1:], '"')
			if end < 0 {
				out = append(out, s[1:])
				break
			}
			out = append(out, s[1:end+1])
			s = strings.TrimSpace(s[end+2:])
			continue
		}
		w, rest, _ := strings.Cut(s, " ")
		out = append(out, w)
		s = strings.TrimSpace(rest)
	}
	return out
}

// picture reads a PNG, JPEG, EMF or WMF picture into the assets (a WMF
// with the placeable header RTF leaves out, sized as shown).
func (em *emitter) picture(g *node) {
	ext := ""
	var hexData []byte
	var bin []byte
	wGoal, hGoal := 0, 0
	for _, k := range g.kids {
		switch k.kind {
		case word:
			switch k.name {
			case "pngblip":
				ext = ".png"
			case "jpegblip":
				ext = ".jpg"
			case "emfblip":
				ext = ".emf"
			case "wmetafile":
				ext = ".wmf"
			case "picwgoal":
				wGoal = k.param
			case "pichgoal":
				hGoal = k.param
			}
		case text:
			hexData = append(hexData, k.data...)
		case binary:
			bin = k.data
		}
	}
	if ext == "" {
		return
	}
	data := bin
	if data == nil {
		data = unhex(hexData)
	}
	if len(data) == 0 {
		return
	}
	if ext == ".wmf" {
		data = placeable(data, wGoal, hGoal)
	}
	em.rd.pictures++
	name := "assets/image" + strconv.Itoa(em.rd.pictures) + ext
	em.rd.files[name] = data
	em.special(model.Inline{Kind: model.Image, URL: name}, &state{})
}

// unhex is a picture's hex digits as bytes (nil if they are not).
func unhex(digits []byte) []byte {
	clean := make([]byte, 0, len(digits))
	for _, c := range digits {
		if isDigit(c) || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' {
			clean = append(clean, c)
		}
	}
	data := make([]byte, len(clean)/2)
	if _, err := hex.Decode(data, clean[:len(data)*2]); err != nil {
		return nil
	}
	return data
}

// placeable is a WMF's records with the placeable header before them
// that a .wmf file has: its bounds the size shown (twips, 1440 an inch).
func placeable(records []byte, w, h int) []byte {
	if w <= 0 || h <= 0 {
		w, h = 1440, 1440
	}
	hdr := make([]byte, 22)
	le.LittleEndian.PutUint32(hdr, 0x9AC6CDD7)
	le.LittleEndian.PutUint16(hdr[10:], uint16(min(w, 0x7fff)))
	le.LittleEndian.PutUint16(hdr[12:], uint16(min(h, 0x7fff)))
	le.LittleEndian.PutUint16(hdr[14:], 1440)
	var sum uint16
	for i := 0; i < 20; i += 2 {
		sum ^= le.LittleEndian.Uint16(hdr[i:])
	}
	le.LittleEndian.PutUint16(hdr[20:], sum)
	return append(hdr, records...)
}

// pn reads an old-style paragraph numbering ({\*\pn …} or {\pn …}).
func (em *emitter) pn(g *node, st *state) {
	st.p.pn, st.p.pnOrd, st.p.pnLevel, st.p.pnStart = true, true, 0, 1
	for _, k := range g.kids {
		if k.kind != word {
			continue
		}
		switch k.name {
		case "pnlvlblt":
			st.p.pnOrd = false
		case "pnlvlbody":
			st.p.pnOrd = true
		case "pnlvl":
			st.p.pnLevel = max(k.param-1, 0)
		case "pnstart":
			st.p.pnStart = k.param
		}
	}
}
