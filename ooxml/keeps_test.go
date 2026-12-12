package ooxml

import (
	"bytes"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office/officetest"
)

// Widows, orphans, keep-together and keep-with-next go out natively and
// come back; a div kept together is its paragraphs kept together and
// with the next; LibreOffice keeps the heading with its entry.
func TestKeepsRoundTrip(t *testing.T) {
	officetest.Keeps(t, ".docx", func(b *bundle.Bundle) ([]byte, error) {
		var out bytes.Buffer
		err := Export(b, &out)
		return out.Bytes(), err
	}, func(d []byte) (*bundle.Bundle, error) { return Read(d, Options{}) })
}
