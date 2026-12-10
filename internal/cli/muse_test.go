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

func TestInsertReportsAddresses(t *testing.T) {
	doc := writeDJ(t, "d.dj", "## Summary {#summary}\n\n{#summary-text}\nWe propose a pilot.\n\nA second paragraph.\n\n| a | b |\n|---|---|\n| 1 | 2 |\n")
	out, errOut, code := run(t, "Inserted.", "insert", doc, "--after", "#summary-text")
	if code != 0 || !strings.Contains(out, "written #summary/2") || !strings.Contains(out, "moved   #summary/3 → #summary/4") {
		t.Errorf("insert: %q %q", out, errOut)
	}
	if strings.Contains(errOut, "positional") {
		t.Errorf("an id address warned: %s", errOut)
	}
	// a positional address warns, on stderr and in --json
	_, errOut, _ = run(t, "", "delete", doc, "summary/2")
	if !strings.Contains(errOut, "positional address") {
		t.Errorf("no warning: %q", errOut)
	}
	out, _, _ = run(t, "Pinned.", "insert", doc, "--before", "summary/2", "--pin", "--json")
	var res struct {
		Result struct {
			Warnings []string
			Effect   struct{ Written []string }
		}
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Result.Warnings) != 1 || len(res.Result.Effect.Written) != 1 || !strings.HasPrefix(res.Result.Effect.Written[0], "#para-") {
		t.Errorf("insert --pin --json: %s", out)
	}
	// the pinned id is made from the text: the same text gets the same id
	src, _ := os.ReadFile(doc)
	if !strings.Contains(string(src), "{"+res.Result.Effect.Written[0]+"}\nPinned.") {
		t.Errorf("pinned: %s", src)
	}
	// apply: per-step positional flag and written addresses
	out, _, _ = run(t, `[{"op":"insert","after":"#summary/1","text":"Batch."},{"op":"delete","at":"#summary-text"}]`, "apply", doc, "-", "--json")
	var ar struct {
		Result struct {
			Steps []struct {
				Positional bool
				Written    []string
			}
			Warnings []string
		}
	}
	if err := json.Unmarshal([]byte(out), &ar); err != nil {
		t.Fatal(err)
	}
	if s := ar.Result.Steps; len(s) != 2 || !s[0].Positional || s[1].Positional || len(s[0].Written) != 1 || len(ar.Result.Warnings) != 1 {
		t.Errorf("apply --json: %s", out)
	}
}
