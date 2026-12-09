package ooxml

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
)

var bullets = []string{"•", "◦", "▪"}

// listLevels are the kind of list at each depth of a list block, and the
// first number at that depth.
type listLevel struct {
	ordered bool
	start   int
	paren   bool
}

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
			lv[d] = listLevel{b.Ordered, max(b.Start, 1), b.Marker == ")"}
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
		fmtVal, text := "bullet", bullets[d%len(bullets)]
		if lv.ordered {
			fmtVal, text = "decimal", "%"+strconv.Itoa(d+1)+"."
			if lv.paren {
				text = "%" + strconv.Itoa(d+1) + ")"
			}
		}
		fmt.Fprintf(&b, `<w:lvl w:ilvl="%d"><w:start w:val="%d"/><w:numFmt w:val="%s"/><w:lvlText w:val="%s"/>`+
			`<w:lvlJc w:val="left"/><w:pPr><w:ind w:left="%d" w:hanging="360"/></w:pPr></w:lvl>`,
			d, lv.start, fmtVal, office.Attr(text), 720*(d+1))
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
// number and its mark.
type numFormat struct {
	ordered bool
	start   int
	paren   bool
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
		abs[id] = levelFormats(a)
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
			if s := o.Child(W, "startOverride"); s != nil {
				f := lv[d]
				f.start = atoi(s.Get(W, "val"))
				lv[d] = f
			}
		}
		defs[id] = lv
	}
	return defs, maxID + 1
}

func levelFormats(a *office.Node) map[int]numFormat {
	lv := map[int]numFormat{}
	for _, l := range a.Children(W, "lvl") {
		f := numFormat{start: 1}
		if s := l.Child(W, "start"); s != nil {
			f.start = atoi(s.Get(W, "val"))
		}
		nf := l.Child(W, "numFmt").Get(W, "val")
		f.ordered = nf != "bullet" && nf != "none" && nf != ""
		f.paren = strings.HasSuffix(l.Child(W, "lvlText").Get(W, "val"), ")")
		lv[atoi(l.Get(W, "ilvl"))] = f
	}
	return lv
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
