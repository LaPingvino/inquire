package corpus

import (
	"bytes"
	"os"
	"path/filepath"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/formats"
	"github.com/LaPingvino/inquire/internal/assets"
)

// noReadBack are formats whose reader does not read what their writer
// writes, with why: the harness checks only that they write.
var noReadBack = map[string]string{
	"latex": "the LaTeX reader reads Beamer only; a document's article class is not read back",
}

// Formats are the registry's formats (formats.All), so a format
// registered there joins the corpus run by itself. Formats with an
// extension go through formats.ReadFile/WriteFile, pictures beside the
// file; one without (Beamer, written as .tex) through its own Read and
// Write with the same folders.
func Formats() []Format {
	var out []Format
	for _, f := range formats.All() {
		ext := ".tex" // Beamer: the only format without an extension of its own
		if len(f.Extensions) > 0 {
			ext = f.Extensions[0]
		}
		c := Format{Name: f.Name, Ext: ext, NoReadBack: noReadBack[f.Name]}
		own := len(f.Extensions) > 0
		if f.CanRead() {
			c.Read = reader(f, own)
		}
		if f.CanWrite() {
			c.Write = writer(f, own)
		}
		out = append(out, c)
	}
	return out
}

// FormatOf is the name of the format a file is read as, by its
// extension ("" when none reads it).
func FormatOf(path string) string {
	if f, ok := formats.ForPath(path); ok {
		return f.Name
	}
	return ""
}

func reader(f formats.Format, own bool) func(string) (*bundle.Bundle, error) {
	if own {
		return func(p string) (*bundle.Bundle, error) { return formats.ReadFile(p, formats.Options{}) }
	}
	return func(p string) (*bundle.Bundle, error) {
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		return f.Read(bytes.NewReader(data), int64(len(data)), formats.Options{ReadAsset: assets.Beside(filepath.Dir(p))})
	}
}

func writer(f formats.Format, own bool) func(*bundle.Bundle, string) error {
	if own {
		return func(b *bundle.Bundle, p string) error { return formats.WriteFile(b, p, formats.Options{}) }
	}
	return func(b *bundle.Bundle, p string) error {
		into := assets.Into(filepath.Dir(p))
		var buf bytes.Buffer
		opt := formats.Options{WriteAsset: func(name string, data []byte) (string, error) { return "", into(name, data) }}
		if err := f.Write(b, &buf, opt); err != nil {
			return err
		}
		return os.WriteFile(p, buf.Bytes(), 0o644)
	}
}
