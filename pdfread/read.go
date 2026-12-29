package pdfread

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/LaPingvino/inquire/pdfparse"
	"github.com/LaPingvino/tompouce"
)

// Options for reading a PDF's pages.
type Options struct {
	// OCR reads pages without text (a scan); without it such a PDF has
	// no text to read.
	OCR OCR
	// OCRText has OCR read the scanned pages that carry a text layer too
	// (a poor OCR's, made with the scan: see GarbledPages), in place of
	// it; a page OCR cannot read keeps its layer.
	OCRText bool
	// Progress, if set, is told how many of the pages are read.
	Progress func(done, pages int)
	// Skipped, if set, is told of a page that could not be read (a broken
	// stream, a scan in a format that cannot be decoded); the document is
	// read without it.
	Skipped func(page int, err error)
	// Context, if set, stops the reading when it is done (a Cancel
	// button): reading returns its error.
	Context context.Context
	// MaxPages, if more than 0, reads only the first so many pages.
	MaxPages int
	// Untagged reads a tagged PDF as an untagged one: its structure
	// guessed from how it looks (ReadLayout, ReadBundle).
	Untagged bool
	// Warn, if set, is told of a caveat in the reading as it happens
	// (an OCR engine's per-page warnings: junk lines suppressed, a
	// language fallback, a blank or faint page). The same caveats,
	// each once, are Document.Warnings / Layout.Warnings.
	Warn func(msg string)
}

// Document is what a PDF gives to read: its pages' lines (the pages that
// could be read), the pages' width in inches (the last page's), and the
// program it was made with (its Info's Creator and Producer).
type Document struct {
	Pages             [][]Line
	Width             float64
	Creator, Producer string
	// Warnings are the reading's caveats (Options.Warn), each once.
	Warnings []string
}

// collectWarnings wraps opts.Warn so every caveat is also gathered
// into *into, each kind once: an OCR engine repeats its caveats per
// page ("page 3: OCR: 5 junk line(s) suppressed…"), and a document's
// notes want the kind, not a copy per page. The Warn callback itself
// still hears every one, page and count included.
func collectWarnings(opts *Options, into *[]string) {
	seen := map[string]bool{}
	warn := opts.Warn
	opts.Warn = func(msg string) {
		key := digits.ReplaceAllString(msg, "#")
		if !seen[key] {
			seen[key] = true
			*into = append(*into, msg)
		}
		if warn != nil {
			warn(msg)
		}
	}
}

// ErrNoText: the PDF's pages have no text (a scan read without OCR).
var ErrNoText = errors.New("the PDF has no text: a scanned document needs OCR")

// Read reads the lines of every page of a PDF that can be read (OCRed if
// opts has an OCR).
//
//nolint:gocyclo // one loop over the pages, each way out said
func Read(r io.ReaderAt, size int64, opts Options) (d Document, err error) {
	defer func() {
		if p := recover(); p != nil { // the PDF library panics on some files
			err = fmt.Errorf("reading the PDF: %v", p)
		}
	}()
	doc, err := pdfparse.NewReader(r, size)
	if err != nil {
		return Document{}, err
	}
	var firstErr error
	var warnings []string
	collectWarnings(&opts, &warnings)
	width := 8.5
	ctx := opts.Context
	if ctx == nil {
		ctx = context.Background()
	}
	last := doc.NumPage()
	if opts.MaxPages > 0 && opts.MaxPages < last {
		last = opts.MaxPages
	}
	var pages [][]Line
	for i := 1; i <= last; i++ {
		if err := ctx.Err(); err != nil {
			return Document{}, err
		}
		p := doc.Page(i)
		if p.V.IsNull() {
			continue
		}
		if _, _, w, _, ok := MediaBox(p); ok {
			width = w
		}
		ls, err := ReadPage(ctx, i, p, width, opts)
		// every page counts, read or not, so the count reaches the end
		if opts.Progress != nil {
			opts.Progress(i, last)
		}
		if ctx.Err() != nil {
			return Document{}, ctx.Err()
		}
		if err != nil {
			// a page that cannot be read is left out, not the document
			if firstErr == nil {
				firstErr = fmt.Errorf("page %d: %v", i, err)
			}
			if opts.Skipped != nil {
				opts.Skipped(i, err)
			}
			continue
		}
		pages = append(pages, ls)
	}
	if len(pages) == 0 {
		if firstErr != nil {
			return Document{}, firstErr
		}
		return Document{}, fmt.Errorf("no pages")
	}
	all := 0
	for _, p := range pages {
		all += len(p)
	}
	if all == 0 {
		return Document{}, ErrNoText
	}
	info := doc.Trailer().Key("Info")
	return Document{Pages: pages, Width: width, Creator: info.Key("Creator").Text(),
		Producer: info.Key("Producer").Text(), Warnings: warnings}, nil
}

// ReadPage is a page's lines: its text, or what OCR reads in its scan
// (opts.OCR, opts.OCRText); width is the page's in inches. A page
// mostly in right-to-left letters is mirrored, to read as a
// left-to-right one; a scan's own text layer is marked Scanned.
func ReadPage(ctx context.Context, i int, p pdfparse.Page, width float64, opts Options) (ls []Line, err error) {
	return readPage(ctx, i, p, nil, width, opts)
}

// readPage is ReadPage with the page's content, if it has been read.
func readPage(ctx context.Context, i int, p pdfparse.Page, c *pdfparse.Content, width float64,
	opts Options) (ls []Line, err error) {
	defer func() {
		if r := recover(); r != nil { // the PDF library panics on broken data
			err = fmt.Errorf("%v", r)
		}
	}()
	defer func() { // each line knows its paper's height (Line.Height)
		if _, _, _, h, ok := MediaBox(p); ok {
			for k := range ls {
				ls[k].PageH = h
			}
		}
	}()
	if c != nil {
		ls = linesOf(i, pageGlyphs(p, *c))
	} else {
		ls = PageLines(i, p)
	}
	if opts.OCR != nil && (len(ls) == 0 || opts.OCRText && IsScan(p)) { // a scanned page
		read, err := ocrPage(ctx, i, p, width, opts)
		if err == nil || len(ls) == 0 || ctx.Err() != nil {
			ls = read
			return ls, err
		}
		// OCR could not read it: its own text layer, then
	}
	if rtlPage(ls) {
		mirror(ls, width, true)
	}
	if len(ls) > 0 && IsScan(p) { // a scan's text layer, an OCR's
		for k := range ls {
			ls[k].Scanned = true
		}
	}
	return ls, nil
}

// ocrPage is a page's lines as OCR reads its scan. A StructuredOCR's
// evidence is used as it stands (StructuredLines: confidence, style,
// ink, rise, region order and header/footer regions kept); any other
// engine goes through hOCR, which drops that evidence (HOCRLines).
func ocrPage(ctx context.Context, i int, p pdfparse.Page, width float64, opts Options) ([]Line, error) {
	img, err := PageImage(p)
	if err != nil {
		return nil, err
	}
	dpi := float64(img.Bounds().Dx()) / width
	var ls []Line
	if s, ok := opts.OCR.(StructuredOCR); ok {
		page, err := s.ReadPage(ctx, img, dpi)
		if err != nil {
			return nil, err
		}
		if opts.Warn != nil {
			for _, w := range pageWarnings(page) {
				opts.Warn(fmt.Sprintf("page %d: OCR: %s", i, w))
			}
		}
		ls = StructuredLines(i, page)
	} else {
		hocr, err := hocrOf(ctx, opts.OCR, img, dpi)
		if err != nil {
			return nil, err
		}
		ls = HOCRLines(i, hocr, dpi)
	}
	if rtlPage(ls) {
		mirror(ls, width, false)
	}
	return ls, nil
}

// pageWarnings are an OCR page's caveats worth surfacing: the
// structured WarningDetails where the engine gives them, filtered
// by kind — "info" is engine/structure narration (which engine ran,
// how many blocks it found, that hints tuned a block), not a caveat
// on the text, and a document's notes are no place for it. Counts
// that qualify the text (junk suppressed, deskew, dictionary) keep
// their own kinds and stay. An engine without details keeps its
// warnings as they stand.
func pageWarnings(p *tompouce.Page) []string {
	if len(p.WarningDetails) == 0 {
		return p.Warnings
	}
	var out []string
	for _, w := range p.WarningDetails {
		if w.Kind != "info" {
			out = append(out, w.Text)
		}
	}
	return out
}

// EachPage gives do every page of the PDF file at path, numbered from 1
// (a page the PDF lacks is left out).
func EachPage(path string, do func(i int, p pdfparse.Page)) (err error) {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil { // the PDF library panics on some files
			err = fmt.Errorf("reading the PDF: %v", p)
		}
	}()
	doc, err := pdfparse.NewReader(f, st.Size())
	if err != nil {
		return err
	}
	for i := 1; i <= doc.NumPage(); i++ {
		if p := doc.Page(i); !p.V.IsNull() {
			do(i, p)
		}
	}
	return nil
}

// ScannedPages counts the pages of the PDF file at path that have no text
// (scanned: OCR reads them) and all its pages, without reading them, so a
// program can ask how to read them first.
func ScannedPages(path string) (scanned, pages int, err error) {
	err = EachPage(path, func(i int, p pdfparse.Page) {
		pages++
		if len(PageLines(i, p)) == 0 {
			scanned++
		}
	})
	return scanned, pages, err
}

// PageLine is a line of text as printed on a page: in inches from the
// page's left edge (where it starts) and top (its baseline).
type PageLine struct {
	X, Y float64
	Text string
}

// Pages are the text lines of each page of the PDF file at path, top to
// bottom, as they are printed (nothing left out, nothing classified): to
// see where a page breaks.
func Pages(path string) (pages [][]PageLine, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	defer func() {
		if p := recover(); p != nil { // the PDF library panics on some files
			err = fmt.Errorf("reading the PDF: %v", p)
		}
	}()
	doc, err := pdfparse.NewReader(f, st.Size())
	if err != nil {
		return nil, err
	}
	for i := 1; i <= doc.NumPage(); i++ {
		var out []PageLine
		if p := doc.Page(i); !p.V.IsNull() {
			for _, l := range PageLines(i, p) {
				out = append(out, PageLine{X: l.X(), Y: l.Y, Text: l.Text()})
			}
		}
		pages = append(pages, out)
	}
	return pages, nil
}
