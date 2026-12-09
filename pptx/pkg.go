// Package pptx writes a presentation as PowerPoint (OOXML
// PresentationML), in pure Go (docs/DESIGN.md §9.4): one slide master,
// a slide layout per master of the bundle's layout (layout.DefaultSlides
// when it has none) with title and body placeholders where the frames
// are, a slide per slides.Split slide, speaker notes as notes slides,
// pictures from the bundle's files, tables, and incremental items and
// pauses as click-by-click "appear" builds.
package pptx

import (
	"archive/zip"
	"bytes"
	"fmt"
	"math"
	"sort"
	"strings"
)

// Relationship and content types.
const (
	nsRel     = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	relOffice = nsRel + "/officeDocument"
	relCore   = "http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties"
	relApp    = nsRel + "/extended-properties"
	relSlide  = nsRel + "/slide"
	relMaster = nsRel + "/slideMaster"
	relLayout = nsRel + "/slideLayout"
	relTheme  = nsRel + "/theme"
	relNotesM = nsRel + "/notesMaster"
	relNotes  = nsRel + "/notesSlide"
	relImage  = nsRel + "/image"
	relLink   = nsRel + "/hyperlink"
	relPres   = nsRel + "/presProps"
	relView   = nsRel + "/viewProps"
	relTables = nsRel + "/tableStyles"

	ctPrefix = "application/vnd.openxmlformats-officedocument.presentationml."
	ctPres   = ctPrefix + "presentation.main+xml"
	ctSlide  = ctPrefix + "slide+xml"
	ctMaster = ctPrefix + "slideMaster+xml"
	ctLayout = ctPrefix + "slideLayout+xml"
	ctNotesM = ctPrefix + "notesMaster+xml"
	ctNotes  = ctPrefix + "notesSlide+xml"
	ctProps  = ctPrefix + "presProps+xml"
	ctView   = ctPrefix + "viewProps+xml"
	ctTables = ctPrefix + "tableStyles+xml"
	ctTheme  = "application/vnd.openxmlformats-officedocument.theme+xml"
	ctCore   = "application/vnd.openxmlformats-package.core-properties+xml"
	ctApp    = "application/vnd.openxmlformats-officedocument.extended-properties+xml"
)

const xmlHead = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"

// emu is EMUs (English Metric Units) a point.
const emu = 12700

func e(pt float64) int64 { return int64(math.Round(pt * emu)) }

// pkg is the parts of an OPC package being written.
type pkg struct {
	names     []string
	parts     map[string][]byte
	overrides map[string]string
	defaults  map[string]string
}

func newPkg() *pkg {
	return &pkg{parts: map[string][]byte{}, overrides: map[string]string{},
		defaults: map[string]string{"xml": "application/xml", "rels": "application/vnd.openxmlformats-package.relationships+xml"}}
}

// add adds a part; ct "" leaves it to the extension's default.
func (p *pkg) add(name string, data []byte, ct string) {
	if _, ok := p.parts[name]; !ok {
		p.names = append(p.names, name)
	}
	p.parts[name] = data
	if ct != "" {
		p.overrides["/"+name] = ct
	}
}

func (p *pkg) zip() ([]byte, error) {
	var ct strings.Builder
	ct.WriteString(xmlHead + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`)
	var exts []string
	for x := range p.defaults {
		exts = append(exts, x)
	}
	sort.Strings(exts)
	for _, x := range exts {
		fmt.Fprintf(&ct, `<Default Extension="%s" ContentType="%s"/>`, x, p.defaults[x])
	}
	for _, n := range p.names {
		if t, ok := p.overrides["/"+n]; ok {
			fmt.Fprintf(&ct, `<Override PartName="/%s" ContentType="%s"/>`, n, t)
		}
	}
	ct.WriteString(`</Types>`)
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	write := func(name string, data []byte) error {
		w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate})
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	if err := write("[Content_Types].xml", []byte(ct.String())); err != nil {
		return nil, err
	}
	for _, n := range p.names {
		if err := write(n, p.parts[n]); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// rels is a part's relationships.
type rels struct{ list [][4]string } // id, type, target, mode

func (r *rels) add(typ, target string) string {
	id := fmt.Sprintf("rId%d", len(r.list)+1)
	r.list = append(r.list, [4]string{id, typ, target, ""})
	return id
}

func (r *rels) external(typ, target string) string {
	for _, x := range r.list {
		if x[1] == typ && x[2] == target && x[3] != "" {
			return x[0]
		}
	}
	id := fmt.Sprintf("rId%d", len(r.list)+1)
	r.list = append(r.list, [4]string{id, typ, target, "External"})
	return id
}

func (r *rels) xml() []byte {
	var b strings.Builder
	b.WriteString(xmlHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for _, x := range r.list {
		fmt.Fprintf(&b, `<Relationship Id="%s" Type="%s" Target="%s"`, x[0], x[1], esc(x[2]))
		if x[3] != "" {
			fmt.Fprintf(&b, ` TargetMode="%s"`, x[3])
		}
		b.WriteString(`/>`)
	}
	b.WriteString(`</Relationships>`)
	return []byte(b.String())
}

// relsName is the relationships part of a part.
func relsName(part string) string {
	i := strings.LastIndexByte(part, '/')
	return part[:i+1] + "_rels/" + part[i+1:] + ".rels"
}

// esc escapes text for XML, dropping characters XML cannot hold.
func esc(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '&':
			b.WriteString("&amp;")
		case r == '<':
			b.WriteString("&lt;")
		case r == '>':
			b.WriteString("&gt;")
		case r == '"':
			b.WriteString("&quot;")
		case r == '\t' || r == '\n' || r == '\r' || r >= 0x20 && r != 0xFFFE && r != 0xFFFF && (r < 0xD800 || r > 0xDFFF):
			b.WriteRune(r)
		}
	}
	return b.String()
}
