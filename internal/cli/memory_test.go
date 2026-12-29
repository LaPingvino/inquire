package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// render and convert take --stream, --resident and --memory for PDF
// out, say the mode and the estimate on stderr and in --json, and
// refuse them where they mean nothing.
func TestMemoryFlags(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "d.dj")
	if err := os.WriteFile(doc, []byte("# Title\n\nWords here.\n\n{.PageBreak}\nMore words.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args []string
		mode string
	}{
		{[]string{"render", doc, "-o", filepath.Join(dir, "a.pdf"), "--stream"}, "streaming"},
		{[]string{"render", doc, "-o", filepath.Join(dir, "b.pdf"), "--resident"}, "resident"},
		{[]string{"render", doc, "-o", filepath.Join(dir, "c.pdf"), "--memory", "1"}, "streaming"},
		{[]string{"render", doc, "-o", filepath.Join(dir, "d.pdf"), "--memory", "2GB"}, "resident"},
		{[]string{"convert", doc, filepath.Join(dir, "e.pdf"), "--memory", "512MB"}, "resident"},
		{[]string{"convert", doc, filepath.Join(dir, "f.pdf"), "--stream"}, "streaming"},
	} {
		out, stderr, code := run(t, "", append(c.args, "--json")...)
		if code != 0 {
			t.Fatalf("%v: %s", c.args, stderr)
		}
		if !strings.Contains(stderr, "pdf "+c.mode+": estimated resident") {
			t.Errorf("%v: stderr %q, want the %s line", c.args, stderr, c.mode)
		}
		var res struct {
			Result struct {
				Memory struct {
					Mode      string `json:"mode"`
					Estimated int64  `json:"estimated_bytes"`
					Budget    int64  `json:"budget_bytes"`
					Peak      int64  `json:"peak_rss_bytes"`
				} `json:"memory"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(out), &res); err != nil || res.Result.Memory.Mode != c.mode ||
			res.Result.Memory.Estimated <= 0 || res.Result.Memory.Budget <= 0 || res.Result.Memory.Peak <= 0 {
			t.Errorf("%v: json %q", c.args, out)
		}
		pdf, err := os.ReadFile(pdfPath(c.args))
		if err != nil || !strings.HasPrefix(string(pdf), "%PDF") {
			t.Errorf("%v: no PDF written: %v", c.args, err)
		}
	}
	for _, args := range [][]string{
		{"render", doc, "--stream", "--resident"},
		{"render", doc, "--memory", "lots"},
		{"render", doc, "--png", "1", "--stream"},
		{"convert", doc, filepath.Join(dir, "x.md"), "--stream"},
	} {
		if _, stderr, code := run(t, "", args...); code != 2 {
			t.Errorf("%v: exit %d (%s), want usage", args, code, stderr)
		}
	}
	if n, err := parseMemory("512MB"); err != nil || n != 512_000_000 {
		t.Errorf("512MB = %d, %v", n, err)
	}
	if n, err := parseMemory("2GiB"); err != nil || n != 2<<30 {
		t.Errorf("2GiB = %d, %v", n, err)
	}
	if n, err := parseMemory("1048576"); err != nil || n != 1048576 {
		t.Errorf("bytes = %d, %v", n, err)
	}
}

func pdfPath(args []string) string {
	for i, a := range args {
		if strings.HasSuffix(a, ".pdf") && i > 0 {
			return a
		}
	}
	return ""
}
