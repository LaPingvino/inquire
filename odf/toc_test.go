package odf

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office/officetest"
)

// A table of contents goes out as text:table-of-content and comes back.
func TestTOCRoundTrip(t *testing.T) {
	officetest.TOC(t, ".odt", func(b *bundle.Bundle) ([]byte, error) {
		var out bytes.Buffer
		err := Export(b, &out)
		return out.Bytes(), err
	}, func(d []byte) (*bundle.Bundle, error) { return Read(d, Options{}) })
}

// A styled table of contents: its entry templates name the page number's
// and leader's styles and a leader a level; its links print plain.
func TestTOCStyled(t *testing.T) {
	var data []byte
	t.Run("roundtrip", func(t *testing.T) {
		officetest.TOCStyled(t, ".odt", func(b *bundle.Bundle) ([]byte, error) {
			var out bytes.Buffer
			err := Export(b, &out)
			data = out.Bytes()
			return data, err
		}, func(d []byte) (*bundle.Bundle, error) { return Read(d, Options{}) })
	})
	_, parts := officetest.Parts(t, data)
	content := string(parts["content.xml"])
	for _, want := range []string{
		`<text:index-entry-tab-stop style:type="right" text:style-name="TOCLeader"/><text:index-entry-page-number text:style-name="TOCPage1"/>`,
		`<text:index-entry-tab-stop style:type="right" style:leader-char="." text:style-name="TOCLeader"/><text:index-entry-page-number text:style-name="TOCPage"/>`,
		`text:style-name="Index_20_Link"`,
	} {
		if !strings.Contains(content, want) {
			t.Errorf("no %s", want)
		}
	}
}
