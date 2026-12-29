// Package formats is InQuire's format registry (docs/DESIGN.md §14.1):
// every reader and writer of the content model in one table, looked up
// by name, extension or MIME type. Other programs (Lexington, Accolade)
// convert through it instead of running pandoc or Calibre:
//
//	b, err := formats.ReadFile("in.docx", formats.Options{})
//	err = formats.WriteFile(b, "out.md", formats.Options{})
//
// or, without files, Lookup("rtf") and its Read/Write on streams.
package formats

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"github.com/LaPingvino/inquire/sile"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/assets"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/pdfread"
	"github.com/LaPingvino/inquire/render"
)

// Options are how a format is read or written. The zero value reads
// without the files beside the input and writes without the files
// beside the output; ReadFile and WriteFile fill those in from the
// path.
type Options struct {
	// Passthrough keeps an office file's package for a faithful
	// export (DOCX, ODT; docs/DESIGN.md §7).
	Passthrough bool
	// ShowChanges shows tracked changes and comments in the output
	// instead of accepting the changes and leaving comments out.
	ShowChanges bool
	// Portable writes Markdown for other tools (GitHub, pandoc)
	// instead of the twin of .dj: changes accepted (unless ShowChanges),
	// styles and ids left out, fields filled in, the bibliography
	// listed, the metadata as YAML.
	Portable bool
	// TargetLang is the language a translation goes into (XLIFF out:
	// its trgLang); "" leaves it to the translator's tool.
	TargetLang string
	// ReadAsset gives a file the input names by a relative path (the
	// pictures of Markdown, HTML, LaTeX); nil: none are read.
	ReadAsset func(name string) ([]byte, bool)
	// WriteAsset takes a file the output names (the assets/… pictures
	// of Markdown and LaTeX) and gives the address the output should
	// name it by: "" keeps name; a data: URI or another folder is fine.
	// nil: the files are left out and the output names them as they
	// are.
	WriteAsset func(name string, data []byte) (string, error)
	// DropFrames are the regions (header, footer, margin, all) whose
	// frames ODT and DOCX leave out, their text with them, said to Warn:
	// for an editor reflowing the text, who would delete them by hand. A
	// running page frame in a band counts as that band's.
	DropFrames []string
	// Warn hears what a writer loses of this document (the limits its
	// format's Lossy list names, as they apply): convert says them.
	// nil: not said.
	Warn func(loss string)
	// Braille is how BRF out is typeset (docs/BRAILLE.md).
	Braille BrailleOptions
	// Stream, Resident and Memory are PDF out's writing mode and
	// resident budget (render.Options): streaming flushes each page
	// as it is finished, in bounded memory, the same bytes; neither
	// set, the estimate chooses against the budget.
	Stream, Resident bool
	Memory           int64
	// MemoryReport, if set, is told how a PDF was written and what
	// it was expected to cost (render.MemoryReport).
	MemoryReport func(render.MemoryReport)
	// OCR reads a scanned PDF's pages (pdfread.OCR; a StructuredOCR's
	// evidence is used as it stands). Nil: no OCR — a conversion
	// never silently starts OCRing image pages. A caller that wants
	// scans read passes pdfread.PreferredOCR(model, lang) (the
	// installed tesseract where it has the language, else tompouce
	// with the supplied model); InQuire embeds no model
	// (docs/OCR.md).
	OCR pdfread.OCR
}

// BrailleOptions are BRF out's settings: the language and grade of
// its table, and the page's size in cells. Zero values: the
// document's language, grade 1 (German grade 0 letters), 40 cells a
// line, 25 lines a page.
type BrailleOptions struct {
	Lang  string // "cs", "nl", "ja-tenji", …; "" = the document's
	Grade int    // 0/1 uncontracted; contracted grades are refused, not approximated
	Cells int    // cells a line
	Lines int    // lines a page, the page-number line among them
}

// warn says each loss to opt.Warn.
func (opt Options) warn(losses []string) {
	if opt.Warn == nil {
		return
	}
	for _, l := range losses {
		opt.Warn(l)
	}
}

// SetGenerator names the program that writes Word and OpenDocument
// files through the registry, as they name their maker ("InQuire" by
// default; Lexington and Accolade set their own).
func SetGenerator(name string) { office.Generator = name }

// ReadFunc reads a format into a bundle.
type ReadFunc func(r io.ReaderAt, size int64, opt Options) (*bundle.Bundle, error)

// WriteFunc writes a bundle in a format.
type WriteFunc func(b *bundle.Bundle, w io.Writer, opt Options) error

// Format is one format InQuire reads or writes.
type Format struct {
	Name       string   // "rtf", "docx", "markdown", …: what --from/--to take
	Title      string   // "Rich Text Format"
	Extensions []string // ".rtf", the first the usual one
	MIME       string
	Read       ReadFunc  // nil: write only
	Write      WriteFunc // nil: read only
	// Lossy are what the format cannot carry, for a warning.
	Lossy []string
}

// CanRead reports whether InQuire reads the format.
func (f Format) CanRead() bool { return f.Read != nil }

// CanWrite reports whether InQuire writes the format.
func (f Format) CanWrite() bool { return f.Write != nil }

var registry []Format

// Register adds a format; a second format of the same name replaces the
// first. Extensions and MIME types go to the first format that names
// them, so a later one may add a name only.
func Register(f Format) {
	if !nativeDiagrams[f.Name] { // diagram blocks as pictures of them, read back from the pictures
		if f.Write != nil {
			f.Write = drawnDiagrams(f.Name, f.Write)
			if !keepsDiagrams[f.Name] {
				f.Lossy = append(slices.Clip(f.Lossy), diagramLoss)
			}
		}
		if f.Read != nil {
			f.Read = restoredDiagrams(f.Read)
		}
	}
	for i := range registry {
		if registry[i].Name == f.Name {
			registry[i] = f
			return
		}
	}
	registry = append(registry, f)
}

// All are the formats, by name.
func All() []Format {
	out := slices.Clone(registry)
	slices.SortFunc(out, func(a, b Format) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// Lookup finds a format by name, else by extension (with or without
// its dot), else by MIME type; case is ignored.
func Lookup(name string) (Format, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, f := range registry {
		if f.Name == name {
			return f, true
		}
	}
	if f, ok := ByExtension(name); ok {
		return f, true
	}
	return ByMIME(name)
}

// ByExtension finds the format of an extension: ".rtf" or "rtf".
func ByExtension(ext string) (Format, bool) {
	ext = strings.ToLower(ext)
	if ext == "" {
		return Format{}, false
	}
	if ext[0] != '.' {
		ext = "." + ext
	}
	for _, f := range registry {
		if slices.Contains(f.Extensions, ext) {
			return f, true
		}
	}
	return Format{}, false
}

// ByMIME finds the format of a MIME type (parameters ignored).
func ByMIME(mime string) (Format, bool) {
	mime, _, _ = strings.Cut(strings.ToLower(mime), ";")
	mime = strings.TrimSpace(mime)
	if mime == "" {
		return Format{}, false
	}
	for _, f := range registry {
		if f.MIME == mime {
			return f, true
		}
	}
	return Format{}, false
}

// ForPath is the format of a file by its extension.
func ForPath(path string) (Format, bool) {
	ext := filepath.Ext(path)
	if strings.EqualFold(ext, ".gz") { // a compressed file: .sla.gz
		if f, ok := ByExtension(filepath.Ext(strings.TrimSuffix(path, ext)) + ext); ok {
			return f, true
		}
	}
	return ByExtension(ext)
}

// IsBundle reports whether a path is an InQuire bundle: a folder (or a
// path without an extension), a .inq zip, a .inqs file, or a .dj or .md
// file.
func IsBundle(path string) bool {
	if st, err := os.Stat(path); err == nil && st.IsDir() {
		return true
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case "", ".dj", ".inq", ".inqs", ".md", ".markdown": // .md: the twin of .dj
		return true
	}
	return false
}

// ReadFile reads a file in the format of its extension; a bundle (a
// folder, .inq or .dj) is loaded as one. Pictures the file names are
// read from its folder unless opt.ReadAsset is set.
func ReadFile(path string, opt Options) (*bundle.Bundle, error) {
	if IsBundle(path) {
		return bundle.Load(path)
	}
	f, ok := ForPath(path)
	var data []byte
	if !ok && strings.EqualFold(filepath.Ext(path), ".xml") { // XML is many formats: SILE's by its root
		var err error
		if data, err = os.ReadFile(path); err != nil {
			return nil, err
		}
		if sile.IsXML(data) {
			f, ok = Lookup("sile")
		}
	}
	if !ok || !f.CanRead() {
		return nil, fmt.Errorf("cannot read %s files", strings.ToLower(filepath.Ext(path)))
	}
	if data == nil {
		var err error
		if data, err = os.ReadFile(path); err != nil {
			return nil, err
		}
	}
	if opt.ReadAsset == nil {
		opt.ReadAsset = assets.Beside(filepath.Dir(path))
	}
	return f.Read(bytes.NewReader(data), int64(len(data)), opt)
}

// WriteFile writes a bundle in the format of path's extension, only once
// it is made; a folder, .inq or .dj path saves a bundle. Pictures the
// output names go beside it unless opt.WriteAsset is set.
func WriteFile(b *bundle.Bundle, path string, opt Options) error {
	if IsBundle(path) && (!opt.Portable || bundle.DialectOf(path) != bundle.Markdown) {
		if st, err := os.Stat(path); err == nil && !st.IsDir() && filepath.Ext(path) == "" {
			return fmt.Errorf("%s is a file, not a bundle folder", path)
		}
		return b.SaveAs(path, bundle.FormOf(path))
	}
	f, ok := ForPath(path)
	if !ok || !f.CanWrite() {
		return fmt.Errorf("cannot write %s files (yet)", strings.ToLower(filepath.Ext(path)))
	}
	if opt.WriteAsset == nil {
		into := assets.Into(filepath.Dir(path))
		opt.WriteAsset = func(name string, data []byte) (string, error) { return "", into(name, data) }
	}
	// written to a file beside the output and renamed over it once
	// made: the output is only ever the whole of it, and a long PDF
	// streams to disk instead of being held whole
	tmp, err := os.CreateTemp(filepath.Dir(path), ".inquire-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // (gone once renamed)
	if opt.Warn != nil && !carriesSpans[f.Name] && docSpans(b) {
		opt.Warn("table cell spans: " + f.Title + " has no spans (a spanned cell is written as its own, its covered cells empty)")
	}
	var out io.Writer = tmp
	var z *gzip.Writer
	if strings.EqualFold(filepath.Ext(path), ".gz") { // .sla.gz: compressed as its extension says
		z = gzip.NewWriter(tmp)
		out = z
	}
	if err := f.Write(b, out, opt); err != nil {
		tmp.Close()
		return err
	}
	if z != nil {
		if err := z.Close(); err != nil {
			tmp.Close()
			return err
		}
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Convert reads in and writes out, each by its extension.
func Convert(in, out string, opt Options) error {
	b, err := ReadFile(in, opt)
	if err != nil {
		return err
	}
	return WriteFile(b, out, opt)
}

// carriesSpans are the formats whose tables have cell spans of their
// own (HTML and EPUB's XHTML, Word's gridSpan/vMerge, OpenDocument's
// spanned cells, tbl's s and ^).
var carriesSpans = map[string]bool{"html": true, "epub": true, "docx": true, "odt": true, "man": true, "pdf": true}

// docSpans reports whether the document has a table with a spanned cell.
func docSpans(b *bundle.Bundle) bool {
	found := false
	if b.Doc != nil {
		model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
			found = found || bl.HasSpans()
			return !found
		})
	}
	return found
}

// handOut hands the bundle's assets/ files to opt.WriteAsset; when it
// gives some another address, the document written is a copy that names
// them so.
func handOut(b *bundle.Bundle, opt Options) (*bundle.Bundle, error) {
	if opt.WriteAsset == nil {
		return b, nil
	}
	var names []string
	named := map[string]bool{} // pictures a .md or .dj names beside it
	model.WalkInlines(b.Doc.Blocks, func(in *model.Inline) {
		if in.Kind == model.Image {
			named[in.URL] = true
		}
	})
	for _, name := range b.DiagramFiles(func(name string) ([]byte, bool) { data, ok := b.Files[name]; return data, ok }) {
		named[name] = true // the diagrams' specs and style sheets
	}
	for name := range b.Files {
		if strings.HasPrefix(name, "assets/") || named[name] && bundle.Inside(name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	moved := map[string]string{}
	for _, name := range names {
		ref, err := opt.WriteAsset(name, b.Files[name])
		if err != nil {
			return nil, err
		}
		if ref != "" && ref != name {
			moved[name] = ref
		}
	}
	if len(moved) == 0 {
		return b, nil
	}
	nb := *b
	nb.Doc = &model.Doc{Blocks: model.CloneBlocks(b.Doc.Blocks)}
	model.WalkInlines(nb.Doc.Blocks, func(in *model.Inline) {
		if to, ok := moved[in.URL]; ok && (in.Kind == model.Image || in.Kind == model.Link) {
			in.URL = to
		}
	})
	return &nb, nil
}

// CanWritePath reports whether WriteFile can write path.
func CanWritePath(path string) bool {
	if IsBundle(path) {
		return true
	}
	f, ok := ForPath(path)
	return ok && f.CanWrite()
}
