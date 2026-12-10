package pptx

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/slides"
)

// pinfo is a paragraph's list look: its level and bullet.
type pinfo struct {
	lvl    int
	bullet string // "", "bullet", "number"
	start  int
	num    string // a number's a:buAutoNum type, "" for arabicPeriod
	char   string // a bullet's character if not a usual one
	font   string // the symbol font it needs (a glyph not mapped)
}

// autoNums are a:buAutoNum's types as a list's numbering and marker
// (model.Block's Number and Marker); others read as "1.".
var autoNums = map[string][2]string{}

func init() {
	for n, name := range map[string]string{"": "arabic", "a": "alphaLc", "A": "alphaUc", "i": "romanLc", "I": "romanUc"} {
		for m, suffix := range map[string]string{".": "Period", ")": "ParenR", "()": "ParenBoth"} {
			autoNums[name+suffix] = [2]string{n, m}
		}
	}
}

// autoNum is a list's numbering and marker as a:buAutoNum's type.
func autoNum(number, marker string) string {
	for t, nm := range autoNums {
		if nm == [2]string{number, marker} {
			return t
		}
	}
	return "arabicPeriod"
}

// plainChars are the bullets a list gets anyway.
var plainChars = map[string]bool{"•": true, "–": true, "◦": true, "▪": true, "-": true, "o": true, "\uf0a7": true, "": true}

// paraInfo reads a paragraph's level and bullet; bullets says whether
// its rshape's paragraphs have bullets unless they say otherwise.
func paraInfo(p *office.Node, bullets bool) pinfo {
	pPr := p.Child(nsA, "pPr")
	in := pinfo{}
	in.lvl, _ = strconv.Atoi(pPr.Get("", "lvl"))
	switch {
	case pPr.Child(nsA, "buNone") != nil:
	case pPr.Child(nsA, "buAutoNum") != nil:
		in.bullet = "number"
		in.start, _ = strconv.Atoi(pPr.Child(nsA, "buAutoNum").Get("", "startAt"))
		if t := pPr.Child(nsA, "buAutoNum").Get("", "type"); t != "arabicPeriod" {
			if _, ok := autoNums[t]; ok {
				in.num = t
			}
		}
	case pPr.Child(nsA, "buChar") != nil || pPr.Child(nsA, "buBlip") != nil || bullets:
		in.bullet = "bullet"
		font := pPr.Child(nsA, "buFont").Get("", "typeface")
		if c, plain := office.BulletChar(font, pPr.Child(nsA, "buChar").Get("", "char")); !plainChars[c] {
			in.char = c
			if !plain {
				in.font = font
			}
		}
	}
	return in
}

// blocks makes paragraphs and lists of a text rshape's paragraphs: a run
// of bulleted paragraphs is a list (nested by level, numbered ones
// ordered), a paragraph without a bullet under a list item continues
// it. slots are the paragraphs each block was made of.
func (d *source) blocks(pt *part, paras []*office.Node, bullets bool) ([]*model.Block, [][]int) {
	var out []*model.Block
	var slots [][]int
	var stack []*model.Block // the open lists, outermost first
	for i, p := range paras {
		in := paraInfo(p, bullets)
		ins := d.inlines(pt, p)
		para := &model.Block{Kind: model.Para, Inlines: ins}
		switch {
		case in.bullet == "" && (len(stack) == 0 || in.lvl == 0):
			stack = nil
			out = append(out, para)
			slots = append(slots, []int{i})
			continue
		case in.bullet == "": // continues an item
			depth := max(min(in.lvl, len(stack)), 1)
			stack = stack[:depth]
			list := stack[depth-1]
			it := list.Children[len(list.Children)-1]
			it.Children = append(it.Children, para)
			slots[len(slots)-1] = append(slots[len(slots)-1], i)
			continue
		}
		ordered := in.bullet == "number"
		depth := min(in.lvl, len(stack))
		var list *model.Block
		number, marker := "", "."
		if nm, ok := autoNums[in.num]; ok {
			number, marker = nm[0], nm[1]
		}
		if len(stack) > depth && stack[depth].Ordered == ordered &&
			(!ordered || stack[depth].Number == number && stack[depth].Marker == marker) &&
			(ordered || stack[depth].Attr.Get("bullet") == in.char) {
			list = stack[depth]
		} else {
			list = &model.Block{Kind: model.List, Ordered: ordered, Marker: "-"}
			if ordered {
				list.Marker, list.Start, list.Number = marker, max(in.start, 1), number
			} else if in.char != "" {
				list.Attr.Set("bullet", in.char)
				if in.font != "" {
					list.Attr.Set("bullet-font", in.font)
				}
			}
			if depth == 0 {
				out = append(out, list)
				slots = append(slots, nil)
			} else {
				parent := stack[depth-1]
				it := parent.Children[len(parent.Children)-1]
				it.Children = append(it.Children, list)
			}
		}
		stack = append(stack[:depth], list)
		list.Children = append(list.Children, &model.Block{Kind: model.Item, Children: []*model.Block{para}})
		slots[len(slots)-1] = append(slots[len(slots)-1], i)
	}
	return out, slots
}

// inlines reads a paragraph's runs, breaks and fields.
func (d *source) inlines(pt *part, p *office.Node) []model.Inline {
	var runs []office.Run
	for _, k := range p.Elements() {
		switch k.Name.Local {
		case "r":
			marks, code := d.runMarks(pt, k.Child(nsA, "rPr"))
			leaf := model.T(k.Child(nsA, "t").InnerText())
			if code {
				leaf.Kind = model.CodeSpan
			}
			runs = append(runs, office.Run{Marks: marks, Leaf: leaf})
		case "br":
			runs = append(runs, office.Run{Leaf: model.Inline{Kind: model.HardBreak}})
		case "m": // a14:m: Office Math
			if tex := office.OMML(k); tex != "" {
				runs = append(runs, office.Run{Leaf: model.Inline{Kind: model.RawInline, URL: "latex", Text: "$" + tex + "$"}})
			}
		case "fld":
			marks, _ := d.runMarks(pt, k.Child(nsA, "rPr"))
			leaf := model.T(k.Child(nsA, "t").InnerText())
			if k.Get("", "type") == "slidenum" {
				leaf = model.Inline{Kind: model.Field, Text: "page"}
			}
			runs = append(runs, office.Run{Marks: marks, Leaf: leaf})
		}
	}
	return office.Tidy(office.Inlines(runs))
}

var monoFonts = []string{"courier", "consolas", "mono", "menlo", "monaco", "lucida console"}

// runMarks are a run's looks; code when its font is monospaced.
func (d *source) runMarks(pt *part, rPr *office.Node) ([]office.Mark, bool) {
	var ms []office.Mark
	if rPr == nil {
		return nil, false
	}
	on := func(a string) bool { v := rPr.Get("", a); return v == "1" || v == "true" }
	if on("b") {
		ms = append(ms, office.Mark{Kind: model.Strong})
	}
	if on("i") {
		ms = append(ms, office.Mark{Kind: model.Emph})
	}
	if s := rPr.Get("", "strike"); s != "" && s != "noStrike" {
		ms = append(ms, office.Mark{Kind: model.Strike})
	}
	if v, err := strconv.Atoi(rPr.Get("", "baseline")); err == nil && v != 0 {
		switch {
		case v == slides.NoteRaise*1000: // a note reference's label
			ms = append(ms, office.Mark{Kind: model.Sup, Key: slides.NoteClass, Attr: model.Attr{Classes: []string{slides.NoteClass}}})
		case v > 0:
			ms = append(ms, office.Mark{Kind: model.Sup})
		default:
			ms = append(ms, office.Mark{Kind: model.Sub})
		}
	}
	if h := rPr.Child(nsA, "hlinkClick"); h != nil {
		if r, ok := pt.rels[h.Get(nsR, "id")]; ok && r.Target != "" {
			ms = append(ms, office.Mark{Kind: model.Link, Key: r.Target, URL: r.Target})
		}
	}
	code := false
	if f := strings.ToLower(rPr.Child(nsA, "latin").Get("", "typeface")); f != "" {
		for _, m := range monoFonts {
			code = code || strings.Contains(f, m)
		}
	}
	return ms, code
}

// unit is a paragraph of a text rshape as the index keys it.
func unitKey(p slides.Para) string {
	return office.Key(strconv.Itoa(p.Level), p.Bullet, djot.WriteInlines(p.Inlines))
}

// unitsOf are a block's paragraphs, one an a:p.
func unitsOf(bl *model.Block) []slides.Para { return slides.Paras([]*model.Block{bl}) }

// index records, a slide each, its anchor, part and content hash, and,
// a top-level block each, the rshape it came from with the hashes of its
// paragraphs.
func (d *source) index(b *bundle.Bundle) (*office.Index, error) {
	idx := &office.Index{Format: "pptx", Elements: len(d.slides)}
	ss := slides.Split(b)
	if len(ss) != len(d.slides) {
		return nil, fmt.Errorf("pptx: %d slides read back from %d", len(ss), len(d.slides))
	}
	byID := map[string]*model.Block{}
	for _, bl := range b.Doc.Blocks {
		byID[bl.ID()] = bl
	}
	for i, s := range d.slides {
		idx.Slides = append(idx.Slides, office.SlideEntry{ID: s.id, Part: s.p.name, Hash: slideHash(ss[i])})
		for _, sh := range s.shapes {
			for k, bl0 := range sh.blocks {
				bl := byID[bl0.Attr.ID]
				if bl == nil {
					return nil, fmt.Errorf("pptx: block #%s not read back", bl0.Attr.ID)
				}
				e := office.Entry{ID: bl.ID(), Kind: bl.Kind.String(), Body: s.id + "/" + sh.key}
				switch sh.kind {
				case shText:
					us := unitsOf(bl)
					if len(us) != len(sh.slots[k]) {
						return nil, fmt.Errorf("pptx: block #%s: %d paragraphs for %d", bl.ID(), len(us), len(sh.slots[k]))
					}
					e.Slots = sh.slots[k]
					for _, u := range us {
						e.Hashes = append(e.Hashes, unitKey(u))
					}
				default:
					e.Hashes = []string{office.Key(djot.WriteBlock(bl))}
				}
				idx.Blocks = append(idx.Blocks, e)
			}
		}
	}
	return idx, nil
}

// slideHash is a slide's content: its title, body, notes and footnotes
// as text.
func slideHash(s slides.Slide) string {
	parts := []string{s.Master, djot.WriteInlines(s.Title)}
	for _, bl := range s.Body {
		parts = append(parts, djot.WriteBlock(bl))
	}
	parts = append(parts, "notes")
	for _, bl := range s.Notes {
		parts = append(parts, djot.WriteBlock(bl))
	}
	if len(s.Footnotes) > 0 { // the footnotes box
		parts = append(parts, "footnotes")
		for _, bl := range s.Footnotes {
			parts = append(parts, djot.WriteBlock(bl))
		}
	}
	return office.Key(parts...)
}
