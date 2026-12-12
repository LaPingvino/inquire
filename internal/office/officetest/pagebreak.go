package officetest

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

// PageBreakSource breaks the page in each way {.PageBreak} is written:
// on a paragraph, as an empty div, on a div of paragraphs, before a
// table.
const PageBreakSource = `First page.

{.PageBreak}
Second page.

::: {.PageBreak}
:::

Third page.

::: {.PageBreak}
Fourth page.

Still the fourth.
:::

::: {.PageBreak}
:::

| Fifth | page |
|-------|------|
| a     | b    |
`

// PageBreaks checks that {.PageBreak} is a real page break in an office
// file (LibreOffice prints five pages) and comes back as {.PageBreak}.
func PageBreaks(t *testing.T, ext string, export func(*bundle.Bundle) ([]byte, error), read func([]byte) (*bundle.Bundle, error)) {
	t.Helper()
	b, err := bundle.Parse(PageBreakSource)
	if err != nil {
		t.Fatal(err)
	}
	data, err := export(b)
	if err != nil {
		t.Fatal(err)
	}
	back, err := read(data)
	if err != nil {
		t.Fatal(err)
	}
	var broken []string
	model.Walk(back.Doc.Blocks, func(x, _ *model.Block) bool {
		if x.Attr.HasClass("PageBreak") {
			broken = append(broken, strings.TrimSpace(model.BlockText(x)))
		}
		return true
	})
	if got := strings.Join(broken, "|"); got != "Second page.|Third page.|Fourth page.|" {
		t.Errorf("%s: read back breaking before %q", ext, got)
	}
	pages := LibreOfficeText(t, data, ext)
	want := []string{"First", "Second", "Third", "Fourth", "Fifth"}
	if len(pages) != len(want) {
		t.Fatalf("%s: LibreOffice printed %d pages, want %d: %q", ext, len(pages), len(want), pages)
	}
	for i, w := range want {
		if !strings.Contains(pages[i], w) {
			t.Errorf("%s: LibreOffice's page %d: %q", ext, i+1, pages[i])
		}
	}
}

// PageBreaksPatched checks a file read for patching (readPatch) keeps
// its breaks when a breaking paragraph is edited, and that a
// {.PageBreak} added to one breaks too: read back (read) and in
// LibreOffice, six pages.
func PageBreaksPatched(t *testing.T, ext string, export func(*bundle.Bundle) ([]byte, error),
	read, readPatch func([]byte) (*bundle.Bundle, error)) {
	t.Helper()
	b, err := bundle.Parse(PageBreakSource)
	if err != nil {
		t.Fatal(err)
	}
	data, err := export(b)
	if err != nil {
		t.Fatal(err)
	}
	pb, err := readPatch(data)
	if err != nil {
		t.Fatal(err)
	}
	edited := 0
	model.Walk(pb.Doc.Blocks, func(x, _ *model.Block) bool {
		switch strings.TrimSpace(model.BlockText(x)) {
		case "Second page.":
			x.Inlines = []model.Inline{{Kind: model.Text, Text: "Second page, edited."}}
			edited++
		case "Still the fourth.":
			x.Attr.Classes = append(x.Attr.Classes, "PageBreak")
			edited++
		}
		return true
	})
	if edited != 2 {
		t.Fatalf("%s: %d paragraphs found to edit", ext, edited)
	}
	out, err := export(pb)
	if err != nil {
		t.Fatal(err)
	}
	back, err := read(out)
	if err != nil {
		t.Fatal(err)
	}
	var broken []string
	model.Walk(back.Doc.Blocks, func(x, _ *model.Block) bool {
		if x.Attr.HasClass("PageBreak") {
			broken = append(broken, strings.TrimSpace(model.BlockText(x)))
		}
		return true
	})
	if got := strings.Join(broken, "|"); got != "Second page, edited.|Third page.|Fourth page.|Still the fourth.|" {
		t.Errorf("%s: patched, read back breaking before %q", ext, got)
	}
	if pages := LibreOfficeText(t, out, ext); len(pages) != 6 {
		t.Errorf("%s: patched, LibreOffice printed %d pages, want 6: %q", ext, len(pages), pages)
	}
}
