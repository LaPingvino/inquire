package office

import (
	"archive/zip"
	"bytes"
	"fmt"
	"hash/crc32"
	"io"
	"regexp"
	"strings"
)

// Package is a zip package (DOCX, ODT) read from bytes.
type Package struct {
	Data   []byte
	Files  []*zip.File
	byName map[string]*zip.File
}

// OpenPackage reads a zip package.
func OpenPackage(data []byte) (*Package, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	p := &Package{Data: data, Files: z.File, byName: map[string]*zip.File{}}
	for _, f := range z.File {
		p.byName[f.Name] = f
	}
	return p, nil
}

// Has reports whether the package has a part.
func (p *Package) Has(name string) bool { _, ok := p.byName[name]; return ok }

// Read is a part's bytes (nil, error if missing).
func (p *Package) Read(name string) ([]byte, error) {
	f, ok := p.byName[name]
	if !ok {
		return nil, fmt.Errorf("no part %s", name)
	}
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

// Names are the parts' names in the package's order.
func (p *Package) Names() []string {
	var out []string
	for _, f := range p.Files {
		out = append(out, f.Name)
	}
	return out
}

// Rewrite writes the package again: every entry copied as it is stored
// (same compressed bytes) except those in changed, which get their new
// bytes; added parts follow in the order given.
func (p *Package) Rewrite(w io.Writer, changed map[string][]byte, added []Part) error {
	z := zip.NewWriter(w)
	for _, f := range p.Files {
		data, ok := changed[f.Name]
		if !ok {
			if err := z.Copy(f); err != nil {
				return err
			}
			continue
		}
		h := f.FileHeader
		if err := writeEntry(z, &h, data); err != nil {
			return err
		}
	}
	for _, a := range added {
		if err := AddPart(z, a.Name, a.Data, false); err != nil {
			return err
		}
	}
	return z.Close()
}

// RewriteWithout is Rewrite leaving out the removed entries.
func (p *Package) RewriteWithout(w io.Writer, changed map[string][]byte, removed map[string]bool, added []Part) error {
	z := zip.NewWriter(w)
	for _, f := range p.Files {
		if removed[f.Name] {
			continue
		}
		data, ok := changed[f.Name]
		if !ok {
			if err := z.Copy(f); err != nil {
				return err
			}
			continue
		}
		h := f.FileHeader
		if err := writeEntry(z, &h, data); err != nil {
			return err
		}
	}
	for _, a := range added {
		if err := AddPart(z, a.Name, a.Data, false); err != nil {
			return err
		}
	}
	return z.Close()
}

// Part is a named part.
type Part struct {
	Name string
	Data []byte
}

func writeEntry(z *zip.Writer, h *zip.FileHeader, data []byte) error {
	h.CRC32, h.CompressedSize64, h.UncompressedSize64 = 0, 0, 0
	if h.Method == zip.Store {
		return addStored(z, h, data)
	}
	h.Flags &^= 0x8 // the writer sets the data descriptor itself
	fw, err := z.CreateHeader(h)
	if err != nil {
		return err
	}
	_, err = fw.Write(data)
	return err
}

// AddPart writes a part, deflated or (stored) uncompressed without a data
// descriptor, as ODF wants its mimetype.
func AddPart(z *zip.Writer, name string, data []byte, stored bool) error {
	h := &zip.FileHeader{Name: name, Method: zip.Deflate}
	if stored {
		h.Method = zip.Store
	}
	return writeEntry(z, h, data)
}

func addStored(z *zip.Writer, h *zip.FileHeader, data []byte) error {
	h.Method = zip.Store
	h.Flags &^= 0x8
	h.CRC32 = crc32.ChecksumIEEE(data)
	h.CompressedSize64 = uint64(len(data))
	h.UncompressedSize64 = uint64(len(data))
	fw, err := z.CreateRaw(h)
	if err != nil {
		return err
	}
	_, err = fw.Write(data)
	return err
}

// strictNS is an ISO Strict OOXML namespace: http://purl.oclc.org/ooxml/
// area/rest is the transitional http://schemas.openxmlformats.org/area/
// 2006/rest (relationship types included).
var strictNS = regexp.MustCompile(`http://purl\.oclc\.org/ooxml/([A-Za-z]+)/`)

// Transitional is a Strict OOXML package with its namespaces and
// relationship types renamed to the transitional ones the readers know;
// ok is false (and data returned as it is) when the package is not
// Strict. Strict-only value forms (percentages, measures with units)
// stay as they are; a patch on it writes a transitional package.
func Transitional(data []byte) (out []byte, ok bool, err error) {
	p, err := OpenPackage(data)
	if err != nil {
		return data, false, err
	}
	changed := map[string][]byte{}
	for _, f := range p.Files {
		if !strings.HasSuffix(f.Name, ".xml") && !strings.HasSuffix(f.Name, ".rels") {
			continue
		}
		d, err := p.Read(f.Name)
		if err != nil || !strictNS.Match(d) {
			continue
		}
		d = strictNS.ReplaceAll(d, []byte("http://schemas.openxmlformats.org/${1}/2006/"))
		d = bytes.ReplaceAll(d, []byte("/relationships/extendedProperties"), []byte("/relationships/extended-properties"))
		changed[f.Name] = d
	}
	if len(changed) == 0 {
		return data, false, nil
	}
	var buf bytes.Buffer
	if err := p.Rewrite(&buf, changed, nil); err != nil {
		return data, false, err
	}
	return buf.Bytes(), true, nil
}
