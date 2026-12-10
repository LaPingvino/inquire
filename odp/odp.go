// Package odp writes a presentation as OpenDocument (ODP) in pure Go
// (docs/DESIGN.md §9.4): a master page a master of the bundle's layout
// (layout.DefaultSlides when it has none) with title and outline
// placeholders where the frames are, a draw:page per slides.Split
// slide, speaker notes as presentation:notes, pictures from the
// bundle's files, tables, and incremental items and pauses as
// on-click "appear" effects.
//
//nolint:lll // XML templates read best on one line each
package odp

import (
	"archive/zip"
	"bytes"
	"fmt"
	"hash/crc32"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/internal/xmlx"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/slides"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// MimeType is ODP's media type, the package's first entry.
const MimeType = "application/vnd.oasis.opendocument.presentation"

const ns = `xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" ` +
	`xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" ` +
	`xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0" xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0" ` +
	`xmlns:xlink="http://www.w3.org/1999/xlink" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:meta="urn:oasis:names:tc:opendocument:xmlns:meta:1.0" ` +
	`xmlns:presentation="urn:oasis:names:tc:opendocument:xmlns:presentation:1.0" xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0" ` +
	`xmlns:smil="urn:oasis:names:tc:opendocument:xmlns:smil-compatible:1.0" xmlns:anim="urn:oasis:names:tc:opendocument:xmlns:animation:1.0" office:version="1.3"`

const xmlHead = `<?xml version="1.0" encoding="UTF-8"?>` + "\n"

func esc(s string) string { return xmlx.Esc(s) }

// cm is a length in points as an ODF length.
func cm(pt float64) string { return fmt.Sprintf("%.3fcm", pt/72*2.54) }

// WriteFile writes a bundle as an .odp file.
func WriteFile(b *bundle.Bundle, path string) error {
	data, err := Write(b)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

type writer struct {
	b                   *bundle.Bundle
	l                   *layout.Layout
	w, h                float64
	titleSize, bodySize float64
	font                string
	masterName          map[string]string // master → style name
	pictures            map[string]string // asset → Pictures/…
	picData             map[string][]byte
	auto                *autoStyles
	lists               []string // list styles beyond L0–L2 (listStyle)
	// pre is before the automatic style names, xml:ids and the like the
	// writer makes ("" fresh; a fresh prefix when patching a package)
	pre string
	// phStyle is the presentation style of a placeholder of a class on a
	// master ("" none)
	phStyle func(master, class string) string
	// pageName is the n-th new page's draw:name; freePart reports
	// whether a part name is free for a new picture
	pageName func(n int) string
	freePart func(name string) bool
}

// ownStyles are the presentation styles a fresh package has.
var ownStyles = map[string]string{"title": "Slide-title", "outline": "Slide-outline1", "subtitle": "Slide-subtitle", "notes": "Slide-notes"}

// styleAttr is the presentation:style-name of a placeholder (with a
// space before it), "" when it has none.
func (w *writer) styleAttr(master, class string) string {
	if s := w.phStyle(master, class); s != "" {
		return ` presentation:style-name="` + esc(s) + `"`
	}
	return ""
}

// Write is a bundle as an .odp package.
func Write(b *bundle.Bundle) ([]byte, error) {
	w := newWriter(b)
	for _, m := range slides.Masters(w.l) {
		w.masterName[m] = ncName(m)
	}
	content := w.content(slides.Split(b))
	styles := w.styles()
	meta := xmlHead + `<office:document-meta ` + ns + `><office:meta><meta:generator>InQuire</meta:generator><dc:title>` + esc(b.Meta.Title) +
		`</dc:title><meta:initial-creator>` + esc(b.Meta.Author) + `</meta:initial-creator></office:meta></office:document-meta>`
	files := map[string][]byte{"content.xml": []byte(content), "styles.xml": []byte(styles), "meta.xml": []byte(meta)}
	for _, name := range w.pictures {
		files[name] = w.picData[name]
	}
	return pack(files)
}

// newWriter is a writer for a bundle with InQuire's own names.
func newWriter(b *bundle.Bundle) *writer {
	w := &writer{b: b, l: slides.Layout(b), masterName: map[string]string{}, pictures: map[string]string{}, picData: map[string][]byte{},
		auto: newAutoStyles(), phStyle: func(_, class string) string { return ownStyles[class] },
		pageName: func(n int) string { return fmt.Sprintf("page%d", n) }, freePart: func(string) bool { return true }}
	w.w, w.h = slides.Size(b)
	w.titleSize, w.bodySize, w.font = 32, 20, "Noto Sans"
	if s := b.Styles.Resolve(style.Paragraph, "SlideTitle").Size; s != nil {
		w.titleSize = s.Pt()
	}
	body := b.Styles.Resolve(style.Paragraph, "SlideBody")
	if body.Size != nil {
		w.bodySize = body.Size.Pt()
	}
	if body.Font != nil {
		w.font = *body.Font
	}
	return w
}

var nonName = regexp.MustCompile(`[^A-Za-z0-9_.-]`)

// ncName is a master's name as a style name (an XML NCName).
func ncName(s string) string {
	n := nonName.ReplaceAllString(s, "_")
	if n == "" || n[0] >= '0' && n[0] <= '9' || n[0] == '-' || n[0] == '.' {
		n = "M" + n
	}
	return n
}

// pack zips the files with mimetype first and stored, and a manifest
// of them all.
func pack(files map[string][]byte) ([]byte, error) {
	var names []string
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	var man strings.Builder
	man.WriteString(xmlHead + `<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0" manifest:version="1.3">`)
	man.WriteString(`<manifest:file-entry manifest:full-path="/" manifest:version="1.3" manifest:media-type="` + MimeType + `"/>`)
	for _, n := range names {
		fmt.Fprintf(&man, `<manifest:file-entry manifest:full-path="%s" manifest:media-type="%s"/>`, esc(n), mediaType(n))
	}
	man.WriteString(`</manifest:manifest>`)
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	mt := []byte(MimeType)
	// stored, no data descriptor, no extra field: readers find it at byte 30
	w, err := z.CreateRaw(&zip.FileHeader{Name: "mimetype", Method: zip.Store, CRC32: crc32.ChecksumIEEE(mt),
		CompressedSize64: uint64(len(mt)), UncompressedSize64: uint64(len(mt))})
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(mt); err != nil {
		return nil, err
	}
	add := func(name string, data []byte) error {
		w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate})
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	if err := add("META-INF/manifest.xml", []byte(man.String())); err != nil {
		return nil, err
	}
	for _, n := range names {
		if err := add(n, files[n]); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func mediaType(name string) string {
	if strings.HasSuffix(name, ".xml") {
		return "text/xml"
	}
	ext := strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))
	if t := imageTypes[ext]; t != "" {
		return t
	}
	return "application/octet-stream"
}

// imageTypes are the media types of the pictures ODP holds, by
// extension (others are kept as octet streams).
var imageTypes = map[string]string{"png": "image/png", "jpg": "image/jpeg", "jpeg": "image/jpeg", "gif": "image/gif",
	"svg": "image/svg+xml", "bmp": "image/bmp", "tif": "image/tiff", "tiff": "image/tiff", "webp": "image/webp",
	"emf": "image/x-emf", "wmf": "image/x-wmf", "svm": "image/x-svm", "pict": "image/x-pict", "pct": "image/x-pict"}

// styles is styles.xml: fonts, the presentation styles, the page layout
// and a master page a master.
func (w *writer) styles() string {
	var x strings.Builder
	x.WriteString(xmlHead + `<office:document-styles ` + ns + `>`)
	x.WriteString(`<office:font-face-decls><style:font-face style:name="` + esc(w.font) + `" svg:font-family="'` + esc(w.font) + `'"/></office:font-face-decls>`)
	font := `style:font-name="` + esc(w.font) + `"`
	x.WriteString(`<office:styles>`)
	x.WriteString(`<style:default-style style:family="graphic"><style:graphic-properties draw:stroke="none" draw:fill="none"/>` +
		`<style:text-properties ` + font + ` fo:font-size="18pt"/></style:default-style>`)
	fmt.Fprintf(&x, `<style:style style:name="Slide-title" style:family="presentation"><style:graphic-properties draw:stroke="none" draw:fill="none" draw:textarea-vertical-align="middle"/>`+
		`<style:paragraph-properties fo:text-align="start"/><style:text-properties %s fo:font-size="%gpt" fo:font-weight="bold"/></style:style>`, font, w.titleSize)
	fmt.Fprintf(&x, `<style:style style:name="Slide-outline1" style:family="presentation"><style:graphic-properties draw:stroke="none" draw:fill="none" draw:textarea-vertical-align="top"/>`+
		`<style:paragraph-properties fo:margin-top="%gpt"/><style:text-properties %s fo:font-size="%gpt"/></style:style>`, w.bodySize*0.4, font, w.bodySize)
	fmt.Fprintf(&x, `<style:style style:name="Slide-subtitle" style:family="presentation"><style:graphic-properties draw:stroke="none" draw:fill="none" draw:textarea-vertical-align="top"/>`+
		`<style:text-properties %s fo:font-size="%gpt"/></style:style>`, font, w.bodySize)
	fmt.Fprintf(&x, `<style:style style:name="Slide-notes" style:family="presentation"><style:graphic-properties draw:stroke="none" draw:fill="none"/>`+
		`<style:text-properties %s fo:font-size="12pt"/></style:style>`, font)
	x.WriteString(`</office:styles><office:automatic-styles>`)
	orient := "landscape"
	if w.h > w.w {
		orient = "portrait"
	}
	fmt.Fprintf(&x, `<style:page-layout style:name="PM1"><style:page-layout-properties fo:margin-top="0cm" fo:margin-bottom="0cm" fo:margin-left="0cm" fo:margin-right="0cm" `+
		`fo:page-width="%s" fo:page-height="%s" style:print-orientation="%s"/></style:page-layout>`, cm(w.w), cm(w.h), orient)
	masters := slides.Masters(w.l)
	for i, m := range masters {
		fill := `draw:fill="none"`
		if r, g, b, ok := units.Color(w.l.Masters[m].Background); ok {
			fill = fmt.Sprintf(`draw:fill="solid" draw:fill-color="#%02x%02x%02x"`, r, g, b)
		}
		fmt.Fprintf(&x, `<style:style style:name="Mdp%d" style:family="drawing-page"><style:drawing-page-properties %s/></style:style>`, i+1, fill)
	}
	x.WriteString(`<style:style style:name="Mgr1" style:family="graphic"><style:graphic-properties draw:stroke="none" draw:fill="none"/></style:style>`)
	var mp strings.Builder
	var textStyles []string
	for i, m := range masters {
		fmt.Fprintf(&mp, `<style:master-page style:name="%s" style:display-name="%s" style:page-layout-name="PM1" draw:style-name="Mdp%d">`,
			w.masterName[m], esc(m), i+1)
		for _, f := range w.l.Frames(m) {
			box := slides.Box{X: f.X.Pt(), Y: f.Y.Pt(), W: f.W.Pt(), H: f.H.Pt()}
			switch {
			case f.Name == "title":
				fmt.Fprintf(&mp, `<draw:frame presentation:style-name="Slide-title" %s presentation:class="title" presentation:placeholder="true"><draw:text-box/></draw:frame>`, geom(box))
			case slides.BodyIndex(f.Name) > 0: // body, and a second column's body2, … as outlines in order
				class, st := "outline", "Slide-outline1"
				if m == slides.TitleMaster && f.Name == "body" {
					class, st = "subtitle", "Slide-subtitle"
				}
				fmt.Fprintf(&mp, `<draw:frame presentation:style-name="%s" %s presentation:class="%s" presentation:placeholder="true"><draw:text-box/></draw:frame>`, st, geom(box), class)
			case f.Text != "":
				name := fmt.Sprintf("MT%d", len(textStyles)+1)
				textStyles = append(textStyles, w.fixedTextStyle(name, f))
				mp.WriteString(w.fixedText(name, f, box))
			}
		}
		mp.WriteString(`</style:master-page>`)
	}
	x.WriteString(strings.Join(textStyles, ""))
	x.WriteString(`</office:automatic-styles><office:master-styles>`)
	x.WriteString(mp.String())
	x.WriteString(`</office:master-styles></office:document-styles>`)
	return x.String()
}

func geom(b slides.Box) string {
	return fmt.Sprintf(`svg:x="%s" svg:y="%s" svg:width="%s" svg:height="%s"`, cm(b.X), cm(b.Y), cm(max(b.W, 0.1)), cm(max(b.H, 0.1)))
}

// fixedTextStyle is the text style of a fixed-text frame's style.
func (w *writer) fixedTextStyle(name string, f layout.Frame) string {
	size := 12.0
	if s := w.b.Styles.Resolve(style.Paragraph, f.Style).Size; s != nil {
		size = s.Pt()
	}
	return fmt.Sprintf(`<style:style style:name="%s" style:family="text"><style:text-properties fo:font-size="%gpt"/></style:style>`, name, size)
}

// fixedText is a master's frame with fixed text ({{page}} a page number
// field), its text in the text style named.
func (w *writer) fixedText(name string, f layout.Frame, box slides.Box) string {
	var x strings.Builder
	fmt.Fprintf(&x, `<draw:frame draw:style-name="Mgr1" %s><draw:text-box><text:p>`, geom(box))
	for _, r := range slides.Runs(djot.ParseInlines(f.Text), w.b) {
		if r.Field == "page" {
			fmt.Fprintf(&x, `<text:span text:style-name="%s"><text:page-number>&lt;number&gt;</text:page-number></text:span>`, name)
			continue
		}
		fmt.Fprintf(&x, `<text:span text:style-name="%s">%s</text:span>`, name, textRun(r.Text, nil))
	}
	x.WriteString(`</text:p></draw:text-box></draw:frame>`)
	return x.String()
}

// textRun is text for text:p: a space after a space (or at the start)
// as text:s, tabs as text:tab, newlines as text:line-break; space
// carries whether the text before ended in a space (nil: at the start).
func textRun(s string, space *bool) string {
	var b strings.Builder
	prev := true // at the start, a space must be written out
	if space != nil {
		prev = *space
	}
	n := 0
	flush := func() {
		if n > 0 {
			fmt.Fprintf(&b, `<text:s text:c="%d"/>`, n)
			n = 0
		}
	}
	for _, r := range s {
		switch r {
		case ' ':
			if prev {
				n++
			} else {
				b.WriteByte(' ')
			}
			prev = true
			continue
		case '\t':
			flush()
			b.WriteString(`<text:tab/>`)
		case '\n':
			flush()
			b.WriteString(`<text:line-break/>`)
		default:
			flush()
			b.WriteString(esc(string(r)))
		}
		prev = r == '\t' || r == '\n'
	}
	flush()
	if space != nil {
		*space = prev
	}
	return b.String()
}
