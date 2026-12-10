// Package markdown imports Markdown written elsewhere and exports
// portable Markdown (docs/DESIGN.md §9.2). A .md file InQuire edits is
// read as the Markdown twin of Djot (package mdtext, through the
// bundle); Import is the conversion of pandoc's and Marp's decks into a
// Djot bundle: YAML-style front matter, a title slide from it, and the
// slide
// conventions of pandoc and Marp: `---` slide breaks, `::: notes`,
// `. . .` pauses, `::: incremental`, `::: columns`, `<!-- … -->` comments
// as speaker notes (Marp directive comments excepted), attribute lines
// `{.incremental}`. Markdown with none of these imports as a document.
package markdown

import (
	"cmp"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/cite"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/internal/assets"
	"github.com/LaPingvino/inquire/mdtext"
	"github.com/LaPingvino/inquire/model"
)

// ImportFile reads a Markdown file; the pictures it names beside it go
// into the bundle's assets/.
func ImportFile(path string) (*bundle.Bundle, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return importText(string(data), assets.Beside(filepath.Dir(path)), false)
}

// Import reads Markdown text into a bundle (kind "slides" when it uses
// slide conventions or its front matter says so, else "document").
func Import(src string) (*bundle.Bundle, error) { return importText(src, nil, false) }

// ImportWith is Import, the pictures the text names read through asset
// (by their relative path) into the bundle's assets/.
func ImportWith(src string, asset func(name string) ([]byte, bool)) (*bundle.Bundle, error) {
	return importText(src, asset, false)
}

// ImportDocument is ImportWith for a document that is never a
// presentation (a story: its rules, a line of ". . ." and its HTML
// comments are its own, not slide breaks, pauses and speaker notes),
// its headings' anchors GitHub's (a link to #chapter-one finds
// "Chapter One!", to #notes-1 the second "Notes"), as the Markdown's
// own links expect.
func ImportDocument(src string, asset func(name string) ([]byte, bool)) (*bundle.Bundle, error) {
	return importText(src, asset, true)
}

func importText(src string, asset assets.ReadFunc, document bool) (*bundle.Bundle, error) {
	fm, body := frontMatter(src)
	marp := fm["marp"] == "true" && !document
	slides := !document && (marp || mdtext.UsesSlides(body) || fm["kind"] == "slides" || fm["slide-level"] != "" ||
		fm["headingdivider"] != "")
	kind := "document"
	if slides {
		kind = "slides"
	}
	b := bundle.New(kind)
	b.Meta.Title, b.Meta.Author, b.Meta.Date, b.Meta.Lang = fm["title"], fm["author"], fm["date"], fm["lang"]
	b.Meta.Bibliography, b.Meta.CSL = fm["bibliography"], fm["csl"]
	for _, k := range []string{"slide-level", "headingdivider"} {
		if n, err := strconv.Atoi(fm[k]); err == nil && n > 0 {
			b.Meta.SlideLevel = n
		}
	}
	if marp && b.Meta.SlideLevel == 0 {
		b.Meta.SlideLevel = -1 // Marp breaks at --- only
	}
	bs := Blocks(body, slides)
	if slides && !marp && b.Meta.Title != "" && !hasTitleSlide(bs) {
		bs = append(titleSlide(b.Meta), bs...)
	}
	if document {
		unpaused(bs)
		githubIDs(bs)
	}
	assets.Gather(bs, asset, b.Files)
	entries(bs)
	b.Content = djot.Write(bs)
	b.Reparse()
	return b, nil
}

// githubIDs gives each heading without an id of its own the anchor
// GitHub gives it: its text in lower case, letters, digits, marks, -
// and _ kept, spaces as -, the rest left out; a repeated one numbered
// (-1, -2…).
func githubIDs(bs []*model.Block) {
	seen := map[string]bool{}
	model.Walk(bs, func(b, _ *model.Block) bool {
		if b.Attr.ID != "" {
			seen[b.Attr.ID] = true
		}
		return true
	})
	model.Walk(bs, func(b, _ *model.Block) bool {
		if b.Kind != model.Heading || b.Attr.ID != "" {
			return true
		}
		var id strings.Builder
		for _, r := range strings.TrimSpace(model.PlainText(b.Inlines)) {
			switch {
			case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '-' || r == '_':
				id.WriteRune(unicode.ToLower(r))
			case r == ' ':
				id.WriteByte('-')
			}
		}
		base := cmp.Or(id.String(), "heading")
		out := base
		for i := 1; seen[out]; i++ {
			out = base + "-" + strconv.Itoa(i)
		}
		seen[out] = true
		b.Attr.ID = out
		return true
	})
}

// unpaused makes a pause a paragraph of its text again: in a document
// ". . ." is a line of the story.
func unpaused(bs []*model.Block) {
	model.Walk(bs, func(b, _ *model.Block) bool {
		if b.Kind == model.Pause {
			*b = model.Block{Kind: model.Para, Inlines: []model.Inline{model.T(". . .")}}
		}
		return true
	})
}

// entries puts the paragraphs that start with cite.EntryMark (the
// bibliography cite.Render writes) in the Bibliography style, their
// hanging indent's (biblio.BibliographyStyle), the mark taken off.
func entries(bs []*model.Block) {
	model.Walk(bs, func(b, _ *model.Block) bool {
		if b.Kind != model.Para || len(b.Inlines) == 0 || b.Inlines[0].Kind != model.Text ||
			!strings.HasPrefix(b.Inlines[0].Text, cite.EntryMark) {
			return true
		}
		b.Inlines[0].Text = strings.TrimPrefix(b.Inlines[0].Text, cite.EntryMark)
		if b.Inlines[0].Text == "" {
			b.Inlines = b.Inlines[1:]
		}
		b.Attr.Classes = append([]string{"Bibliography"}, b.Attr.Classes...)
		return false
	})
}

// Blocks reads Markdown (without front matter) into blocks; slides makes
// HTML comments speaker notes.
func Blocks(src string, slides bool) []*model.Block {
	bs := mdtext.Parse(src, mdtext.Options{Slides: slides}).Blocks
	for _, b := range bs {
		b.Src = model.Range{}
	}
	return bs
}

// hasTitleSlide reports whether a deck has its title slide already (a
// heading on the Title master, as InQuire writes it).
func hasTitleSlide(bs []*model.Block) bool {
	for _, bl := range bs {
		if bl.Kind == model.Heading && bl.Attr.Get("master") == "Title" {
			return true
		}
	}
	return false
}

// titleSlide is pandoc's title slide from the metadata.
func titleSlide(m bundle.Meta) []*model.Block {
	h := &model.Block{Kind: model.Heading, Level: 1, Inlines: []model.Inline{model.T(m.Title)}}
	h.Attr.Set("master", "Title")
	out := []*model.Block{h}
	var by []string
	for _, s := range []string{m.Author, m.Date} {
		if s != "" {
			by = append(by, s)
		}
	}
	if len(by) > 0 {
		out = append(out, &model.Block{Kind: model.Para, Inlines: []model.Inline{model.T(strings.Join(by, " · "))}})
	}
	return out
}

// frontMatter reads a leading YAML-style block between --- lines: flat
// key: value pairs, and lists of values joined by ", ". Keys are lower
// case.
func frontMatter(src string) (map[string]string, string) {
	fm := map[string]string{}
	src = strings.TrimPrefix(src, "\ufeff")
	if !strings.HasPrefix(src, "---\n") && !strings.HasPrefix(src, "---\r\n") {
		return fm, src
	}
	lines := strings.SplitAfter(src, "\n")
	end := -1
	for i := 1; i < len(lines); i++ {
		if t := strings.TrimSpace(lines[i]); t == "---" || t == "..." {
			end = i
			break
		}
	}
	if end < 0 {
		return fm, src
	}
	key := ""
	for _, l := range lines[1:end] {
		t := strings.TrimRight(l, "\r\n")
		if item, ok := strings.CutPrefix(strings.TrimSpace(t), "- "); ok && key != "" {
			v := unquote(item)
			if fm[key] != "" {
				v = fm[key] + ", " + v
			}
			fm[key] = v
			continue
		}
		k, v, ok := strings.Cut(t, ":")
		if !ok || strings.HasPrefix(t, " ") || strings.HasPrefix(t, "#") {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(k))
		fm[key] = unquote(strings.TrimSpace(v))
	}
	return fm, strings.Join(lines[end+1:], "")
}

func unquote(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		if u, err := strconv.Unquote(s); err == nil {
			return u
		}
		return s[1 : len(s)-1]
	}
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'")
	}
	return s
}
