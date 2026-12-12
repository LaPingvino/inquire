package ooxml

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office/officetest"
)

// A table of contents goes out as Word's (a TOC field in its content
// control) and comes back.
func TestTOCRoundTrip(t *testing.T) {
	officetest.TOC(t, ".docx", func(b *bundle.Bundle) ([]byte, error) {
		var out bytes.Buffer
		err := Export(b, &out)
		return out.Bytes(), err
	}, func(d []byte) (*bundle.Bundle, error) { return Read(d, Options{}) })
}

// A styled table of contents: the ornament under its title stands before
// the field (Word keeps it when it updates the entries); the entries'
// leaders and page numbers are runs in their character styles.
func TestTOCStyled(t *testing.T) {
	var data []byte
	t.Run("roundtrip", func(t *testing.T) {
		officetest.TOCStyled(t, ".docx", func(b *bundle.Bundle) ([]byte, error) {
			var out bytes.Buffer
			err := Export(b, &out)
			data = out.Bytes()
			return data, err
		}, func(d []byte) (*bundle.Bundle, error) { return Read(d, Options{}) })
	})
	_, parts := officetest.Parts(t, data)
	doc := string(parts["word/document.xml"])
	sep, field := strings.Index(doc, `<w:pStyle w:val="TOCSeparator"/>`), strings.Index(doc, `TOC \o`)
	if sep < 0 || field < 0 || sep > field {
		t.Errorf("the title's ornament is not before the field (%d, %d)", sep, field)
	}
	for _, want := range []string{`<w:rStyle w:val="TOCLeader"/></w:rPr><w:tab/>`, `<w:rStyle w:val="TOCPage1"/>`, `<w:rStyle w:val="TOCPage"/>`} {
		if !strings.Contains(doc, want) {
			t.Errorf("no %s", want)
		}
	}
}
