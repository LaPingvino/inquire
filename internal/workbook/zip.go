// Package workbook makes the template fixtures of docs/TEMPLATES.md: an
// invented children's workbook ("The Little River") as Word would hold
// it in a template gallery — once as the sample full of filler (Lorem
// Ipsum, "Click here to enter text.", content controls showing their
// placeholder, a picture placeholder), once filled with English text in
// the same layout — plus a certificate for mail merge, an ODT sample
// with text:placeholder and a PPTX whose layouts carry the prompts.
//
// The XML is written by hand, not by InQuire's writers, so the fixtures
// test InQuire against files shaped like Word's, LibreOffice's and
// PowerPoint's, not against itself. Every part is stored (not deflated)
// with a fixed time, so the bytes do not change with the Go version:
// TestFixtures checks the committed files in testdata/templates are
// what this package makes (INQUIRE_UPDATE_FIXTURES=1 writes them).
// All text is invented.
package workbook

import (
	"archive/zip"
	"bytes"
	"hash/crc32"
	"time"
)

// part is one file of a package.
type part struct {
	name string
	data string
}

// stamp is every part's time: the zip format's earliest.
var stamp = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)

// pack zips parts in order, stored, with a fixed time.
func pack(parts []part, bins map[string][]byte) []byte {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	add := func(name string, data []byte) {
		h := &zip.FileHeader{Name: name, Method: zip.Store, Modified: stamp}
		h.CRC32 = crc32.ChecksumIEEE(data)
		h.CompressedSize64 = uint64(len(data))
		h.UncompressedSize64 = uint64(len(data))
		w, err := z.CreateRaw(h)
		if err != nil {
			panic(err)
		}
		if _, err := w.Write(data); err != nil {
			panic(err)
		}
	}
	for _, p := range parts {
		add(p.name, []byte(p.data))
	}
	for _, name := range sortedKeys(bins) {
		add(name, bins[name])
	}
	if err := z.Close(); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func sortedKeys(m map[string][]byte) []string {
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

const xmlHead = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"

// Files are the fixtures by their name in testdata/templates.
func Files() map[string][]byte {
	return map[string][]byte{
		"workbook-sample.docx":    WorkbookDOCX(Sample, English),
		"workbook-filled.docx":    WorkbookDOCX(Filled, English),
		"workbook-sample-nl.docx": WorkbookDOCX(Sample, Dutch),
		"certificate.docx":        CertificateDOCX(),
		"certificate-rows.csv":    []byte(CertificateRows),
		"lesson-sample.odt":       SampleODT(),
		"lesson-sample.pptx":      SamplePPTX(),
		"workbook-content.dj":     []byte(ContentDJ(Filled)),
		"river.png":               RiverPNG(),
	}
}
