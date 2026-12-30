// SPDX-License-Identifier: MIT

// Package pdfw writes PDF files: pages of text, paths and pictures,
// with fonts embedded and subset (TrueType and CFF/OpenType, as Type0
// CID fonts with a ToUnicode map, so that text copies and searches as
// written), links, an outline, page labels, metadata and, when asked,
// the structure a screen reader reads (tagged PDF: headings,
// paragraphs, lists, tables, figures with their alternative text, in
// reading order, with the document's language).
//
// It is self-contained: it knows nothing of the programs that use it.
// Lengths are in points (1/72 inch); a page's coordinates have their
// origin at its top left corner, y growing downwards, as a layout
// thinks of a page (the PDF's own, from the bottom left, are written
// for it).
package pdfw

import (
	"bytes"
	"compress/zlib"
	"crypto/md5"
	"errors"
	"fmt"
	"hash"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// Document is a PDF being made: its pages, fonts, pictures and the rest,
// written out by Write. A Document is not safe for use by several
// goroutines at once.
//
// One serializer writes it, in one order, whether the pages are kept
// until Write (resident) or each page's content stream is flushed to
// the output as the page is finished (streaming: BeginStream,
// FlushPage): the header, the pages' content streams in page order,
// the page dictionaries with their shadings and annotations, the pages
// tree, the fonts (subset from the glyphs used), the pictures, the
// graphics states, the structure tree, the outline, the metadata, the
// catalog, the information dictionary and the cross-reference table.
// Flushing the pages in page order therefore makes the same bytes as
// keeping them: what streaming drops is each finished page's content,
// not a different PDF. What stays resident either way is the compact
// index the tail is written from: the pages' sizes, resources,
// annotations and marked-content ids, the structure elements, the
// fonts and pictures, and the outline.
type Document struct {
	// Info is the document's information dictionary (and XMP metadata).
	Info Info
	// Lang is the document's natural language, a BCP 47 tag ("en", "ar"):
	// what a screen reader speaks it in.
	Lang string
	// Compress compresses the streams (on by New).
	Compress bool
	// CompressLevel is zlib's level for the streams (zlib.BestCompression by New).
	CompressLevel int
	// PageLayout and PageMode as the PDF names them ("", "OneColumn",
	// "UseOutlines"); "" leaves them out. PageMode is UseOutlines when
	// the document has an outline and it is not set.
	PageLayout, PageMode string
	// OutputIntent, when set, is written in the catalog: the press
	// condition the document's CMYK numbers mean (PDF/X's output
	// intent), with its ICC profile embedded.
	OutputIntent *OutputIntent

	pages    []*Page
	fonts    []*Font
	stdFonts []*StdFont
	images   []*Image
	outline  []outlineItem
	labels   []PageLabel
	gstates  map[gstateKey]string
	gsOrder  []gstateKey
	structs  *StructTree
	removed  map[*Page]bool
	nextFont int
	// sink is the streaming output begun by BeginStream, done that
	// Write has finished it (a streamed document is written once: its
	// pages' content is gone)
	sink *writer
	done bool
}

// OutputIntent is a press condition a document's colours are meant
// for: Identifier the registry name ("FOGRA39"), Info a human
// description, Profile the ICC output profile embedded as the
// destination profile (nil: named only, no profile embedded).
// Writing one does not by itself make a PDF/X file; it is the
// output-intent part of one.
type OutputIntent struct {
	Identifier, Info string
	Profile          []byte
}

// Info is a document's metadata.
type Info struct {
	Title, Author, Subject, Keywords, Creator, Producer string
	// CreationDate and ModDate: zero leaves them out (a document made
	// twice is then the same, byte for byte).
	CreationDate, ModDate time.Time
}

// New is an empty document, its streams compressed.
func New() *Document {
	return &Document{Compress: true, CompressLevel: zlib.BestCompression, gstates: map[gstateKey]string{}}
}

// Pages are the document's pages, in order.
func (d *Document) Pages() []*Page { return d.pages }

// AddPage adds a page w by h points at the end.
func (d *Document) AddPage(w, h float64) *Page {
	p := &Page{doc: d, W: w, H: h, index: len(d.pages)}
	d.pages = append(d.pages, p)
	return p
}

// RemovePages takes out of the document the pages keep says no to (by
// their index, from 0): they are not written, and links and outline
// entries to them go.
func (d *Document) RemovePages(keep func(i int) bool) {
	if d.removed == nil {
		d.removed = map[*Page]bool{}
	}
	for i, p := range d.pages {
		if !keep(i) {
			if p.flushed {
				panic("pdfw: a flushed page cannot be taken out")
			}
			d.removed[p] = true
		}
	}
}

// writer writes the PDF's objects to out as they are made, keeping
// their cross-reference entries and the hash the trailer's ID is made
// from. A page's content stream flushed early is written then, and
// the rest follows in the same order a resident document's is written
// in. Dictionary objects (no stream) are the exception: when the
// document compresses they are held back and packed into compressed
// object streams at the end — a book-length tagged document is mostly
// small dictionaries (structure elements, the parent tree), and
// written one by one they were two thirds of the file. They are made
// in Write's tail, so holding them does not hold the pages.
type writer struct {
	d       *Document
	out     io.Writer
	hash    hash.Hash
	pos     int64
	entries []xrefEntry // by object number
	packed  map[int]string
	order   []int // packed object numbers, as written
	err     error
}

// xrefEntry is one cross-reference entry: kind 0 free, 1 at a byte
// offset, 2 in object stream a at index b.
type xrefEntry struct {
	kind byte
	a, b int
}

func newWriter(d *Document, out io.Writer) *writer {
	w := &writer{d: d, out: out, hash: md5.New(), entries: []xrefEntry{{}}}
	w.writeString("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	return w
}

func (w *writer) write(b []byte) {
	if w.err != nil {
		return
	}
	w.hash.Write(b)
	n, err := w.out.Write(b)
	w.pos += int64(n)
	if err == nil && n < len(b) {
		err = io.ErrShortWrite
	}
	w.err = err
}

func (w *writer) writeString(s string) { w.write([]byte(s)) }

func (w *writer) printf(format string, args ...any) {
	w.writeString(fmt.Sprintf(format, args...))
}

// alloc is a new object's number.
func (w *writer) alloc() int {
	w.entries = append(w.entries, xrefEntry{})
	return len(w.entries) - 1
}

// obj writes object n, a dictionary (or other non-stream body):
// packed into an object stream at the end when the document
// compresses, written now when it does not.
func (w *writer) obj(n int, dict string) {
	if w.d.Compress {
		if w.packed == nil {
			w.packed = map[int]string{}
		}
		if _, seen := w.packed[n]; !seen {
			w.order = append(w.order, n)
		}
		w.packed[n] = dict
		return
	}
	w.entries[n] = xrefEntry{kind: 1, a: int(w.pos)}
	w.printf("%d 0 obj\n%s\nendobj\n", n, dict)
}

// stream writes object n, a stream of data with the dictionary's
// entries dict (without << >>), compressed if the document compresses
// and the data is not compressed already (filtered).
func (w *writer) stream(n int, dict string, data []byte, filtered bool) {
	if w.d.Compress && !filtered && len(data) > 0 {
		var z bytes.Buffer
		zw, err := zlib.NewWriterLevel(&z, w.d.CompressLevel)
		if err != nil {
			zw = zlib.NewWriter(&z)
		}
		_, werr := zw.Write(data)
		cerr := zw.Close()
		if werr == nil && cerr == nil && z.Len() < len(data) {
			data = z.Bytes()
			dict = "/Filter /FlateDecode " + dict
		}
	}
	w.entries[n] = xrefEntry{kind: 1, a: int(w.pos)}
	w.printf("%d 0 obj\n<< %s/Length %d >>\nstream\n", n, dict, len(data))
	w.write(data)
	w.writeString("\nendstream\nendobj\n")
}

func ref(n int) string { return strconv.Itoa(n) + " 0 R" }

// BeginStream starts writing the PDF to out now: the header goes out,
// and FlushPage writes each finished page's content stream as it is
// finished, dropping it. Write(nil) finishes the document on the
// same output. The pages must be flushed in page order for the bytes
// to be a resident document's (Document); a page flushed out of order
// still makes a sound PDF, numbered as flushed.
func (d *Document) BeginStream(out io.Writer) error {
	if d.sink != nil || d.done {
		return errors.New("pdfw: the document is already being written")
	}
	if out == nil {
		return errors.New("pdfw: BeginStream to no output")
	}
	d.sink = newWriter(d, out)
	return d.sink.err
}

// Streaming reports whether BeginStream has begun the document and
// Write has not finished it.
func (d *Document) Streaming() bool { return d.sink != nil }

// FlushPage writes page p's content stream to the streaming output
// and drops it: the page is finished, and drawing on it afterwards
// panics, as a page taken out after flushing does. Its size,
// resources, annotations and marked-content ids stay for the page
// dictionary and the structure tree Write makes.
func (d *Document) FlushPage(p *Page) error {
	if d.sink == nil {
		return errors.New("pdfw: FlushPage before BeginStream")
	}
	if p == nil || p.doc != d {
		return errors.New("pdfw: FlushPage of another document's page")
	}
	if d.removed[p] {
		return errors.New("pdfw: FlushPage of a page taken out")
	}
	if p.flushed {
		return errors.New("pdfw: the page is flushed already")
	}
	p.FlushText()
	p.contentObj = d.sink.alloc()
	d.sink.stream(p.contentObj, "", p.content.Bytes(), false)
	p.content = bytes.Buffer{} // dropped, its capacity with it
	p.flushed = true
	return d.sink.err
}

// Write writes the PDF to out: a resident document whole, or, when
// BeginStream began it, the rest of it (out nil then: the output is
// the stream's). A streamed document is written once. A resident one
// may be written again, the same bytes while nothing is drawn between.
//
// The objects go out as they are made, in the order Document says: an
// error part way (a font that cannot be embedded, an output that
// fails) leaves a partial PDF on out, resident and streaming alike.
func (d *Document) Write(out io.Writer) error {
	var w *writer
	switch {
	case d.done:
		return errors.New("pdfw: the document is written already")
	case d.sink != nil:
		if out != nil {
			return errors.New("pdfw: a streaming document is finished with Write(nil)")
		}
		w, d.sink, d.done = d.sink, nil, true
	case out == nil:
		return errors.New("pdfw: Write to no output (BeginStream first, for Write(nil))")
	default:
		w = newWriter(d, out)
	}
	pages := d.written()
	plan := w.number(pages)
	// the content streams not flushed yet, in page order: in a
	// resident document, all of them
	for _, p := range pages {
		if !p.flushed {
			p.FlushText()
			w.stream(p.contentObj, "", p.content.Bytes(), false)
		}
	}
	for _, p := range pages {
		w.page(p, plan.pagesObj, plan.gs)
	}
	kids := make([]string, len(pages))
	for i, p := range pages {
		kids[i] = ref(p.obj)
	}
	w.obj(plan.pagesObj, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(pages)))
	if err := w.resources(plan.gs); err != nil {
		return err
	}
	if d.structs != nil {
		d.structs.write(w, plan.structRoot, pages)
	}
	outline := w.outlines(pages)
	mode := d.PageMode
	if outline != 0 && mode == "" {
		mode = "UseOutlines"
	}
	meta := 0
	if d.structs != nil || d.Info.Title != "" {
		meta = w.alloc()
		w.stream(meta, "/Type /Metadata /Subtype /XML ", d.xmp(), true)
	}
	if plan.intent != 0 {
		oi := d.OutputIntent
		dict := fmt.Sprintf("<< /Type /OutputIntent /S /GTS_PDFX /OutputConditionIdentifier %s "+
			"/RegistryName (http://www.color.org) /Info %s", textString(oi.Identifier), textString(oi.Info))
		if plan.profile != 0 {
			w.stream(plan.profile, "/N 4 ", oi.Profile, false)
			dict += " /DestOutputProfile " + ref(plan.profile)
		}
		w.obj(plan.intent, dict+" >>")
	}
	w.obj(plan.catalog, w.catalog(pages, plan, outline, mode, meta))
	w.obj(plan.info, d.Info.dict())
	if w.err != nil {
		return w.err
	}

	w.pack()
	if w.err != nil {
		return w.err
	}
	// the cross-reference stream
	xrefObj := w.alloc()
	xref := int(w.pos)
	w.entries[xrefObj] = xrefEntry{kind: 1, a: xref}
	id := w.hash.Sum(nil) // of everything before the xref stream, as it was of the buffer
	var table bytes.Buffer
	for i, e := range w.entries {
		if i == 0 {
			table.Write([]byte{0, 0, 0, 0, 0, 0xff, 0xff})
			continue
		}
		table.WriteByte(e.kind)
		table.Write([]byte{byte(e.a >> 24), byte(e.a >> 16), byte(e.a >> 8), byte(e.a)})
		table.Write([]byte{byte(e.b >> 8), byte(e.b)})
	}
	w.stream(xrefObj, fmt.Sprintf("/Type /XRef /Size %d /Root %s /Info %s /ID [<%x> <%x>] /W [1 4 2] ",
		len(w.entries), ref(plan.catalog), ref(plan.info), id, id), table.Bytes(), false)
	if w.err != nil {
		return w.err
	}
	// the trailer is not part of the ID's hash, as it never was
	_, err := fmt.Fprintf(w.out, "startxref\n%d\n%%%%EOF\n", xref)
	return err
}

// pack writes the held-back dictionary objects into compressed object
// streams, a few hundred at a time, and points their cross-reference
// entries at them.
func (w *writer) pack() {
	const perStream = 200
	for start := 0; start < len(w.order); start += perStream {
		chunk := w.order[start:min(start+perStream, len(w.order))]
		var header, bodies strings.Builder
		for _, n := range chunk {
			fmt.Fprintf(&header, "%d %d ", n, bodies.Len())
			bodies.WriteString(w.packed[n])
			bodies.WriteByte('\n')
		}
		objStm := w.alloc()
		for i, n := range chunk {
			w.entries[n] = xrefEntry{kind: 2, a: objStm, b: i}
		}
		w.stream(objStm, fmt.Sprintf("/Type /ObjStm /N %d /First %d ",
			len(chunk), header.Len()), []byte(header.String()+bodies.String()), false)
	}
	w.packed, w.order = nil, nil
}

// written are the pages written: those not removed (a blank Letter page
// if none is).
func (d *Document) written() []*Page {
	pages := make([]*Page, 0, len(d.pages))
	for _, p := range d.pages {
		if !d.removed[p] {
			pages = append(pages, p)
		}
	}
	if len(pages) == 0 {
		pages = append(pages, &Page{doc: d, W: 612, H: 792})
	}
	return pages
}

// plan is the object numbers Write's tail is written with, given out
// before it is written: a page dictionary names its fonts, pictures
// and graphics states, whose objects are written after it, and an
// annotation the page it goes to.
type plan struct {
	pagesObj, catalog, info, structRoot int
	intent, profile                     int            // the output intent and its ICC profile (0: none)
	gs                                  map[string]int // graphics states, by resource name
}

// number gives everything Write writes its object, in a fixed order:
// the content streams not flushed yet (in page order, after the
// flushed ones), the fonts, pictures and graphics states, the
// structure tree, the pages with their shadings and annotations, the
// pages tree, the catalog and the information dictionary. The
// structure parents are numbered as the page dictionaries have always
// numbered them: a page's annotations', then the page's.
func (w *writer) number(pages []*Page) plan {
	d := w.d
	// a page taken out, or an annotation not written, has no object: none
	// is left over from an earlier Write, to name another object now
	for _, p := range d.pages {
		p.obj, p.shadeObjs = 0, nil
		if !p.flushed {
			p.contentObj = 0
		}
		for _, a := range p.annots {
			a.obj = 0
		}
	}
	for _, p := range pages {
		if p.contentObj == 0 {
			p.contentObj = w.alloc()
		}
	}
	for _, f := range d.fonts {
		f.obj = 0
		if f.used() {
			f.obj = w.alloc()
		}
	}
	for _, f := range d.stdFonts {
		f.obj = w.alloc()
	}
	for _, im := range d.images {
		im.obj = w.alloc()
	}
	gs := map[string]int{}
	for _, k := range d.gsOrder {
		gs[d.gstates[k]] = w.alloc()
	}
	var structRoot int
	if d.structs != nil {
		structRoot = w.alloc()
		d.structs.number(w)
	}
	for _, p := range pages {
		p.obj = w.alloc()
	}
	for _, p := range pages {
		for range p.shades {
			p.shadeObjs = append(p.shadeObjs, w.alloc())
		}
		for _, a := range p.annots {
			if _, ok := w.annotAction(a); ok {
				a.obj = w.alloc()
				if a.elem != nil && d.structs != nil {
					a.parent = d.structs.annotParent(a)
				}
			}
		}
		if d.structs != nil {
			d.structs.pageParent(p)
		}
	}
	pl := plan{pagesObj: w.alloc(), catalog: w.alloc(), info: w.alloc(), structRoot: structRoot, gs: gs}
	if d.OutputIntent != nil {
		pl.intent = w.alloc()
		if d.OutputIntent.Profile != nil {
			pl.profile = w.alloc()
		}
	}
	return pl
}

// resources writes the fonts, pictures and graphics states.
func (w *writer) resources(gs map[string]int) error {
	d := w.d
	for _, f := range d.fonts {
		if f.obj != 0 {
			if err := f.write(w); err != nil {
				return err
			}
		}
	}
	for _, f := range d.stdFonts {
		f.write(w)
	}
	for _, im := range d.images {
		im.write(w)
	}
	for _, k := range d.gsOrder {
		w.obj(gs[d.gstates[k]], k.dict())
	}
	return w.err
}

// catalog is the catalog dictionary: the outline, structure and
// metadata it refers to are written before it (Write).
func (w *writer) catalog(pages []*Page, plan plan, outline int, mode string, meta int) string {
	d := w.d
	var cat strings.Builder
	fmt.Fprintf(&cat, "<< /Type /Catalog /Pages %s", ref(plan.pagesObj))
	if plan.intent != 0 {
		fmt.Fprintf(&cat, " /OutputIntents [%s]", ref(plan.intent))
	}
	if outline != 0 {
		fmt.Fprintf(&cat, " /Outlines %s", ref(outline))
	}
	for _, e := range []struct{ k, v string }{{"PageMode", mode}, {"PageLayout", d.PageLayout}} {
		if e.v != "" {
			fmt.Fprintf(&cat, " /%s /%s", e.k, e.v)
		}
	}
	if l := w.pageLabels(pages); l != "" {
		fmt.Fprintf(&cat, " /PageLabels %s", l)
	}
	if d.Lang != "" {
		fmt.Fprintf(&cat, " /Lang %s", textString(d.Lang))
	}
	if d.structs != nil {
		fmt.Fprintf(&cat, " /StructTreeRoot %s /MarkInfo << /Marked true >>", ref(plan.structRoot))
	}
	if d.Info.Title != "" {
		cat.WriteString(" /ViewerPreferences << /DisplayDocTitle true >>")
	}
	if meta != 0 {
		fmt.Fprintf(&cat, " /Metadata %s", ref(meta))
	}
	cat.WriteString(" >>")
	return cat.String()
}

func (i Info) dict() string {
	var b strings.Builder
	b.WriteString("<<")
	for _, e := range []struct{ k, v string }{
		{"Title", i.Title}, {"Author", i.Author}, {"Subject", i.Subject},
		{"Keywords", i.Keywords}, {"Creator", i.Creator}, {"Producer", i.Producer},
	} {
		if e.v != "" {
			fmt.Fprintf(&b, " /%s %s", e.k, textString(e.v))
		}
	}
	if !i.CreationDate.IsZero() {
		fmt.Fprintf(&b, " /CreationDate %s", literal(pdfDate(i.CreationDate)))
	}
	if !i.ModDate.IsZero() {
		fmt.Fprintf(&b, " /ModDate %s", literal(pdfDate(i.ModDate)))
	}
	b.WriteString(" >>")
	return b.String()
}

func pdfDate(t time.Time) string {
	s := t.Format("20060102150405")
	_, off := t.Zone()
	if off == 0 {
		return "D:" + s + "Z"
	}
	sign := '+'
	if off < 0 {
		sign, off = '-', -off
	}
	return fmt.Sprintf("D:%s%c%02d'%02d'", s, sign, off/3600, off%3600/60)
}

// xmp is the document's XMP metadata: its title and the rest, and that
// it is tagged for PDF/UA when it is.
func (d *Document) xmp() []byte {
	var b strings.Builder
	b.WriteString(`<?xpacket begin="` + "\ufeff" + `" id="W5M0MpCehiHzreSzNTczkc9d"?>` + "\n")
	b.WriteString(`<x:xmpmeta xmlns:x="adobe:ns:meta/">` +
		`<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">` + "\n")
	b.WriteString(`<rdf:Description rdf:about="" xmlns:dc="http://purl.org/dc/elements/1.1/" ` +
		`xmlns:pdf="http://ns.adobe.com/pdf/1.3/" xmlns:xmp="http://ns.adobe.com/xap/1.0/" ` +
		`xmlns:pdfuaid="http://www.aiim.org/pdfua/ns/id/">` + "\n")
	b.WriteString("<dc:format>application/pdf</dc:format>\n")
	i := d.Info
	alt := `<rdf:Alt><rdf:li xml:lang="x-default">%s</rdf:li></rdf:Alt>`
	for _, e := range []struct{ format, v string }{
		{"<dc:title>" + alt + "</dc:title>", i.Title},
		{"<dc:creator><rdf:Seq><rdf:li>%s</rdf:li></rdf:Seq></dc:creator>", i.Author},
		{"<dc:description>" + alt + "</dc:description>", i.Subject},
		{"<dc:language><rdf:Bag><rdf:li>%s</rdf:li></rdf:Bag></dc:language>", d.Lang},
		{"<pdf:Keywords>%s</pdf:Keywords>", i.Keywords},
		{"<pdf:Producer>%s</pdf:Producer>", i.Producer},
		{"<xmp:CreatorTool>%s</xmp:CreatorTool>", i.Creator},
		{"<xmp:CreateDate>%s</xmp:CreateDate>", xmpDate(i.CreationDate)},
		{"<xmp:ModifyDate>%s</xmp:ModifyDate>", xmpDate(i.ModDate)},
	} {
		if e.v != "" {
			fmt.Fprintf(&b, e.format+"\n", xmlEscape(e.v))
		}
	}
	if d.structs != nil {
		b.WriteString("<pdfuaid:part>1</pdfuaid:part>\n")
	}
	b.WriteString("</rdf:Description></rdf:RDF></x:xmpmeta>\n<?xpacket end=\"w\"?>")
	return []byte(b.String())
}

func xmpDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}

func xmlEscape(s string) string {
	return strings.NewReplacer("<", "&lt;", ">", "&gt;", "&", "&amp;").Replace(s)
}

// textString is s as a PDF text string: PDFDocEncoding's ASCII as it
// is, anything else in UTF-16BE with its byte order mark.
func textString(s string) string {
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 || s[i] < 0x20 && s[i] != '\n' && s[i] != '\t' {
			ascii = false
			break
		}
	}
	if ascii {
		return literal(s)
	}
	var b bytes.Buffer
	b.WriteString("\xfe\xff")
	for _, u := range utf16.Encode([]rune(s)) {
		b.WriteByte(byte(u >> 8))
		b.WriteByte(byte(u))
	}
	return literal(b.String())
}

// literal is s as a PDF literal string (bytes as they are).
func literal(s string) string {
	var b strings.Builder
	b.WriteByte('(')
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '(', ')', '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case '\r':
			b.WriteString(`\r`)
		case '\n':
			b.WriteString(`\n`)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte(')')
	return b.String()
}

// TextString is s as a PDF text string (for marked content properties
// written as they are: Page.BeginMarked).
func TextString(s string) string { return textString(s) }

// num is a number as the PDF writes it: up to three decimals, no
// trailing zeros.
func num(f float64) string {
	s := strconv.FormatFloat(f, 'f', 3, 64)
	if strings.IndexByte(s, '.') >= 0 {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	if s == "-0" {
		s = "0"
	}
	return s
}

// pos is a position or length in a page's content: hundredths of a
// point, trailing zeros dropped (72, not 72.00).
func pos(f float64) string {
	s := strconv.FormatFloat(f, 'f', 2, 64)
	if strings.IndexByte(s, '.') >= 0 {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	if s == "-0" {
		s = "0"
	}
	return s
}

// name is s as a PDF name.
func name(s string) string {
	var b strings.Builder
	b.WriteByte('/')
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < '!' || c > '~' || strings.IndexByte("#()<>[]{}/%", c) >= 0 {
			fmt.Fprintf(&b, "#%02X", c)
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// gstateKey is a graphics state's settings (SetAlpha).
type gstateKey struct {
	fill, stroke float64
	blend        string
}

func (k gstateKey) dict() string {
	s := fmt.Sprintf("<< /Type /ExtGState /ca %s /CA %s", num(k.fill), num(k.stroke))
	if k.blend != "" {
		s += " /BM " + name(k.blend)
	}
	return s + " >>"
}

// gstate is the resource name of a graphics state.
func (d *Document) gstate(k gstateKey) string {
	if n, ok := d.gstates[k]; ok {
		return n
	}
	n := "GS" + strconv.Itoa(len(d.gsOrder)+1)
	d.gstates[k] = n
	d.gsOrder = append(d.gsOrder, k)
	return n
}

// sortedKeys are a map's keys in order.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
