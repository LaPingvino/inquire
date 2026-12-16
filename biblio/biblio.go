// Package biblio gives a document's writers what InQuire's text says
// with marks rather than words (docs/DESIGN.md §3.5): [@key] citations
// looked up in the bibliography and set in the citation style, the
// bibliography they make, a quote's source= as its attribution under
// it, and a container's lang= handed down to the blocks in it.
//
// View works on a copy and leaves the document as it was; a document
// with none of these is given back as it is (so an imported office
// file's unedited blocks stay byte for byte).
package biblio

import (
	"cmp"
	"fmt"
	"sort"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/cite"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/edit"
	"github.com/LaPingvino/inquire/latex"
	"github.com/LaPingvino/inquire/markdown"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/syntax"
)

// Mode is what a writer does with citations.
type Mode int

// The modes.
const (
	// Resolve: citations become their text in the style, the
	// bibliography is added (PDF, DOCX, ODT, HTML, EPUB, …).
	Resolve Mode = iota
	// Keep: citations stay [@key] (Markdown's, for pandoc), the
	// bibliography is added.
	Keep
	// KeepLaTeX: citations stay [@key] (the LaTeX writer makes them
	// \cite), the bibliography is a thebibliography of \bibitem by key.
	KeepLaTeX
	// ResolveWord: as Resolve, each bracketed citation in Word's
	// CITATION field (its set text the field's result) and the
	// bibliography in a BIBLIOGRAPHY field, so they stay live in Word
	// (which has the sources: the DOCX writer's b:Sources part) and
	// read back as [@key] and the #refs div (DOCX).
	ResolveWord
)

// Attribution is the paragraph style of a quote's source.
const Attribution = "Attribution"

// BibliographyStyle is the paragraph style of a bibliography's entries.
const BibliographyStyle = "Bibliography"

// RefsKey is data's table of references written in the document:
// [data.references.KEY] with BibTeX's field names.
const RefsKey = "references"

// Library is the document's bibliography: the file meta's bibliography
// names (in the bundle) and the references in data, nil when it has
// neither. A file named and missing is an error.
func Library(b *bundle.Bundle) (*cite.Library, error) {
	var es []*cite.Entry
	if name := b.Meta.Bibliography; name != "" {
		data, ok := b.Files[name]
		if !ok {
			return nil, fmt.Errorf("bibliography %s is not beside the document", name)
		}
		lib, err := cite.Parse(name, data)
		if err != nil {
			return nil, err
		}
		es = append(es, lib.Entries...)
	}
	if refs, ok := b.Data[RefsKey].(map[string]any); ok && len(refs) > 0 {
		more, err := cite.ParseBibTeX([]byte(bibtexOf(refs)))
		if err != nil && len(more) == 0 {
			return nil, fmt.Errorf("data.%s: %w", RefsKey, err)
		}
		es = append(es, more...)
	}
	if len(es) == 0 {
		return nil, nil
	}
	// A title's capitals: BibTeX titles are sentence-cased for CSL
	// on the assumption they are English. A document in another
	// language, or title-case = "preserve", keeps them as written
	// (a legal title: «Código de Processo Civil»); title-case =
	// "sentence" sentence-cases regardless.
	lang, _, _ := strings.Cut(strings.ToLower(b.Meta.Lang), "-")
	if b.Meta.TitleCase == "preserve" || b.Meta.TitleCase != "sentence" && lang != "" && lang != "en" {
		for _, e := range es {
			delete(e.More, "title#sentence")
			delete(e.More, "container-title#sentence")
		}
	}
	return cite.NewLibrary(es), nil
}

// bibtexOf is references written in TOML as BibTeX: a table a work, its
// type (book unless type says another of BibTeX's), its fields by
// BibTeX's names; a list of authors is joined with "and".
func bibtexOf(refs map[string]any) string {
	keys := make([]string, 0, len(refs))
	for k := range refs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		fields, ok := refs[k].(map[string]any)
		if !ok {
			continue
		}
		typ := "book"
		if t, ok := fields["type"].(string); ok && t != "" {
			typ = t
		}
		b.WriteString("@" + typ + "{" + k + ",\n")
		names := make([]string, 0, len(fields))
		for f := range fields {
			if f != "type" {
				names = append(names, f)
			}
		}
		sort.Strings(names)
		for _, f := range names {
			var v string
			switch x := fields[f].(type) {
			case []any:
				var parts []string
				for _, p := range x {
					parts = append(parts, fmt.Sprint(p))
				}
				v = strings.Join(parts, " and ")
			default:
				v = fmt.Sprint(x)
			}
			b.WriteString("  " + f + " = {" + strings.NewReplacer("{", "", "}", "").Replace(v) + "},\n")
		}
		b.WriteString("}\n\n")
	}
	return b.String()
}

// Style is the document's citation style: meta's csl, a style of the
// cite package's by name or a .csl file in the bundle; nil is cite's
// own author-date style.
func Style(b *bundle.Bundle, lib *cite.Library) *cite.Style {
	name := b.Meta.CSL
	if name == "" {
		return nil
	}
	if data, ok := b.Files[name]; ok {
		if st, err := cite.ParseStyle(data); err == nil {
			return st
		}
	}
	return cite.StyleOf(name, lib)
}

// occurrence is a citation in the text: the block it is in (by
// address) and its text.
type occurrence struct {
	addr string
	c    syntax.Citation
	text string
}

// Problem is something wrong with the citations.
type Problem struct {
	Error   bool
	Code    string
	Address string
	Message string
}

// Problems are a document's citation problems: a bibliography file
// missing or unreadable, a key no work has (or citations with no
// bibliography at all).
func Problems(b *bundle.Bundle) []Problem {
	lib, err := Library(b)
	var ps []Problem
	if err != nil {
		ps = append(ps, Problem{true, "bibliography", "", err.Error()})
	}
	if lib != nil && lib.Warning != "" {
		ps = append(ps, Problem{false, "bibliography", "", lib.Warning})
	}
	seen := map[string]bool{}
	cited := map[string]bool{}
	for _, o := range occurrences(b.Doc.Blocks, lib) {
		for _, k := range o.c.Keys {
			cited[k.Key] = true
			if lib.Get(k.Key) != nil || seen[o.addr+"@"+k.Key] {
				continue
			}
			seen[o.addr+"@"+k.Key] = true
			msg := "[@" + k.Key + "]: no work of that key in the bibliography"
			if lib == nil {
				msg = "[@" + k.Key + "]: the document has no bibliography (meta's bibliography = \"refs.bib\", or [data.references." + k.Key + "])"
			} else if near := nearKey(lib, k.Key); near != "" {
				msg += " (did you mean [@" + near + "]?)"
			}
			ps = append(ps, Problem{false, "unknown_citation", o.addr, msg})
		}
	}
	ps = append(ps, consolidate(lib, cited, Nocite(b.Meta.Nocite))...)
	return ps
}

// occurrences are the citations in blocks, in reading order: bracketed
// ones always, @key in the text only when the library has the key.
func occurrences(bs []*model.Block, lib *cite.Library) []occurrence {
	var out []occurrence
	addrs := edit.Addresses(&model.Doc{Blocks: bs})
	for i, top := range bs {
		model.Walk([]*model.Block{top}, func(bl, _ *model.Block) bool {
			if bl.Kind == model.Code || bl.Kind == model.Raw {
				return false
			}
			each := func(ins []model.Inline) {
				eachText(ins, func(text string) {
					for _, c := range citations(text, lib) {
						r := []rune(text)
						out = append(out, occurrence{addrs[i], c, string(r[c.Start:c.End])})
					}
				})
			}
			each(bl.Inlines)
			for _, row := range bl.Rows {
				for _, cell := range row {
					each(cell)
				}
			}
			return true
		})
	}
	return out
}

// citations are the citations of a text: bracketed ones, and @key alone
// when lib has the key.
func citations(text string, lib *cite.Library) []syntax.Citation {
	var out []syntax.Citation
	for _, c := range syntax.Citations(text) {
		if c.InText && (lib == nil || len(c.Keys) == 0 || lib.Get(c.Keys[0].Key) == nil) {
			continue
		}
		out = append(out, c)
	}
	return out
}

// eachText calls f with each run of text inlines (adjacent ones joined),
// in emphasis and spans too; not in code, links or tracked deletions.
func eachText(ins []model.Inline, f func(string)) {
	var run strings.Builder
	flush := func() {
		if run.Len() > 0 {
			f(run.String())
			run.Reset()
		}
	}
	for _, in := range ins {
		switch in.Kind {
		case model.Text:
			run.WriteString(in.Text)
			continue
		case model.Emph, model.Strong, model.Span, model.Insert, model.Mark, model.Sub, model.Sup, model.Strike:
			flush()
			eachText(in.Children, f)
		}
		flush()
	}
	flush()
}

// needs reports whether View has anything to do.
func needs(bs []*model.Block, handDown bool) bool {
	found := false
	model.Walk(bs, func(bl, _ *model.Block) bool {
		if bl.Kind == model.Quote && bl.Attr.Get("source") != "" || handDown && bl.Attr.Get("lang") != "" && len(bl.Children) > 0 {
			found = true
		}
		return !found
	})
	if found {
		return true
	}
	model.WalkInlines(bs, func(in *model.Inline) {
		if in.Kind == model.Text && strings.ContainsRune(in.Text, '@') {
			found = true
		}
	})
	return found
}

// View is the document as a writer in mode m sets it: quotes' sources
// under them, citations and the bibliography per m, and, with handDown,
// a container's lang= given to every block in it (for formats whose
// paragraphs do not inherit a language from what holds them: DOCX,
// ODT). The bundle given is not changed; with nothing to do it is
// returned.
func View(b *bundle.Bundle, m Mode, handDown bool) *bundle.Bundle {
	if b == nil || b.Doc == nil || !needs(b.Doc.Blocks, handDown) && b.Meta.Nocite == "" {
		return b
	}
	nb := *b
	nb.Doc = &model.Doc{Blocks: model.CloneBlocks(b.Doc.Blocks)}
	sources(nb.Doc.Blocks, b.Meta.Lang)
	if handDown {
		handDownLang(nb.Doc.Blocks, "")
	}
	lib, _ := Library(b)
	if lib != nil {
		citeView(&nb, lib, m)
	}
	return &nb
}

// sources puts each quote's source= under it as an attribution
// paragraph, "— source", in the Attribution style; the quote's last
// block is kept with it. The source is in the document's language
// (lang, meta's), not the quote's, unless source-lang= says another.
func sources(bs []*model.Block, lang string) {
	model.Walk(bs, func(bl, _ *model.Block) bool {
		src := bl.Attr.Get("source")
		if bl.Kind != model.Quote || src == "" {
			return true
		}
		if n := len(bl.Children); n > 0 {
			last := bl.Children[n-1]
			if last.Attr.Get("keep-with-next") == "" {
				last.Attr.Set("keep-with-next", "true")
			}
		}
		a := model.Attr{Classes: []string{Attribution}}
		if l := cmp.Or(bl.Attr.Get("source-lang"), lang); l != "" && bl.Attr.Get("lang") != "" {
			a.Set("lang", l)
		}
		ins := djot.ParseInlines(src)
		if len(ins) > 0 && ins[0].Kind == model.Text {
			ins[0].Text = "— " + ins[0].Text
		} else {
			ins = append([]model.Inline{model.T("— ")}, ins...)
		}
		bl.Children = append(bl.Children, &model.Block{Kind: model.Para, Attr: a, Inlines: ins})
		bl.Attr.Delete("source")
		return false
	})
}

// handDownLang gives each block inside a container with lang= the
// container's lang, unless it says its own.
func handDownLang(bs []*model.Block, lang string) {
	for _, bl := range bs {
		own := bl.Attr.Get("lang")
		if own == "" && lang != "" && bl.Kind != model.Raw && bl.Kind != model.Code {
			bl.Attr.Set("lang", lang)
			own = lang
		}
		handDownLang(bl.Children, own)
	}
}

// citeView sets the citations of nb (a copy) and adds its bibliography.
func citeView(nb *bundle.Bundle, lib *cite.Library, m Mode) {
	occs := occurrences(nb.Doc.Blocks, lib)
	nocite := Nocite(nb.Meta.Nocite)
	if len(occs) == 0 && len(nocite) == 0 {
		return
	}
	st := Style(nb, lib)
	lines := make([]string, len(occs))
	for i, o := range occs {
		lines[i] = o.text
	}
	body := strings.Join(lines, "\n")
	switch m {
	case Resolve, ResolveWord:
		texts := &setTexts{written: lines, set: strings.Split(cite.RenderWith(body, lib, nocite, st), "\n")}
		replaceCitations(nb.Doc.Blocks, lib, func(c syntax.Citation, written string) []model.Inline {
			set, ok := texts.of(written)
			if !ok {
				return nil
			}
			if m == ResolveWord && !c.InText { // (Word has no narrative citation: one in the text stays its text)
				return wordField(citationInstr(c, written), mdInlines(set))
			}
			return mdInlines(set)
		})
	case Keep, KeepLaTeX: // @key in the text: as written for pandoc, \cite for LaTeX (the writers escape a bare @)
		replaceCitations(nb.Doc.Blocks, lib, func(c syntax.Citation, written string) []model.Inline {
			if !c.InText {
				return nil
			}
			if m == Keep {
				return []model.Inline{{Kind: model.RawInline, URL: "markdown", Text: written}}
			}
			return []model.Inline{{Kind: model.RawInline, URL: "latex", Text: "\\cite{" + c.Keys[0].Key + "}"}}
		})
	}
	refs := cite.References(body, lib, nocite, st)
	if len(refs) == 0 {
		return
	}
	var entries []*model.Block
	for _, r := range refs {
		entries = append(entries, &model.Block{Kind: model.Para,
			Attr:    model.Attr{Classes: []string{cmp.Or(nb.Meta.BibliographyEntryStyle, BibliographyStyle)}},
			Inlines: mdInlines(r.Markdown)})
	}
	if m == KeepLaTeX {
		w := latex.New(nb)
		var tb strings.Builder
		tb.WriteString("\\begin{thebibliography}{" + fmt.Sprint(len(refs)) + "}\n")
		for i, r := range refs {
			entry := w.Blocks([]*model.Block{{Kind: model.Para, Inlines: entries[i].Inlines}})
			tb.WriteString("\\bibitem{" + r.Key + "} " + strings.TrimSpace(entry) + "\n")
		}
		tb.WriteString("\\end{thebibliography}")
		nb.Doc.Blocks = append(nb.Doc.Blocks, &model.Block{Kind: model.Code, Lang: "=latex", Text: tb.String()})
		return
	}
	if m == ResolveWord {
		entries[0].Inlines = append([]model.Inline{fieldStart("BIBLIOGRAPHY")}, entries[0].Inlines...)
		last := entries[len(entries)-1]
		last.Inlines = append(last.Inlines, fieldEnd())
	}
	placeEntries(nb, entries)
}

// wordField is a Word field around its result: begin, instruction,
// separate, the result's inlines, end (raw OOXML runs).
func wordField(instr string, result []model.Inline) []model.Inline {
	return append(append([]model.Inline{fieldStart(instr)}, result...), fieldEnd())
}

func fieldStart(instr string) model.Inline {
	esc := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(instr)
	return model.Inline{Kind: model.RawInline, URL: "openxml", Text: `<w:r><w:fldChar w:fldCharType="begin"/></w:r>` +
		`<w:r><w:instrText xml:space="preserve"> ` + esc + ` </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r>`}
}

func fieldEnd() model.Inline {
	return model.Inline{Kind: model.RawInline, URL: "openxml", Text: `<w:r><w:fldChar w:fldCharType="end"/></w:r>`}
}

// citationInstr is a citation as Word's CITATION instruction: its
// first key, \p for a page locator, \m for each further key, \n when
// the author is left out.
func citationInstr(c syntax.Citation, written string) string {
	r := []rune(written)
	var s strings.Builder
	s.WriteString("CITATION")
	for i, k := range c.Keys {
		if i > 0 {
			s.WriteString(` \m`)
		}
		s.WriteString(" " + k.Key)
		start, end := k.End-c.Start, len(r)
		if start < 0 || start > len(r) {
			continue
		}
		if j := strings.IndexAny(string(r[start:]), ";]"); j >= 0 {
			end = start + len([]rune(string(r[start:])[:j]))
		}
		loc := strings.TrimSpace(strings.TrimLeft(string(r[start:end]), ", "))
		for _, p := range []string{"pp.", "p.", "pages", "page"} {
			if n, ok := strings.CutPrefix(loc, p); ok && strings.TrimSpace(n) != "" && !strings.ContainsAny(strings.TrimSpace(n), " \"") {
				s.WriteString(` \p ` + strings.TrimSpace(n))
				break
			}
		}
	}
	if len(c.Keys) > 0 && c.Keys[0].Suppress {
		s.WriteString(` \n`)
	}
	return s.String()
}

// Nocite are meta's nocite keys ("@a, @b"; "*" for every work).
func Nocite(s string) []string {
	var out []string
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\n' }) {
		if k := strings.TrimPrefix(f, "@"); k != "" {
			out = append(out, k)
		}
	}
	return out
}

// placeEntries puts the bibliography into the ::: {#refs} div (where
// the document puts it: front matter for a list of cited instruments),
// else at the end under a heading of its own. Meta's
// bibliography-title is that heading's text; inside a div it is
// added unless the div already holds a heading (then that one, in
// its own style, is the title).
func placeEntries(nb *bundle.Bundle, entries []*model.Block) {
	placed := false
	model.Walk(nb.Doc.Blocks, func(bl, _ *model.Block) bool {
		if !placed && bl.Kind == model.Div && bl.Attr.ID == "refs" {
			if t := nb.Meta.BibliographyTitle; t != "" && !hasHeading(bl.Children) {
				bl.Children = append(bl.Children, &model.Block{Kind: model.Heading, Level: 1,
					Attr: model.Attr{ID: "references"}, Inlines: []model.Inline{model.T(t)}})
			}
			bl.Children = append(bl.Children, entries...)
			placed = true
		}
		return !placed
	})
	if placed {
		return
	}
	h1s := 0
	for _, bl := range nb.Doc.Blocks {
		if bl.Kind == model.Heading && bl.Level == 1 {
			h1s++
		}
	}
	level := 2
	if h1s >= 2 {
		level = 1
	}
	head := &model.Block{Kind: model.Heading, Level: level, Attr: model.Attr{ID: "references"},
		Inlines: []model.Inline{model.T(cmp.Or(nb.Meta.BibliographyTitle, Heading(nb.Meta.Lang)))}}
	nb.Doc.Blocks = append(append(nb.Doc.Blocks, head), entries...)
}

func hasHeading(bs []*model.Block) bool {
	for _, bl := range bs {
		if bl.Kind == model.Heading {
			return true
		}
	}
	return false
}

// Heading is the bibliography's heading in a language.
func Heading(lang string) string {
	base, _, _ := strings.Cut(strings.ToLower(lang), "-")
	if h, ok := map[string]string{"pt": "Referências", "es": "Referencias", "fr": "Références", "de": "Literatur",
		"nl": "Literatuur", "it": "Bibliografia", "eo": "Referencoj"}[base]; ok {
		return h
	}
	return "References"
}

// mdInlines are a line of Markdown (cite's output) as inlines.
func mdInlines(md string) []model.Inline {
	md = strings.TrimPrefix(md, cite.EntryMark)
	if strings.TrimSpace(md) == "" {
		return nil
	}
	ib, err := markdown.Import(md + "\n")
	if err != nil {
		return []model.Inline{model.T(md)}
	}
	var ins []model.Inline
	model.Walk(ib.Doc.Blocks, func(b, _ *model.Block) bool { // the first text, also in a list ("1. Doe J …")
		if ins == nil && len(b.Inlines) > 0 {
			ins = b.Inlines
		}
		return ins == nil
	})
	if ins == nil {
		return []model.Inline{model.T(md)}
	}
	return ins
}

// setTexts are the citations as written and as set, in reading order;
// next is the one to come.
type setTexts struct {
	written, set []string
	next         int
}

// of is the set text of the next citation, written as w.
func (s *setTexts) of(w string) (string, bool) {
	i := s.next
	s.next++
	if i < len(s.written) && i < len(s.set) && s.written[i] == w {
		return s.set[i], true
	}
	return "", false
}

// replaceCitations replaces each citation in the text with its set
// text.
// replaceCitations replaces each citation in the text with what set
// gives for it (nil: left as written).
func replaceCitations(bs []*model.Block, lib *cite.Library, set func(c syntax.Citation, written string) []model.Inline) {
	model.Walk(bs, func(bl, _ *model.Block) bool {
		if bl.Kind == model.Code || bl.Kind == model.Raw {
			return false
		}
		bl.Inlines = replaceIn(bl.Inlines, lib, set)
		for _, row := range bl.Rows {
			for c := range row {
				row[c] = replaceIn(row[c], lib, set)
			}
		}
		return true
	})
}

func replaceIn(ins []model.Inline, lib *cite.Library, set func(c syntax.Citation, written string) []model.Inline) []model.Inline {
	var out []model.Inline
	var run strings.Builder
	flush := func() {
		if run.Len() == 0 {
			return
		}
		text := run.String()
		run.Reset()
		cs := citations(text, lib)
		if len(cs) == 0 {
			out = append(out, model.T(text))
			return
		}
		r := []rune(text)
		at := 0
		for _, c := range cs {
			if c.Start > at {
				out = append(out, model.T(string(r[at:c.Start])))
			}
			if got := set(c, string(r[c.Start:c.End])); got != nil {
				out = append(out, got...)
			} else {
				out = append(out, model.T(string(r[c.Start:c.End])))
			}
			at = c.End
		}
		if at < len(r) {
			out = append(out, model.T(string(r[at:])))
		}
	}
	for _, in := range ins {
		if in.Kind == model.Text {
			run.WriteString(in.Text)
			continue
		}
		flush()
		switch in.Kind {
		case model.Emph, model.Strong, model.Span, model.Insert, model.Mark, model.Sub, model.Sup, model.Strike:
			in.Children = replaceIn(in.Children, lib, set)
		}
		out = append(out, in)
	}
	flush()
	return out
}
