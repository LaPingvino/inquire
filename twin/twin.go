// Package twin is the small, stable API for a text editor in front of
// InQuire (Accolade's Markdown editor, a preview): a document's text in
// Djot (.dj) or in its Markdown twin (.md) — the same content spelled
// two ways — converted between the two without loss, and rendered
// through the format registry (PDF, HTML, DOCX…). Text in, text or
// bytes out; no files, no cgo, wasm-safe.
package twin

import (
	"fmt"
	"io"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/check"
	"github.com/LaPingvino/inquire/formats"
)

// Dialect is how a text is spelled.
type Dialect = bundle.Dialect

// The dialects.
const (
	Djot     = bundle.Djot
	Markdown = bundle.Markdown
)

// DialectOf is the dialect a file name asks for: .md and .markdown are
// Markdown, anything else Djot.
func DialectOf(name string) Dialect { return bundle.DialectOf(name) }

// Open reads a document's text (front matter and content) in a dialect.
func Open(text string, d Dialect) (*bundle.Bundle, error) { return bundle.ParseAs(text, d) }

// Convert respells a document's text in another dialect: the same
// blocks, front matter kept (Markdown's YAML becomes TOML in Djot).
// Text already in the canonical spelling comes back byte for byte after
// a conversion there and back.
func Convert(text string, from, to Dialect) (string, error) {
	b, err := Open(text, from)
	if err != nil {
		return "", err
	}
	if from == to {
		return text, nil
	}
	b.SetDialect(to)
	return b.Text(), nil
}

// ToMarkdown is a .dj text as its .md twin.
func ToMarkdown(dj string) (string, error) { return Convert(dj, Djot, Markdown) }

// ToDjot is a .md text as its .dj twin.
func ToDjot(md string) (string, error) { return Convert(md, Markdown, Djot) }

// Options are how Render writes.
type Options struct {
	// ReadAsset gives a file the text names (a picture, the
	// bibliography) by its relative path; nil: none.
	ReadAsset func(name string) ([]byte, bool)
	// ShowChanges shows tracked changes and comments instead of
	// accepting them.
	ShowChanges bool
}

// Render writes a document's text in a format of the registry, named
// ("pdf", "html", "docx", "epub"…) or by extension (".pdf").
func Render(text string, d Dialect, format string, w io.Writer, opt Options) error {
	b, err := Open(text, d)
	if err != nil {
		return err
	}
	if opt.ReadAsset != nil {
		b.ReadAssets(opt.ReadAsset)
	}
	f, ok := formats.Lookup(strings.ToLower(format))
	if !ok {
		f, ok = formats.ByExtension(format)
	}
	if !ok || !f.CanWrite() {
		return fmt.Errorf("twin: cannot write %q", format)
	}
	return f.Write(b, w, formats.Options{ShowChanges: opt.ShowChanges})
}

// Problem is one thing check finds in a document.
type Problem = check.Problem

// Check is what is wrong or doubtful in a document's text: ids, styles,
// fields, notes, links, marks spelled in the other dialect.
func Check(text string, d Dialect) ([]Problem, error) {
	b, err := Open(text, d)
	if err != nil {
		return nil, err
	}
	return check.Run(b), nil
}
