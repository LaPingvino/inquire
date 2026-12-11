package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The s-expression form through the commands: a path into the tree,
// get and set as a tree, and convert to and from .inqs.
func TestInqsCommands(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "d.dj")
	src := "# Steps\n\n{#steps}\n1. Mix.\n\n   a. flour\n   b. water\n\n2. Bake.\n"
	if err := os.WriteFile(doc, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	out, e, code := run(t, "", "get", doc, "steps/0/1", "--inqs")
	if code != 0 || !strings.Contains(out, `(item (para "flour"))`) || !strings.Contains(out, `:number "a"`) {
		t.Fatalf("get --inqs: %q %s", out, e)
	}
	tree := `(list :ordered true :start 1 :marker "." :number "i" (item (para "rye")))`
	if _, e, code = run(t, tree, "set", doc, "steps/0/1", "--inqs"); code != 0 {
		t.Fatalf("set --inqs: %s", e)
	}
	got, _ := os.ReadFile(doc)
	if !strings.Contains(string(got), "   i. rye\n") || !strings.HasPrefix(string(got), "# Steps\n\n{#steps}\n1. Mix.\n") {
		t.Errorf("set --inqs wrote:\n%s", got)
	}
	if out, _, _ = run(t, "", "outline", doc, "--inqs"); !strings.HasPrefix(out, "(doc\n  (heading :level 1") {
		t.Errorf("outline --inqs: %q", out)
	}
	one := filepath.Join(dir, "d.inqs")
	if _, e, code = run(t, "", "convert", doc, one); code != 0 {
		t.Fatalf("convert to .inqs: %s", e)
	}
	back := filepath.Join(dir, "back.dj")
	if _, e, code = run(t, "", "convert", one, back); code != 0 {
		t.Fatalf("convert from .inqs: %s", e)
	}
	if again, _ := os.ReadFile(back); string(again) != string(got) {
		t.Errorf(".dj → .inqs → .dj:\n%s\nwas\n%s", again, got)
	}
	// a .inqs is edited in place, like a .dj
	if _, e, code = run(t, "Stir.", "set", one, "steps/0/0"); code != 0 {
		t.Fatalf("set in a .inqs: %s", e)
	}
	if text, _ := os.ReadFile(one); !strings.Contains(string(text), `(para "Stir.")`) {
		t.Errorf("the .inqs after set:\n%s", text)
	}
}
