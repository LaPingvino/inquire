// Package odf reads and writes ODT (docs/DESIGN.md §8): own ODF with
// styles, lists, tables, pictures, footnotes, fields, tracked changes and
// annotations. Import keeps the original package and an index of what it
// mapped (§7), so an export to ODT patches that package and leaves what
// was not edited byte for byte.
package odf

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
	Office   = "urn:oasis:names:tc:opendocument:xmlns:office:1.0"
	Style    = "urn:oasis:names:tc:opendocument:xmlns:style:1.0"
	Text     = "urn:oasis:names:tc:opendocument:xmlns:text:1.0"
	Table    = "urn:oasis:names:tc:opendocument:xmlns:table:1.0"
	Draw     = "urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"
	FO       = "urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"
	XLink    = "http://www.w3.org/1999/xlink"
	DC       = "http://purl.org/dc/elements/1.1/"
	Meta     = "urn:oasis:names:tc:opendocument:xmlns:meta:1.0"
	SVG      = "urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0"
	Manifest = "urn:oasis:names:tc:opendocument:xmlns:manifest:1.0"
	// LOExt is LibreOffice's extensions' (a page's gutter)
	LOExt = "urn:org:documentfoundation:names:experimental:office:xmlns:loext:1.0"
)

const mimeODT = "application/vnd.oasis.opendocument.text"

const xmlHeader = `<?xml version="1.0" encoding="UTF-8"?>` + "\n"

// rootNS are the declarations content.xml and styles.xml carry.
const rootNS = `xmlns:office="` + Office + `" xmlns:style="` + Style + `" xmlns:text="` + Text + `" xmlns:table="` + Table +
	`" xmlns:draw="` + Draw + `" xmlns:fo="` + FO + `" xmlns:xlink="` + XLink + `" xmlns:dc="` + DC + `" xmlns:meta="` + Meta +
	`" xmlns:svg="` + SVG + `" xmlns:loext="` + LOExt + `" office:version="1.3"`

// manifestXML lists the package's parts.
func manifestXML(parts []string) []byte {
	var b strings.Builder
	b.WriteString(xmlHeader + `<manifest:manifest xmlns:manifest="` + Manifest + `" manifest:version="1.3">`)
	b.WriteString(`<manifest:file-entry manifest:full-path="/" manifest:version="1.3" manifest:media-type="` + mimeODT + `"/>`)
	for _, p := range parts {
		b.WriteString(manifestEntry(p))
	}
	b.WriteString("</manifest:manifest>")
	return []byte(b.String())
}

func manifestEntry(p string) string {
	return fmt.Sprintf(`<manifest:file-entry manifest:full-path="%s" manifest:media-type="%s"/>`, office.Attr(p), mediaType(p))
}

func mediaType(p string) string {
	if strings.HasSuffix(p, ".xml") {
		return "text/xml"
	}
	m := map[string]string{"png": "image/png", "jpg": "image/jpeg", "jpeg": "image/jpeg", "gif": "image/gif",
		"svg": "image/svg+xml", "bmp": "image/bmp", "webp": "image/webp",
		"wmf": "image/x-wmf", "emf": "image/x-emf"}[strings.ToLower(strings.TrimPrefix(path.Ext(p), "."))]
	if m == "" {
		m = "application/octet-stream"
	}
	return m
}

func metaXML(m bundle.Meta, props []office.Prop) []byte {
	title, author, date := m.Title, m.Author, m.Date
	var b strings.Builder
	b.WriteString(xmlHeader + `<office:document-meta ` + rootNS + `><office:meta>`)
	b.WriteString(`<meta:generator>` + office.Esc(office.Generator) + `</meta:generator>`)
	if title != "" {
		b.WriteString("<dc:title>" + office.Esc(title) + "</dc:title>")
	}
	if author != "" {
		b.WriteString("<meta:initial-creator>" + office.Esc(author) + "</meta:initial-creator>")
	}
	if date != "" {
		b.WriteString("<meta:creation-date>" + office.Esc(dateTime(date)) + "</meta:creation-date>")
	}
	if m.Lang != "" {
		b.WriteString("<dc:language>" + office.Esc(m.Lang) + "</dc:language>")
	}
	for _, p := range props {
		b.WriteString(`<meta:user-defined meta:name="` + office.Attr(p.Name) + `">` + office.Esc(p.Value) + "</meta:user-defined>")
	}
	b.WriteString("</office:meta></office:document-meta>")
	return []byte(b.String())
}

// dateTime is a date as ODF writes it ("2026-12-09" → midnight).
func dateTime(d string) string {
	if len(d) == 10 && d[4] == '-' && d[7] == '-' {
		return d + "T00:00:00"
	}
	return d
}

// plainDate is the reverse of dateTime.
func plainDate(d string) string {
	d = strings.TrimSuffix(d, "Z")
	return strings.TrimSuffix(d, "T00:00:00")
}

func sortedKeys[V any](m map[string]V) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
