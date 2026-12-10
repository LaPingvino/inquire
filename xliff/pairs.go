package xliff

import "github.com/LaPingvino/inquire/model"

// Pair is a translatable place's text in the source and the target
// language ("" when not translated).
type Pair struct {
	ID, Source, Target string
}

// Pairs are the file's units with their text in both languages, in
// the file's order (kept blocks left out).
func (f *File) Pairs() []Pair {
	var out []Pair
	var walk func(items []any)
	walk = func(items []any) {
		for _, it := range items {
			switch x := it.(type) {
			case *Unit:
				if k := x.Attrs["kind"]; k == "block" || k == "front" {
					continue
				}
				p := Pair{ID: x.ID, Source: model.PlainText(x.Source)}
				if x.HasTarget {
					p.Target = model.PlainText(x.Target)
				}
				out = append(out, p)
			case *Group:
				walk(x.Items)
			}
		}
	}
	walk(f.Root.Items)
	return out
}

// DocPairs pairs a document's translatable places with a translation's
// of the same layout (both read the same way, so their places get the
// same ids), in the source's order; a place the translation lacks has
// no target.
func DocPairs(src, trg *model.Doc) []Pair {
	texts := map[string]string{}
	leaves(trg, func(n node) { texts[n.id] = n.text() })
	var out []Pair
	leaves(src, func(n node) { out = append(out, Pair{ID: n.id, Source: n.text(), Target: texts[n.id]}) })
	return out
}

// PlaceLangs are the languages a document's translatable places are
// marked in (their own lang), by place id; places with none are left out.
func PlaceLangs(d *model.Doc) map[string]string {
	out := map[string]string{}
	leaves(d, func(n node) {
		if l := n.block.Attr.Get("lang"); l != "" && !n.cell && !n.source {
			out[n.id] = l
		}
	})
	return out
}

// text is the place's plain text.
func (n node) text() string {
	switch {
	case n.source:
		return n.block.Attr.Get("source")
	case n.cell:
		return model.PlainText(n.block.Rows[n.row][n.col])
	}
	return model.PlainText(n.block.Inlines)
}
