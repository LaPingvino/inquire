package edit

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

const doc = `# Report

Intro   paragraph with  odd   spacing kept.

## Market Size

{#est .Lead}
We estimate *ten* units.

- a
- b

## Costs {#costs}

Costs are low.
`

func load(t *testing.T) *bundle.Bundle {
	t.Helper()
	b, err := bundle.Parse(doc)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// An edit changes the bytes of its block and nothing else.
func TestSetSplicesOnlyTheBlock(t *testing.T) {
	b := load(t)
	if err := Set(b, "#est", "We estimate *twelve* units."); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(doc, "{#est .Lead}\nWe estimate *ten* units.", "{.Lead #est}\nWe estimate *twelve* units.", 1)
	if b.Content != want {
		t.Errorf("got\n%s\nwant\n%s", b.Content, want)
	}
	// the id is kept, so the address still works
	if src, err := Get(b, "est"); err != nil || !strings.Contains(src, "twelve") {
		t.Errorf("get after set: %q %v", src, err)
	}
}

func TestSetNewAttrsKeepID(t *testing.T) {
	b := load(t)
	if err := Set(b, "#est", "{.Warning}\nCareful."); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.Content, "{.Warning #est}\nCareful.") {
		t.Errorf("got\n%s", b.Content)
	}
}

func TestSetHeadingPinsAutoID(t *testing.T) {
	b := load(t)
	if err := Set(b, "#market-size", "## Market"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.Content, "## Market {#market-size}\n") {
		t.Errorf("heading id not pinned:\n%s", b.Content)
	}
	if _, err := Resolve(b.Doc, "market-size"); err != nil {
		t.Error(err)
	}
}

func TestPositionalAndNested(t *testing.T) {
	b := load(t)
	src, err := Get(b, "#market-size/2")
	if err != nil || src != "- a\n- b" {
		t.Fatalf("positional: %q %v", src, err)
	}
	if src, err := Get(b, "#/2"); err != nil || !strings.HasPrefix(src, "Intro   paragraph") {
		t.Fatalf("from the top: %q %v", src, err)
	}
	if err := Pin(b, "#market-size/2", "items"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.Content, "{#items}\n- a\n- b\n") {
		t.Errorf("pin:\n%s", b.Content)
	}
	if _, err := Resolve(b.Doc, "#nope"); err == nil {
		t.Error("an unknown id resolved")
	}
}

func TestInsertDelete(t *testing.T) {
	b := load(t)
	if err := Insert(b, "#costs", "{#new}\nNew paragraph.", true); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.Content, "## Costs {#costs}\n\n{#new}\nNew paragraph.\n\nCosts are low.") {
		t.Errorf("insert:\n%s", b.Content)
	}
	if err := Delete(b, "#new"); err != nil {
		t.Fatal(err)
	}
	if b.Content != doc {
		t.Errorf("delete did not restore:\n%q", b.Content)
	}
	if err := Delete(b, "#costs/1"); err != nil { // the last block
		t.Fatal(err)
	}
	if !strings.HasSuffix(b.Content, "## Costs {#costs}\n") {
		t.Errorf("delete last:\n%q", b.Content)
	}
}

func TestDiff(t *testing.T) {
	a := load(t)
	b := load(t)
	_ = Set(b, "#est", "We estimate *twelve* units.")
	_ = Delete(b, "#/2")
	cs := Diff(a.Doc, b.Doc)
	ops := map[string]string{}
	for _, c := range cs {
		ops[c.Address] = c.Op
	}
	if ops["#est"] != "changed" || ops["#report/1"] != "removed" {
		t.Errorf("diff: %+v", cs)
	}
}

func TestUnified(t *testing.T) {
	d := Unified("a\nb\nc\n", "a\nB\nc\n", "x", "y")
	if !strings.Contains(d, "-b\n+B\n") || !strings.Contains(d, "@@ -1,3 +1,3 @@") {
		t.Errorf("unified:\n%s", d)
	}
}
