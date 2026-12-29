package roff_test

import (
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/formats"
)

func gunzip(t *testing.T, path string) []byte {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return data
}


// The registry knows the man format both ways, by name and by the
// extensions of a man page.
func TestRegistered(t *testing.T) {
	f, ok := formats.Lookup("man")
	if !ok || !f.CanRead() || !f.CanWrite() {
		t.Fatalf("man format: %+v %v", f, ok)
	}
	for _, ext := range []string{".1", ".man", ".roff", "1"} {
		if g, ok := formats.ByExtension(ext); !ok || g.Name != "man" {
			t.Errorf("extension %s: %+v %v", ext, g, ok)
		}
	}
	found := false
	for _, f := range formats.All() {
		if f.Name == "man" {
			found = true
		}
	}
	if !found {
		t.Error("man not in formats.All (help formats would not list it)")
	}
}

// A document converts to a man page and back through the registry,
// and a system man page converts to .dj and to a PDF.
func TestConvertThroughRegistry(t *testing.T) {
	dir := t.TempDir()
	dj := filepath.Join(dir, "w.dj")
	if err := os.WriteFile(dj, []byte("# NAME\n\nwidget \\- does things\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	man := filepath.Join(dir, "w.1")
	if err := formats.Convert(dj, man, formats.Options{}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(man)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), ".SH NAME") {
		t.Errorf("converted page:\n%s", data)
	}
	back := filepath.Join(dir, "back.dj")
	if err := formats.Convert(man, back, formats.Options{}); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(back)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "does things") {
		t.Errorf("read back:\n%s", out)
	}
}

func TestSystemPageToPDF(t *testing.T) {
	if _, err := os.Stat("/usr/share/man/man1/ls.1.gz"); err != nil {
		t.Skip("no system ls.1")
	}
	dir := t.TempDir()
	ls := filepath.Join(dir, "ls.1")
	data := gunzip(t, "/usr/share/man/man1/ls.1.gz")
	if err := os.WriteFile(ls, data, 0o644); err != nil {
		t.Fatal(err)
	}
	dj := filepath.Join(dir, "ls.dj")
	if err := formats.Convert(ls, dj, formats.Options{}); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(dj)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"DESCRIPTION", "--all", "SEE ALSO"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("ls.dj lost %q", want)
		}
	}
	pdf := filepath.Join(dir, "ls.pdf")
	if err := formats.Convert(ls, pdf, formats.Options{}); err != nil {
		t.Fatal(err)
	}
	pdata, err := os.ReadFile(pdf)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(pdata), "%PDF") || len(pdata) < 10000 {
		t.Errorf("pdf: %d bytes, head %q", len(pdata), pdata[:min(8, len(pdata))])
	}
}
