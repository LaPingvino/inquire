package odp

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/slides"
)

// list labels
const (
	lblNone   = ""
	lblBullet = "bullet"
	lblNumber = "number"
)

// listLabel is what a list style gives a level (depth 0 the outermost):
// a bullet (also when the style is unknown), a number with its start,
// or none (a number style without a format, as InQuire writes plain
// paragraphs in an outline).
func (d *deck) listLabel(styleName string, depth int) (string, int) {
	lk := d.listLook(styleName, depth)
	return lk.label, lk.start
}

// look is a list level's label and how it looks: a number's start,
// numbering and marker (model.Block's), a bullet's character if not a
// usual one.
type look struct {
	label          string
	start          int
	number, marker string
	char, font     string
}

// listLook is what a list style says of a level.
func (d *deck) listLook(styleName string, depth int) look {
	ls := d.lists[styleName]
	bullet := look{label: lblBullet, start: 1}
	if ls == nil {
		return bullet
	}
	for _, l := range ls.Elements() {
		if l.Get(nsText, "level") != strconv.Itoa(depth+1) {
			continue
		}
		if l.Is(nsText, "list-level-style-number") {
			f := l.Get(nsStyle, "num-format")
			if f == "" {
				return look{label: lblNone, start: 1}
			}
			start, _ := strconv.Atoi(l.Get(nsText, "start-value"))
			lk := look{label: lblNumber, start: max(start, 1), marker: "."}
			switch f {
			case "a", "A", "i", "I":
				lk.number = f
			}
			switch suffix := l.Get(nsStyle, "num-suffix"); {
			case l.Get(nsStyle, "num-prefix") == "(" && suffix == ")":
				lk.marker = "()"
			case suffix == ")":
				lk.marker = ")"
			}
			return lk
		}
		if c := l.Get(nsText, "bullet-char"); c != "" {
			font := l.Child(nsStyle, "text-properties").Get(nsFO, "font-family")
			if ch, plain := office.BulletChar(strings.Trim(font, "'\""), c); !plainChars[ch] {
				bullet.char = ch
				if !plain {
					bullet.font = strings.Trim(font, "'\"")
				}
			}
		}
		return bullet
	}
	return bullet
}

// list is an empty list of the look.
func (lk look) list() *model.Block {
	l := &model.Block{Kind: model.List, Marker: "-"}
	if lk.label == lblNumber {
		l.Ordered, l.Marker, l.Start, l.Number = true, lk.marker, lk.start, lk.number
	} else if lk.char != "" {
		l.Attr.Set("bullet", lk.char)
		if lk.font != "" {
			l.Attr.Set("bullet-font", lk.font)
		}
	}
	return l
}

// plainChars are the bullets a list gets anyway.
var plainChars = map[string]bool{"•": true, "–": true, "◦": true, "▪": true, "-": true, "o": true, "\uf0a7": true, "●": true, "": true}

// element is the block a text box's paragraph or list is: a paragraph,
// or a list; a list whose outer level has no labels is a paragraph of
// its lines.
func (d *deck) element(e *office.Node) *model.Block {
	if !e.Is(nsText, "list") {
		return &model.Block{Kind: model.Para, Inlines: d.inlines(e, false)}
	}
	if lbl, _ := d.listLabel(e.Get(nsText, "style-name"), 0); lbl == lblNone {
		return &model.Block{Kind: model.Para, Inlines: d.flatInlines(e)}
	}
	if l := d.list(e, "", 0); l != nil {
		return l
	}
	return &model.Block{Kind: model.Para, Inlines: d.flatInlines(e)}
}

// flatInlines are the paragraphs under e as one run of lines.
func (d *deck) flatInlines(e *office.Node) []model.Inline {
	if e.Is(nsText, "p") || e.Is(nsText, "h") {
		return d.inlines(e, false)
	}
	var out []model.Inline
	var walk func(n *office.Node)
	walk = func(n *office.Node) {
		for _, k := range n.Elements() {
			switch {
			case k.Is(nsText, "p") || k.Is(nsText, "h"):
				if !hasText(k) {
					continue
				}
				if len(out) > 0 {
					out = append(out, model.Inline{Kind: model.HardBreak})
				}
				out = append(out, d.inlines(k, false)...)
			default:
				walk(k)
			}
		}
	}
	walk(e)
	return out
}

// list reads a text:list: its items' paragraphs and nested lists; an
// item holding only a deeper list (LibreOffice's way to go a level down)
// continues the item before it.
func (d *deck) list(e *office.Node, styleName string, depth int) *model.Block {
	if s := e.Get(nsText, "style-name"); s != "" {
		styleName = s
	}
	l := d.listLook(styleName, depth).list()
	for _, li := range e.Elements() {
		if !li.Is(nsText, "list-item") && !li.Is(nsText, "list-header") {
			continue
		}
		if v, err := strconv.Atoi(li.Get(nsText, "start-value")); err == nil && l.Ordered && len(l.Children) == 0 {
			l.Start = max(v, 1)
		}
		it := &model.Block{Kind: model.Item}
		for _, c := range li.Elements() {
			switch {
			case (c.Is(nsText, "p") || c.Is(nsText, "h")) && hasText(c):
				it.Children = append(it.Children, &model.Block{Kind: model.Para, Inlines: d.inlines(c, false)})
			case c.Is(nsText, "list"):
				if sub := d.list(c, styleName, depth+1); sub != nil {
					it.Children = append(it.Children, sub)
				}
			}
		}
		switch {
		case len(it.Children) == 0:
		case it.Children[0].Kind == model.List && len(l.Children) > 0:
			prev := l.Children[len(l.Children)-1]
			prev.Children = append(prev.Children, it.Children...)
		default:
			l.Children = append(l.Children, it)
		}
	}
	if len(l.Children) == 0 {
		return nil
	}
	return l
}

var spaceRE = regexp.MustCompile(`[ \t\r\n]+`)

// runReader collects a paragraph's runs.
type runReader struct {
	d        *deck
	runs     []office.Run
	noStrong bool // a header cell's: its bold is the header's look
}

// inlines reads a paragraph's spans, links, spaces, breaks and fields;
// its paragraph style's text properties apply to all of it.
func (d *deck) inlines(p *office.Node, noStrong bool) []model.Inline {
	rr := &runReader{d: d, noStrong: noStrong}
	rr.walk(p, d.marks("paragraph", p.Get(nsText, "style-name")))
	return office.Tidy(office.Inlines(rr.runs))
}

// marks are the marks an automatic style's text properties give.
func (d *deck) marks(family, name string) []office.Mark {
	if name == "" {
		return nil
	}
	if a := d.autos[family+"/"+name]; a != nil {
		tp := a.Child(nsStyle, "text-properties")
		ms := office.ODFPropMarks(tp)
		if strings.HasPrefix(tp.Get(nsStyle, "text-position"), fmt.Sprintf("%d%% ", slides.NoteRaise)) { // a note reference's label
			for i := range ms {
				if ms[i].Kind == model.Sup {
					ms[i].Key, ms[i].Attr = slides.NoteClass, model.Attr{Classes: []string{slides.NoteClass}}
				}
			}
		}
		return ms
	}
	return nil
}

func (rr *runReader) walk(n *office.Node, marks []office.Mark) {
	for _, k := range n.Kids {
		if k.IsText() {
			rr.text(spaceRE.ReplaceAllString(k.Text, " "), marks)
			continue
		}
		switch {
		case k.Is(nsText, "span"):
			rr.walk(k, append(append([]office.Mark{}, marks...), rr.d.marks("text", k.Get(nsText, "style-name"))...))
		case k.Is(nsText, "a"):
			m := office.Mark{Kind: model.Link, URL: k.Get(nsXLink, "href"), Key: "a" + strconv.Itoa(k.Start)}
			rr.walk(k, append(append([]office.Mark{}, marks...), m))
		case k.Is(nsText, "s"):
			c, _ := strconv.Atoi(k.Get(nsText, "c"))
			rr.text(strings.Repeat(" ", max(c, 1)), marks)
		case k.Is(nsText, "tab"):
			rr.text("\t", marks)
		case k.Is(nsText, "line-break"):
			rr.leaf(model.Inline{Kind: model.HardBreak}, marks)
		case k.Is(nsText, "page-number"):
			rr.leaf(model.Inline{Kind: model.Field, Text: "page"}, marks)
		case k.Name.Space == nsOffice || k.Name.Space == nsDraw || k.Is(nsText, "soft-page-break") || k.Is(nsText, "bookmark") ||
			k.Is(nsText, "bookmark-start") || k.Is(nsText, "bookmark-end") || k.Is(nsText, "note"):
		default: // fields and the like: their text
			rr.walk(k, marks)
		}
	}
}

func (rr *runReader) text(s string, marks []office.Mark) {
	if s == "" {
		return
	}
	rr.leaf(model.Inline{Kind: model.Text, Text: s}, marks)
}

// leaf adds a run; a monospaced mark makes its text code.
func (rr *runReader) leaf(in model.Inline, marks []office.Mark) {
	var ms []office.Mark
	for _, m := range marks {
		switch {
		case m.Kind == model.CodeSpan:
			if in.Kind == model.Text {
				in.Kind = model.CodeSpan
			}
		case m.Kind == model.Strong && rr.noStrong:
		default:
			ms = append(ms, m)
		}
	}
	rr.runs = append(rr.runs, office.Run{Marks: ms, Leaf: in})
}

// table reads a table: header rows first (marked a header), covered
// cells empty, repeated cells repeated; alignment from the first body
// row's paragraph styles.
func (d *deck) table(t *office.Node) *model.Block {
	bl := &model.Block{Kind: model.Table}
	var rows []*office.Node
	header := 0
	for _, k := range t.Elements() {
		switch {
		case k.Is(nsTable, "table-header-rows"):
			hr := k.Children(nsTable, "table-row")
			rows = append(rows, hr...)
			header += len(hr)
		case k.Is(nsTable, "table-rows"):
			rows = append(rows, k.Children(nsTable, "table-row")...)
		case k.Is(nsTable, "table-row"):
			rows = append(rows, k)
		}
	}
	bl.Header = header > 0
	var align []string
	for r, tr := range rows {
		var row [][]model.Inline
		for _, tc := range tr.Elements() {
			if !tc.Is(nsTable, "table-cell") && !tc.Is(nsTable, "covered-table-cell") {
				continue
			}
			cell := d.cell(tc, r < header)
			rep, _ := strconv.Atoi(tc.Get(nsTable, "number-columns-repeated"))
			for i := 0; i < min(max(rep, 1), 64); i++ {
				row = append(row, cell)
				if r == header {
					align = append(align, d.cellAlign(tc))
				}
			}
		}
		bl.Rows = append(bl.Rows, row)
	}
	cols := 0
	for _, r := range bl.Rows {
		cols = max(cols, len(r))
	}
	for i := range bl.Rows {
		for len(bl.Rows[i]) < cols {
			bl.Rows[i] = append(bl.Rows[i], nil)
		}
	}
	bl.Align = make([]string, cols)
	copy(bl.Align, align)
	return bl
}

func (d *deck) cell(tc *office.Node, header bool) []model.Inline {
	var cell []model.Inline
	if tc.Is(nsTable, "covered-table-cell") {
		return nil
	}
	for _, p := range tc.Elements() {
		if !p.Is(nsText, "p") && !p.Is(nsText, "h") {
			continue
		}
		ins := d.inlines(p, header)
		if len(cell) > 0 && len(ins) > 0 {
			cell = append(cell, model.T(" "))
		}
		cell = append(cell, ins...)
	}
	return cell
}

func (d *deck) cellAlign(tc *office.Node) string {
	p := tc.Child(nsText, "p")
	a := d.autos["paragraph/"+p.Get(nsText, "style-name")]
	algn := a.Child(nsStyle, "paragraph-properties").Get(nsFO, "text-align")
	return map[string]string{"start": "left", "left": "left", "center": "center", "end": "right", "right": "right"}[algn]
}
