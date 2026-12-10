package typeset

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

// An ODT's mimetype is its first entry, stored, with its sizes in the local
// header (no data descriptor: bit 3 of the flags); LibreOffice refuses the
// file otherwise. And a DOCX names no author it does not know.
func TestOfficeZipHeaders(t *testing.T) {
	d := FromMarkdown("# Title\n\nText.\n")
	var odt bytes.Buffer
	if err := d.WriteODT(&odt); err != nil {
		t.Fatal(err)
	}
	raw := odt.Bytes()
	if !bytes.HasPrefix(raw, []byte("PK\x03\x04")) || raw[6]&0x08 != 0 || string(raw[30:38]) != "mimetype" {
		t.Errorf("mimetype header: flags %#x name %q", raw[6], raw[30:38])
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil || zr.File[0].Name != "mimetype" || zr.File[0].Method != zip.Store {
		t.Fatalf("first entry: %v", err)
	}
	var docx bytes.Buffer
	if err := d.WriteDOCX(&docx); err != nil {
		t.Fatal(err)
	}
	zr, err = zip.NewReader(bytes.NewReader(docx.Bytes()), int64(docx.Len()))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if f.Name == "docProps/core.xml" {
			rc, _ := f.Open()
			var b bytes.Buffer
			_, _ = b.ReadFrom(rc)
			_ = rc.Close()
			if strings.Contains(b.String(), "dc:creator") {
				t.Errorf("core.xml names a creator: %s", b.String())
			}
		}
	}
}
