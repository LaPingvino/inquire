// Package fb2 writes an InQuire document as a FictionBook 2.0 book and
// reads one back (docs/DESIGN.md §14).
//
// Headings become nested sections (a section holds either sections or
// text, so text before a section's first subsection goes into an
// untitled one); emphasis, strong, strikethrough, sub, sup and code map
// one to one; footnotes go into the notes body; pictures are base64
// binaries; tables are FB2 tables. FB2 has no lists: items are written
// as paragraphs that start with a bullet or a number, and read back as
// lists. Paragraph styles are kept in p's style attribute, character
// styles as <style name>, their looks in a stylesheet element.
package fb2

import (
	"encoding/base64"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/html"
	"github.com/LaPingvino/inquire/images"
	"github.com/LaPingvino/inquire/internal/metaview"
	"github.com/LaPingvino/inquire/model"
)

// Options change how a book is written.
type Options struct {
	// ShowChanges shows tracked changes (deletions struck through)
	// instead of accepting them.
	ShowChanges bool
}

// The namespaces.
const (
	NS      = "http://www.gribuser.ru/xml/fictionbook/2.0"
	XLinkNS = "http://www.w3.org/1999/xlink"
)

// list marks by depth; a numbered item is "N. "
var bullets = []string{"• ", "◦ ", "▪ "}

type writer struct {
	b     *bundle.Bundle
	opt   Options
	s     strings.Builder
	notes map[string]*model.Block
	num   map[string]int
	order []string
	bins  map[string]string // an asset → its binary's id
	inA   bool              // writing a link's text
	// speaker are the speaker notes, in order: each is a section of the
	// speaker-notes body, its place in the text an empty paragraph
	// with the section's id and "-at"
	speaker []*model.Block
}

// SpeakerNotes is the name of the body holding a deck's speaker notes.
const SpeakerNotes = "speaker-notes"

func speakerID(n int) string { return fmt.Sprintf("%s-%d", SpeakerNotes, n) }

// section is a heading and what it holds.
type section struct {
	heading *model.Block
	level   int
	content []*model.Block
	kids    []*section
}

// Write writes the document as FB2.
func Write(b *bundle.Bundle, w io.Writer, opt Options) error {
	b = metaview.View(b, metaview.Any) // FB2 holds PNG and JPEG: metafiles as their PNG drawings
	wr := &writer{b: b, opt: opt, notes: map[string]*model.Block{}, num: map[string]int{}, bins: map[string]string{}}
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
		if bl.Kind == model.Footnote {
			wr.notes[bl.Label] = bl
		}
		return true
	})
	wr.binaryIDs()
	var body strings.Builder
	wr.s.Reset()
	for _, sec := range sections(b.Doc.Blocks) {
		wr.section(sec)
	}
	body.WriteString(wr.s.String())
	speaker := wr.speakerBody()
	notes := wr.notesBody()

	var s strings.Builder
	s.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	s.WriteString(`<FictionBook xmlns="` + NS + `" xmlns:l="` + XLinkNS + `">` + "\n")
	s.WriteString("<stylesheet type=\"text/css\">\n" + esc(html.CSS(b.Styles)) + "</stylesheet>\n")
	s.WriteString(wr.description())
	s.WriteString("<body>\n")
	if b.Meta.Title != "" {
		s.WriteString("<title><p>" + esc(b.Meta.Title) + "</p></title>\n")
	}
	s.WriteString(body.String())
	s.WriteString("</body>\n")
	s.WriteString(notes)
	s.WriteString(speaker)
	for _, name := range sortedKeys(wr.bins) {
		fmt.Fprintf(&s, "<binary id=\"%s\" content-type=\"%s\">%s</binary>\n", wr.bins[name], html.MediaType(name),
			base64.StdEncoding.EncodeToString(b.Files[name]))
	}
	s.WriteString("</FictionBook>\n")
	_, err := io.WriteString(w, s.String())
	return err
}

func esc(s string) string { return html.Esc(s) }

func sortedKeys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// binaryIDs names the pictures the text shows, as XML ids.
func (wr *writer) binaryIDs() {
	used := map[string]bool{}
	model.WalkInlines(wr.b.Doc.Blocks, func(in *model.Inline) {
		if in.Kind != model.Image || wr.b.Files[in.URL] == nil || wr.bins[in.URL] != "" {
			return
		}
		id := xmlID(path.Base(in.URL))
		for i := 2; used[id]; i++ {
			id = xmlID(strings.TrimSuffix(path.Base(in.URL), path.Ext(in.URL)) + "-" + strconv.Itoa(i) + path.Ext(in.URL))
		}
		used[id] = true
		wr.bins[in.URL] = id
	})
}

func xmlID(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	id := b.String()
	if id == "" || id[0] >= '0' && id[0] <= '9' || id[0] == '-' || id[0] == '.' {
		id = "i" + id
	}
	return id
}

func (wr *writer) description() string {
	m := wr.b.Meta
	var s strings.Builder
	s.WriteString("<description>\n<title-info>\n<genre>prose</genre>\n")
	authors := splitAuthors(m.Author)
	if len(authors) == 0 {
		authors = []string{""}
	}
	for _, a := range authors {
		s.WriteString(author(a))
	}
	title := m.Title
	if title == "" {
		title = "Untitled"
	}
	s.WriteString("<book-title>" + esc(title) + "</book-title>\n")
	if m.Date != "" {
		s.WriteString("<date>" + esc(m.Date) + "</date>\n")
	}
	lang := m.Lang
	if lang == "" {
		lang = "en"
	}
	s.WriteString("<lang>" + esc(lang) + "</lang>\n</title-info>\n")
	s.WriteString("<document-info>\n<author><nickname>InQuire</nickname></author>\n<program-used>InQuire</program-used>\n")
	if m.Date != "" {
		s.WriteString("<date>" + esc(m.Date) + "</date>\n")
	} else {
		s.WriteString("<date></date>\n")
	}
	s.WriteString("<id>" + esc(bookID(wr.b)) + "</id>\n<version>1.0</version>\n</document-info>\n</description>\n")
	return s.String()
}

// splitAuthors reads "A, B" as two authors.
func splitAuthors(s string) []string {
	var out []string
	for _, a := range strings.Split(s, ",") {
		if a = strings.TrimSpace(a); a != "" {
			out = append(out, a)
		}
	}
	return out
}

// author is an author's name as FB2 splits it: the last word the last
// name, the rest the first; one word a nickname.
func author(name string) string {
	f := strings.Fields(name)
	switch len(f) {
	case 0:
		return "<author><nickname>Unknown</nickname></author>\n"
	case 1:
		return "<author><nickname>" + esc(f[0]) + "</nickname></author>\n"
	}
	first := f[0]
	middle := strings.Join(f[1:len(f)-1], " ")
	s := "<author><first-name>" + esc(first) + "</first-name>"
	if middle != "" {
		s += "<middle-name>" + esc(middle) + "</middle-name>"
	}
	return s + "<last-name>" + esc(f[len(f)-1]) + "</last-name></author>\n"
}

func bookID(b *bundle.Bundle) string {
	var h uint64 = 14695981039346656037 // FNV-1a over the title, author and text
	for _, c := range []byte(b.Meta.Title + "\x00" + b.Meta.Author + "\x00" + b.Content) {
		h ^= uint64(c)
		h *= 1099511628211
	}
	return fmt.Sprintf("inquire-%016x", h)
}

// sections nests the top-level blocks under their headings.
func sections(bs []*model.Block) []*section {
	top := 7
	for _, bl := range bs {
		if bl.Kind == model.Heading && bl.Level < top {
			top = bl.Level
		}
	}
	root := &section{level: top - 1}
	stack := []*section{root}
	for _, bl := range bs {
		if bl.Kind == model.Footnote {
			continue
		}
		if bl.Kind == model.Heading {
			for len(stack) > 1 && stack[len(stack)-1].level >= bl.Level {
				stack = stack[:len(stack)-1]
			}
			s := &section{heading: bl, level: bl.Level}
			parent := stack[len(stack)-1]
			parent.kids = append(parent.kids, s)
			stack = append(stack, s)
			continue
		}
		cur := stack[len(stack)-1]
		if len(cur.kids) > 0 { // text after subsections: an untitled one
			last := cur.kids[len(cur.kids)-1]
			if last.heading != nil {
				last = &section{level: cur.level + 1}
				cur.kids = append(cur.kids, last)
			}
			last.content = append(last.content, bl)
			continue
		}
		cur.content = append(cur.content, bl)
	}
	if len(root.content) > 0 {
		root.kids = append([]*section{{level: top, content: root.content}}, root.kids...)
	}
	if len(root.kids) == 0 {
		root.kids = []*section{{level: top}}
	}
	return root.kids
}

func (wr *writer) section(sec *section) {
	s := &wr.s
	s.WriteString("<section")
	if sec.heading != nil {
		id := sec.heading.ID()
		if id == "" {
			id = model.Slug(model.PlainText(sec.heading.Inlines))
		}
		s.WriteString(` id="` + esc(id) + `"`)
	}
	s.WriteString(">\n")
	if sec.heading != nil {
		s.WriteString("<title><p>")
		wr.inlines(sec.heading.Inlines)
		s.WriteString("</p></title>\n")
	}
	switch {
	case len(sec.kids) > 0:
		if len(sec.content) > 0 {
			wr.section(&section{level: sec.level + 1, content: sec.content})
		}
		for _, k := range sec.kids {
			wr.section(k)
		}
	case len(sec.content) > 0:
		wr.blocks(sec.content, false)
	default:
		s.WriteString("<empty-line/>\n")
	}
	s.WriteString("</section>\n")
}

// blocks writes blocks; inCite is inside a <cite>, which holds no
// pictures.
func (wr *writer) blocks(bs []*model.Block, inCite bool) {
	for _, b := range bs {
		wr.block(b, inCite)
	}
}

//nolint:gocyclo,funlen // one case a kind of block
func (wr *writer) block(b *model.Block, inCite bool) {
	s := &wr.s
	switch b.Kind {
	case model.Para:
		if len(b.Inlines) == 1 && b.Inlines[0].Kind == model.Image && !inCite && wr.bins[b.Inlines[0].URL] != "" {
			wr.image(b.Inlines[0], b.Attr.ID)
			s.WriteString("\n")
			return
		}
		wr.para(b, "")
	case model.Heading:
		s.WriteString("<subtitle" + pAttrs(b.Attr) + ">")
		wr.inlines(b.Inlines)
		s.WriteString("</subtitle>\n")
	case model.List:
		wr.list(b, 0)
	case model.Quote:
		if inCite {
			wr.blocks(b.Children, true)
			return
		}
		s.WriteString("<cite" + idAttr(b.Attr.ID) + ">\n")
		wr.blocks(b.Children, true)
		s.WriteString("</cite>\n")
	case model.Div:
		if b.Attr.Style() == "notes" {
			wr.speaker = append(wr.speaker, b)
			fmt.Fprintf(&wr.s, "<p id=\"%s-at\"></p>\n", speakerID(len(wr.speaker)))
			return
		}
		wr.blocks(b.Children, inCite)
	case model.Code:
		if strings.HasPrefix(b.Lang, "=") {
			return
		}
		for i, line := range strings.Split(strings.TrimSuffix(b.Text, "\n"), "\n") {
			id := ""
			if i == 0 {
				id = idAttr(b.Attr.ID)
			}
			s.WriteString("<p" + id + "><code>" + esc(line) + "</code></p>\n")
		}
	case model.Table:
		wr.table(b)
	case model.Break:
		s.WriteString("<subtitle>* * *</subtitle>\n")
	}
}

func idAttr(id string) string {
	if id == "" {
		return ""
	}
	return ` id="` + esc(id) + `"`
}

// pAttrs are a paragraph's id and style (its classes).
func pAttrs(a model.Attr) string {
	out := idAttr(a.ID)
	if len(a.Classes) > 0 {
		out += ` style="` + esc(strings.Join(a.Classes, " ")) + `"`
	}
	return out
}

func (wr *writer) para(b *model.Block, mark string) {
	wr.s.WriteString("<p" + pAttrs(b.Attr) + ">" + esc(mark))
	wr.inlines(b.Inlines)
	wr.s.WriteString("</p>\n")
}

// list writes items as paragraphs led by their mark.
func (wr *writer) list(l *model.Block, depth int) {
	n := l.Start
	if n == 0 {
		n = 1
	}
	for i, it := range l.Children {
		mark := bullets[min(depth, len(bullets)-1)]
		if l.Ordered { // as it reads: "c) ", "(iv) "
			mark = model.ListMark(l, n+i) + " "
		}
		mark = strings.Repeat("  ", depth) + mark
		marked := false
		for _, c := range it.Children {
			switch {
			case c.Kind == model.List:
				wr.list(c, depth+1)
			case c.Kind == model.Para && !marked:
				wr.para(c, mark)
				marked = true
			default:
				wr.block(c, false)
			}
		}
		if !marked && len(it.Children) == 0 {
			wr.s.WriteString("<p>" + esc(mark) + "</p>\n")
		}
	}
}

func (wr *writer) table(b *model.Block) {
	s := &wr.s
	s.WriteString("<table" + idAttr(b.Attr.ID) + ">\n")
	for r, row := range b.Rows {
		s.WriteString("<tr>")
		tag := "td"
		if r == 0 && b.Header {
			tag = "th"
		}
		for c, cell := range row {
			al := ""
			if c < len(b.Align) && b.Align[c] != "" {
				al = ` align="` + b.Align[c] + `"`
			}
			s.WriteString("<" + tag + al + ">")
			wr.inlines(cell)
			s.WriteString("</" + tag + ">")
		}
		s.WriteString("</tr>\n")
	}
	s.WriteString("</table>\n")
}

func (wr *writer) image(in model.Inline, id string) {
	alt := ""
	if in.Text != "" {
		alt = ` alt="` + esc(in.Text) + `"`
	}
	if in.Title != "" {
		alt += ` title="` + esc(in.Title) + `"`
	}
	wr.s.WriteString(`<image l:href="#` + esc(wr.bins[in.URL]) + `"` + alt + idAttr(id) + "/>")
}

//nolint:gocyclo,funlen // one case a kind of inline
func (wr *writer) inlines(ins []model.Inline) {
	s := &wr.s
	wrap := func(tag string, in model.Inline) {
		s.WriteString("<" + tag + ">")
		wr.inlines(in.Children)
		s.WriteString("</" + tag + ">")
	}
	for _, in := range ins {
		switch in.Kind {
		case model.Text:
			s.WriteString(esc(in.Text))
		case model.SoftBreak, model.HardBreak:
			s.WriteString(" ") // FB2's paragraphs have no line breaks
		case model.CodeSpan:
			s.WriteString("<code>" + esc(in.Text) + "</code>")
		case model.Emph:
			wrap("emphasis", in)
		case model.Strong:
			wrap("strong", in)
		case model.Strike:
			wrap("strikethrough", in)
		case model.Sub:
			wrap("sub", in)
		case model.Sup:
			wrap("sup", in)
		case model.Span:
			if st := in.Attr.Style(); st != "" {
				s.WriteString(`<style name="` + esc(st) + `">`)
				wr.inlines(in.Children)
				s.WriteString("</style>")
			} else {
				wr.inlines(in.Children)
			}
		case model.Link:
			s.WriteString(`<a l:href="` + esc(in.URL) + `">`)
			saved := wr.inA
			wr.inA = true
			wr.inlines(in.Children)
			wr.inA = saved
			s.WriteString("</a>")
		case model.Image:
			switch {
			case wr.bins[in.URL] != "":
				wr.image(in, "")
			case images.IsRemote(in.URL) && !wr.inA:
				// FB2 holds its pictures as binaries: one named by its
				// address is a link to it, its description the text
				text := in.Text
				if text == "" {
					text = in.URL
				}
				s.WriteString(`<a l:href="` + esc(in.URL) + `">` + esc(text) + "</a>")
			default:
				s.WriteString(esc(in.Text))
			}
		case model.NoteRef:
			wr.noteRef(in.Text)
		case model.Field:
			if v, ok := wr.b.Field(in.Text); ok {
				s.WriteString(esc(v))
			} else {
				s.WriteString(esc("{{" + in.Text + "}}"))
			}
		case model.Insert, model.Mark:
			wr.inlines(in.Children)
		case model.Delete:
			if wr.opt.ShowChanges {
				wrap("strikethrough", in)
			}
		case model.Comment:
			if wr.opt.ShowChanges {
				s.WriteString("<emphasis>[" + esc(in.Text) + "]</emphasis>")
			}
		}
	}
}

func (wr *writer) noteRef(label string) {
	if wr.notes[label] == nil {
		wr.s.WriteString(esc("[^" + label + "]"))
		return
	}
	n, ok := wr.num[label]
	if !ok {
		n = len(wr.num) + 1
		wr.num[label] = n
		wr.order = append(wr.order, label)
	}
	fmt.Fprintf(&wr.s, `<a l:href="#%s" type="note">[%d]</a>`, html.NoteID(label), n)
}

// speakerBody is the speaker notes as a body of their own, a section
// each (written before the notes: they may refer to notes).
func (wr *writer) speakerBody() string {
	if len(wr.speaker) == 0 {
		return ""
	}
	var out strings.Builder
	out.WriteString("<body name=\"" + SpeakerNotes + "\">\n")
	for i, bl := range wr.speaker {
		wr.s.Reset()
		fmt.Fprintf(&wr.s, "<section id=\"%s\">\n", speakerID(i+1))
		if len(bl.Children) == 0 {
			wr.s.WriteString("<empty-line/>\n")
		}
		wr.blocks(bl.Children, false)
		wr.s.WriteString("</section>\n")
		out.WriteString(wr.s.String())
	}
	out.WriteString("</body>\n")
	return out.String()
}

// notesBody is the notes, in the order they are first referred to.
func (wr *writer) notesBody() string {
	if len(wr.order) == 0 {
		return ""
	}
	var out strings.Builder
	out.WriteString("<body name=\"notes\">\n<title><p>Notes</p></title>\n")
	for i := 0; i < len(wr.order); i++ { // a note may refer to another: the order grows
		label := wr.order[i]
		wr.s.Reset()
		fmt.Fprintf(&wr.s, "<section id=\"%s\">\n<title><p>%d</p></title>\n", html.NoteID(label), wr.num[label])
		kids := wr.notes[label].Children
		if len(kids) == 0 {
			wr.s.WriteString("<empty-line/>\n")
		}
		wr.blocks(kids, false)
		wr.s.WriteString("</section>\n")
		out.WriteString(wr.s.String())
	}
	out.WriteString("</body>\n")
	return out.String()
}
