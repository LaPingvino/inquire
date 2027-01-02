package formats

import (
	"errors"
	"fmt"
	"github.com/LaPingvino/inquire/internal/metaview"
	"github.com/LaPingvino/inquire/internal/office"
	"io"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/LaPingvino/inquire/beamer"
	"github.com/LaPingvino/inquire/biblio"
	"github.com/LaPingvino/inquire/braille"
	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/doc"
	"github.com/LaPingvino/inquire/epub"
	"github.com/LaPingvino/inquire/fb2"
	"github.com/LaPingvino/inquire/html"
	"github.com/LaPingvino/inquire/images"
	"github.com/LaPingvino/inquire/latex"
	"github.com/LaPingvino/inquire/markdown"
	"github.com/LaPingvino/inquire/metafile"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/odf"
	"github.com/LaPingvino/inquire/odp"
	"github.com/LaPingvino/inquire/ooxml"
	"github.com/LaPingvino/inquire/pdfread"
	"github.com/LaPingvino/inquire/plaintext"
	"github.com/LaPingvino/inquire/pptx"
	"github.com/LaPingvino/inquire/render"
	"github.com/LaPingvino/inquire/roff"
	"github.com/LaPingvino/inquire/rtf"
	"github.com/LaPingvino/inquire/sile"
	"github.com/LaPingvino/inquire/sla"
	"github.com/LaPingvino/inquire/xliff"
)

// The built-in formats, one line each; the read and write functions
// that adapt a package to the registry's shape follow, by format.
//
//nolint:lll // one line a format
func init() {
	Register(Format{Name: "inquire", Title: "InQuire single file", Extensions: []string{".dj"}, MIME: "text/x-inquire", Read: readDj, Write: writeDj})
	Register(Format{Name: "inq", Title: "InQuire bundle, zipped", Extensions: []string{".inq"}, MIME: "application/x-inquire+zip", Read: readInq, Write: writeInq})
	Register(Format{Name: "inqs", Title: "InQuire bundle as one s-expression (the whole bundle, files embedded)", Extensions: []string{".inqs"}, MIME: "text/x-inquire-sexpr", Read: readInqs, Write: writeInqs})
	Register(Format{Name: "markdown", Title: "Markdown: the twin of .dj (CommonMark, pandoc's extensions)", Extensions: []string{".md", ".markdown"}, MIME: "text/markdown", Read: readMarkdown, Write: writeMarkdown})
	Register(Format{Name: "html", Title: "HTML (one XHTML5 file)", Extensions: []string{".html", ".htm", ".xhtml"}, MIME: "text/html", Read: readHTML, Write: flat("HTML", false, tocWritten(false, titled(viewed(biblio.Resolve, false, writeHTML))))})
	Register(Format{Name: "epub", Title: "EPUB 3 (reads EPUB 2)", Extensions: []string{".epub"}, MIME: "application/epub+zip", Read: readEPUB, Write: flat("EPUB", false, tocWritten(false, viewed(biblio.Resolve, false, writeEPUB)))})
	Register(Format{Name: "fb2", Title: "FictionBook 2", Extensions: []string{".fb2"}, MIME: "application/x-fictionbook+xml", Read: readFB2, Write: flat("FictionBook", false, tocWritten(false, viewed(biblio.Resolve, false, writeFB2)))})
	Register(Format{Name: "docx", Title: "Word (OOXML)", Extensions: []string{".docx"}, MIME: "application/vnd.openxmlformats-officedocument.wordprocessingml.document", Read: readDOCX, Write: coverKept(inFlow(titled(viewed(biblio.ResolveWord, true, writeDOCX)))), Lossy: lossyDOCX})
	Register(Format{Name: "odt", Title: "OpenDocument text", Extensions: []string{".odt"}, MIME: "application/vnd.oasis.opendocument.text", Read: readODT, Write: coverKept(inFlow(titled(viewed(biblio.Resolve, true, writeODT)))), Lossy: lossyODT})
	Register(Format{Name: "pptx", Title: "PowerPoint (OOXML)", Extensions: []string{".pptx"}, MIME: "application/vnd.openxmlformats-officedocument.presentationml.presentation", Read: readPPTX, Write: flat("PPTX", false, tocWritten(false, viewed(biblio.Resolve, true, writePPTX)))})
	Register(Format{Name: "odp", Title: "OpenDocument presentation", Extensions: []string{".odp"}, MIME: "application/vnd.oasis.opendocument.presentation", Read: readODP, Write: flat("ODP", false, tocWritten(false, viewed(biblio.Resolve, true, writeODP)))})
	Register(Format{Name: "latex", Title: "LaTeX (Beamer for slides)", Extensions: []string{".tex", ".latex"}, MIME: "application/x-tex", Read: readLaTeX, Write: flat("LaTeX", false, viewed(biblio.KeepLaTeX, false, writeLaTeX))})
	Register(Format{Name: "beamer", Title: "Beamer slides (LaTeX)", Read: readBeamer, Write: flat("Beamer", false, tocWritten(false, viewed(biblio.KeepLaTeX, false, writeBeamer)))})
	Register(Format{Name: "rtf", Title: "Rich Text Format", Extensions: []string{".rtf"}, MIME: "application/rtf", Read: readRTF, Write: flat("RTF", false, tocWritten(true, inFlow(titled(viewed(biblio.Resolve, true, writeRTF))))), Lossy: lossyRTF})
	Register(Format{Name: "doc", Title: "Word 97–2003", Extensions: []string{".doc"}, MIME: "application/msword", Read: readDoc, Write: flat(".doc", false, tocWritten(true, inFlow(titled(viewed(biblio.Resolve, true, writeDoc))))), Lossy: lossyDoc})
	Register(Format{Name: "pdf", Title: "PDF (reads tagged PDFs by their structure, others by how they look)", Extensions: []string{".pdf"}, MIME: "application/pdf", Read: readPDF, Write: writePDF, Lossy: lossyPDF})
	Register(Format{Name: "sla", Title: "Scribus 1.6", Extensions: []string{".sla", ".sla.gz"}, MIME: "application/vnd.scribus", Read: readSLA, Write: flat("Scribus", true, tocWritten(true, writeSLA)), Lossy: lossySLA})
	Register(Format{Name: "sile", Title: "SILE (SIL)", Extensions: []string{".sil"}, MIME: "text/x-sile", Read: readSILE, Write: flat("SILE", false, tocWritten(true, inFlow(titled(viewed(biblio.Resolve, true, writeSILE))))), Lossy: lossySILE})
	Register(Format{Name: "xliff", Title: "XLIFF 2.1 (for translation)", Extensions: []string{".xlf", ".xliff"}, MIME: "application/xliff+xml", Read: readXLIFF, Write: writeXLIFF, Lossy: lossyXLIFF})
	Register(Format{Name: "text", Title: "Plain text", Extensions: []string{".txt"}, MIME: "text/plain", Write: tocWritten(false, viewed(biblio.Resolve, false, writeText))})
	// BRF paginates itself and writes its own TOC (with braille page
	// numbers), so no tocWritten: the toc div is read by the writer.
	Register(Format{Name: "brf", Title: "Braille (BRF, grade 1)", Extensions: []string{".brf"}, MIME: "text/plain", Write: viewed(biblio.Resolve, true, writeBRF), Lossy: lossyBRF})
	Register(Format{Name: "man", Title: "Man page (groff -man; reads -man and -mdoc pages)", Extensions: []string{".1", ".man", ".roff"}, MIME: "text/troff", Read: readMan, Write: viewed(biblio.Resolve, false, writeMan), Lossy: lossyMan})
}

// viewed is a writer given the document as biblio sets it for its
// kind of format: citations, quotes' sources, lang handed down.
// flat writes b with RGB colours only and no gradients (office.FlatView;
// keepCMYK: CMYK kept, for a format that has it), the losses said.
func flat(format string, keepCMYK bool, w WriteFunc) WriteFunc {
	return func(b *bundle.Bundle, out io.Writer, opt Options) error {
		fb, losses := office.FlatView(b, format, keepCMYK)
		opt.warn(losses)
		return w(fb, out, opt)
	}
}

func viewed(m biblio.Mode, handDown bool, w WriteFunc) WriteFunc {
	return func(b *bundle.Bundle, out io.Writer, opt Options) error {
		return w(biblio.View(b, m, handDown), out, opt)
	}
}

// all reads a stream whole.
func all(r io.ReaderAt, size int64) ([]byte, error) {
	return io.ReadAll(io.NewSectionReader(r, 0, size))
}

func readDj(r io.ReaderAt, size int64, _ Options) (*bundle.Bundle, error) {
	data, err := all(r, size)
	if err != nil {
		return nil, err
	}
	return bundle.Parse(string(data))
}

func writeDj(b *bundle.Bundle, w io.Writer, _ Options) error {
	_, err := io.WriteString(w, b.TextIn(bundle.Djot))
	return err
}

func readInq(r io.ReaderAt, size int64, _ Options) (*bundle.Bundle, error) {
	return bundle.ReadZip(r, size)
}

func writeInq(b *bundle.Bundle, w io.Writer, _ Options) error { return b.WriteZip(w) }

// readInqs reads a .inqs file: the whole bundle, its files embedded.
func readInqs(r io.ReaderAt, size int64, _ Options) (*bundle.Bundle, error) {
	data, err := all(r, size)
	if err != nil {
		return nil, err
	}
	return bundle.ParseInqs(string(data))
}

// writeInqs writes the bundle as it is (no view of it), files embedded.
func writeInqs(b *bundle.Bundle, w io.Writer, _ Options) error {
	_, err := io.WriteString(w, b.Inqs(bundle.Embedded))
	return err
}

func writePortable(b *bundle.Bundle, w io.Writer, opt Options) error {
	b, err := handOut(b, opt)
	if err != nil {
		return err
	}
	return markdown.Write(b, w, markdown.WriteOptions{ShowChanges: opt.ShowChanges})
}

// readMarkdown reads a .md file: the Markdown twin of a .dj, pictures
// it names read through opt.ReadAsset (by the name it gives them).
func readMarkdown(r io.ReaderAt, size int64, opt Options) (*bundle.Bundle, error) {
	data, err := all(r, size)
	if err != nil {
		return nil, err
	}
	b, err := bundle.ParseAs(string(data), bundle.Markdown)
	if err != nil {
		return nil, err
	}
	if opt.ReadAsset != nil {
		b.ReadAssets(opt.ReadAsset)
	}
	return b, nil
}

// writeMarkdown writes the Markdown twin: everything a .dj would say;
// with opt.Portable, Markdown for other tools.
func writeMarkdown(b *bundle.Bundle, w io.Writer, opt Options) error {
	if opt.Portable {
		return viewed(biblio.Keep, false, writePortable)(b, w, opt)
	}
	b, err := handOut(b, opt)
	if err != nil {
		return err
	}
	_, err = io.WriteString(w, b.TextIn(bundle.Markdown))
	return err
}

func readHTML(r io.ReaderAt, size int64, opt Options) (*bundle.Bundle, error) {
	return html.Read(r, size, html.ReadOptions{Asset: opt.ReadAsset})
}

func writeText(b *bundle.Bundle, w io.Writer, opt Options) error {
	return plaintext.Write(b, w, plaintext.Options{ShowChanges: opt.ShowChanges})
}

// lossyBRF: what a braille book cannot carry of a document.
var lossyBRF = []string{
	"pictures: their alt text only",
	"table layout: rows of cells, no braille table layout yet",
	"colour and style beyond emphasis",
	"diagram blocks: their caption only",
	"raw content for other formats",
}

func writeBRF(b *bundle.Bundle, w io.Writer, opt Options) error {
	return braille.Write(b, w, braille.Options{
		Lang: opt.Braille.Lang, Grade: opt.Braille.Grade,
		Cells: opt.Braille.Cells, Lines: opt.Braille.Lines,
		ShowChanges: opt.ShowChanges, Warn: opt.Warn,
	})
}

// lossyMan: what a man page cannot carry of a document.
var lossyMan = []string{
	"styles (a man page has none of its own: sections, paragraphs, lists, quotes and tables only)",
	"pictures (their alt text is kept)",
	"table cell styles (the table is set with tbl; its spans are tbl's own)",
	"footnote places (the notes are gathered at the end, under FOOTNOTES)",
	"tracked changes (accepted) and comments",
}

func readMan(r io.ReaderAt, size int64, _ Options) (*bundle.Bundle, error) { return roff.Read(r, size) }

func writeMan(b *bundle.Bundle, w io.Writer, opt Options) error {
	return roff.Write(b, w, roff.Options{ShowChanges: opt.ShowChanges})
}

func writeHTML(b *bundle.Bundle, w io.Writer, opt Options) error {
	opt.warn(office.BookLosses(b, "HTML"))
	return html.Write(b, w, html.Options{ShowChanges: opt.ShowChanges})
}

func readEPUB(r io.ReaderAt, size int64, _ Options) (*bundle.Bundle, error) {
	return epub.Read(r, size)
}

func writeEPUB(b *bundle.Bundle, w io.Writer, opt Options) error {
	opt.warn(office.BookLosses(b, "EPUB"))
	return epub.Write(b, w, epub.Options{ShowChanges: opt.ShowChanges})
}

func readFB2(r io.ReaderAt, size int64, _ Options) (*bundle.Bundle, error) { return fb2.Read(r, size) }

func writeFB2(b *bundle.Bundle, w io.Writer, opt Options) error {
	return fb2.Write(b, w, fb2.Options{ShowChanges: opt.ShowChanges})
}

func readDOCX(r io.ReaderAt, size int64, opt Options) (*bundle.Bundle, error) {
	data, err := all(r, size)
	if err != nil {
		return nil, err
	}
	b, err := ooxml.Read(data, ooxml.Options{Passthrough: opt.Passthrough})
	if err == nil {
		readLinked(b, opt.ReadAsset)
	}
	return b, err
}

func writeDOCX(b *bundle.Bundle, w io.Writer, opt Options) error {
	b = dropFrames(b, opt)
	opt.warn(ooxml.WriteLosses(b))
	return ooxml.ExportWarn(b, w, opt.Warn)
}

func readODT(r io.ReaderAt, size int64, opt Options) (*bundle.Bundle, error) {
	data, err := all(r, size)
	if err != nil {
		return nil, err
	}
	b, err := odf.Read(data, odf.Options{Passthrough: opt.Passthrough})
	if err == nil {
		readLinked(b, opt.ReadAsset)
	}
	return b, err
}

// readLinked reads the pictures an office file links rather than embeds,
// from beside it (read, never outside its folder), into the bundle, so
// they are drawn and kept; only what reads as a picture is taken, and a
// picture not found stays a link (check names it).
func readLinked(b *bundle.Bundle, read func(name string) ([]byte, bool)) {
	if read == nil {
		return
	}
	model.WalkInlines(b.Doc.Blocks, func(in *model.Inline) {
		if in.Kind != model.Image || strings.Contains(in.URL, ":") || !bundle.Inside(in.URL) {
			return
		}
		if _, ok := b.Files[in.URL]; ok {
			return
		}
		data, ok := read(in.URL)
		if !ok {
			return
		}
		if _, err := images.Decode(data, in.URL); err == nil || metafile.Drawable(data) != nil {
			b.Files[in.URL] = data
		}
	})
}

func writeODT(b *bundle.Bundle, w io.Writer, opt Options) error {
	b = dropFrames(b, opt)
	opt.warn(odf.WriteLosses(b))
	return odf.ExportWarn(b, w, opt.Warn)
}

func readPPTX(r io.ReaderAt, size int64, opt Options) (*bundle.Bundle, error) {
	data, err := all(r, size)
	if err != nil {
		return nil, err
	}
	b, err := pptx.Read(data)
	if err == nil && !opt.Passthrough {
		dropPassthrough(b)
	}
	return b, err
}

// dropPassthrough leaves out what a reader kept for patching the source
// package.
func dropPassthrough(b *bundle.Bundle) {
	for name := range b.Files {
		if strings.HasPrefix(name, "passthrough/") {
			delete(b.Files, name)
		}
	}
}

// writePPTX patches the imported package when the bundle came from one.
func writePPTX(b *bundle.Bundle, w io.Writer, opt Options) error {
	opt.warn(svgFontLosses(b, "applications without SVG")) // the SVG is kept: only its PNG drawing has the computer's fonts
	return pptx.Export(b, w)
}

func readODP(r io.ReaderAt, size int64, opt Options) (*bundle.Bundle, error) {
	data, err := all(r, size)
	if err != nil {
		return nil, err
	}
	b, err := odp.Read(data)
	if err == nil && !opt.Passthrough {
		dropPassthrough(b)
	}
	return b, err
}

// writeODP patches the imported package when the bundle came from one.
func writeODP(b *bundle.Bundle, w io.Writer, _ Options) error { return odp.Export(b, w) }

func readBeamer(r io.ReaderAt, size int64, opt Options) (*bundle.Bundle, error) {
	data, err := all(r, size)
	if err != nil {
		return nil, err
	}
	return beamer.ImportWith(string(data), opt.ReadAsset)
}

var documentClass = regexp.MustCompile(`\\documentclass\s*(\[[^\]]*\])?\s*\{([^}]*)\}`)

// readLaTeX reads Beamer (LaTeX documents of other classes are not read
// yet: it says so rather than make slides of them).
func readLaTeX(r io.ReaderAt, size int64, opt Options) (*bundle.Bundle, error) {
	data, err := all(r, size)
	if err != nil {
		return nil, err
	}
	if m := documentClass.FindSubmatch(data); m != nil && strings.TrimSpace(string(m[2])) != "beamer" {
		return nil, fmt.Errorf("reading LaTeX of class %s is not built yet (Beamer is)", m[2])
	}
	return beamer.ImportWith(string(data), opt.ReadAsset)
}

func writeBeamer(b *bundle.Bundle, w io.Writer, opt Options) error {
	b, err := handOut(b, opt)
	if err != nil {
		return err
	}
	_, err = io.WriteString(w, beamer.Write(b))
	return err
}

// writeLaTeX is Beamer for slides, else an article.
func writeLaTeX(b *bundle.Bundle, w io.Writer, opt Options) error {
	if b.Meta.Slides() {
		return writeBeamer(b, w, opt)
	}
	b, err := handOut(b, opt)
	if err != nil {
		return err
	}
	return latex.Write(b, w, latex.Options{ShowChanges: opt.ShowChanges})
}

// lossyODT, lossyDOCX: the limits of a frame chain in a word processor
// (docs/DESIGN.md §5), said by convert where they apply (WriteLosses).
var (
	lossyODT  = []string{office.ChainFixedLoss, office.ChainKeptLoss, office.BoxLoss, PictureFitLoss, DropCapLoss, BarcodeLoss}
	lossyDOCX = []string{office.ChainFixedLoss, office.ChainKeptLoss, office.ChainNotesLoss, office.ChainNotesKeptLoss,
		DropCapLoss, BarcodeLoss,
		"a frame placed on a page keeps its place, not its page number (Word anchors it in a paragraph): read back, it goes with its paragraph",
		WeightLoss, office.BoxLoss, PictureFitLoss}
)

// PictureFitLoss is what the office and Scribus writers do with a
// picture's fit and focal point: neither is written, the picture
// stretched to its slot (its mat kept as its paragraph's box).
// DropCapLoss and BarcodeLoss are what the office and Scribus
// writers do with a drop cap and a barcode field: neither is
// written (the initial prints at the text's size, the field as
// written); PDF, HTML and EPUB carry both.
const DropCapLoss = "a drop cap (drop-cap): the initial prints at the text's size"

const BarcodeLoss = "a barcode field ({{barcode:…}}): written as the field itself, not its bars"

const PictureFitLoss = "a picture's fit (cover or contain) and focal point: the picture is stretched to its slot, " +
	"its mat kept as its paragraph's box"

// WeightLoss is what DOCX does with a font weight: Word has bold only, so
// a weight other than 400 and 700 is written as the name Word gives the
// family's face ("Lato Light"), which prints the same and reads back as
// that font; a weight on a style with no font of its own cannot be said.
const WeightLoss = "a font weight other than regular and bold is written as the face's name (font \"Lato Light\" for " +
	"Lato at weight 300), read back so; a weight without a font of its own is lost"

var lossyRTF = []string{"layout", "passthrough (office parts kept for export)", "colours", "comments"}

func readRTF(r io.ReaderAt, size int64, _ Options) (*bundle.Bundle, error) { return rtf.Read(r, size) }

func writeRTF(b *bundle.Bundle, w io.Writer, opt Options) error {
	opt.warn(office.BookLosses(b, "RTF"))
	opt.warn(svgFontLosses(b, "RTF"))
	return rtf.Write(b, w, rtf.Options{ShowChanges: opt.ShowChanges})
}

// lossySLA is what a Scribus document written anew cannot say (one read
// from an .sla keeps the rest of its source).
var lossySLA = []string{
	"link targets (links keep their look)", "comments", "tracked changes (accepted)", "raw blocks for other formats",
	"footnote formatting (plain text in Scribus's notes)", "cell-level table styles", PictureFitLoss,
	DropCapLoss, BarcodeLoss,
	"a table cell's own background and a table style's header-background",
}

func readSLA(r io.ReaderAt, size int64, opt Options) (*bundle.Bundle, error) {
	data, err := all(r, size)
	if err != nil {
		return nil, err
	}
	b, err := sla.Read(data, sla.ReadOptions{Passthrough: opt.Passthrough})
	if err == nil {
		readLinked(b, opt.ReadAsset)
	}
	return b, err
}

// lossySILE is what a SILE document cannot keep.
// lossySILE: what the typeset PDF does not show. Comments, tracked
// changes (shown accepted), raw content for other formats, grid tables'
// layout and pictures linked by URL stay in the .sil for InQuire.
var lossySILE = []string{"comments (kept, not typeset)", "tracked changes (typeset accepted, kept)",
	"pictures linked by URL or not found (kept, not typeset)", "grid tables (cells typeset one after another)",
	"footnote formatting (SILE's own)", "frames anchored to the text (set in it)", "frames' borders",
	"syntax highlighting", "tab stops", "paragraph backgrounds and borders"}

func writeSILE(b *bundle.Bundle, w io.Writer, opt Options) error {
	b = sile.PNGView(metaview.View(b, metaview.Any)) // SILE shows PNG, JPEG, PDF and SVG: others as PNGs
	b, err := handOut(b, opt)
	if err != nil {
		return err
	}
	return sile.Write(b, w, sile.Options{ShowChanges: opt.ShowChanges})
}

func readSILE(r io.ReaderAt, size int64, opt Options) (*bundle.Bundle, error) {
	data, err := all(r, size)
	if err != nil {
		return nil, err
	}
	b, err := sile.Read(data, sile.ReadOptions{Passthrough: opt.Passthrough})
	if err == nil {
		readLinked(b, opt.ReadAsset)
	}
	return b, err
}

// writeSLA writes the document as the office formats get it (in one
// flow, a title page made, citations resolved); the file keeps the
// document as it was.
func writeSLA(b *bundle.Bundle, w io.Writer, opt Options) error {
	write := func(vb *bundle.Bundle, w io.Writer, opt Options) error {
		return sla.Write(vb, w, sla.Options{ShowChanges: opt.ShowChanges, Original: b})
	}
	return inFlow(titled(viewed(biblio.Resolve, true, write)))(b, w, opt)
}

var lossyDoc = []string{
	"layout frames other than headers and footers", "comments", "tracked changes", "table styles", "endnotes (as footnotes)",
}

func writeDoc(b *bundle.Bundle, w io.Writer, opt Options) error {
	opt.warn(office.BookLosses(b, ".doc"))
	opt.warn(svgFontLosses(b, ".doc"))
	if l := b.Layout; l != nil && (l.Page.MirrorMargins || l.Page.Gutter > 0) {
		opt.warn([]string{"mirror-margins and the gutter: a .doc is written with plain left and right margins (the " +
			"gutter not in them); DOCX and ODT keep both"})
	}
	return doc.Write(b, w, doc.Options{ShowChanges: opt.ShowChanges})
}

// readDoc reads a Word 97–2003 file; one that is really RTF or DOCX
// (Word saves both under .doc) goes to that reader.
func readDoc(r io.ReaderAt, size int64, opt Options) (*bundle.Bundle, error) {
	b, err := doc.Read(r, size)
	switch {
	case errors.Is(err, doc.ErrRTF):
		return readRTF(r, size, opt)
	case errors.Is(err, doc.ErrDOCX):
		return readDOCX(r, size, opt)
	}
	return b, err
}

// lossyPDF: what a PDF read back does not give.
var lossyPDF = []string{"styles (a document's look is read as structure only)", "an untagged PDF's structure (guessed)"}

func readPDF(r io.ReaderAt, size int64, opt Options) (*bundle.Bundle, error) {
	// No OCR by default: converting a PDF must not silently start
	// OCRing its image pages (slow, and garbage words where a
	// picture was). A caller that wants scans read passes
	// Options.OCR — pdfread.PreferredOCR(model, lang) picks the
	// engine; the choice is the program's (docs/OCR.md).
	return pdfread.ReadBundle(r, size, pdfread.Options{OCR: opt.OCR, Warn: opt.Warn})
}

func writePDF(b *bundle.Bundle, w io.Writer, opt Options) error {
	res, err := render.PDF(b, w, render.Options{Final: !opt.ShowChanges,
		Stream: opt.Stream, Resident: opt.Resident, Memory: opt.Memory})
	if err == nil && opt.MemoryReport != nil {
		opt.MemoryReport(res.Memory)
	}
	return err
}

// lossyXLIFF: an XLIFF file carries the text to translate, the
// settings (front matter) and pictures beside it; an office file's
// package stays in the file it was made from, which merge --like puts
// the translation back into.
var lossyXLIFF = []string{"the office package (merge the file --like the original to get it back)"}

func readXLIFF(r io.ReaderAt, size int64, opt Options) (*bundle.Bundle, error) {
	data, err := all(r, size)
	if err != nil {
		return nil, err
	}
	f, err := xliff.Parse(data)
	if err != nil {
		return nil, err
	}
	b, err := f.Bundle()
	if err == nil && opt.ReadAsset != nil {
		b.ReadAssets(opt.ReadAsset)
	}
	return b, err
}

func writeXLIFF(b *bundle.Bundle, w io.Writer, opt Options) error {
	b, err := handOut(b, opt) // the pictures beside it, as Markdown's
	if err != nil {
		return err
	}
	o := xliff.Options{TrgLang: opt.TargetLang}
	if b.Path != "" {
		o.Original = filepath.Base(b.Path)
	}
	return xliff.Write(b, w, o)
}

// dropFrames is b without the frames of opt.DropFrames' regions, said.
func dropFrames(b *bundle.Bundle, opt Options) *bundle.Bundle {
	nb, names := office.DropRegions(b, opt.DropFrames)
	if len(names) > 0 {
		opt.warn([]string{fmt.Sprintf("left out as asked (--drop-frames %s), their text with them: %s",
			strings.Join(opt.DropFrames, ","), strings.Join(names, ", "))})
	}
	return nb
}
