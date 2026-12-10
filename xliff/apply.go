package xliff

import (
	"sort"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/model"
)

// Report is what Apply did.
type Report struct {
	SrcLang, TrgLang string
	// Translated are the units whose target went into the document.
	Translated []string `json:"translated"`
	// Untranslated are the units with no target: their places keep the
	// source text, marked as in the source language.
	Untranslated []string `json:"untranslated,omitempty"`
	// Quotations are quotations with a source left in the source
	// language: their authorised translation is still to be put in.
	Quotations []string `json:"quotations,omitempty"`
	// Ignored are units whose target was not put in: a quotation from a
	// published source (translate="no", or a quotation with a source in
	// the document) takes its authorised translation, not one made anew.
	// Its place stays in the source language and is listed among the
	// Quotations still to get theirs.
	Ignored []string `json:"ignored,omitempty"`
	// Unknown are units of the file the document has no place for (the
	// file was made from another version of it).
	Unknown []string `json:"unknown,omitempty"`
	// Missing are the document's translatable places the file has no
	// unit for.
	Missing []string `json:"missing,omitempty"`
}

// Apply puts the file's translations into the document it was made
// from (read the same way, so its places get the same ids), by unit id:
// each translated place's text is replaced and its lang set to the
// target language; a place left untranslated is marked as in the source
// language; the document's language becomes the target's. Formatting
// of the places stays the document's (the passthrough writers keep each
// paragraph's look).
func Apply(b *bundle.Bundle, f *File) *Report {
	r := &Report{SrcLang: f.SrcLang, TrgLang: f.TrgLang}
	seen := map[string]bool{}
	if u, ok := f.Units["meta.title"]; ok {
		seen[u.ID] = true
		if u.HasTarget {
			b.Meta.Title = model.PlainText(u.Target)
			r.Translated = append(r.Translated, u.ID)
		}
	}
	src := sourced(b.Doc)
	var quote []*model.Block // quotes with a source around the place
	var kept []*model.Block  // places left in the source language
	visit(b.Doc, visitor{
		enter: func(_ string, bl *model.Block) {
			if src[bl] {
				quote = append(quote, bl)
			}
		},
		leave: func(_ string, bl *model.Block) {
			if n := len(quote); n > 0 && quote[n-1] == bl {
				quote = quote[:n-1]
			}
		},
		opaque: func(string, *model.Block) {},
		unit: func(n node) {
			seen[n.id] = true
			if put(n, f, r, len(quote) > 0) {
				kept = append(kept, n.block)
			}
		},
	})
	for id := range f.Units {
		if k := f.Units[id].Attrs["kind"]; !seen[id] && k != "block" && k != "front" {
			r.Unknown = append(r.Unknown, id)
		}
	}
	sort.Strings(r.Unknown)
	if f.TrgLang != "" && len(r.Translated) > 0 {
		b.Meta.Lang = f.TrgLang
	}
	for _, bl := range kept {
		setLang(bl, f.SrcLang, b.Meta.Lang)
	}
	b.Content = b.WriteBlocks(b.Doc.Blocks)
	b.Reparse()
	return r
}

// setLang sets a block's lang, unless it is unknown or the document's.
func setLang(bl *model.Block, lang, doc string) {
	if lang == "" || lang == "und" || lang == doc {
		return
	}
	bl.Attr.Set("lang", lang)
}

// put puts a unit's translation into its place, and reports in r; it
// says whether the place keeps its source text as a block of its own
// (to be marked as in the source language).
func put(n node, f *File, r *Report, quoted bool) (kept bool) {
	u, ok := f.Units[n.id]
	if !ok {
		r.Missing = append(r.Missing, n.id)
		return false
	}
	if u.Refused || u.HasTarget && quoted && !n.source {
		r.Ignored = append(r.Ignored, n.id)
	}
	if !u.HasTarget || quoted && !n.source {
		r.Untranslated = append(r.Untranslated, n.id)
		if quoted && !n.source {
			r.Quotations = append(r.Quotations, n.id)
		}
		return !n.cell && !n.source
	}
	r.Translated = append(r.Translated, n.id)
	switch {
	case n.source:
		n.block.Attr.Set("source", djot.WriteInlines(u.Target))
	case n.cell:
		n.block.Rows[n.row][n.col] = u.Target
	default:
		n.block.Inlines = u.Target
		setLang(n.block, f.TrgLang, "")
	}
	return false
}
