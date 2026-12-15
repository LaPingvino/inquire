package markdown

import (
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/mdtext"
	"github.com/LaPingvino/inquire/model"
)

// WriteOptions are how a document is written as Markdown.
type WriteOptions struct {
	// Attributes keeps every attribute: a paragraph's style and id on
	// an attribute line over it ({.Style #id}), a span's as
	// [text]{.Style}. Without it the Markdown is portable (CommonMark
	// with pandoc's extensions) and only headings, divs, pictures and
	// links keep theirs.
	Attributes bool
	// ShowChanges writes tracked changes and comments as CriticMarkup
	// ({++ ++}, {-- --}, {>> <<}) instead of accepting the changes and
	// leaving comments out.
	ShowChanges bool
}

// Write writes a document as Markdown: CommonMark with pandoc's
// extensions where the content needs them (footnotes, pipe tables,
// fenced divs, heading and picture attributes, ~sub~ and ^super^, raw
// blocks), the metadata as YAML front matter. The pictures it names are
// the bundle's assets/… paths; the registry hands them out beside the
// file.
func Write(b *bundle.Bundle, w io.Writer, opt WriteOptions) error {
	mw := &mdWriter{b: b, opt: opt}
	var out strings.Builder
	out.WriteString(mw.front())
	bs := b.Doc.Blocks
	if b.Meta.Slides() {
		bs = mw.skipTitleSlide(bs)
	}
	out.WriteString(mdtext.WriteWith(bs, mdtext.WriteOptions{Attributes: opt.Attributes, ShowChanges: opt.ShowChanges, Field: b.Field}))
	_, err := io.WriteString(w, out.String())
	return err
}

type mdWriter struct {
	b   *bundle.Bundle
	opt WriteOptions
}

// front is the YAML front matter ("" when there is no metadata).
func (mw *mdWriter) front() string {
	m := mw.b.Meta
	var lines []string
	add := func(k, v string) {
		if v != "" {
			lines = append(lines, k+": "+yamlString(v))
		}
	}
	add("title", m.Title)
	add("author", m.Author)
	add("date", m.Date)
	add("lang", m.Lang)
	add("bibliography", m.Bibliography) // pandoc --citeproc reads [@key] with these
	add("csl", m.CSL)
	add("diagram-style", m.DiagramStyle)
	add("nocite", m.Nocite)
	add("bibliography-title", m.BibliographyTitle)
	add("bibliography-entry-style", m.BibliographyEntryStyle)
	add("title-case", m.TitleCase)
	if m.Slides() {
		switch {
		case m.SlideLevel > 0:
			lines = append(lines, "slide-level: "+strconv.Itoa(m.SlideLevel))
		case m.SlideLevel < 0:
			lines = append(lines, "marp: true")
		default:
			lines = append(lines, "kind: slides")
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return "---\n" + strings.Join(lines, "\n") + "\n---\n\n"
}

// yamlString is a value for the front matter, quoted when YAML would
// read it otherwise.
func yamlString(s string) string {
	if yamlPlain.MatchString(s) && !strings.Contains(s, ": ") && !strings.Contains(s, " #") {
		return s
	}
	return strconv.Quote(s)
}

var yamlPlain = regexp.MustCompile(`^[\p{L}\p{N}(][^\n"']*[^\s:]$|^[\p{L}\p{N}]$`)

// skipTitleSlide leaves out the title slide the reader makes from the
// metadata (the front matter says it again).
func (mw *mdWriter) skipTitleSlide(bs []*model.Block) []*model.Block {
	m := mw.b.Meta
	if len(bs) == 0 || m.Title == "" || bs[0].Kind != model.Heading || bs[0].Attr.Get("master") != "Title" ||
		model.PlainText(bs[0].Inlines) != m.Title {
		return bs
	}
	bs = bs[1:]
	var by []string
	for _, s := range []string{m.Author, m.Date} {
		if s != "" {
			by = append(by, s)
		}
	}
	if len(bs) > 0 && len(by) > 0 && bs[0].Kind == model.Para && model.PlainText(bs[0].Inlines) == strings.Join(by, " · ") {
		bs = bs[1:]
	}
	return bs
}
