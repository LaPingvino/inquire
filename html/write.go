// Package html writes an InQuire document as one self-contained HTML
// file (polyglot XHTML5: well-formed XML that browsers read as HTML) and
// reads HTML back into the content model (docs/DESIGN.md §14).
//
// Paragraph and character styles become CSS classes, generated from the
// resolved styles; ids stay element ids; footnotes become a list at the
// end with links both ways; pictures are embedded as data: URIs. Fields
// are filled from the document's data, tracked changes are accepted
// (Options.ShowChanges shows them as <ins>/<del>) and comments are left
// out, as in render's final output.
//
// The fragment writer (Fragment) and the reader (Importer) are exported
// for the formats built on XHTML (EPUB).
package html

import (
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"path"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/barcode"
	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/direction"
	"github.com/LaPingvino/inquire/internal/metaview"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
)

// Options change how a document is written.
type Options struct {
	// ShowChanges shows tracked changes as <ins>/<del> and comments in
	// brackets; by default insertions are accepted, deletions and
	// comments left out.
	ShowChanges bool
}

// Write writes the document as one HTML file.
func Write(b *bundle.Bundle, w io.Writer, opt Options) error {
	b = metaview.View(b, metaview.Any) // no browser shows a metafile: their PNG drawings
	f := NewFragment(b, opt)
	var s strings.Builder
	lang := b.Meta.Lang
	if lang == "" {
		lang = "en"
	}
	s.WriteString("<!DOCTYPE html>\n")
	dir := "ltr"
	if direction.LangRTL(lang) {
		dir = "rtl"
	}
	s.WriteString(`<html xmlns="http://www.w3.org/1999/xhtml" lang="` + Esc(lang) + `" xml:lang="` + Esc(lang) + `" dir="` + dir + "\">\n<head>\n")
	s.WriteString("<meta charset=\"utf-8\"/>\n")
	s.WriteString("<meta name=\"generator\" content=\"InQuire\"/>\n")
	title := b.Meta.Title
	if title == "" {
		title = firstHeading(b.Doc.Blocks)
	}
	s.WriteString("<title>" + Esc(title) + "</title>\n")
	if b.Meta.Author != "" {
		s.WriteString(`<meta name="author" content="` + Esc(b.Meta.Author) + "\"/>\n")
	}
	if b.Meta.Date != "" {
		s.WriteString(`<meta name="dcterms.date" content="` + Esc(b.Meta.Date) + "\"/>\n")
	}
	s.WriteString("<style>\n" + CSS(b.Styles) + "</style>\n</head>\n<body>\n")
	f.Blocks(&s, b.Doc.Blocks)
	f.Notes(&s)
	s.WriteString("</body>\n</html>\n")
	_, err := io.WriteString(w, s.String())
	return err
}

func firstHeading(bs []*model.Block) string {
	for _, b := range bs {
		if b.Kind == model.Heading {
			return model.PlainText(b.Inlines)
		}
	}
	return "Untitled"
}

// Fragment writes blocks as XHTML for a page: Write's body, or an EPUB
// chapter's.
type Fragment struct {
	B   *bundle.Bundle
	Opt Options
	// EPUB marks notes with epub:type and writes each as an <aside>.
	EPUB bool
	// Href rewrites a link's target (nil: as is); EPUB points #id at the
	// chapter holding it.
	Href func(url string) string
	// Src is a picture's src (nil: a data: URI when the bundle has the
	// file, else the URL as written).
	Src func(url string) string

	notes   map[string]*model.Block
	num     map[string]int // a note's number, from 1, by label
	pending []string       // notes referred to since the last Notes
	refs    map[string]int // references written, by label
}

// NewFragment is a fragment writer for the bundle.
func NewFragment(b *bundle.Bundle, opt Options) *Fragment {
	f := &Fragment{B: b, Opt: opt, notes: map[string]*model.Block{}, num: map[string]int{}, refs: map[string]int{}}
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
		if bl.Kind == model.Footnote {
			f.notes[bl.Label] = bl
		}
		return true
	})
	return f
}

// NoteID is the element id of a footnote's text.
func NoteID(label string) string { return "fn-" + idSafe(label) }

// NoteRefID is the element id of the n-th (from 1) reference to a note.
func NoteRefID(label string, n int) string {
	if n > 1 {
		return "fnref-" + idSafe(label) + "-" + strconv.Itoa(n)
	}
	return "fnref-" + idSafe(label)
}

func idSafe(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	return b.String()
}

// Esc escapes text and attribute values for XML.
func Esc(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		default:
			if r < 0x20 && r != '\t' && r != '\n' && r != '\r' || r == 0xFFFE || r == 0xFFFF {
				continue // not allowed in XML
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}

// direct is a paragraph's own formatting (attributes named as
// styles.toml's: align, space-before, indent-left, keep-with-next,
// page-break-before…) as its style attribute, lengths in em of its
// style's size; "" for none. The data- attributes keep them too.
func (f *Fragment) direct(b *model.Block) string {
	a := b.Attr
	p, set := style.Direct(a, false)
	if !set {
		return ""
	}
	size := 12.0
	if f.B != nil && f.B.Styles != nil {
		name := a.Style()
		if name == "" {
			name = "Normal"
		}
		if r := f.B.Styles.Resolve(style.Paragraph, name); r.Size != nil && r.Size.Pt() > 0 {
			size = r.Size.Pt()
		}
	}
	d := decls(p, style.Props{}, size)
	if len(d) == 0 {
		return ""
	}
	return ` style="` + Esc(strings.Join(d, "; ")) + `"`
}

// attrs are an element's id, classes and key=value properties (as
// data-key), with extra classes after the block's own.
func attrs(a model.Attr, id string, extra ...string) string {
	var b strings.Builder
	if id == "" {
		id = a.ID
	}
	if id != "" {
		b.WriteString(` id="` + Esc(id) + `"`)
	}
	cls := append(append([]string{}, a.Classes...), extra...)
	if len(cls) > 0 {
		b.WriteString(` class="` + Esc(strings.Join(cls, " ")) + `"`)
	}
	for _, kv := range a.KV {
		if !validName(kv.Key) {
			continue
		}
		if kv.Key == "lang" { // the element's language (polyglot: both), and its direction
			dir := "ltr"
			if direction.LangRTL(kv.Value) {
				dir = "rtl"
			}
			b.WriteString(` lang="` + Esc(kv.Value) + `" xml:lang="` + Esc(kv.Value) + `" dir="` + dir + `"`)
			continue
		}
		b.WriteString(` data-` + kv.Key + `="` + Esc(kv.Value) + `"`)
	}
	return b.String()
}

func validName(k string) bool {
	if k == "" {
		return false
	}
	for _, r := range k {
		ok := r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.'
		if !ok {
			return false
		}
	}
	return true
}

// Blocks writes blocks.
func (f *Fragment) Blocks(s *strings.Builder, bs []*model.Block) {
	for _, b := range bs {
		f.block(s, b)
	}
}

//nolint:gocyclo,funlen // one case a kind of block
func (f *Fragment) block(s *strings.Builder, b *model.Block) {
	switch b.Kind {
	case model.Para:
		s.WriteString("<p" + attrs(b.Attr, "") + f.direct(b) + ">")
		f.Inlines(s, b.Inlines)
		s.WriteString("</p>\n")
	case model.Heading:
		lv := strconv.Itoa(min(max(b.Level, 1), 6))
		id := b.ID()
		if id == "" {
			id = model.Slug(model.PlainText(b.Inlines))
		}
		s.WriteString("<h" + lv + attrs(b.Attr, id) + f.direct(b) + ">")
		f.Inlines(s, b.Inlines)
		s.WriteString("</h" + lv + ">\n")
	case model.List:
		tag := "ul"
		extra := ""
		if b.Ordered {
			tag = "ol"
			if b.Number != model.Decimal {
				extra = ` type="` + b.Number + `"`
			}
			if b.Start > 1 {
				extra += ` start="` + strconv.Itoa(b.Start) + `"`
			}
			if b.Marker == ")" || b.Marker == "()" { // HTML numbers "1."; the mark kept beside
				extra += ` data-marker="` + b.Marker + `"`
			}
		} else if c := b.Attr.Get("bullet"); c != "" && b.Attr.Get("bullet-font") == "" {
			extra = ` style="list-style-type: '` + Esc(strings.ReplaceAll(c, "'", "\\'")) + ` '"`
		}
		s.WriteString("<" + tag + attrs(b.Attr, "") + extra + ">\n")
		for _, it := range b.Children {
			s.WriteString("<li" + attrs(it.Attr, "") + ">")
			f.item(s, it, !b.Loose)
			s.WriteString("</li>\n")
		}
		s.WriteString("</" + tag + ">\n")
	case model.Quote:
		s.WriteString("<blockquote" + attrs(b.Attr, "") + ">\n")
		f.Blocks(s, b.Children)
		s.WriteString("</blockquote>\n")
	case model.Div:
		if b.Attr.Style() == "notes" {
			// speaker notes: hidden by the style sheet, shown in
			// print-notes mode (CSS)
			typ := ` role="note"`
			if f.EPUB {
				typ = ` epub:type="notes"`
			}
			s.WriteString("<aside" + attrs(b.Attr, "") + typ + ">\n")
			f.Blocks(s, b.Children)
			s.WriteString("</aside>\n")
			return
		}
		s.WriteString("<div" + attrs(b.Attr, "") + f.direct(b) + ">\n")
		f.Blocks(s, b.Children)
		s.WriteString("</div>\n")
	case model.Code:
		if raw, ok := strings.CutPrefix(b.Lang, "="); ok {
			if raw == "html" || raw == "xhtml" {
				s.WriteString(b.Text + "\n")
			}
			return
		}
		lang := ""
		if b.Lang != "" {
			lang = ` class="language-` + Esc(b.Lang) + `"`
		}
		s.WriteString("<pre" + attrs(b.Attr, "") + "><code" + lang + ">" + Esc(strings.TrimSuffix(b.Text, "\n")) + "</code></pre>\n")
	case model.Table:
		f.table(s, b)
	case model.Break:
		s.WriteString("<hr" + attrs(b.Attr, "") + "/>\n")
	}
	// footnotes are written by Notes; raw blocks and pauses not at all
}

// item writes a list item: a tight item's paragraphs without <p>.
func (f *Fragment) item(s *strings.Builder, it *model.Block, tight bool) {
	if !tight {
		s.WriteString("\n")
		f.Blocks(s, it.Children)
		return
	}
	for i, c := range it.Children {
		if c.Kind == model.Para && c.Attr.Empty() {
			if i > 0 {
				s.WriteString("<br/>")
			}
			f.Inlines(s, c.Inlines)
			continue
		}
		s.WriteString("\n")
		f.block(s, c)
	}
}

func (f *Fragment) table(s *strings.Builder, b *model.Block) {
	s.WriteString("<table" + attrs(b.Attr, "") + ">\n")
	for r, row := range b.Rows {
		head := r == 0 && b.Header
		if head {
			s.WriteString("<thead>\n")
		} else if r == 0 || r == 1 && b.Header {
			s.WriteString("<tbody>\n")
		}
		s.WriteString("<tr>")
		tag := "td"
		if head {
			tag = "th"
		}
		for c, cell := range row {
			if b.Covered(r, c) {
				continue // a span's covered cells are not cells of their own
			}
			var ds []string
			if c < len(b.Align) && b.Align[c] != "" {
				ds = append(ds, "text-align: "+b.Align[c])
			}
			if bg := b.CellBackgroundAt(r, c); bg != "" {
				ds = append(ds, "background-color: "+bg)
			}
			st := ""
			if len(ds) > 0 {
				st = ` style="` + Esc(strings.Join(ds, "; ")) + `"`
			}
			if sp := b.CellSpanAt(r, c); sp.Cols > 1 || sp.Rows > 1 {
				if sp.Cols > 1 {
					st += fmt.Sprintf(` colspan="%d"`, sp.Cols)
				}
				if sp.Rows > 1 {
					st += fmt.Sprintf(` rowspan="%d"`, sp.Rows)
				}
			}
			s.WriteString("<" + tag + st + ">")
			f.Inlines(s, cell)
			s.WriteString("</" + tag + ">")
		}
		s.WriteString("</tr>\n")
		if head {
			s.WriteString("</thead>\n")
		}
	}
	if len(b.Rows) > 1 || len(b.Rows) == 1 && !b.Header {
		s.WriteString("</tbody>\n")
	}
	s.WriteString("</table>\n")
}

// Inlines writes inlines.
//
//nolint:gocyclo,funlen // one case a kind of inline
func (f *Fragment) Inlines(s *strings.Builder, ins []model.Inline) {
	wrap := func(tag string, in model.Inline) {
		s.WriteString("<" + tag + attrs(in.Attr, "") + ">")
		f.Inlines(s, in.Children)
		s.WriteString("</" + tag + ">")
	}
	for _, in := range ins {
		switch in.Kind {
		case model.Text:
			s.WriteString(Esc(in.Text))
		case model.SoftBreak:
			s.WriteString("\n")
		case model.HardBreak:
			s.WriteString("<br/>")
		case model.CodeSpan:
			s.WriteString("<code" + attrs(in.Attr, "") + ">" + Esc(in.Text) + "</code>")
		case model.RawInline:
			if in.URL == "html" || in.URL == "xhtml" {
				s.WriteString(in.Text)
			}
		case model.Emph:
			wrap("em", in)
		case model.Strong:
			wrap("strong", in)
		case model.Strike:
			wrap("s", in)
		case model.Sub:
			wrap("sub", in)
		case model.Sup:
			wrap("sup", in)
		case model.Span:
			wrap("span", in)
		case model.Link:
			u := in.URL
			if f.Href != nil {
				u = f.Href(u)
			}
			t := ""
			if in.Title != "" {
				t = ` title="` + Esc(in.Title) + `"`
			}
			s.WriteString(`<a href="` + Esc(u) + `"` + t + attrs(in.Attr, "") + ">")
			f.Inlines(s, in.Children)
			s.WriteString("</a>")
		case model.Image:
			f.image(s, in)
		case model.NoteRef:
			f.noteRef(s, in.Text)
		case model.Field:
			if code, is, err := barcode.Parse(in.Text); is && err == nil {
				s.WriteString(code.SVG())
			} else if v, ok := f.B.Field(in.Text); ok {
				s.WriteString(Esc(v))
			} else {
				s.WriteString(Esc("{{" + in.Text + "}}"))
			}
		case model.Insert:
			if !f.Opt.ShowChanges {
				f.Inlines(s, in.Children)
				continue
			}
			s.WriteString("<ins" + changeAttrs(in.Attr) + ">")
			f.Inlines(s, in.Children)
			s.WriteString("</ins>")
		case model.Delete:
			if !f.Opt.ShowChanges {
				continue
			}
			s.WriteString("<del" + changeAttrs(in.Attr) + ">")
			f.Inlines(s, in.Children)
			s.WriteString("</del>")
		case model.Mark:
			if f.Opt.ShowChanges {
				wrap("mark", in)
			} else {
				f.Inlines(s, in.Children)
			}
		case model.Comment:
			if f.Opt.ShowChanges {
				who := in.Attr.Get("author")
				if who != "" {
					who += ": "
				}
				s.WriteString(`<span class="comment">[` + Esc(who+in.Text) + "]</span>")
			}
		}
	}
}

// changeAttrs are a tracked change's author and date.
func changeAttrs(a model.Attr) string {
	out := ""
	if v := a.Get("author"); v != "" {
		out += ` data-author="` + Esc(v) + `"`
	}
	if v := a.Get("date"); v != "" {
		out += ` datetime="` + Esc(v) + `"`
	}
	return out
}

func (f *Fragment) image(s *strings.Builder, in model.Inline) {
	src := in.URL
	switch {
	case f.Src != nil:
		src = f.Src(src)
	default:
		if data, ok := f.B.Files[in.URL]; ok {
			src = DataURI(in.URL, data)
		}
	}
	t := ""
	if in.Title != "" {
		t = ` title="` + Esc(in.Title) + `"`
	}
	if ds := imageDecls(in); len(ds) > 0 {
		t += ` style="` + Esc(strings.Join(ds, "; ")) + `"`
	}
	s.WriteString(`<img src="` + Esc(src) + `" alt="` + Esc(in.Text) + `"` + t + attrs(in.Attr, "") + "/>")
}

// DataURI is a file as a data: URI.
func DataURI(name string, data []byte) string {
	return "data:" + MediaType(name) + ";base64," + base64.StdEncoding.EncodeToString(data)
}

// MediaType is a file's media type by its extension.
func MediaType(name string) string {
	ext := strings.ToLower(path.Ext(name))
	switch ext {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".svg":
		return "image/svg+xml"
	case ".webp":
		return "image/webp"
	case ".css":
		return "text/css"
	case ".xhtml":
		return "application/xhtml+xml"
	case ".ttf":
		return "font/ttf"
	case ".otf":
		return "font/otf"
	case ".woff":
		return "font/woff"
	case ".woff2":
		return "font/woff2"
	}
	if t := mime.TypeByExtension(ext); t != "" {
		t, _, _ = strings.Cut(t, ";")
		return t
	}
	return "application/octet-stream"
}

func (f *Fragment) noteRef(s *strings.Builder, label string) {
	if f.notes[label] == nil {
		s.WriteString(Esc("[^" + label + "]"))
		return
	}
	n, ok := f.num[label]
	if !ok {
		n = len(f.num) + 1
		f.num[label] = n
		f.pending = append(f.pending, label)
	}
	f.refs[label]++
	typ := ""
	if f.EPUB {
		typ = ` epub:type="noteref"`
	}
	href := "#" + NoteID(label)
	if f.Href != nil {
		href = f.Href(href)
	}
	fmt.Fprintf(s, `<a href="%s" id="%s" class="footnote-ref" role="doc-noteref"%s><sup>%d</sup></a>`,
		Esc(href), NoteRefID(label, f.refs[label]), typ, n)
}

// Notes writes the footnotes referred to since the last call (and the
// notes those refer to): a list for HTML, an <aside> each for EPUB.
func (f *Fragment) Notes(s *strings.Builder) {
	if len(f.pending) == 0 {
		return
	}
	if f.EPUB {
		for len(f.pending) > 0 {
			label := f.pending[0]
			f.pending = f.pending[1:]
			fmt.Fprintf(s, `<aside id="%s" class="footnote" epub:type="footnote" role="doc-footnote">`+"\n", NoteID(label))
			f.noteBody(s, label)
			s.WriteString("</aside>\n")
		}
		return
	}
	fmt.Fprintf(s, "<aside class=\"footnotes\" role=\"doc-endnotes\">\n<hr/>\n<ol start=\"%d\">\n", f.num[f.pending[0]])
	for len(f.pending) > 0 {
		label := f.pending[0]
		f.pending = f.pending[1:]
		fmt.Fprintf(s, `<li id="%s">`+"\n", NoteID(label))
		f.noteBody(s, label)
		s.WriteString("</li>\n")
	}
	s.WriteString("</ol>\n</aside>\n")
}

// noteBody is a note's blocks with a link back to its first reference
// at the end of its last paragraph.
func (f *Fragment) noteBody(s *strings.Builder, label string) {
	n := f.notes[label]
	back := fmt.Sprintf(` <a href="#%s" class="footnote-back" role="doc-backlink">↩</a>`, NoteRefID(label, 1))
	kids := n.Children
	if len(kids) > 0 && kids[len(kids)-1].Kind == model.Para {
		f.Blocks(s, kids[:len(kids)-1])
		last := kids[len(kids)-1]
		s.WriteString("<p" + attrs(last.Attr, "") + ">")
		f.Inlines(s, last.Inlines)
		s.WriteString(back + "</p>\n")
		return
	}
	f.Blocks(s, kids)
	s.WriteString("<p>" + back + "</p>\n")
}

// imageDecls are a picture's own attributes as CSS: its slot (width,
// height), its fit and focal point (object-fit, object-position) and
// its mat (border, padding, background, radius). Its class's style
// carries the same through the style sheet (.Framed on the img).
func imageDecls(in model.Inline) []string {
	var ds []string
	for _, k := range []string{"width", "height"} {
		if v := in.Attr.Get(k); v != "" {
			ds = append(ds, k+": "+v)
		}
	}
	if fit := style.FitOf(in.Attr.Get("fit")); fit != "" {
		ds = append(ds, "object-fit: "+fit)
	}
	if focal := strings.TrimSpace(in.Attr.Get("focal")); focal != "" {
		if _, _, ok := style.ParseFocal(focal); ok {
			ds = append(ds, "object-position: "+focal)
		}
	}
	if d, ok := style.Direct(in.Attr, false); ok {
		for _, decl := range decls(style.BoxOnly(d), style.Props{}, baseSize) {
			ds = append(ds, decl)
		}
	}
	return ds
}
