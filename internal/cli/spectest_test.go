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
