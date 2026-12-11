package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// check's switches: --strict fails on a warning, --ignore leaves a code
// out, --error raises one, and [check] in the document says the same
// (the flags over it).
func TestCheckSwitches(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "d.dj")
	write := func(s string) {
		if err := os.WriteFile(doc, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("+++\n[styles.paragraph.Normal]\ncolour = \"#ff0000\"\n+++\nText.\n")
	if out, _, code := run(t, "", "check", doc); code != 0 || !strings.Contains(out, "unknown_property") {
		t.Errorf("plain: code %d\n%s", code, out)
	}
	if _, _, code := run(t, "", "check", "--strict", doc); code != 1 {
		t.Errorf("--strict: code %d", code)
	}
	if out, _, code := run(t, "", "check", "--strict", "--ignore", "unknown_property", doc); code != 0 || out != "ok\n" {
		t.Errorf("--ignore: code %d\n%s", code, out)
	}
	if out, _, code := run(t, "", "check", "--error", "unknown_property", doc); code != 1 || !strings.Contains(out, "error unknown_property") {
		t.Errorf("--error: code %d\n%s", code, out)
	}
	write("+++\n[styles.paragraph.Normal]\ncolour = \"#ff0000\"\n[check]\nstrict = true\n+++\nText.\n")
	if _, _, code := run(t, "", "check", doc); code != 1 {
		t.Errorf("[check] strict: code %d", code)
	}
	if _, _, code := run(t, "", "check", "--strict=false", doc); code != 0 {
		t.Errorf("--strict=false over [check]: code %d", code)
	}
	if out, _, _ := run(t, "", "check", "--profile", "kpd", doc); !strings.Contains(out, "unknown_profile") {
		t.Errorf("a profile that does not exist not said:\n%s", out)
	}
}
