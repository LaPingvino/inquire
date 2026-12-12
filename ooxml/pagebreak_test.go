package ooxml

import (
	"bytes"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office/officetest"
)

// {.PageBreak} is a page break in the file and comes back.
func TestPageBreaks(t *testing.T) {
	officetest.PageBreaks(t, ".docx", func(b *bundle.Bundle) ([]byte, error) {
		var out bytes.Buffer
		err := Export(b, &out)
		return out.Bytes(), err
	}, func(d []byte) (*bundle.Bundle, error) { return Read(d, Options{}) })
}

// A file read for patching keeps its breaks through an edit, and a
// {.PageBreak} added breaks.
func TestPageBreaksPatched(t *testing.T) {
	officetest.PageBreaksPatched(t, ".docx", func(b *bundle.Bundle) ([]byte, error) {
		var out bytes.Buffer
		err := Export(b, &out)
		return out.Bytes(), err
	}, func(d []byte) (*bundle.Bundle, error) { return Read(d, Options{}) },
		func(d []byte) (*bundle.Bundle, error) { return Read(d, Options{Passthrough: true}) })
}
