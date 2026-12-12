package odf

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif" // picture sizes
	_ "image/jpeg"
	_ "image/png"
	"path"
	"strings"

	"github.com/LaPingvino/inquire/images"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/metafile"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// runWriter writes one paragraph's inlines.
type runWriter struct {
	w       *writer
	out     strings.Builder
	link    *office.Mark
	deleted int // inside a deletion: its text went into the change region
	started bool
}

func (w *writer) inlines(ins []model.Inline) string {
	rw := &runWriter{w: w}
	for _, p := range office.Flatten(ins) {
		rw.piece(p)
	}
	rw.closeLink()
	return rw.out.String()
}

func (rw *runWriter) closeLink() {
	if rw.link != nil {
		rw.out.WriteString("</text:a>")
		rw.link = nil
	}
}

func (rw *runWriter) piece(p office.Piece) {
	switch {
	case p.Begin != nil:
		rw.begin(p)
	case p.End != nil:
		rw.end(p)
	case p.Leaf != nil && rw.deleted == 0:
		rw.wrap(p.Marks)
		rw.out.WriteString(rw.leaf(p))
		rw.started = true
	}
}

func (rw *runWriter) begin(p office.Piece) {
	w := rw.w
	m := p.Begin
	switch {
	case m.Kind == model.Insert && rw.deleted == 0:
		id := w.change("insertion", m, "")
		m.URL = id
		rw.out.WriteString(`<text:change-start text:change-id="` + id + `"/>`)
	case m.Kind == model.Delete && rw.deleted == 0:
		id := w.change("deletion", m, model.PlainText(p.Inline.Children))
		rw.out.WriteString(`<text:change text:change-id="` + id + `"/>`)
		rw.deleted++
	case m.Kind == model.Delete:
		rw.deleted++
	case m.Kind == model.Mark && p.Pair > 0 && rw.deleted == 0:
		w.nextID++
		m.URL = fmt.Sprintf("__Annotation__%d", w.nextID)
		rw.out.WriteString(annotation(m.URL, p.Comment))
	case m.Kind == model.Span && m.Attr.ID != "" && rw.deleted == 0:
		rw.out.WriteString(w.bookmark(m.Attr.ID)[0])
	case m.Kind == model.Span && w.inLine[m.Attr.Get("frame")] != nil && rw.deleted == 0:
		rw.out.WriteString(w.freshFrame(w.inLine[m.Attr.Get("frame")])) // a frame set as a character
	}
}

func (rw *runWriter) end(p office.Piece) {
	m := p.End
	switch {
	case m.Kind == model.Delete:
		rw.deleted--
	case rw.deleted > 0:
	case m.Kind == model.Insert:
		rw.out.WriteString(`<text:change-end text:change-id="` + m.URL + `"/>`)
	case m.Kind == model.Mark && p.Pair > 0:
		rw.out.WriteString(`<office:annotation-end office:name="` + m.URL + `"/>`)
	case m.Kind == model.Span && m.Attr.ID != "":
		rw.out.WriteString(rw.w.bookmark(m.Attr.ID)[1])
	}
}

// annotation is an office:annotation (named when it opens a range).
func annotation(name string, c *model.Inline) string {
	var b strings.Builder
	b.WriteString("<office:annotation")
	if name != "" {
		b.WriteString(` office:name="` + name + `"`)
	}
	b.WriteString(">")
	if c != nil {
		author := c.Attr.Get("author")
		if author == "" {
			author = "InQuire"
		}
		b.WriteString("<dc:creator>" + office.Esc(author) + "</dc:creator>")
		if d := c.Attr.Get("date"); d != "" {
			b.WriteString("<dc:date>" + office.Esc(dateTime(d)) + "</dc:date>")
		}
		for _, line := range strings.Split(c.Text, "\n") {
			b.WriteString("<text:p>" + textXML(line, true) + "</text:p>")
		}
	}
	b.WriteString("</office:annotation>")
	return b.String()
}

// change registers a tracked change region; its id.
func (w *writer) change(kind string, m *office.Mark, deleted string) string {
	w.nextID++
	id := fmt.Sprintf("%sct%d", w.prefix, w.nextID)
	author := m.Attr.Get("author")
	if author == "" {
		author = "InQuire"
	}
	info := "<office:change-info><dc:creator>" + office.Esc(author) + "</dc:creator>"
	if d := m.Attr.Get("date"); d != "" {
		info += "<dc:date>" + office.Esc(dateTime(d)) + "</dc:date>"
	}
	info += "</office:change-info>"
	body := ""
	if kind == "deletion" {
		body = "<text:p>" + textXML(deleted, true) + "</text:p>"
	}
	w.changes = append(w.changes, `<text:changed-region text:id="`+id+`"><text:`+kind+`>`+info+body+`</text:`+kind+`></text:changed-region>`)
	return id
}

// wrap opens the link a leaf is in.
func (rw *runWriter) wrap(marks []office.Mark) {
	link := office.Innermost(marks, model.Link)
	if rw.link != nil && (link == nil || link.Key != rw.link.Key) {
		rw.closeLink()
	}
	if link != nil && rw.link == nil {
		title := ""
		if t := link.Attr.Get("title"); t != "" {
			title = ` office:title="` + office.Attr(t) + `"`
		}
		if rw.w.tocLinks {
			title += ` text:style-name="` + indexLink + `" text:visited-style-name="` + indexLink + `"`
		}
		rw.out.WriteString(`<text:a xlink:type="simple" xlink:href="` + office.Attr(link.URL) + `"` + title + `>`)
		rw.link = link
	}
}

func (rw *runWriter) leaf(p office.Piece) string {
	w := rw.w
	in := p.Leaf
	f := office.FormatsOf(p.Marks)
	switch in.Kind {
	case model.Text, model.CodeSpan, model.SoftBreak:
		t := in.Text
		if in.Kind == model.SoftBreak {
			t = " "
		}
		return w.span(&f, in.Kind == model.CodeSpan, textXML(t, !rw.started))
	case model.HardBreak:
		return "<text:line-break/>"
	case model.RawInline:
		if in.URL == "odt" || in.URL == "opendocument" {
			return in.Text
		}
	case model.Image:
		return w.picture(in)
	case model.NoteRef:
		return w.note(in.Text)
	case model.Field:
		return w.span(&f, false, w.field(in.Text))
	case model.Comment:
		if p.Pair == 0 {
			return annotation("", in)
		}
	}
	return ""
}

// span wraps text in the span its formatting asks for.
func (w *writer) span(f *office.Formats, code bool, inner string) string {
	if inner == "" {
		return ""
	}
	parent := f.Style
	if parent == "" && code {
		parent = "CodeChar"
	}
	var a strings.Builder
	if f.Strong {
		a.WriteString(` fo:font-weight="bold"`)
	}
	if f.Emph {
		a.WriteString(` fo:font-style="italic"`)
	}
	if f.Strike {
		a.WriteString(` style:text-line-through-style="solid"`)
	}
	if f.Sub {
		a.WriteString(` style:text-position="sub 58%"`)
	}
	if f.Sup {
		a.WriteString(` style:text-position="super 58%"`)
	}
	if code && f.Style != "" {
		a.WriteString(` fo:font-family="` + monoFont + `"`)
	}
	if d, ok := style.Direct(f.Direct, true); ok {
		a.WriteString(propsAttrs(&d, true) + textBackground(&d))
	}
	name := parent
	if a.Len() > 0 {
		attrs := ""
		if parent != "" {
			attrs = ` style:parent-style-name="` + office.Attr(parent) + `"`
		}
		name = w.autoStyle("text", attrs, "<style:text-properties"+a.String()+"/>")
	}
	if parent != "" {
		w.useStyle(style.Character, parent)
	}
	if name == "" {
		return inner
	}
	return `<text:span text:style-name="` + office.Attr(name) + `">` + inner + "</text:span>"
}

// field is a field: page numbers as ODF's own fields, the others as
// their value inside a bookmark that names the field.
func (w *writer) field(name string) string {
	if counter, ok := strings.CutPrefix(name, model.SeqField); ok {
		return w.sequence(counter)
	}
	switch name {
	case "page":
		return `<text:page-number text:select-page="current">1</text:page-number>`
	case "pages":
		return `<text:page-count>1</text:page-count>`
	case "section", "subsection": // the heading of its level in force on the page
		return `<text:chapter text:display="name" text:outline-level="` + map[string]string{"section": "1", "subsection": "2"}[name] + `"/>`
	}
	v, ok := w.b.Field(name)
	if !ok {
		v = "{{" + name + "}}"
	}
	w.fieldN++
	n := office.Attr(fmt.Sprintf("%s%d_%s", fieldPrefix, w.fieldN, name))
	return `<text:bookmark-start text:name="` + n + `"/>` + textXML(v, false) + `<text:bookmark-end text:name="` + n + `"/>`
}

const fieldPrefix = "_InQ"

// note is a footnote, written where it is referred to.
func (w *writer) note(label string) string {
	w.noteN++
	bl := w.notes[label]
	saved := w.openLists // a note in a list item starts outside any list
	w.openLists = nil
	defer func() { w.openLists = saved }()
	var body strings.Builder
	if bl != nil {
		for _, c := range bl.Children {
			for _, u := range unitsOf(c) {
				if u.b.Kind == model.Para && u.b.Attr.Style() == "" {
					w.useStyle(style.Paragraph, "FootnoteText")
					body.WriteString(`<text:p text:style-name="FootnoteText">` + w.content(u.b, u.b.Attr.ID) + "</text:p>")
					continue
				}
				body.WriteString(w.unitXML(u, nil))
			}
		}
	}
	if body.Len() == 0 {
		body.WriteString("<text:p/>")
	}
	return fmt.Sprintf(`<text:note text:id="%sftn%d" text:note-class="footnote"><text:note-citation>%d</text:note-citation>`+
		`<text:note-body>%s</text:note-body></text:note>`, w.prefix, w.noteN, w.noteN, body.String())
}

// picture is a picture from the bundle's assets, anchored as a character.
func (w *writer) picture(in *model.Inline) string {
	if k := in.URL + "\x00" + in.Attr.String(); len(w.keepPics[k]) > 0 { // the paragraph's own frame, as it was
		q := w.keepPics[k]
		w.keepPics[k] = q[1:]
		return q[0]
	}
	data, ok := w.b.Files[in.URL]
	var href string
	switch {
	case ok && !in.Linked():
		part, ok := w.media[in.URL]
		if !ok {
			part = w.mediaName(in.URL)
			w.media[in.URL] = part
			w.newMedia = append(w.newMedia, office.Part{Name: part, Data: data})
		}
		href = part
	case images.IsRemote(in.URL): // linked by its address, not in the package
		href = in.URL
	case in.URL != "" && !strings.HasPrefix(in.URL, "/") && !strings.Contains(in.URL, ":"):
		// a file beside the document, not in the bundle: linked, relative
		// to the document (ODF counts from inside the package, hence ../)
		href = "../" + in.URL
	default:
		return textXML(in.Text, false)
	}
	cw, ch := pictureSize(data, in.Attr.Get("width"))
	w.picN++
	var b strings.Builder
	anchor := `text:anchor-type="as-char"`
	if in.Attr.Get("anchor") == "paragraph" { // drawn where it says from the paragraph, the text not moved
		anchor = `text:anchor-type="paragraph"`
		for _, k := range []string{"x", "y"} {
			if l, err := units.ParseLength(in.Attr.Get(k)); err == nil {
				pl := units.Length(l)
				anchor += ` svg:` + k + `="` + ptLen(&pl) + `"`
			}
		}
		wrap := "none" // the paragraph's text under it
		if in.Attr.Get("wrap") == "through" {
			wrap = `run-through" style:run-through="foreground`
		}
		anchor += ` draw:style-name="` + w.autoStyle("graphic", ` style:parent-style-name="Graphics"`,
			`<style:graphic-properties style:wrap="`+wrap+`" style:vertical-pos="from-top" style:vertical-rel="paragraph"`+
				` style:horizontal-pos="from-left" style:horizontal-rel="paragraph"/>`) + `"`
	}
	fmt.Fprintf(&b, `<draw:frame draw:name="%sPicture%d" %s svg:width="%s" svg:height="%s"`+zAttr(nil)+`>`+
		`<draw:image xlink:href="%s" xlink:type="simple" xlink:show="embed" xlink:actuate="onLoad"/>`,
		w.prefix, w.picN, anchor, ptLen(&cw), ptLen(&ch), office.Attr(href))
	if in.Title != "" {
		b.WriteString("<svg:title>" + office.Esc(in.Title) + "</svg:title>")
	}
	if in.Text != "" {
		b.WriteString("<svg:desc>" + office.Esc(in.Text) + "</svg:desc>")
	}
	b.WriteString("</draw:frame>")
	return b.String()
}

func (w *writer) mediaName(asset string) string {
	base := path.Base(asset)
	name := "Pictures/" + base
	taken := func(n string) bool {
		for _, p := range w.newMedia {
			if p.Name == n {
				return true
			}
		}
		return w.existing[n]
	}
	for n := 2; taken(name); n++ {
		name = fmt.Sprintf("Pictures/%d-%s", n, base)
	}
	return name
}

// naturalSize is a picture's size in points at 96 dpi (a metafile's
// its own), at most 6 inches wide (3×2 inches if it cannot be read).
func naturalSize(data []byte) (units.Length, units.Length) {
	var w, h float64
	if c, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil && c.Width > 0 && c.Height > 0 {
		w, h = float64(c.Width)*0.75, float64(c.Height)*0.75
	} else if p, err := metafile.Decode(data); err == nil && p.W > 0 && p.H > 0 { // a metafile: its own size
		w, h = p.Bounds()
	} else {
		return 216, 144
	}
	if w > 432 {
		h = h * 432 / w
		w = 432
	}
	return units.Length(w), units.Length(h)
}

func pictureSize(data []byte, width string) (units.Length, units.Length) {
	w, h := naturalSize(data)
	if width == "" {
		return w, h
	}
	pt, err := units.ParseLength(width)
	if err != nil || pt <= 0 {
		return w, h
	}
	return units.Length(pt), units.Length(float64(h) * pt / float64(w))
}
