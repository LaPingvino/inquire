package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeDoc writes a .dj file in a fresh folder.
func writeDJ(t *testing.T, name, text string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestOutlineJSONFullText(t *testing.T) {
	long := "One two three four five six seven eight nine ten eleven twelve thirteen."
	doc := writeDJ(t, "d.dj", "# Title\n\n"+long+"\n")
	out, _, code := run(t, "", "outline", doc, "--json")
	var res struct {
		Result []struct {
			Text     string `json:"text"`
			FullText string `json:"full_text"`
		}
	}
	if code != 0 || json.Unmarshal([]byte(out), &res) != nil || len(res.Result) != 2 {
		t.Fatalf("outline --json: %s", out)
	}
	if p := res.Result[1]; !strings.HasSuffix(p.Text, "…") || p.FullText != long {
		t.Errorf("text %q, full_text %q", p.Text, p.FullText)
	}
	if out, _, _ := run(t, "", "outline", doc); strings.Contains(out, "thirteen") {
		t.Errorf("the text outline is no longer short: %s", out)
	}
}

func TestNewWritesStylesAndTemplate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "doc")
	if _, e, code := run(t, "", "new", dir); code != 0 {
		t.Fatalf("new: %s", e)
	}
	st, err := os.ReadFile(filepath.Join(dir, "styles.toml"))
	if err != nil || !strings.Contains(string(st), "# [paragraph.Lead]") {
		t.Fatalf("styles.toml: %q %v", st, err)
	}
	if out, _, code := run(t, "", "check", dir); code != 0 || out != "ok\n" {
		t.Errorf("check of a fresh bundle: %s", out)
	}
	for _, p := range []string{filepath.Join(t.TempDir(), "tpl"), filepath.Join(t.TempDir(), "tpl.dj")} {
		if _, e, code := run(t, "", "new", "--template", p); code != 0 {
			t.Fatalf("new --template %s: %s", p, e)
		}
		if out, _, code := run(t, "", "check", p); code != 0 || out != "ok\n" {
			t.Errorf("check of the template %s: %s", p, out)
		}
		out, _, _ := run(t, "", "outline", p)
		for _, want := range []string{".Lead", "quote", "footnote"} {
			if !strings.Contains(out, want) {
				t.Errorf("template %s has no %s:\n%s", p, want, out)
			}
		}
		if _, e, code := run(t, "", "render", p, "-o", filepath.Join(t.TempDir(), "t.pdf")); code != 0 {
			t.Errorf("render of the template: %s", e)
		}
	}
}

func TestGetSection(t *testing.T) {
	text := "# Doc\n\nIntro.\n\n## A {#a}\n\nA text.\n\n- one\n- two\n\n### A1\n\nDeep.\n\n#### A1x\n\nDeeper.\n\n### A2\n\nAlso deep.\n\n## B\n\nB text.\n"
	doc := writeDJ(t, "d.dj", text)
	out, _, code := run(t, "", "get", doc, "#a", "--section")
	want := text[strings.Index(text, "## A"):strings.Index(text, "\n\n## B")] + "\n"
	if code != 0 || out != want {
		t.Errorf("--section:\n%q\nwant\n%q", out, want)
	}
	out, errOut, _ := run(t, "", "get", doc, "a", "--depth", "0")
	if out != "## A {#a}\n\nA text.\n\n- one\n- two\n" || !strings.Contains(errOut, "#a1") {
		t.Errorf("--depth 0: %q / %q", out, errOut)
	}
	out, _, _ = run(t, "", "get", doc, "a", "--depth", "1", "--json")
	var res struct {
		Result struct {
			Source  string
			Blocks  []string
			Omitted []string
		}
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatal(err)
	}
	r := res.Result
	if strings.Contains(r.Source, "Deeper.") || !strings.Contains(r.Source, "### A2\n\nAlso deep.") ||
		len(r.Omitted) != 1 || r.Omitted[0] != "#a1x" || len(r.Blocks) != 7 {
		t.Errorf("--depth 1: %+v", r)
	}
}
