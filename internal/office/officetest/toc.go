package officetest

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

// TOCSource is a small book with a table of contents: levels 2 to 3, a
// title, no leader, an entry with a subtitle, a heading left out.
const TOCSource = `+++
[layout.page]
paper = "432pt×648pt"
margins = "54pt"
+++
{levels="2-3" leaders=none title="Enhavo"}
::: toc
:::

# Parto

## Unua {toc-subtitle="§§ 1–10"}

One.

{page-break-before=true}
## Dua

Two.

### Sub

## Kaŝita {toc=false}

Hidden.
`

// TOC checks that a table of contents goes out as the format's own and
// comes back as it was (its attributes, the headings' entry attributes),
// and that LibreOffice prints its entries with the pages InQuire found.
func TOC(t *testing.T, ext string, export func(*bundle.Bundle) ([]byte, error), read func([]byte) (*bundle.Bundle, error)) {
	t.Helper()
	b, err := bundle.Parse(TOCSource)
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
	var toc *model.Block
	model.Walk(back.Doc.Blocks, func(bl, _ *model.Block) bool {
		if model.IsTOC(bl) && toc == nil {
			toc = bl
		}
		return true
	})
	if toc == nil {
		t.Fatalf("%s: no table of contents read back:\n%s", ext, back.Content)
	}
	if got := model.TOCOf(toc); got.From != 2 || got.To != 3 || got.Leader != "" || got.Title != "Enhavo" {
		t.Errorf("%s: table of contents read back as %+v (%s)", ext, got, toc.Attr.String())
	}
	for _, want := range []string{`## Unua {toc-subtitle="§§ 1–10"}`, `## Kaŝita {toc=false}`} {
		if !strings.Contains(back.Content, want) {
			t.Errorf("%s: %q not read back:\n%s", ext, want, back.Content)
		}
	}
	pages := PDFText(t, LibreOfficePDF(t, data, ext), "-layout")
	got := strings.Join(strings.Fields(pages[0]), " ")
	if want := "Enhavo Unua 1 §§ 1–10 Dua 2 Sub 2"; !strings.HasPrefix(got, want) {
		t.Errorf("%s: LibreOffice's contents: %q, want %q", ext, got, want)
	}
}
