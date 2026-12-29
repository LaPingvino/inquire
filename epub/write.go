// Package epub writes an InQuire document as an EPUB 3 book (with an
// EPUB 2 table of contents for older readers) and reads EPUB 2 and 3
// books back (docs/DESIGN.md §14).
//
// A book is one XHTML file a chapter, split at the highest level of
// heading; the table of contents (nav.xhtml and toc.ncx) comes from the
// headings, the style sheet from the document's styles (as the html
// package writes them), pictures from the bundle's files. Footnotes are
// EPUB footnotes (epub:type noteref/footnote) at the end of the chapter
// that refers to them.
package epub

import (
	"archive/zip"
	"bytes"
	"crypto/sha1"
	"fmt"
	"hash/crc32"
	"io"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/direction"
	"github.com/LaPingvino/inquire/html"
	"github.com/LaPingvino/inquire/internal/metaview"
	"github.com/LaPingvino/inquire/model"
)

// Options change how a book is written.
type Options struct {
	// ShowChanges shows tracked changes instead of accepting them.
	ShowChanges bool
	// Identifier is the book's dc:identifier; "" is a urn:uuid made from
	// the book's title, author and text, the same each time.
	Identifier string
	// Modified is the book's dcterms:modified; zero takes the document's
	// date, else 2000-01-01.
	Modified time.Time
}

// MediaType is EPUB's.
const MediaType = "application/epub+zip"

// The book's files, under dir in the zip.
const (
	dir     = "EPUB/"
	cssFile = "style.css"
	navFile = "nav.xhtml"
	ncxFile = "toc.ncx"
	opfFile = "content.opf"
)

type chapter struct {
	file   string
	title  string
	blocks []*model.Block
}

// tocEntry is a heading in the table of contents.
type tocEntry struct {
	level int
	title string
	href  string
	kids  []*tocEntry
}

// Write writes the document as an EPUB.
func Write(b *bundle.Bundle, w io.Writer, opt Options) error {
	b = metaview.View(b, metaview.Any) // no reading system shows a metafile: their PNG drawings
	chs := chapters(b)
	where := placeIDs(chs)
	f := html.NewFragment(b, html.Options{ShowChanges: opt.ShowChanges})
	f.EPUB = true
	cur := ""
	f.Href = func(u string) string {
		if id, ok := strings.CutPrefix(u, "#"); ok {
			if _, known := where[id]; !known && strings.HasPrefix(id, "fn-") {
				where[id] = cur // a note goes at the end of the chapter that first refers to it
			}
			if file := where[id]; file != "" && file != cur {
				return file + u
			}
		}
		return u
	}
	files := bookFiles(b)
	f.Src = func(u string) string {
		for _, bf := range files {
			if bf.src == u {
				return bf.path
			}
		}
		return u
	}

	z := zip.NewWriter(w)
	if err := writeMimetype(z); err != nil {
		return err
	}
	add := func(name, content string) error {
		fw, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate})
		if err != nil {
			return err
		}
		_, err = io.WriteString(fw, content)
		return err
	}
	if err := add("META-INF/container.xml", containerXML); err != nil {
		return err
	}
	lang := b.Meta.Lang
	if lang == "" {
		lang = "en"
	}
	for _, ch := range chs {
		cur = ch.file
		var s strings.Builder
		s.WriteString(xhtmlHead(lang, ch.title, `<link rel="stylesheet" type="text/css" href="`+cssFile+`"/>`))
		f.Blocks(&s, ch.blocks)
		f.Notes(&s)
		s.WriteString("</body>\n</html>\n")
		if err := add(dir+ch.file, s.String()); err != nil {
			return err
		}
	}
	toc := tocOf(chs)
	title := bookTitle(b, chs)
	id := opt.Identifier
	if id == "" {
		id = identifier(b)
	}
	own := map[string]string{
		navFile: navXHTML(lang, toc),
		ncxFile: ncx(id, title, toc),
		// Long unbroken words (an identifier, a URL) wrap instead of
		// running off a narrow page.
		cssFile: html.CSS(b.Styles) + "body { overflow-wrap: anywhere; }\n",
		opfFile: opf(b, opt, id, title, chs, files),
	}
	for _, name := range []string{opfFile, navFile, ncxFile, cssFile} {
		if err := add(dir+name, own[name]); err != nil {
			return err
		}
	}
	for _, bf := range files {
		fw, err := z.CreateHeader(&zip.FileHeader{Name: dir + bf.path, Method: zip.Deflate})
		if err != nil {
			return err
		}
		if _, err := fw.Write(b.Files[bf.src]); err != nil {
			return err
		}
	}
	return z.Close()
}

// placeIDs are the chapters holding the document's ids.
func placeIDs(chs []chapter) map[string]string {
	where := map[string]string{}
	for _, ch := range chs {
		model.Walk(ch.blocks, func(bl, _ *model.Block) bool {
			if id := bl.ID(); id != "" {
				where[id] = ch.file
			}
			return true
		})
		model.WalkInlines(ch.blocks, func(in *model.Inline) {
			if in.Attr.ID != "" {
				where[in.Attr.ID] = ch.file
			}
		})
	}
	return where
}

// writeMimetype writes the mimetype file first, stored, with no data
// descriptor and no extra field, as OCF asks.
func writeMimetype(z *zip.Writer) error {
	data := []byte(MediaType)
	fw, err := z.CreateRaw(&zip.FileHeader{Name: "mimetype", Method: zip.Store, CRC32: crc32.ChecksumIEEE(data),
		CompressedSize64: uint64(len(data)), UncompressedSize64: uint64(len(data))})
	if err != nil {
		return err
	}
	_, err = fw.Write(data)
	return err
}

const containerXML = `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
<rootfiles>
<rootfile full-path="` + dir + opfFile + `" media-type="application/oebps-package+xml"/>
</rootfiles>
</container>
`

func xhtmlHead(lang, title, extra string) string {
	dir := "ltr"
	if direction.LangRTL(lang) {
		dir = "rtl"
	}
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops" lang="` + html.Esc(lang) +
		`" xml:lang="` + html.Esc(lang) + `" dir="` + dir + `">
<head>
<meta charset="utf-8"/>
<title>` + html.Esc(title) + `</title>
` + extra + `
</head>
<body>
`
}

// chapters splits the document at its highest level of heading; what
// comes before the first is a chapter of its own. Footnotes go with the
// chapters that refer to them.
func chapters(b *bundle.Bundle) []chapter {
	top := 7
	for _, bl := range b.Doc.Blocks {
		if bl.Kind == model.Heading && bl.Level < top {
			top = bl.Level
		}
	}
	var chs []chapter
	for _, bl := range b.Doc.Blocks {
		if bl.Kind == model.Footnote {
			continue
		}
		if len(chs) == 0 || bl.Kind == model.Heading && bl.Level == top && len(chs[len(chs)-1].blocks) > 0 {
			chs = append(chs, chapter{})
		}
		ch := &chs[len(chs)-1]
		if ch.title == "" && bl.Kind == model.Heading {
			ch.title = model.PlainText(bl.Inlines)
		}
		ch.blocks = append(ch.blocks, bl)
	}
	if len(chs) == 0 {
		chs = []chapter{{}}
	}
	for i := range chs {
		chs[i].file = fmt.Sprintf("ch%03d.xhtml", i+1)
		if chs[i].title == "" {
			chs[i].title = b.Meta.Title
		}
		if chs[i].title == "" {
			chs[i].title = "Chapter " + strconv.Itoa(i+1)
		}
	}
	return chs
}

func bookTitle(b *bundle.Bundle, chs []chapter) string {
	if b.Meta.Title != "" {
		return b.Meta.Title
	}
	return chs[0].title
}

// tocOf is the table of contents: the top-level headings, nested by
// level; a chapter without one gets an entry of its own.
func tocOf(chs []chapter) []*tocEntry {
	var root tocEntry
	root.level = 0
	stack := []*tocEntry{&root}
	for _, ch := range chs {
		found := false
		for _, bl := range ch.blocks {
			if bl.Kind != model.Heading {
				continue
			}
			href := ch.file
			if !found {
				found = true // a chapter's first heading: the chapter itself
			} else {
				href += "#" + bl.ID()
			}
			e := &tocEntry{level: bl.Level, title: model.PlainText(bl.Inlines), href: href}
			for len(stack) > 1 && stack[len(stack)-1].level >= e.level {
				stack = stack[:len(stack)-1]
			}
			parent := stack[len(stack)-1]
			parent.kids = append(parent.kids, e)
			stack = append(stack, e)
		}
		if !found {
			stack = stack[:1]
			e := &tocEntry{level: 1, title: ch.title, href: ch.file}
			root.kids = append(root.kids, e)
		}
	}
	return root.kids
}

func navXHTML(lang string, toc []*tocEntry) string {
	var s strings.Builder
	s.WriteString(xhtmlHead(lang, "Contents", ""))
	s.WriteString("<nav epub:type=\"toc\" id=\"toc\" role=\"doc-toc\">\n<h1>Contents</h1>\n")
	var list func(es []*tocEntry)
	list = func(es []*tocEntry) {
		s.WriteString("<ol>\n")
		for _, e := range es {
			s.WriteString(`<li><a href="` + html.Esc(e.href) + `">` + html.Esc(e.title) + "</a>")
			if len(e.kids) > 0 {
				s.WriteString("\n")
				list(e.kids)
			}
			s.WriteString("</li>\n")
		}
		s.WriteString("</ol>\n")
	}
	list(toc)
	s.WriteString("</nav>\n</body>\n</html>\n")
	return s.String()
}

func ncx(id, title string, toc []*tocEntry) string {
	var s strings.Builder
	depth := 0
	var measure func(es []*tocEntry, d int)
	measure = func(es []*tocEntry, d int) {
		for _, e := range es {
			depth = max(depth, d)
			measure(e.kids, d+1)
		}
	}
	measure(toc, 1)
	s.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1">
<head>
<meta name="dtb:uid" content="` + html.Esc(id) + `"/>
<meta name="dtb:depth" content="` + strconv.Itoa(depth) + `"/>
<meta name="dtb:totalPageCount" content="0"/>
<meta name="dtb:maxPageNumber" content="0"/>
</head>
<docTitle><text>` + html.Esc(title) + `</text></docTitle>
<navMap>
`)
	n := 0
	var points func(es []*tocEntry)
	points = func(es []*tocEntry) {
		for _, e := range es {
			n++
			fmt.Fprintf(&s, "<navPoint id=\"nav%d\" playOrder=\"%d\"><navLabel><text>%s</text></navLabel><content src=\"%s\"/>\n",
				n, n, html.Esc(e.title), html.Esc(e.href))
			points(e.kids)
			s.WriteString("</navPoint>\n")
		}
	}
	points(toc)
	s.WriteString("</navMap>\n</ncx>\n")
	return s.String()
}

// identifier is a urn:uuid made from the book's title, author and text.
func identifier(b *bundle.Bundle) string {
	h := sha1.Sum([]byte(b.Meta.Title + "\x00" + b.Meta.Author + "\x00" + b.Content))
	h[6] = h[6]&0x0f | 0x50 // a name-based (version 5) UUID
	h[8] = h[8]&0x3f | 0x80
	return fmt.Sprintf("urn:uuid:%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

// dateOf reads the document's date.
func dateOf(s string) (time.Time, bool) {
	for _, layout := range []string{time.RFC3339, "2006-01-02", "2006-01", "2006"} {
		if t, err := time.Parse(layout, strings.TrimSpace(s)); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

// bookFile is a file of the bundle the book carries, and its path in
// the book.
type bookFile struct{ src, path string }

// bookFiles are the files a book carries: the bundle's assets/ and every
// other file a picture names (not passthrough). A name that would leave
// the book's folder or meet one of its own files goes into assets/.
func bookFiles(b *bundle.Bundle) []bookFile {
	srcs := map[string]bool{}
	for name := range b.Files {
		if strings.HasPrefix(name, "assets/") {
			srcs[name] = true
		}
	}
	model.WalkInlines(b.Doc.Blocks, func(in *model.Inline) {
		if in.Kind == model.Image && b.Files[in.URL] != nil {
			srcs[in.URL] = true
		}
	})
	names := make([]string, 0, len(srcs))
	for n := range srcs {
		names = append(names, n)
	}
	sort.Strings(names)
	taken := map[string]bool{navFile: true, ncxFile: true, cssFile: true, opfFile: true}
	var out []bookFile
	for _, src := range names {
		p := path.Clean(src)
		if path.IsAbs(p) || p == ".." || strings.HasPrefix(p, "../") || taken[p] || strings.HasPrefix(p, "ch") &&
			strings.HasSuffix(p, ".xhtml") {
			p = "assets/" + path.Base(p)
		}
		for i := 2; taken[p]; i++ {
			ext := path.Ext(p)
			p = strings.TrimSuffix(p, ext) + "-" + strconv.Itoa(i) + ext
		}
		taken[p] = true
		out = append(out, bookFile{src, p})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].path < out[j].path })
	return out
}

func opf(b *bundle.Bundle, opt Options, id, title string, chs []chapter, files []bookFile) string {
	var s strings.Builder
	lang := b.Meta.Lang
	if lang == "" {
		lang = "en"
	}
	mod := opt.Modified
	if mod.IsZero() {
		if t, ok := dateOf(b.Meta.Date); ok {
			mod = t
		} else {
			mod = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
		}
	}
	s.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="bookid" xml:lang="` + html.Esc(lang) + `">
<metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
<dc:identifier id="bookid">` + html.Esc(id) + `</dc:identifier>
<dc:title>` + html.Esc(title) + `</dc:title>
<dc:language>` + html.Esc(lang) + "</dc:language>\n")
	if b.Meta.Author != "" {
		s.WriteString("<dc:creator id=\"creator\">" + html.Esc(b.Meta.Author) + "</dc:creator>\n")
	}
	if _, ok := dateOf(b.Meta.Date); ok {
		s.WriteString("<dc:date>" + html.Esc(strings.TrimSpace(b.Meta.Date)) + "</dc:date>\n")
	}
	s.WriteString(`<meta property="dcterms:modified">` + mod.UTC().Format("2006-01-02T15:04:05Z") + "</meta>\n")
	// A reflowable book, said out loud: a reader (a Kindle converting
	// to Enhanced Typesetting) need not guess the layout.
	s.WriteString("<meta property=\"rendition:layout\">reflowable</meta>\n")
	s.WriteString("<meta property=\"rendition:orientation\">auto</meta>\n")
	cover := ""
	for _, bf := range files {
		// The cover is a raster image: an SVG cover stops a Kindle
		// converting the book to Enhanced Typesetting, so a cover.svg
		// is carried as a picture but never declared the cover.
		if strings.HasPrefix(path.Base(bf.path), "cover.") && rasterCover(html.MediaType(bf.path)) {
			cover = bf.path
			s.WriteString(`<meta name="cover" content="` + itemID(bf.path) + "\"/>\n")
			break
		}
	}
	s.WriteString("</metadata>\n<manifest>\n")
	s.WriteString(`<item id="nav" href="` + navFile + `" media-type="application/xhtml+xml" properties="nav"/>` + "\n")
	s.WriteString(`<item id="ncx" href="` + ncxFile + `" media-type="application/x-dtbncx+xml"/>` + "\n")
	s.WriteString(`<item id="css" href="` + cssFile + `" media-type="text/css"/>` + "\n")
	for _, ch := range chs {
		s.WriteString(`<item id="` + itemID(ch.file) + `" href="` + ch.file + `" media-type="application/xhtml+xml"/>` + "\n")
	}
	for _, bf := range files {
		name := bf.path
		props := ""
		if name == cover {
			props = ` properties="cover-image"`
		}
		s.WriteString(`<item id="` + itemID(name) + `" href="` + html.Esc(name) + `" media-type="` + html.MediaType(name) + `"` +
			props + "/>\n")
	}
	if direction.LangRTL(lang) {
		s.WriteString("</manifest>\n<spine toc=\"ncx\" page-progression-direction=\"rtl\">\n")
	} else {
		s.WriteString("</manifest>\n<spine toc=\"ncx\">\n")
	}
	for _, ch := range chs {
		s.WriteString(`<itemref idref="` + itemID(ch.file) + "\"/>\n")
	}
	s.WriteString("</spine>\n</package>\n")
	return s.String()
}

// rasterCover tells whether a media type may be declared the cover:
// PNG, JPEG or GIF. SVG may not (see opf).
func rasterCover(mediaType string) bool {
	switch mediaType {
	case "image/png", "image/jpeg", "image/gif":
		return true
	}
	return false
}

// itemID is a manifest id for a file: an XML name.
func itemID(name string) string {
	var b bytes.Buffer
	b.WriteString("i-")
	for _, r := range name {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}
