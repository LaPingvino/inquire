package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func run(t *testing.T, stdin string, args ...string) (string, string, int) {
	t.Helper()
	var out, errb bytes.Buffer
	code := Main(args, &Env{Stdin: strings.NewReader(stdin), Stdout: &out, Stderr: &errb})
	return out.String(), errb.String(), code
}

func TestCommands(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "d.dj")
	if _, e, code := run(t, "", "new", doc); code != 0 {
		t.Fatalf("new: %s", e)
	}
	before, _ := os.ReadFile(doc)
	out, e, code := run(t, "", "outline", doc)
	if code != 0 || !strings.Contains(out, "#title") {
		t.Fatalf("outline: %q %s", out, e)
	}
	// dry run: a diff, nothing written
	out, _, code = run(t, "Changed *text*.", "set", doc, "title/1", "--dryrun")
	if code != 0 || !strings.Contains(out, "+Changed *text*.") {
		t.Fatalf("dryrun: %q", out)
	}
	if now, _ := os.ReadFile(doc); !bytes.Equal(now, before) {
		t.Fatal("dryrun wrote")
	}
	if _, e, code = run(t, "Changed *text*.", "set", doc, "#title/1"); code != 0 {
		t.Fatalf("set: %s", e)
	}
	out, _, _ = run(t, "", "get", doc, "#title/1")
	if out != "Changed *text*.\n" {
		t.Errorf("get: %q", out)
	}
	out, _, code = run(t, "", "get", doc, "#nope", "--json")
	var res struct {
		OK    bool
		Error struct{ Code string }
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil || res.OK || res.Error.Code != "not_found" || code != 1 {
		t.Errorf("json error: %q", out)
	}
	if _, _, code = run(t, "", "check", doc); code != 0 {
		t.Errorf("check of a fresh doc failed")
	}
	if _, _, code = run(t, "{#dup}\nA.\n\n{#dup}\nB.", "insert", doc, "--end"); code != 0 {
		t.Fatal("insert")
	}
	out, _, code = run(t, "", "check", doc)
	if code != 1 || !strings.Contains(out, "duplicate_id") {
		t.Errorf("check: %d %q", code, out)
	}
	if _, _, code = run(t, "", "bogus"); code != 2 {
		t.Error("unknown command")
	}
}

func TestHelpFormats(t *testing.T) {
	out, _, code := run(t, "", "help", "formats")
	for _, want := range []string{"markdown  yes  yes", "rtf       yes  yes   .rtf", "latex", ".docx"} {
		if code != 0 || !strings.Contains(out, want) {
			t.Errorf("%d: lacks %q:\n%s", code, want, out)
		}
	}
	if _, _, code := run(t, "", "help", "nonsense"); code != 2 {
		t.Errorf("unknown topic: %d", code)
	}
}

// The version comes from the build, never a fixed string that goes stale.
func TestVersionFromBuild(t *testing.T) {
	if Version == "" || Version == "0.1.0-dev" {
		t.Errorf("version %q", Version)
	}
}
