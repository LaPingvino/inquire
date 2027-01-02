package sexpr

import (
	"fmt"
	"strconv"

	"github.com/LaPingvino/inquire/model"
)

// The forms of the content model:
//
//	(para (@ :id "x" :class "lead" "key" "value") "text " (emph "word"))
//	(heading :level 2 "Title")
//	(list :ordered true :start 3 :marker "." :number "i" :loose true (item (para "…")))
//	(code :lang "go" :text "fmt.Println()\n")
//	(table :header true :align ("" "right") (row (cell "a") (cell "b")))
//	(footnote :label "1" (para "…"))
//
// A block's fields come first, then its attributes (@ …), its inlines,
// its child blocks and a table's rows, in that order. An inline is a
// string when it is plain text, else (kind :text :url :title :subst
// (@ …) child…). Every field is written for every kind when it is set
// and left out when it is zero, so there is one form for each tree.

var blockKinds = map[string]model.Kind{}

var inlineNames = [...]string{"text", "emph", "strong", "code-span", "link", "image", "span", "note-ref", "field",
	"insert", "delete", "mark", "comment", "hard-break", "soft-break", "sub", "sup", "raw-inline", "strike"}

var inlineKinds = map[string]model.InlineKind{}

func init() {
	for k := model.Para; k <= model.LastKind; k++ {
		blockKinds[k.String()] = k
	}
	for i, n := range inlineNames {
		inlineKinds[n] = model.InlineKind(i)
	}
}

// spansUsed reports whether any span in a row is a real span.
func spansUsed(spans []model.CellSpan) bool {
	for _, s := range spans {
		if s.Cols > 1 || s.Rows > 1 {
			return true
		}
	}
	return false
}

// InlineName is an inline kind's name in the s-expression form.
func InlineName(k model.InlineKind) string {
	if int(k) < len(inlineNames) {
		return inlineNames[k]
	}
	return "?"
}

// Attr writes attributes as (@ :id "x" :class "a" "key" "value" …); the
// zero node (Kind List, no items) when they are empty.
func Attr(a model.Attr) (Node, bool) {
	if a.Empty() {
		return Node{}, false
	}
	n := L(Sym("@"))
	if a.ID != "" {
		n.Items = append(n.Items, Kw("id"), Str(a.ID))
	}
	for _, c := range a.Classes {
		n.Items = append(n.Items, Kw("class"), Str(c))
	}
	for _, kv := range a.KV {
		n.Items = append(n.Items, Str(kv.Key), Str(kv.Value))
	}
	return n, true
}

// Blocks writes blocks as their forms.
func Blocks(bs []*model.Block) []Node {
	out := make([]Node, 0, len(bs))
	for _, b := range bs {
		out = append(out, Block(b))
	}
	return out
}

// Block writes one block.
func Block(b *model.Block) Node {
	n := L(Sym(b.Kind.String()))
	if b.Level != 0 {
		n.Items = append(n.Items, Kw("level"), IntNode(int64(b.Level)))
	}
	if b.Ordered {
		n.Items = append(n.Items, Kw("ordered"), Bool(true))
	}
	if b.Start != 0 {
		n.Items = append(n.Items, Kw("start"), IntNode(int64(b.Start)))
	}
	str := func(key, v string) {
		if v != "" {
			n.Items = append(n.Items, Kw(key), Str(v))
		}
	}
	str("marker", b.Marker)
	str("number", b.Number)
	if b.Loose {
		n.Items = append(n.Items, Kw("loose"), Bool(true))
	}
	str("lang", b.Lang)
	str("text", b.Text)
	if len(b.Align) > 0 {
		al := L()
		for _, a := range b.Align {
			al.Items = append(al.Items, Str(a))
		}
		n.Items = append(n.Items, Kw("align"), al)
	}
	if b.Header {
		n.Items = append(n.Items, Kw("header"), Bool(true))
	}
	str("label", b.Label)
	if a, ok := Attr(b.Attr); ok {
		n.Items = append(n.Items, a)
	}
	n.Items = append(n.Items, Inlines(b.Inlines)...)
	n.Items = append(n.Items, Blocks(b.Children)...)
	for ri, r := range b.Rows {
		row := L(Sym("row"))
		for ci, c := range r {
			cell := []Node{Sym("cell")}
			if s := b.CellSpanAt(ri, ci); s.Cols > 1 || s.Rows > 1 {
				if s.Cols > 1 {
					cell = append(cell, Kw("cols"), IntNode(int64(s.Cols)))
				}
				if s.Rows > 1 {
					cell = append(cell, Kw("rows"), IntNode(int64(s.Rows)))
				}
			}
			if bg := b.CellBackgroundAt(ri, ci); bg != "" {
				cell = append(cell, Kw("background"), Str(bg))
			}
			row.Items = append(row.Items, L(append(cell, Inlines(c)...)...))
		}
		n.Items = append(n.Items, row)
	}
	return n
}

// Inlines writes inlines.
func Inlines(ins []model.Inline) []Node {
	out := make([]Node, 0, len(ins))
	for _, in := range ins {
		out = append(out, Inline(in))
	}
	return out
}

// Inline writes one inline: plain text as a string.
func Inline(in model.Inline) Node {
	if in.Kind == model.Text && in.Attr.Empty() && len(in.Children) == 0 && in.URL == "" && in.Title == "" && !in.Subst {
		return Str(in.Text)
	}
	n := L(Sym(InlineName(in.Kind)))
	if in.Text != "" || in.Kind == model.Text {
		n.Items = append(n.Items, Kw("text"), Str(in.Text))
	}
	if in.URL != "" {
		n.Items = append(n.Items, Kw("url"), Str(in.URL))
	}
	if in.Title != "" {
		n.Items = append(n.Items, Kw("title"), Str(in.Title))
	}
	if in.Subst {
		n.Items = append(n.Items, Kw("subst"), Bool(true))
	}
	if a, ok := Attr(in.Attr); ok {
		n.Items = append(n.Items, a)
	}
	n.Items = append(n.Items, Inlines(in.Children)...)
	return n
}

// ModelLayout is how the model's forms break over lines: a paragraph,
// a heading, an inline and a table cell on one line; the document and a
// container of blocks a child to a line.
var ModelLayout = Layout{
	Flat: func(n Node) bool {
		switch h := n.Head(); h {
		case "para", "heading", "cell", "@", "code", "raw", "break", "pause":
			return true
		default:
			_, inline := inlineKinds[h]
			return inline
		}
	},
	Break: func(n Node) bool {
		switch n.Head() {
		case "doc", "list", "quote", "div", "footnote", "table", "inqs", "assets", "base64":
			return true
		}
		return false
	},
}

// errAt is an error at a node's line.
func errAt(n Node, format string, a ...any) error {
	if n.Line > 0 {
		return fmt.Errorf("line %d: %s", n.Line, fmt.Sprintf(format, a...))
	}
	return fmt.Errorf(format, a...)
}

// ReadAttr reads (@ …).
func ReadAttr(n Node) (model.Attr, error) {
	var a model.Attr
	for i := 1; i < len(n.Items); i++ {
		it := n.Items[i]
		if i+1 >= len(n.Items) {
			return a, errAt(it, "(@ …): %s has no value", Flat(it))
		}
		v := n.Items[i+1]
		i++
		if v.Kind != String {
			return a, errAt(v, "(@ …): a value is a string, not %s", Flat(v))
		}
		switch {
		case it.Kind == Keyword && it.Text == "id":
			a.ID = v.Text
		case it.Kind == Keyword && it.Text == "class":
			a.Classes = append(a.Classes, v.Text)
		case it.Kind == String:
			a.KV = append(a.KV, model.KV{Key: it.Text, Value: v.Text})
		default:
			return a, errAt(it, "(@ …) takes :id, :class and \"key\" \"value\", not %s", Flat(it))
		}
	}
	return a, nil
}

// ReadBlocks reads block forms.
func ReadBlocks(ns []Node) ([]*model.Block, error) {
	var out []*model.Block
	for _, n := range ns {
		b, err := ReadBlock(n)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

// ReadBlock reads one block form.
func ReadBlock(n Node) (*model.Block, error) {
	k, ok := blockKinds[n.Head()]
	if !ok {
		return nil, errAt(n, "%s is not a block", short(Flat(n)))
	}
	b := &model.Block{Kind: k}
	for i := 1; i < len(n.Items); i++ {
		it := n.Items[i]
		if it.Kind == Keyword {
			if i+1 >= len(n.Items) {
				return nil, errAt(it, ":%s has no value", it.Text)
			}
			i++
			if err := blockField(b, it.Text, n.Items[i]); err != nil {
				return nil, err
			}
			continue
		}
		switch h := it.Head(); {
		case it.Kind == String:
			b.Inlines = append(b.Inlines, model.T(it.Text))
		case h == "@":
			a, err := ReadAttr(it)
			if err != nil {
				return nil, err
			}
			b.Attr = a
		case h == "row":
			row := [][]model.Inline{}
			var spans []model.CellSpan
			var bgs []string
			for _, c := range it.Items[1:] {
				if c.Head() != "cell" {
					return nil, errAt(c, "a row holds (cell …), not %s", short(Flat(c)))
				}
				items := c.Items[1:]
				var sp model.CellSpan
				bg := ""
				for len(items) >= 2 && items[0].Kind == Keyword &&
					(items[0].Text == "cols" || items[0].Text == "rows" || items[0].Text == "background") {
					v := items[1]
					if items[0].Text == "background" {
						if v.Kind != String {
							return nil, errAt(v, ":background is a colour string")
						}
						bg, items = v.Text, items[2:]
						continue
					}
					if v.Kind != Int {
						return nil, errAt(v, ":cols and :rows are whole numbers, not %s", short(Flat(v)))
					}
					n, err := strconv.Atoi(v.Text)
					if err != nil || n < 1 {
						return nil, errAt(v, ":cols and :rows are whole numbers from 1")
					}
					if items[0].Text == "cols" {
						sp.Cols = n
					} else {
						sp.Rows = n
					}
					items = items[2:]
				}
				ins, err := ReadInlines(items)
				if err != nil {
					return nil, err
				}
				if ins == nil {
					ins = []model.Inline{}
				}
				row = append(row, ins)
				spans = append(spans, sp)
				bgs = append(bgs, bg)
			}
			b.Rows = append(b.Rows, row)
			if b.Spans != nil || spansUsed(spans) {
				for len(b.Spans) < len(b.Rows)-1 {
					b.Spans = append(b.Spans, nil)
				}
				b.Spans = append(b.Spans, spans)
			}
			bgUsed := false
			for _, bg := range bgs {
				bgUsed = bgUsed || bg != ""
			}
			if b.CellBackgrounds != nil || bgUsed {
				for len(b.CellBackgrounds) < len(b.Rows)-1 {
					b.CellBackgrounds = append(b.CellBackgrounds, nil)
				}
				b.CellBackgrounds = append(b.CellBackgrounds, bgs)
			}
		case isBlockName(h):
			c, err := ReadBlock(it)
			if err != nil {
				return nil, err
			}
			b.Children = append(b.Children, c)
		default:
			in, err := ReadInline(it)
			if err != nil {
				return nil, err
			}
			b.Inlines = append(b.Inlines, in)
		}
	}
	return b, nil
}

func blockField(b *model.Block, key string, v Node) error {
	str := func(dst *string) error {
		if v.Kind != String {
			return errAt(v, ":%s is a string, not %s", key, short(Flat(v)))
		}
		*dst = v.Text
		return nil
	}
	num := func(dst *int) error {
		if v.Kind != Int {
			return errAt(v, ":%s is a whole number, not %s", key, short(Flat(v)))
		}
		x, err := strconv.Atoi(v.Text)
		*dst = x
		return err
	}
	flag := func(dst *bool) error {
		x, err := ReadBool(v)
		*dst = x
		return err
	}
	switch key {
	case "level":
		return num(&b.Level)
	case "ordered":
		return flag(&b.Ordered)
	case "start":
		return num(&b.Start)
	case "marker":
		return str(&b.Marker)
	case "number":
		return str(&b.Number)
	case "loose":
		return flag(&b.Loose)
	case "lang":
		return str(&b.Lang)
	case "text":
		return str(&b.Text)
	case "header":
		return flag(&b.Header)
	case "label":
		return str(&b.Label)
	case "align":
		if v.Kind != List {
			return errAt(v, ":align is a list of strings")
		}
		b.Align = []string{}
		for _, a := range v.Items {
			if a.Kind != String {
				return errAt(a, ":align is a list of strings")
			}
			b.Align = append(b.Align, a.Text)
		}
		return nil
	}
	return errAt(v, "a block has no field :%s", key)
}

// ReadBool reads true or false.
func ReadBool(v Node) (bool, error) {
	if v.Kind == Symbol && (v.Text == "true" || v.Text == "false") {
		return v.Text == "true", nil
	}
	return false, errAt(v, "want true or false, not %s", short(Flat(v)))
}

// ReadInlines reads inline forms and strings.
func ReadInlines(ns []Node) ([]model.Inline, error) {
	var out []model.Inline
	for _, n := range ns {
		in, err := ReadInline(n)
		if err != nil {
			return nil, err
		}
		out = append(out, in)
	}
	return out, nil
}

// ReadInline reads one inline.
func ReadInline(n Node) (model.Inline, error) {
	if n.Kind == String {
		return model.T(n.Text), nil
	}
	k, ok := inlineKinds[n.Head()]
	if !ok {
		return model.Inline{}, errAt(n, "%s is not an inline", short(Flat(n)))
	}
	in := model.Inline{Kind: k}
	for i := 1; i < len(n.Items); i++ {
		it := n.Items[i]
		if it.Kind == Keyword {
			if i+1 >= len(n.Items) {
				return in, errAt(it, ":%s has no value", it.Text)
			}
			i++
			v := n.Items[i]
			var err error
			switch it.Text {
			case "text", "url", "title":
				if v.Kind != String {
					return in, errAt(v, ":%s is a string", it.Text)
				}
				switch it.Text {
				case "text":
					in.Text = v.Text
				case "url":
					in.URL = v.Text
				default:
					in.Title = v.Text
				}
			case "subst":
				in.Subst, err = ReadBool(v)
			default:
				err = errAt(it, "an inline has no field :%s", it.Text)
			}
			if err != nil {
				return in, err
			}
			continue
		}
		switch it.Head() {
		case "@":
			a, err := ReadAttr(it)
			if err != nil {
				return in, err
			}
			in.Attr = a
		default:
			c, err := ReadInline(it)
			if err != nil {
				return in, err
			}
			in.Children = append(in.Children, c)
		}
	}
	return in, nil
}

// WriteDoc writes a document's blocks as (doc …), canonically.
func WriteDoc(bs []*model.Block) string {
	return Format(L(append([]Node{Sym("doc")}, Blocks(bs)...)...), ModelLayout) + "\n"
}

// ReadDoc reads (doc …), or bare block forms.
func ReadDoc(text string) ([]*model.Block, error) {
	ns, err := Parse(text)
	if err != nil {
		return nil, err
	}
	if len(ns) == 1 && ns[0].Head() == "doc" {
		ns = ns[0].Items[1:]
	}
	return ReadBlocks(ns)
}

// isBlockName reports whether a head names a block kind.
func isBlockName(h string) bool { _, ok := blockKinds[h]; return ok }
