package ooxml

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif" // picture sizes
	_ "image/jpeg"
	_ "image/png"
	"net/url"
	"path"
	"sort"
	"strings"

	"github.com/LaPingvino/inquire/images"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/metafile"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// runWriter writes one paragraph's inlines: runs, wrapped in hyperlinks
// and tracked changes as their marks say.
type runWriter struct {
	w      *writer
	out    strings.Builder
	link   *office.Mark
	change *office.Mark
}

func (w *writer) inlines(ins []model.Inline) string {
	rw := &runWriter{w: w}
	for _, p := range office.Flatten(ins) {
		rw.piece(p)
	}
	rw.closeChange()
	rw.closeLink()
	return rw.out.String()
}

func (rw *runWriter) closeChange() {
	if rw.change != nil {
		if rw.change.Kind == model.Delete {
			rw.out.WriteString("</w:del>")
		} else {
			rw.out.WriteString("</w:ins>")
		}
		rw.change = nil
	}
}

func (rw *runWriter) closeLink() {
	if rw.link != nil {
		rw.out.WriteString("</w:hyperlink>")
		rw.link = nil
	}
}

func sameMark(a, b *office.Mark) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Kind == b.Kind && a.Key == b.Key
}

func (rw *runWriter) piece(p office.Piece) {
	w := rw.w
	switch {
	case p.Begin != nil:
		switch {
		case p.Begin.Kind == model.Mark && p.Pair > 0:
			fmt.Fprintf(&rw.out, `<w:commentRangeStart w:id="%d"/>`, w.comment(p.Comment, p.Pair))
		case p.Begin.Kind == model.Span && p.Begin.Attr.ID != "":
			bm := w.bookmark(p.Begin.Attr.ID)
			rw.out.WriteString(bm[0])
			p.Begin.URL = bm[1] // its end, written at the span's end
		}
	case p.End != nil:
		switch {
		case p.End.Kind == model.Mark && p.Pair > 0:
			fmt.Fprintf(&rw.out, `<w:commentRangeEnd w:id="%d"/>`, w.comment(p.Comment, p.Pair))
		case p.End.Kind == model.Span && p.End.Attr.ID != "":
			rw.out.WriteString(p.End.URL)
		}
	case p.Leaf != nil:
		rw.wrap(p.Marks)
		rw.out.WriteString(rw.leaf(p))
	}
}

// wrap opens the hyperlink and tracked change the run is in.
func (rw *runWriter) wrap(marks []office.Mark) {
	link := office.Innermost(marks, model.Link)
	change := office.Innermost(marks, model.Insert, model.Delete)
	if !sameMark(rw.link, link) {
		rw.closeChange()
		rw.closeLink()
		if link != nil {
			rw.out.WriteString(rw.w.hyperlink(link))
			rw.link = link
		}
	}
	if !sameMark(rw.change, change) {
		rw.closeChange()
		if change != nil {
			rw.out.WriteString(rw.w.changeStart(change))
			rw.change = change
		}
	}
}

func (w *writer) hyperlink(m *office.Mark) string {
	tip := ""
	if t := m.Attr.Get("title"); t != "" {
		tip = ` w:tooltip="` + office.Attr(t) + `"`
	}
	if strings.HasPrefix(m.URL, "#") {
		return `<w:hyperlink w:anchor="` + office.Attr(m.URL[1:]) + `"` + tip + `>`
	}
	return `<w:hyperlink r:id="` + w.cur.id(relLink, m.URL, true) + `"` + tip + `>`
}

func (w *writer) changeStart(m *office.Mark) string {
	tag := "w:ins"
	if m.Kind == model.Delete {
		tag = "w:del"
	}
	author := m.Attr.Get("author")
	if author == "" {
		author = "InQuire"
	}
	id := w.nextID
	w.nextID++
	s := fmt.Sprintf(`<%s w:id="%d" w:author="%s"`, tag, id, office.Attr(author))
	if d := m.Attr.Get("date"); d != "" {
		s += ` w:date="` + office.Attr(dateTime(d)) + `"`
	}
	return s + ">"
}

// leaf is one leaf's runs.
func (rw *runWriter) leaf(p office.Piece) string {
	w := rw.w
	in := p.Leaf
	deleted := rw.change != nil && rw.change.Kind == model.Delete
	f := office.FormatsOf(p.Marks)
	link := rw.link != nil
	switch in.Kind {
	case model.Text:
		return "<w:r>" + w.rPr(&f, false, link) + textXML(in.Text, deleted) + "</w:r>"
	case model.SoftBreak:
		return "<w:r>" + w.rPr(&f, false, link) + textXML(" ", deleted) + "</w:r>"
	case model.HardBreak:
		return "<w:r><w:br/></w:r>"
	case model.CodeSpan:
		return "<w:r>" + w.rPr(&f, true, link) + textXML(in.Text, deleted) + "</w:r>"
	case model.RawInline:
		if in.URL == "openxml" {
			return in.Text
		}
		return ""
	case model.Image:
		return w.picture(in)
	case model.NoteRef:
		return w.noteRef(in.Text)
	case model.Field:
		return w.field(in.Text, &f, link)
	case model.Comment:
		id := w.comment(in, p.Pair)
		if p.Pair == 0 {
			return fmt.Sprintf(`<w:commentRangeStart w:id="%d"/><w:commentRangeEnd w:id="%d"/>`, id, id) + commentRef(id)
		}
		return commentRef(id)
	}
	return ""
}

func commentRef(id int) string {
	return fmt.Sprintf(`<w:r><w:rPr><w:rStyle w:val="CommentReference"/></w:rPr><w:commentReference w:id="%d"/></w:r>`, id)
}

// field is a field's runs: page numbers as real PAGE/NUMPAGES fields, the
// others as their value inside a bookmark that names the field.
func (w *writer) field(name string, f *office.Formats, link bool) string {
	rPr := w.rPr(f, false, link)
	if counter, ok := strings.CutPrefix(name, seqField); ok { // a caption's number: SEQ, its result the number now
		return `<w:r>` + rPr + `<w:fldChar w:fldCharType="begin"/></w:r><w:r>` + rPr + `<w:instrText xml:space="preserve"> SEQ ` +
			office.Esc(seqName(counter)) + ` \* ` + seqFormats[w.counterDef(counter).LevelStyle(1)] + ` </w:instrText></w:r><w:r>` + rPr +
			`<w:fldChar w:fldCharType="separate"/></w:r><w:r>` + rPr + textXML(w.seqValue(counter), false) + `</w:r><w:r>` + rPr +
			`<w:fldChar w:fldCharType="end"/></w:r>`
	}
	switch name {
	case "page", "pages", "section", "subsection":
		// (a section: the heading of its level in force on the page, Word's STYLEREF)
		instr := map[string]string{"page": "PAGE", "pages": "NUMPAGES", "section": `STYLEREF "heading 1"`,
			"subsection": `STYLEREF "heading 2"`}[name]
		return `<w:r>` + rPr + `<w:fldChar w:fldCharType="begin"/></w:r><w:r>` + rPr + `<w:instrText xml:space="preserve"> ` + instr +
			` </w:instrText></w:r><w:r>` + rPr + `<w:fldChar w:fldCharType="separate"/></w:r><w:r>` + rPr +
			`<w:t>1</w:t></w:r><w:r>` + rPr + `<w:fldChar w:fldCharType="end"/></w:r>`
	}
	v, ok := w.b.Field(name)
	if key, isData := strings.CutPrefix(name, "data."); !ok && isData && !strings.Contains(key, ".") {
		// no value: a mail merge's field, for Word to fill (read back as data.key)
		return `<w:r>` + rPr + `<w:fldChar w:fldCharType="begin"/></w:r><w:r>` + rPr + `<w:instrText xml:space="preserve"> MERGEFIELD ` +
			office.Esc(key) + ` </w:instrText></w:r><w:r>` + rPr + `<w:fldChar w:fldCharType="separate"/></w:r><w:r>` + rPr +
			textXML("«"+key+"»", false) + `</w:r><w:r>` + rPr + `<w:fldChar w:fldCharType="end"/></w:r>`
	}
	if !ok {
		v = "{{" + name + "}}"
	}
	w.fieldN++
	bm := w.bookmark(fmt.Sprintf("%s%d_%s", fieldPrefix, w.fieldN, name))
	return bm[0] + "<w:r>" + rPr + textXML(v, false) + "</w:r>" + bm[1]
}

// fieldPrefix starts the (hidden) bookmarks that name a field around its
// value.
const fieldPrefix = "_InQ"

// rPr order (CT_RPr)
var rPrOrder = func() map[string]int {
	m := map[string]int{}
	for i, n := range strings.Fields(`rStyle rFonts b bCs i iCs caps smallCaps strike dstrike outline shadow emboss imprint
		noProof snapToGrid vanish webHidden color spacing w kern position sz szCs highlight u effect bdr shd fitText vertAlign
		rtl cs em lang eastAsianLayout specVanish oMath`) {
		m[n] = i
	}
	return m
}()

type rprEl struct {
	name, xml string
}

// rPr is a run's properties: its formatting over the template run's look.
func (w *writer) rPr(f *office.Formats, code, link bool) string {
	els := map[string]string{}
	if w.tmplRun != "" {
		if t, err := office.Parse([]byte("<x xmlns:w=\"" + W + "\">" + w.tmplRun + "</x>")); err == nil {
			src := "<x xmlns:w=\"" + W + "\">" + w.tmplRun + "</x>"
			for _, k := range t.Root().Elements() {
				els[k.Name.Local] = src[k.Start:k.End]
			}
		}
	}
	if f != nil {
		addFormats(els, f, w)
	}
	if w.lang != "" {
		els["lang"] = `<w:lang w:val="` + office.Attr(w.lang) + `"/>`
	}
	switch {
	case f != nil && f.Style != "" && code:
		els["rFonts"] = `<w:rFonts w:ascii="` + monoFont + `" w:hAnsi="` + monoFont + `" w:cs="` + monoFont + `"/>`
	case code:
		w.useStyle(style.Character, "CodeChar")
		els["rStyle"] = `<w:rStyle w:val="CodeChar"/>`
	case link && els["rStyle"] == "" && !w.plainLinks:
		w.useStyle(style.Character, "Hyperlink")
		els["rStyle"] = `<w:rStyle w:val="Hyperlink"/>`
	}
	if len(els) == 0 {
		return ""
	}
	var list []rprEl
	for n, x := range els {
		list = append(list, rprEl{n, x})
	}
	sort.Slice(list, func(i, j int) bool {
		oi, iok := rPrOrder[list[i].name]
		oj, jok := rPrOrder[list[j].name]
		if !iok {
			oi = 100
		}
		if !jok {
			oj = 100
		}
		return oi < oj || oi == oj && list[i].name < list[j].name
	})
	var b strings.Builder
	b.WriteString("<w:rPr>")
	for _, e := range list {
		b.WriteString(e.xml)
	}
	b.WriteString("</w:rPr>")
	return b.String()
}

func addFormats(els map[string]string, f *office.Formats, w *writer) {
	if f.Style != "" {
		w.useStyle(style.Character, f.Style)
		els["rStyle"] = `<w:rStyle w:val="` + office.Attr(f.Style) + `"/>`
	}
	if f.Strong {
		els["b"] = "<w:b/>"
	}
	if f.Emph {
		els["i"] = "<w:i/>"
	}
	if f.Strike {
		els["strike"] = "<w:strike/>"
	}
	if f.Sub {
		els["vertAlign"] = `<w:vertAlign w:val="subscript"/>`
	}
	if f.Sup {
		els["vertAlign"] = `<w:vertAlign w:val="superscript"/>`
	}
	runDirectXML(els, f.Direct)
}

const emuPerPt = 12700

// picture is an inline picture from the bundle's assets.
func (w *writer) picture(in *model.Inline) string {
	data, ok := w.b.Files[in.URL]
	blip := "r:embed"
	var rid string
	switch {
	case ok && !in.Linked():
		part, ok := w.media[in.URL]
		if !ok {
			part = w.mediaName(in.URL)
			w.media[in.URL] = part
			w.mediaParts = append(w.mediaParts, office.Part{Name: part, Data: data})
		}
		rid = w.cur.id(relImage, strings.TrimPrefix(part, "word/"), false)
	case images.IsRemote(in.URL), strings.HasPrefix(in.URL, "file:"): // linked, not embedded: Word fetches it
		blip, rid = "r:link", w.cur.id(relImage, in.URL, true)
	case in.URL != "" && !strings.HasPrefix(in.URL, "/") && !strings.Contains(in.URL, ":"):
		// a file beside the document, not in the bundle: linked, relative
		// to the document, as Word links a picture it does not embed
		blip, rid = "r:link", w.cur.id(relImage, (&url.URL{Path: in.URL}).EscapedPath(), true)
	default:
		return "<w:r>" + textXML(in.Text, false) + "</w:r>"
	}
	cx, cy := pictureSize(data, in.Attr.Get("width"))
	id := w.docPr
	w.docPr++
	title := ""
	if in.Title != "" {
		title = ` title="` + office.Attr(in.Title) + `"`
	}
	name := office.Attr(path.Base(in.URL))
	return fmt.Sprintf(`<w:r><w:drawing><wp:inline distT="0" distB="0" distL="0" distR="0"><wp:extent cx="%d" cy="%d"/>`+
		`<wp:docPr id="%d" name="Picture %d" descr="%s"%s/><a:graphic><a:graphicData uri="`+PIC+`"><pic:pic><pic:nvPicPr>`+
		`<pic:cNvPr id="0" name="%s"/><pic:cNvPicPr/></pic:nvPicPr><pic:blipFill><a:blip %s="%s"/><a:stretch><a:fillRect/>`+
		`</a:stretch></pic:blipFill><pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect">`+
		`<a:avLst/></a:prstGeom></pic:spPr></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r>`,
		cx, cy, id, id, office.Attr(in.Text), title, name, blip, rid, cx, cy)
}

// mediaName is a free part name in word/media for an asset.
func (w *writer) mediaName(asset string) string {
	base := path.Base(asset)
	name := "word/media/" + base
	for n := 2; w.mediaTaken(name); n++ {
		name = fmt.Sprintf("word/media/%d-%s", n, base)
	}
	return name
}

func (w *writer) mediaTaken(name string) bool {
	for _, p := range w.mediaParts {
		if p.Name == name {
			return true
		}
	}
	return w.existing != nil && w.existing[name]
}

// naturalSize is a picture's size in EMU at 96 dpi (a metafile's its
// own), at most 6 inches wide (3×2 inches if it cannot be read).
func naturalSize(data []byte) (int64, int64) {
	var cx, cy int64
	if c, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil && c.Width > 0 && c.Height > 0 {
		cx, cy = int64(c.Width)*9525, int64(c.Height)*9525
	} else if p, err := metafile.Decode(data); err == nil && p.W >= 1 && p.H >= 1 { // a metafile: its own size
		cx, cy = int64(p.W*emuPerPt), int64(p.H*emuPerPt)
	} else {
		return 3 * 72 * emuPerPt, 2 * 72 * emuPerPt
	}
	if limit := int64(6 * 72 * emuPerPt); cx > limit {
		cy = cy * limit / cx
		cx = limit
	}
	return cx, cy
}

// pictureSize is the size a picture is shown at: its width attribute
// (the height keeping the aspect), else its natural size.
func pictureSize(data []byte, width string) (int64, int64) {
	cx, cy := naturalSize(data)
	if width == "" {
		return cx, cy
	}
	pt, err := units.ParseLength(width)
	if err != nil || pt <= 0 {
		return cx, cy
	}
	nx := int64(pt * emuPerPt)
	return nx, cy * nx / max(cx, 1)
}

// seqFormats are a counter's numberings as SEQ's \* switch.
var seqFormats = map[string]string{model.Decimal: "ARABIC", model.LowerAlpha: "alphabetic", model.UpperAlpha: "ALPHABETIC",
	model.LowerRoman: "roman", model.UpperRoman: "ROMAN"}

// seqName is a counter's name as a SEQ identifier: one word.
func seqName(s string) string { return strings.Join(strings.Fields(s), "_") }

// seqValue is the number the caption being written shows: the next of
// its counter, in order.
func (w *writer) seqValue(counter string) string {
	if w.seqCount == nil {
		w.seqCount = map[string]int{}
	}
	w.seqCount[counter]++
	c := w.counterDef(counter)
	return model.NumberLabel(c.LevelStyle(1), c.StartAt()-1+w.seqCount[counter])
}
