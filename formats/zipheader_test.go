package formats

import (
	"archive/zip"
	"bytes"
	"testing"

	"github.com/LaPingvino/inquire/markdown"
)

// An ODT's mimetype is its first entry, stored, with its sizes in the
// local header (no data descriptor: bit 3 of the flags); LibreOffice
// refuses the file otherwise. A DOCX of a document without an author
// names none (not the program).
func TestOfficeZipHeaders(t *testing.T) {
	b, err := markdown.Import("# Title\n\nText.\n")
	if err != nil {
		t.Fatal(err)
	}
	odt, _ := Lookup("odt")
	var out bytes.Buffer
	if err := odt.Write(b, &out, Options{}); err != nil {
		t.Fatal(err)
	}
	raw := out.Bytes()
	if !bytes.HasPrefix(raw, []byte("PK\x03\x04")) || raw[6]&0x08 != 0 || string(raw[30:38]) != "mimetype" {
		t.Errorf("mimetype header: flags %#x name %q", raw[6], raw[30:38])
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil || zr.File[0].Name != "mimetype" || zr.File[0].Method != zip.Store {
		t.Fatalf("first entry: %v", err)
	}
	docx, _ := Lookup("docx")
	out.Reset()
	if err := docx.Write(b, &out, Options{}); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(unzipAll(t, out.Bytes()), []byte("dc:creator")) {
		t.Error("the DOCX names a creator")
	}
}
