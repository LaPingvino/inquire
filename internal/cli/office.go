package cli

import (
	"bytes"
	"io"
	"os"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/odf"
	"github.com/LaPingvino/inquire/ooxml"
)

// DOCX (and ODT) in and out, by extension (docs/DESIGN.md §7, §8).
func init() {
	converters[".docx"] = writeWith(ooxml.Export)
	importers[".docx"] = ooxml.Import
	converters[".odt"] = writeWith(odf.Export)
	importers[".odt"] = odf.Import
}

// writeWith writes a file with an exporter, only once it succeeded.
func writeWith(export func(*bundle.Bundle, io.Writer) error) func(*bundle.Bundle, string) error {
	return func(b *bundle.Bundle, out string) error {
		var buf bytes.Buffer
		if err := export(b, &buf); err != nil {
			return err
		}
		return os.WriteFile(out, buf.Bytes(), 0o644)
	}
}
