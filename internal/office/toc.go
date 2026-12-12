package office

import (
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/model"
)

// A table of contents in a word processor's file (ODF
// text:table-of-content, Word's TOC field) says which levels it lists up
// to, its title and its leader; what it cannot say (the level it starts
// from, a heading left out with toc=false, an entry's toc-subtitle) rides
// along as custom properties (docs/DESIGN.md §1.7), read back onto the
// table of contents and the headings.

// TOCProp is the custom property holding the nth table of contents'
// attributes (from 1).
func TOCProp(n int) string { return PropPrefix + "toc:" + strconv.Itoa(n) }

// tocHeadingProp is the custom property holding a heading's toc=… and
// toc-subtitle=…, by its id.
func tocHeadingProp(id string) string { return PropPrefix + "toc-heading:" + id }

// tocHeadingKeys are a heading's attributes about its table-of-contents
// entry.
var tocHeadingKeys = []string{"toc", "toc-subtitle"}

// TOCProps are the custom properties of a document's tables of contents
// and of its headings' entries.
func TOCProps(bs []*model.Block) []Prop {
	var ps []Prop
	n := 0
	model.Walk(bs, func(b, _ *model.Block) bool {
		switch {
		case model.IsTOC(b):
			n++
			a := model.Attr{Classes: b.Attr.Unstyled(), KV: b.Attr.KV}
			if s := a.String(); s != "" {
				ps = append(ps, Prop{TOCProp(n), s})
			}
			return false
		case b.Kind == model.Heading && b.ID() != "":
			var a model.Attr
			for _, k := range tocHeadingKeys {
				if b.Attr.Has(k) {
					a.Set(k, b.Attr.Get(k))
				}
			}
			if !a.Empty() {
				ps = append(ps, Prop{tocHeadingProp(b.ID()), a.String()})
			}
		}
		return true
	})
	return ps
}

// TOCAttr is the nth table of contents' attributes its custom property
// keeps (ok false: none).
func TOCAttr(props map[string]string, n int) (model.Attr, bool) {
	v, ok := props[TOCProp(n)]
	if !ok {
		return model.Attr{}, false
	}
	a, _, _, ok := djot.ParseAttr(v)
	return a, ok
}

// TOCMerged is a table of contents' attributes as read from its file
// (its levels up to, title and leader) over what InQuire kept of the nth
// in its custom property: the rest of its attributes, and the level it
// starts from when it still fits.
func TOCMerged(read model.Attr, props map[string]string, n int) model.Attr {
	kept, ok := TOCAttr(props, n)
	if !ok {
		return read
	}
	out := model.Attr{Classes: read.Classes, ID: read.ID}
	for _, kv := range kept.KV {
		if kv.Key != "levels" && kv.Key != "title" && kv.Key != "leaders" {
			out.Set(kv.Key, kv.Value)
		}
	}
	want, got := model.TOCOf(&model.Block{Attr: kept}), model.TOCOf(&model.Block{Attr: read})
	want.To = got.To
	if want.From > want.To {
		want.From = 1
	}
	if want.From != 1 || want.To != 3 {
		out.Set("levels", strconv.Itoa(want.From)+"-"+strconv.Itoa(want.To))
	}
	for _, k := range []string{"title", "leaders"} {
		if read.Has(k) {
			out.Set(k, read.Get(k))
		}
	}
	if len(want.Leaders) > 1 && want.Leader == got.Leader { // a leader a level, the file's first as kept: kept
		out.Set("leaders", kept.Get("leaders"))
	}
	return out
}

// TOCWithoutOrnament are a table of contents' blocks as read, without
// the ornament under its title that its writing added (the last block,
// when ornament says it is one and the nth's kept attributes put one
// there): it is made again from its separator= attribute.
func TOCWithoutOrnament(bs []*model.Block, props map[string]string, n int, ornament func(*model.Block) bool) []*model.Block {
	kept, ok := TOCAttr(props, n)
	if !ok || !model.TOCOf(&model.Block{Attr: kept}).SeparatorAt["title"] || len(bs) == 0 || !ornament(bs[len(bs)-1]) {
		return bs
	}
	return bs[:len(bs)-1]
}

// ApplyTOCProps puts back the headings' entry attributes the custom
// properties keep (TOCProps).
func ApplyTOCProps(bs []*model.Block, props map[string]string) {
	if len(props) == 0 {
		return
	}
	model.Walk(bs, func(b, _ *model.Block) bool {
		if b.Kind != model.Heading {
			return true
		}
		id := b.ID()
		if id == "" { // (read from a file: the id its text gives)
			id = model.Slug(model.PlainText(b.Inlines))
		}
		v, ok := props[tocHeadingProp(id)]
		if !ok {
			return true
		}
		if a, _, _, ok := djot.ParseAttr(v); ok {
			for _, kv := range a.KV {
				if !b.Attr.Has(kv.Key) {
					b.Attr.Set(kv.Key, kv.Value)
				}
			}
		}
		return true
	})
}

// TOCLevels reads the levels of Word's TOC field instruction (\o "1-3");
// from and to 0 when it gives none.
func TOCLevels(instr string) (from, to int) {
	i := strings.Index(instr, `\o`)
	if i < 0 {
		return 0, 0
	}
	rest := strings.TrimSpace(instr[i+2:])
	rest = strings.TrimPrefix(rest, `"`)
	if j := strings.IndexByte(rest, '"'); j >= 0 {
		rest = rest[:j]
	}
	from, to, ok := model.ParseLevels(rest)
	if !ok {
		return 0, 0
	}
	return from, to
}
