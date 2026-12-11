package ooxml

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
)

var bullets = []string{"•", "◦", "▪"}

// listLevels are the kind of list at each depth of a list block: its
// look (as read, numFormat) and first number.
type listLevel = numFormat

func levelsOf(l *model.Block) [9]listLevel {
	var lv [9]listLevel
	seen := [9]bool{}
	var walk func(b *model.Block, d int)
	walk = func(b *model.Block, d int) {
		if d > 8 {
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

// wordFmts are the lists' numberings as Word's w:numFmt.
var wordFmts = map[string]string{model.Decimal: "decimal", model.LowerAlpha: "lowerLetter",
	model.UpperAlpha: "upperLetter", model.LowerRoman: "lowerRoman", model.UpperRoman: "upperRoman"}

// lvlXML is one level of a list's numbering definition.
func lvlXML(d int, lv listLevel) string {
	fmtVal, text, rpr := "bullet", bullets[d%len(bullets)], ""
	if lv.ordered {
		fmtVal = wordFmts[lv.number]
		if fmtVal == "" {
			fmtVal = "decimal"
		}
		n := "%" + strconv.Itoa(d+1)
		switch lv.marker {
		case ")":
			text = n + ")"
		case "()":
			text = "(" + n + ")"
		default:
			text = n + "."
		}
	} else if lv.bullet != "" {
		text = lv.bullet
		if lv.font != "" {
			f := office.Attr(lv.font)
			rpr = `<w:rPr><w:rFonts w:ascii="` + f + `" w:hAnsi="` + f + `" w:hint="default"/></w:rPr>`
		}
	}
	return fmt.Sprintf(`<w:lvl w:ilvl="%d"><w:start w:val="%d"/><w:numFmt w:val="%s"/><w:lvlText w:val="%s"/>`+
		`<w:lvlJc w:val="left"/><w:pPr><w:ind w:left="%d" w:hanging="360"/></w:pPr>%s</w:lvl>`,
		d, lv.start, fmtVal, office.Attr(text), 720*(d+1), rpr)
}

// numOf is the numId of a list's items: own, a sublist at some depth
// in the top-level list top. A list and its sublists share one
// definition, a level a depth, as Word's lists do; a sublist whose look
// or first number differs from its depth's there (a second sublist
// "5. 6." after an "e) f)" one) gets a definition of its own, its
// parents' levels and its own from its depth on, so each keeps its
// numbering.
func (w *writer) numOf(top, own *model.Block) int {
	if id, ok := w.listNum[own]; ok {
		return id
	}
	if own == nil || own == top {
		if prev := w.numbers().Continues[top]; prev != nil && top.Start == w.numbers().Expected[top] {
			if id, ok := w.listNum[prev]; ok { // a list of its name going on: Word goes on counting in its num
				w.listNum[top] = id
				return id
			}
		}
		id := w.num.addNamed(levelsOf(top), model.ListName(top))
		w.listNum[top] = id
		return id
	}
	parent, depth := parentList(top, own)
	id := w.numOf(top, parent)
	lv := w.num.levels[id]
	ownLv := levelsOf(own)
	if ownLv[0] != lv[depth] || followsSublist(parent, own) { // (a later sublist of an item counts from its own start)
		for d := depth; d < len(lv); d++ {
			lv[d] = ownLv[d-depth]
		}
		id = w.num.add(lv)
	}
	w.listNum[own] = id
	return id
}

// followsSublist reports whether sublist l comes after another list in
// its item of parent: a list of its own, which Word's numbering would
// otherwise continue.
func followsSublist(parent, l *model.Block) bool {
	for _, it := range parent.Children {
		before := false
		for _, c := range it.Children {
			if c == l {
				return before
			}
			before = before || c.Kind == model.List
		}
	}
	return false
}

// parentList is the list holding the item that holds sublist l, and
// l's depth (top's items are depth 0).
func parentList(top, l *model.Block) (*model.Block, int) {
	var walk func(b *model.Block, d int) (*model.Block, int)
	walk = func(b *model.Block, d int) (*model.Block, int) {
		for _, it := range b.Children {
			for _, c := range it.Children {
				if c.Kind != model.List {
					continue
				}
				if c == l {
					return b, d + 1
				}
				if p, pd := walk(c, d+1); p != nil {
					return p, pd
				}
			}
		}
		return nil, 0
	}
	p, d := walk(top, 0)
	if p == nil {
		return top, 0
	}
	return p, d
}

// numbering collects the lists' numbering definitions.
type numbering struct {
	abstracts, nums []string
	next            int // the next free id (abstractNumId and numId alike)
	levels          map[int][9]listLevel
}

// add defines a numbering of these levels; it returns the numId.
func (n *numbering) add(levels [9]listLevel) int { return n.addNamed(levels, "") }

// addNamed defines a numbering of these levels, named (w:name: a named
// list's name, docs/DESIGN.md §3.9) unless name is "".
func (n *numbering) addNamed(levels [9]listLevel, name string) int {
	id := n.next
	n.next++
	if n.levels == nil {
		n.levels = map[int][9]listLevel{}
	}
	n.levels[id] = levels
	var b strings.Builder
	fmt.Fprintf(&b, `<w:abstractNum w:abstractNumId="%d"><w:multiLevelType w:val="hybridMultilevel"/>`, id)
	if name != "" {
		b.WriteString(`<w:name w:val="` + office.Attr(name) + `"/>`)
	}
	for d, lv := range levels {
		b.WriteString(lvlXML(d, lv))
	}
	b.WriteString("</w:abstractNum>")
	n.abstracts = append(n.abstracts, b.String())
	n.nums = append(n.nums, fmt.Sprintf(`<w:num w:numId="%d"><w:abstractNumId w:val="%d"/></w:num>`, id, id))
	return id
}

func (n *numbering) xml() []byte {
	return []byte(xmlHeader + `<w:numbering xmlns:w="` + W + `">` + strings.Join(n.abstracts, "") +
		strings.Join(n.nums, "") + "</w:numbering>")
}

// patch adds the new definitions to an existing numbering part.
func (n *numbering) patch(orig []byte) []byte {
	if len(n.nums) == 0 {
		return orig
	}
	s := insertString(string(orig), "</w:numbering>", "<!---->")
	i := strings.Index(s, "<w:num ")
	end := strings.LastIndex(s, "</w:numbering>")
	if end < 0 {
		return n.xml()
	}
	s = strings.Replace(s, "<!---->", "", 1)
	end = strings.LastIndex(s, "</w:numbering>")
	if i < 0 {
		i = end
	}
	return []byte(s[:i] + strings.Join(n.abstracts, "") + s[i:end] + strings.Join(n.nums, "") + s[end:])
}

// numFormat is what a list level looks like: ordered or not, its first
// number, its numbering and marker, its bullet.
type numFormat struct {
	ordered bool
	start   int
	number  string // model.Block.Number
	marker  string // ".", ")" or "()"
	bullet  string // a bullet other than the usual ones ("" for those)
	font    string // the font the bullet needs (a symbol font's glyph not mapped)
	// name is the abstract numbering's w:name: a named list's name
	name string
	// text is the level's w:lvlText (%1.%2.)
	text string
	// counter is whose count the level's items take up: the abstract
	// numbering's (lists of it continue each other) unless the num
	// restarts the level
	counter string
}

// numDefs are a numbering part read: (numId, level) → format.
type numDefs map[string]map[int]numFormat

func readNumbering(data []byte) (numDefs, int) {
	defs := numDefs{}
	maxID := 0
	t, err := office.Parse(data)
	if err != nil || t.Root() == nil {
		return defs, 1
	}
	abs := map[string]map[int]numFormat{}
	for _, a := range t.Root().Children(W, "abstractNum") {
		id := a.Get(W, "abstractNumId")
		maxID = max(maxID, atoi(id))
		abs[id] = levelFormats(a, "a"+id)
	}
	for _, n := range t.Root().Children(W, "num") {
		id := n.Get(W, "numId")
		maxID = max(maxID, atoi(id))
		lv := map[int]numFormat{}
		for k, v := range abs[n.Child(W, "abstractNumId").Get(W, "val")] {
			lv[k] = v
		}
		for _, o := range n.Children(W, "lvlOverride") {
			d := atoi(o.Get(W, "ilvl"))
			if l := o.Child(W, "lvl"); l != nil { // the whole level redefined
				f := levelFormat(l)
				f.counter = "n" + id
				lv[d] = f
			}
			if s := o.Child(W, "startOverride"); s != nil {
				f := lv[d]
				f.start = atoi(s.Get(W, "val"))
				f.counter = "n" + id
				lv[d] = f
			}
		}
		defs[id] = lv
	}
	return defs, maxID + 1
}

func levelFormats(a *office.Node, counter string) map[int]numFormat {
	lv := map[int]numFormat{}
	name := a.Child(W, "name").Get(W, "val")
	for _, l := range a.Children(W, "lvl") {
		f := levelFormat(l)
		f.counter, f.name = counter, name
		lv[atoi(l.Get(W, "ilvl"))] = f
	}
	return lv
}

// numFmts are Word's number formats InQuire's lists have; others
// (ordinals, words, other scripts' digits) are read as decimal.
var numFmts = map[string]string{"lowerLetter": model.LowerAlpha, "upperLetter": model.UpperAlpha,
	"lowerRoman": model.LowerRoman, "upperRoman": model.UpperRoman}

// plainBullets are the bullets lists get anyway (Word's own three among
// them: Symbol's •, Courier New's o, Wingdings' ▪).
var plainBullets = map[string]bool{"•": true, "◦": true, "▪": true, "o": true, "\uf0a7": true, "": true}

// levelFormat reads one w:lvl.
func levelFormat(l *office.Node) numFormat {
	f := numFormat{start: 1, marker: "."}
	if s := l.Child(W, "start"); s != nil {
		f.start = atoi(s.Get(W, "val"))
	}
	nf := l.Child(W, "numFmt").Get(W, "val")
	text := l.Child(W, "lvlText").Get(W, "val")
	f.text = text
	f.ordered = nf != "bullet" && nf != "none" && nf != ""
	if !f.ordered {
		if nf != "bullet" || strings.Contains(text, "%") || utf8.RuneCountInString(text) > 2 {
			return f // no mark, or a text InQuire's bullets do not hold
		}
		font := l.Path(W, "rPr", "rFonts")
		name := font.Get(W, "ascii")
		if name == "" {
			name = font.Get(W, "hAnsi")
		}
		if b, plain := office.BulletChar(name, text); !plainBullets[b] {
			f.bullet = b
			if !plain {
				f.font = name
			}
		}
		return f
	}
	f.number = numFmts[nf]
	switch {
	case strings.HasPrefix(text, "(") && strings.HasSuffix(text, ")"):
		f.marker = "()"
	case strings.HasSuffix(text, ")"):
		f.marker = ")"
	}
	return f
}
func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// counterPrefix marks a numbering that is a named counter's (w:name
// "counter:chapters"), not a list's.
const counterPrefix = "counter:"

// headingNum is the numId and level a heading numbered by a counter
// takes: the counter's numbering, its levels the counter's formats
// (Word's outline numbering; docs/DESIGN.md §3.9).
func (w *writer) headingNum(b *model.Block) (id, lvl int, ok bool) {
	name, isCounter := w.numbers().Counter[b]
	if !isCounter || b.Kind != model.Heading {
		return 0, 0, false
	}
	if w.counterNum == nil {
		w.counterNum = map[string]int{}
	}
	id, ok = w.counterNum[name]
	if !ok {
		c := w.counterDef(name)
		var lv [9]listLevel
		texts := make([]string, 9)
		for d := range lv {
			lv[d] = listLevel{ordered: true, start: 1, number: c.LevelStyle(d + 1)}
			texts[d] = c.LevelFormat(d + 1)
		}
		lv[0].start = c.StartAt()
		id = w.num.addCounter(lv, texts, counterPrefix+name)
		w.counterNum[name] = id
	}
	return id, min(w.numbers().Level[b], 9) - 1, true
}

// counterDef is a counter's definition: styles.toml's, else the default.
func (w *writer) counterDef(name string) model.Counter {
	if c, ok := w.sheet.Numbering[name]; ok {
		return c
	}
	return model.DefaultCounter(name)
}

// captioned is a paragraph's text with its counter's label before it,
// the number a SEQ field (Word's captions: Figure {SEQ Figure}); a
// heading's number is its numbering's, not text.
func (w *writer) captioned(b *model.Block) []model.Inline {
	name, ok := w.numbers().Counter[b]
	if !ok || b.Kind != model.Para {
		return b.Inlines
	}
	f := w.counterDef(name).LevelFormat(1)
	pre, post, one := strings.Cut(f, "%1")
	if !one || strings.Contains(post, "%") {
		return append([]model.Inline{model.T(w.numbers().Labels[b] + " ")}, b.Inlines...)
	}
	out := []model.Inline{}
	if pre != "" {
		out = append(out, model.T(pre))
	}
	out = append(out, model.Inline{Kind: model.Field, Text: seqField + name}, model.T(post+" "))
	return append(out, b.Inlines...)
}

// seqField is a counter's number as a field inline: Word's SEQ.
const seqField = model.SeqField

// addCounter defines a counter's numbering: its levels with their own
// texts (%1.%2 …), a space after the number.
func (n *numbering) addCounter(levels [9]listLevel, texts []string, name string) int {
	id := n.next
	n.next++
	if n.levels == nil {
		n.levels = map[int][9]listLevel{}
	}
	n.levels[id] = levels
	var b strings.Builder
	fmt.Fprintf(&b, `<w:abstractNum w:abstractNumId="%d"><w:multiLevelType w:val="multilevel"/><w:name w:val="%s"/>`, id, office.Attr(name))
	for d, lv := range levels {
		fmtVal := wordFmts[lv.number]
		if fmtVal == "" {
			fmtVal = "decimal"
		}
		fmt.Fprintf(&b, `<w:lvl w:ilvl="%d"><w:start w:val="%d"/><w:numFmt w:val="%s"/><w:lvlText w:val="%s"/>`+
			`<w:lvlJc w:val="left"/><w:suff w:val="space"/></w:lvl>`,
			d, lv.start, fmtVal, office.Attr(texts[d]))
	}
	b.WriteString("</w:abstractNum>")
	n.abstracts = append(n.abstracts, b.String())
	n.nums = append(n.nums, fmt.Sprintf(`<w:num w:numId="%d"><w:abstractNumId w:val="%d"/></w:num>`, id, id))
	return id
}

// counterOf is the counter a numbering of headings is: its name (the
// w:name InQuire wrote, else "outline") and its levels as formats.
func counterOf(levels map[int]numFormat) (string, model.Counter) {
	name := "outline"
	if n, ok := strings.CutPrefix(levels[0].name, counterPrefix); ok && n != "" {
		name = n
	}
	var c model.Counter
	last := 0
	for d := range 9 {
		if _, ok := levels[d]; ok {
			last = d
		}
	}
	for d := 0; d <= last; d++ {
		f := levels[d]
		st := f.number
		if st == model.Decimal {
			st = "1"
		}
		c.Format, c.Style = append(c.Format, f.text), append(c.Style, st)
	}
	if s := levels[0].start; s > 1 {
		c.Start = s
	}
	return name, c
}
