package formats

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// A deck's second-column text (frame=body2) written to a document is in
// the flow, after the first column's, not a text box.
func TestDeckColumnsInFlow(t *testing.T) {
	b, err := bundle.Parse(`+++
[meta]
kind = "slides"
+++
## Two columns {#s1 master=TwoContent}

{#s1-1}
Left column text.

{#s1-2 frame=body2}
Right column text.
`)
	if err != nil {
		t.Fatal(err)
	}
	for name, part := range map[string]string{"docx": "word/document.xml", "odt": "content.xml"} {
		f, _ := Lookup(name)
		var buf bytes.Buffer
		if err := f.Write(b, &buf, Options{}); err != nil {
			t.Fatal(err)
		}
		zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		if err != nil {
			t.Fatal(err)
		}
		var x string
		for _, zf := range zr.File {
			if zf.Name == part {
				rc, _ := zf.Open()
				data, _ := io.ReadAll(rc)
				rc.Close()
				x = string(data)
			}
		}
		l, r := strings.Index(x, "Left column"), strings.Index(x, "Right column")
		if l < 0 || r < l || strings.Contains(x, "txbx") || strings.Contains(x, "text-box") {
			t.Errorf("%s: the right column is not in the flow after the left:\n%s", name, x)
		}
	}
	if !strings.Contains(b.Content, "frame=body2") {
		t.Error("the deck itself lost its mark")
	}
}
