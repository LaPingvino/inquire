// SPDX-License-Identifier: MIT

package pdfw

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A book-length tagged document is mostly small dictionary objects
// (structure elements, the parent tree): they belong in compressed
// object streams, not written out one by one. Without them a
// 446-prayer book was 9.7 MB of which two thirds was uncompressed
// objects.
func TestObjectStreams(t *testing.T) {
	d := New()
	d.Info = Info{Title: "Many elements", Producer: "pdfw"}
	d.Lang = "en"
	root := d.Tag()
	p := d.AddPage(595, 842)
	for i := 0; i < 600; i++ {
		el := root.Add("P")
		el.Alt = fmt.Sprintf("paragraph %d with some repeated words in it", i)
		p.BeginContent(el)
		p.EndMarked()
	}
	var out bytes.Buffer
	if err := d.Write(&out); err != nil {
		t.Fatal(err)
	}
	data := out.Bytes()
	if !bytes.Contains(data, []byte("/ObjStm")) {
		t.Error("no object stream: small objects written uncompressed")
	}
	if !bytes.Contains(data, []byte("/XRef")) {
		t.Error("no xref stream")
	}
	// 600 structure elements with alt text: uncompressed that is well
	// over 100 KB of dictionaries alone.
	if len(data) > 60_000 {
		t.Errorf("document is %d bytes; object streams should keep it small", len(data))
	}
	// A reader still sees the structure.
	dir := t.TempDir()
	file := filepath.Join(dir, "t.pdf")
	if err := os.WriteFile(file, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if o, err := exec.Command("pdfinfo", "-struct-text", file).CombinedOutput(); err == nil {
		if n := strings.Count(string(o), "P (block)"); n != 600 {
			t.Errorf("structure read back with %d P elements, want 600:\n%.500s", n, o)
		}
	} else {
		t.Skip("no poppler")
	}
}
