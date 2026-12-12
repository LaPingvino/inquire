// Package ooxml reads and writes DOCX (docs/DESIGN.md §8): own OOXML
// with styles, lists, tables, pictures, footnotes, fields, tracked
// changes and comments. Import keeps the original package and an index
// of what it mapped (§7), so an export to DOCX patches that package and
// leaves what was not edited byte for byte.
package ooxml

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office"
)

// The namespaces.
const (
	W    = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
	R    = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	WP   = "http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"
	A    = "http://schemas.openxmlformats.org/drawingml/2006/main"
	PIC  = "http://schemas.openxmlformats.org/drawingml/2006/picture"
	PR   = "http://schemas.openxmlformats.org/package/2006/relationships"
	CT   = "http://schemas.openxmlformats.org/package/2006/content-types"
	XMLN = "http://www.w3.org/XML/1998/namespace"
	MC   = "http://schemas.openxmlformats.org/markup-compatibility/2006"
	VML  = "urn:schemas-microsoft-com:vml"
)

// relationship types
const (
	relDoc       = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument"
	relStyles    = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles"
	relNumbering = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/numbering"
	relNotes     = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/footnotes"
	relComments  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/comments"
	relSettings  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/settings"
	relImage     = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/image"
	relLink      = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink"
	relCore      = "http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties"
	relApp       = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/extended-properties"
	relCustom    = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/custom-properties"
	relCustomXML = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/customXml"
)

const xmlHeader = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"

// docNS are the namespace declarations document.xml (and notes,
// comments) carry.
const docNS = `xmlns:w="` + W + `" xmlns:r="` + R + `" xmlns:wp="` + WP + `" xmlns:a="` + A + `" xmlns:pic="` + PIC + `"`

// rel is one relationship.
type rel struct {
	ID, Type, Target string
	External         bool
}

// rels are a part's relationships: those it had and those added.
type rels struct {
	items  []rel
	added  []rel
	prefix string
	n      int
}

func newRels(prefix string) *rels { return &rels{prefix: prefix} }

// id is the relationship to target of a type, added if new.
func (r *rels) id(typ, target string, external bool) string {
	for _, x := range append(r.items, r.added...) {
		if x.Type == typ && x.Target == target {
			return x.ID
		}
	}
	r.n++
	for r.has(fmt.Sprintf("%s%d", r.prefix, r.n)) { // made by an earlier export
		r.n++
	}
	x := rel{fmt.Sprintf("%s%d", r.prefix, r.n), typ, target, external}
	r.added = append(r.added, x)
	return x.ID
}

func (r *rels) has(id string) bool {
	for _, x := range append(r.items, r.added...) {
		if x.ID == id {
			return true
		}
	}
	return false
}

// target is the target of a relationship id ("" if none).
func (r *rels) target(id string) (string, bool) {
	for _, x := range append(r.items, r.added...) {
		if x.ID == id {
			return x.Target, x.External
		}
	}
	return "", false
}

func relXML(x rel) string {
	s := fmt.Sprintf(`<Relationship Id="%s" Type="%s" Target="%s"`, office.Attr(x.ID), x.Type, office.Attr(x.Target))
	if x.External {
		s += ` TargetMode="External"`
	}
	return s + "/>"
}

// xml is a fresh .rels part.
func (r *rels) xml() []byte {
	var b strings.Builder
	b.WriteString(xmlHeader + `<Relationships xmlns="` + PR + `">`)
	for _, x := range append(r.items, r.added...) {
		b.WriteString(relXML(x))
	}
	b.WriteString("</Relationships>")
	return []byte(b.String())
}

// patch is the original .rels part with the added relationships before
// its end (the original unchanged when nothing was added).
func (r *rels) patch(orig []byte) []byte {
	if len(r.added) == 0 {
		return orig
	}
	s := string(orig)
	i := strings.LastIndex(s, "</Relationships>")
	if i < 0 {
		return r.xml()
	}
	var b strings.Builder
	for _, x := range r.added {
		b.WriteString(relXML(x))
	}
	return []byte(s[:i] + b.String() + s[i:])
}

// readRels reads a .rels part.
func readRels(data []byte, prefix string) *rels {
	r := newRels(prefix)
	t, err := office.Parse(data)
	if err != nil {
		return r
	}
	for _, x := range t.Root().Children(PR, "Relationship") {
		r.items = append(r.items, rel{x.Get("", "Id"), x.Get("", "Type"), x.Get("", "Target"), x.Get("", "TargetMode") == "External"})
	}
	return r
}

// contentTypes is [Content_Types].xml for the parts.
func contentTypes(parts []string) []byte {
	defaults := map[string]string{"rels": "application/vnd.openxmlformats-package.relationships+xml", "xml": "application/xml"}
	over := map[string]string{
		"/word/document.xml":        "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml",
		"/word/styles.xml":          "application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml",
		"/word/numbering.xml":       "application/vnd.openxmlformats-officedocument.wordprocessingml.numbering+xml",
		"/word/footnotes.xml":       "application/vnd.openxmlformats-officedocument.wordprocessingml.footnotes+xml",
		"/word/comments.xml":        "application/vnd.openxmlformats-officedocument.wordprocessingml.comments+xml",
		"/word/settings.xml":        "application/vnd.openxmlformats-officedocument.wordprocessingml.settings+xml",
		"/docProps/core.xml":        "application/vnd.openxmlformats-package.core-properties+xml",
		"/docProps/app.xml":         "application/vnd.openxmlformats-officedocument.extended-properties+xml",
		"/docProps/custom.xml":      "application/vnd.openxmlformats-officedocument.custom-properties+xml",
		"/customXml/itemProps1.xml": "application/vnd.openxmlformats-officedocument.customXmlProperties+xml",
	}
	var b strings.Builder
	b.WriteString(xmlHeader + `<Types xmlns="` + CT + `">`)
	exts := map[string]bool{}
	for _, p := range parts {
		if ext := strings.TrimPrefix(path.Ext(p), "."); ext != "" && mediaType(ext) != "" {
			exts[ext] = true
		}
	}
	keys := []string{"rels", "xml"}
	for e := range exts {
		if e != "rels" && e != "xml" {
			keys = append(keys, e)
		}
	}
	sort.Strings(keys[2:])
	for _, e := range keys {
		ct := defaults[e]
		if ct == "" {
			ct = mediaType(e)
		}
		fmt.Fprintf(&b, `<Default Extension="%s" ContentType="%s"/>`, e, ct)
	}
	for _, p := range parts {
		switch {
		case strings.HasPrefix(p, "word/header") && strings.HasSuffix(p, ".xml"):
			over["/"+p] = "application/vnd.openxmlformats-officedocument.wordprocessingml.header+xml"
		case strings.HasPrefix(p, "word/footer") && strings.HasSuffix(p, ".xml"):
			over["/"+p] = "application/vnd.openxmlformats-officedocument.wordprocessingml.footer+xml"
		}
		if ct, ok := over["/"+p]; ok {
			fmt.Fprintf(&b, `<Override PartName="/%s" ContentType="%s"/>`, p, ct)
		}
	}
	b.WriteString("</Types>")
	return []byte(b.String())
}

func mediaType(ext string) string {
	return map[string]string{"png": "image/png", "jpg": "image/jpeg", "jpeg": "image/jpeg", "gif": "image/gif",
		"bmp": "image/bmp", "svg": "image/svg+xml", "tif": "image/tiff", "tiff": "image/tiff", "webp": "image/webp",
		"emf": "image/x-emf", "wmf": "image/x-wmf"}[strings.ToLower(ext)]
}

// settingsXML is a fresh settings.xml; lang (meta's) is the language
// Word's theme fonts are chosen for; hyphenate: a style or paragraph
// asks for hyphenation (docDefaults then suppress it where none does).
func settingsXML(lang string, background, mirror, sided, hyphenate bool) []byte {
	themeLang := ""
	if lang != "" {
		themeLang = `<w:themeFontLang w:val="` + office.Attr(lang) + `"/>`
	}
	bg := ""
	if background { // Word shows the document's background colour
		bg = `<w:displayBackgroundShape/>`
	}
	if mirror { // the margins' left the inside, right the outside (the schema's order: after the background)
		bg += `<w:mirrorMargins/>`
	}
	if hyphenate { // hyphenation on, off where a style or paragraph suppresses it (after mirrorMargins)
		bg += `<w:autoHyphenation/>`
	}
	if sided { // even pages' headers and footers their own (after mirrorMargins, before footnotePr)
		bg += `<w:evenAndOddHeaders/>`
	}
	return []byte(xmlHeader + `<w:settings xmlns:w="` + W + `">` + bg + `<w:footnotePr><w:footnote w:id="-1"/><w:footnote w:id="0"/>` +
		`</w:footnotePr><w:compat><w:compatSetting w:name="compatibilityMode" w:uri="http://schemas.microsoft.com/office/word" ` +
		`w:val="15"/></w:compat>` + themeLang + `</w:settings>`)
}

func coreXML(m bundle.Meta) []byte {
	title, author, date := m.Title, m.Author, m.Date
	var b strings.Builder
	b.WriteString(xmlHeader + `<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" ` +
		`xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" ` +
		`xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">`)
	if title != "" {
		b.WriteString("<dc:title>" + office.Esc(title) + "</dc:title>")
	}
	if author != "" {
		b.WriteString("<dc:creator>" + office.Esc(author) + "</dc:creator>")
	}
	if date != "" {
		b.WriteString(`<dcterms:created xsi:type="dcterms:W3CDTF">` + office.Esc(dateTime(date)) + "</dcterms:created>")
	}
	if m.Lang != "" {
		b.WriteString("<dc:language>" + office.Esc(m.Lang) + "</dc:language>")
	}
	b.WriteString("</cp:coreProperties>")
	return []byte(b.String())
}

// customXML is docProps/custom.xml: custom properties, as text.
func customXML(props []office.Prop) []byte {
	var b strings.Builder
	b.WriteString(xmlHeader + `<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/custom-properties" ` +
		`xmlns:vt="http://schemas.openxmlformats.org/officeDocument/2006/docPropsVTypes">`)
	for i, p := range props {
		fmt.Fprintf(&b, `<property fmtid="{D5CDD505-2E9C-101B-9397-08002B2CF9AE}" pid="%d" name="%s"><vt:lpwstr>%s</vt:lpwstr></property>`,
			i+2, office.Attr(p.Name), office.Esc(p.Value))
	}
	b.WriteString("</Properties>")
	return []byte(b.String())
}

// appXML is docProps/app.xml: the program that wrote the file.
func appXML() string {
	return xmlHeader + `<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties">` +
		`<Application>` + office.Esc(office.Generator) + `</Application></Properties>`
}

// dateTime is a date as xsd:dateTime ("2026-12-09" → midnight UTC).
func dateTime(d string) string {
	if len(d) == 10 && d[4] == '-' && d[7] == '-' {
		return d + "T00:00:00Z"
	}
	return d
}

// plainDate is the reverse of dateTime.
func plainDate(d string) string { return strings.TrimSuffix(d, "T00:00:00Z") }
