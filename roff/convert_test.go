package roff_test

import (
	"compress/gzip"
	"fmt"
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

// A full generated page converts to .dj and to a PDF with its
// sections and option list intact. Generated, not the system's
// ls.1: a distro's page differs between machines (CI's ls.1 has no
// SEE ALSO), so exact content is pinned here and the system page
// below is a smoke test.
func TestFullPageToPDF(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(".TH WIDGET 1 \"December 2026\" \"widget 1.0\" \"User Commands\"\n")
	sb.WriteString(".SH NAME\nwidget \\- frobnicate widgets\n")
	sb.WriteString(".SH SYNOPSIS\n.B widget\n[\\fIOPTION\\fR]... \\fIFILE\\fR...\n")
	sb.WriteString(".SH DESCRIPTION\nFrobnicate each \\fIFILE\\fR.\n.SH OPTIONS\n")
	const numbered = 54
	sb.WriteString(".TP\n\\fB\\-a\\fR, \\fB\\-\\-all\\fR\ndo not ignore entries starting with .\n")
	for i := 1; i <= numbered; i++ {
		fmt.Fprintf(&sb, ".TP\n\\fB\\-\\-option\\-%02d\\fR\nperform operation %d on each widget, at some length so the page fills\n", i, i)
	}
	sb.WriteString(".TP\n\\fB\\-\\-help\\fR\ndisplay this help and exit\n")
	sb.WriteString(".SH AUTHOR\nWritten by A. U. Thor.\n")
	sb.WriteString(".SH \"SEE ALSO\"\n.BR gadget (1)\n")
	dir := t.TempDir()
	page := filepath.Join(dir, "widget.1")
	if err := os.WriteFile(page, []byte(sb.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	dj := filepath.Join(dir, "widget.dj")
	if err := formats.Convert(page, dj, formats.Options{}); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(dj)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"DESCRIPTION", "--all", "--option-54", "AUTHOR", "SEE ALSO"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("widget.dj lost %q", want)
		}
	}
	if n := strings.Count(string(out), "--option-"); n != numbered {
		t.Errorf("widget.dj has %d numbered options, want %d", n, numbered)
	}
	pdf := filepath.Join(dir, "widget.pdf")
	if err := formats.Convert(page, pdf, formats.Options{}); err != nil {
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

// The system's ls.1 converts too, whatever sections this distro
// ships; exact content is TestFullPageToPDF's business.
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
	for _, want := range []string{"DESCRIPTION", "--all"} {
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
	if !strings.HasPrefix(string(pdata), "%PDF") || len(pdata) < 2000 {
		t.Errorf("pdf: %d bytes, head %q", len(pdata), pdata[:min(8, len(pdata))])
	}
}
