package edit

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

const nested = `# Steps

Before.

{#steps}
1. Mix.

   a. flour
   b. water

2. Bake.

{#prices}
| a | b |
|---|---|
| c | d |

After.
`

func loadNested(t *testing.T) *bundle.Bundle {
	t.Helper()
	b, err := bundle.Parse(nested)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestPathResolve(t *testing.T) {
	b := loadNested(t)
	for addr, want := range map[string]string{
		"steps/0/1":   "(list :ordered true :start 1 :marker \".\" :number \"a\"\n  (item (para \"flour\"))\n  (item (para \"water\")))",
		"steps/0/1/1": `(item (para "water"))`,
		"#steps/1":    `(item (para "Bake."))`,
		"/2/0/0":      `(para "Mix.")`,
		"prices/1/0":  `(cell "c")`,
		"/3/0/1":      `(cell "b")`,
	} {
		got, err := GetInqs(b.Doc, addr)
		if err != nil {
			t.Errorf("%s: %v", addr, err)
			continue
		}
		if got != want {
			t.Errorf("%s: got\n%s\nwant\n%s", addr, got, want)
		}
	}
	// the older forms keep their meaning: #/N and #heading/N from 1
	if src, _ := Get(b, "/2"); src != "Before." {
		t.Errorf("/2 is %q", src)
	}
	if src, _ := Get(b, "steps/1"); src != "Bake." {
		t.Errorf("steps/1 (a list's: its second item) is %q", src)
	}
	for _, bad := range []string{"steps/5", "steps/0/9", "prices/1", "prices/0/7", "steps/nope"} {
		if _, err := Resolve(b.Doc, bad); err == nil {
			t.Errorf("%s resolved", bad)
		}
	}
	if !Positional("steps/0/1") || Positional("steps/x") || Positional("#intro") {
		t.Error("Positional")
	}
}

// set replaces a subtree structurally, from Djot or an s-expression;
// only the touched block's text changes, and get gives back the tree
// that was set.
func TestPathSet(t *testing.T) {
	b := loadNested(t)
	tree := `(list :ordered true :start 1 :marker "." :number "i" (item (para "rye")) (item (para "salt")))`
	text, err := ReadInqs(b, tree)
	if err != nil {
		t.Fatal(err)
	}
	if err := Set(b, "steps/0/1", text); err != nil {
		t.Fatal(err)
	}
	got, err := GetInqs(b.Doc, "steps/0/1")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(strings.Fields(got), " ") != strings.Join(strings.Fields(strings.ReplaceAll(tree, "(item", "\n(item")), " ") {
		t.Errorf("set then get: %s", got)
	}
	if !strings.HasPrefix(b.Content, "# Steps\n\nBefore.\n\n") || !strings.HasSuffix(b.Content, "{#prices}\n| a | b |\n|---|---|\n| c | d |\n\nAfter.\n") {
		t.Errorf("more than the list changed:\n%s", b.Content)
	}
	// a cell
	cell, _ := ReadInqs(b, `(cell "C" (emph "!"))`)
	if err := Set(b, "prices/1/0", cell); err != nil {
		t.Fatal(err)
	}
	if got, _ := GetInqs(b.Doc, "prices/1/0"); got != `(cell "C" (emph "!"))` {
		t.Errorf("cell: %s", got)
	}
	if err := Insert(b, "prices/1/0", "x", true); err == nil {
		t.Error("insert at a cell")
	}
	// an item: its blocks
	if err := Set(b, "steps/1", "Bake *well*."); err != nil {
		t.Fatal(err)
	}
	if got, _ := GetInqs(b.Doc, "steps/1"); got != `(item (para "Bake " (strong "well") "."))` {
		t.Errorf("item: %s", got)
	}
	if err := Insert(b, "steps/1", "Cool.", true); err != nil {
		t.Fatal(err)
	}
	if got, _ := GetInqs(b.Doc, "steps/2"); got != `(item (para "Cool."))` {
		t.Errorf("inserted item: %s", got)
	}
	// delete an item
	if err := Delete(b, "steps/1"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.Content, "Bake *well*") {
		t.Error("the item is still there")
	}
}

// Every address outline gives still names its block, when blocks with
// children (a list, a div, a table) have ids: paths reach into those
// only past a number after the id.
func TestAddressesStillResolve(t *testing.T) {
	b, err := bundle.Parse(`# Top {#top}

{#l}
- a
- b

After the list.

{#d}
::: box
In the box.
:::

{#t}
| a | b |

After the table.
`)
	if err != nil {
		t.Fatal(err)
	}
	for i, a := range Addresses(b.Doc) {
		got, err := Resolve(b.Doc, a)
		if err != nil || got.Block != b.Doc.Blocks[i] {
			t.Errorf("%s (block %d) resolves to %v, %v", a, i, got.Block, err)
		}
	}
	if got, _ := Resolve(b.Doc, "top/2"); got.Block != b.Doc.Blocks[2] {
		t.Error("top/2 is not the second block after the heading")
	}
	if got, _ := Resolve(b.Doc, "l/1"); got.Block != b.Doc.Blocks[1].Children[1] {
		t.Error("l/1 is not the list's second item")
	}
}

// A Markdown bundle's cells are its own spelling: *x* there is emphasis.
func TestCellInMarkdown(t *testing.T) {
	b, err := bundle.ParseAs("{#t}\n| a | b |\n|---|---|\n| *c* | d |\n", bundle.Markdown)
	if err != nil {
		t.Fatal(err)
	}
	src, err := Get(b, "t/1/0")
	if err != nil {
		t.Fatal(err)
	}
	if err := Set(b, "t/1/0", src); err != nil {
		t.Fatal(err)
	}
	if got, _ := GetInqs(b.Doc, "t/1/0"); got != `(cell (emph "c"))` {
		t.Errorf("get then set changed the cell: %s (source %q)", got, src)
	}
}
