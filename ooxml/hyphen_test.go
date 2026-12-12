package ooxml

import (
	"bytes"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office/officetest"
)

// Hyphenation on and off and a style's language go out and come back.
func TestHyphenationRoundTrip(t *testing.T) {
	officetest.Hyphenation(t, ".docx", func(b *bundle.Bundle) ([]byte, error) {
		var out bytes.Buffer
		err := Export(b, &out)
		return out.Bytes(), err
	}, func(d []byte) (*bundle.Bundle, error) { return Read(d, Options{}) })
}
