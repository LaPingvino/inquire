package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A .md is edited in place like a .dj: only the touched block's bytes
// change, addresses and ids are the same as in its .dj twin.
func TestEditMarkdownInPlace(t *testing.T) {
	dir := t.TempDir()
	md := filepath.Join(dir, "notes.md")
	src := "---\ntitle: Notes\ntags: [a, b]\n---\n\n# Notes\n\nFirst   *para*  with [a ref][r].\n\n" +
		"Second para\n===========\n\n{.Lead}\nStyled {++new++}{#c1} text.\n\n- one\n- two\n\n[r]: https://example.org\n"
	if err := os.WriteFile(md, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	outMD, e, code := run(t, "", "outline", md)
	if code != 0 {
		t.Fatalf("outline: %s", e)
	}
	if _, e, code := run(t, "", "convert", md); code != 0 {
		t.Fatalf("convert: %s", e)
	}
	dj := filepath.Join(dir, "notes.dj")
	outDJ, _, _ := run(t, "", "outline", dj)
	if outMD != outDJ {
		t.Errorf("outlines differ:\n%s\n---\n%s", outMD, outDJ)
	}
	if _, e, code := run(t, "Changed **text**.", "set", md, "#notes/1"); code != 0 {
		t.Fatalf("set: %s", e)
	}
	got, _ := os.ReadFile(md)
	want := strings.Replace(src, "First   *para*  with [a ref][r].", "Changed **text**.", 1)
	if string(got) != want {
		t.Errorf("set:\n%s\nwant\n%s", got, want)
	}
	if _, e, code := run(t, "", "accept", md, "c1"); code != 0 {
		t.Fatalf("accept: %s", e)
	}
	if _, e, code := run(t, "", "id", md, "#second-para", "two"); code != 0 {
		t.Fatalf("id: %s", e)
	}
	if _, e, code := run(t, "Third.", "insert", md, "--after", "#two"); code != 0 {
		t.Fatalf("insert: %s", e)
	}
	if _, e, code := run(t, "", "delete", md, "#two/3"); code != 0 { // the list
		t.Fatalf("delete: %s", e)
	}
	got, _ = os.ReadFile(md)
	want = "---\ntitle: Notes\ntags: [a, b]\n---\n\n# Notes\n\nChanged **text**.\n\n" +
		"Second para {#two}\n===========\n\nThird.\n\n{.Lead}\nStyled new text.\n\n[r]: https://example.org\n"
	if string(got) != want {
		t.Errorf("edits:\n%s\nwant\n%s", got, want)
	}
	if out, _, code := run(t, "", "check", md); code != 0 || strings.Contains(out, "error") {
		t.Errorf("check: %s", out)
	}
}

// convert without OUT writes the twin beside the file, and not over a
// twin edited since.
func TestConvertTwin(t *testing.T) {
	dir := t.TempDir()
	dj := filepath.Join(dir, "a.dj")
	if err := os.WriteFile(dj, []byte("+++\n[meta]\ntitle = \"A\"\n+++\n# A\n\nSome *strong* and _emph_.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, e, code := run(t, "", "convert", dj); code != 0 {
		t.Fatalf("convert: %s", e)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "a.md"))
	if want := "+++\n[meta]\ntitle = \"A\"\n+++\n# A\n\nSome **strong** and *emph*.\n"; string(got) != want {
		t.Errorf("a.md:\n%s", got)
	}
	if err := os.Remove(dj); err != nil {
		t.Fatal(err)
	}
	if _, e, code := run(t, "", "convert", filepath.Join(dir, "a.md")); code != 0 {
		t.Fatalf("convert back: %s", e)
	}
	back, _ := os.ReadFile(dj)
	if string(back) != "+++\n[meta]\ntitle = \"A\"\n+++\n# A\n\nSome *strong* and _emph_.\n" {
		t.Errorf("a.dj:\n%s", back)
	}
	// a.dj is newer now; said by the clock, not by how fast the test ran
	// (both files can share a timestamp on a busy machine)
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(dir, "a.md"), past, past); err != nil {
		t.Fatal(err)
	}
	_, e, code := run(t, "", "convert", filepath.Join(dir, "a.md"))
	if code == 0 || !strings.Contains(e, "newer") {
		t.Errorf("overwrote a newer twin: %d %s", code, e)
	}
}
