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

// numbering collects the lists' numbering definitions.
type numbering struct {
	abstracts, nums []string
	next            int // the next free id (abstractNumId and numId alike)
}

// add defines a list's numbering; it returns the numId.
func (n *numbering) add(l *model.Block) int {
	id := n.next
	n.next++
	var b strings.Builder
	fmt.Fprintf(&b, `<w:abstractNum w:abstractNumId="%d"><w:multiLevelType w:val="hybridMultilevel"/>`, id)
	for d, lv := range levelsOf(l) {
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
	for _, l := range a.Children(W, "lvl") {
		f := levelFormat(l)
		f.counter = counter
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
