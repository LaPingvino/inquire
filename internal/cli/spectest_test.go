package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// inquire test takes DOC.test.toml beside the document, or --spec;
// exit 1 when an assertion fails, 0 when all hold.
func TestInquireTest(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "g.dj")
	write := func(name, s string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("g.dj", "# Guide\n\nTrafaria €1.50.\n\n{.PageBreak}\nCacilhas €1.40.\n")
	if out, _, code := run(t, "", "test", doc); code != 0 || !strings.Contains(out, "3 passed, 0 failed") {
		t.Errorf("defaults: code %d\n%s", code, out)
	}
	write("g.test.toml", "pages = \"2\"\n[[text]]\npage = \"last\"\ncontains = [\"Cacilhas €1.40\"]\n")
	if out, _, code := run(t, "", "test", doc); code != 0 || !strings.Contains(out, `ok   "Cacilhas €1.40" on page 2`) {
		t.Errorf("own spec: code %d\n%s", code, out)
	}
	write("other.toml", "pages = \"3-\"\n")
	out, _, code := run(t, "", "test", "--spec", filepath.Join(dir, "other.toml"), doc)
	if code != 1 || !strings.Contains(out, "FAIL pages 3-: 2 pages") {
		t.Errorf("--spec: code %d\n%s", code, out)
	}
	write("bad.toml", "pagez = 3\n")
	if _, _, code := run(t, "", "test", "--spec", filepath.Join(dir, "bad.toml"), doc); code == 0 {
		t.Error("an unknown key passes")
	}
}

// A line running past the right margin (a picture in it wider than the
// column) fails the default margins assertion.
func TestInquireTestMargins(t *testing.T) {
	dir := t.TempDir()
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="300" height="20" viewBox="0 0 300 20"><rect width="300" height="20"/></svg>`
	if err := os.WriteFile(filepath.Join(dir, "wide.svg"), []byte(svg), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := filepath.Join(dir, "g.dj")
	src := "+++\n[layout.page]\npaper = \"200pt×300pt\"\nmargins = \"36pt\"\n+++\nText ![bar](wide.svg) more text.\n"
	if err := os.WriteFile(doc, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, code := run(t, "", "test", doc)
	if code != 1 || !strings.Contains(out, "FAIL text inside the margins: page 1: a line of \"Text bar more text.\", 61.7pt past the right margin") {
		t.Errorf("code %d\n%s", code, out)
	}
}
