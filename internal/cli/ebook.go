package cli

import (
	"bytes"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/epub"
	"github.com/LaPingvino/inquire/fb2"
	"github.com/LaPingvino/inquire/html"
)

// The ebook formats (docs/DESIGN.md §14): HTML, EPUB, FB2, both ways.
func init() {
	writeWith := func(write func(b *bundle.Bundle, w *bytes.Buffer) error) func(b *bundle.Bundle, out string) error {
		return func(b *bundle.Bundle, out string) error {
			var buf bytes.Buffer
			if err := write(b, &buf); err != nil {
				return err
			}
			return os.WriteFile(out, buf.Bytes(), 0o644)
		}
	}
	readHTML := func(in string) (*bundle.Bundle, error) {
		data, err := os.ReadFile(in)
		if err != nil {
			return nil, err
		}
		dir := filepath.Dir(in)
		return html.Read(bytes.NewReader(data), int64(len(data)), html.ReadOptions{Asset: besideFile(dir)})
	}
	converters[".epub"] = writeWith(func(b *bundle.Bundle, w *bytes.Buffer) error { return epub.Write(b, w, epub.Options{}) })
	importers[".epub"] = func(in string) (*bundle.Bundle, error) {
		f, err := os.Open(in)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil {
			return nil, err
		}
		return epub.Read(f, st.Size())
	}
	converters[".fb2"] = writeWith(func(b *bundle.Bundle, w *bytes.Buffer) error { return fb2.Write(b, w, fb2.Options{}) })
	importers[".fb2"] = func(in string) (*bundle.Bundle, error) {
		data, err := os.ReadFile(in)
		if err != nil {
			return nil, err
		}
		return fb2.Read(bytes.NewReader(data), int64(len(data)))
	}
	for _, ext := range []string{".html", ".htm", ".xhtml"} {
		converters[ext] = writeWith(func(b *bundle.Bundle, w *bytes.Buffer) error { return html.Write(b, w, html.Options{}) })
		importers[ext] = readHTML
	}
}

// besideFile reads the files a page names from its folder, never from
// outside it.
func besideFile(dir string) func(name string) ([]byte, bool) {
	return func(name string) ([]byte, bool) {
		name = path.Clean(name)
		if path.IsAbs(name) || name == ".." || strings.HasPrefix(name, "../") {
			return nil, false
		}
		d, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		return d, err == nil
	}
}
