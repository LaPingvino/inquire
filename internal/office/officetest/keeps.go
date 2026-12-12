package officetest

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

// KeepsSource is a page where a heading and the entry kept together
// under it would straddle the page break: the glossary's letter and its
// first entry, a div of paragraphs kept together, widows and orphans of
// 3 on the body.
const KeepsSource = `+++
[layout.page]
paper = "288pt×288pt"
margins = "36pt"
page-numbers = false
[styles.paragraph.Body]
based-on = "Normal"
widows = 3
orphans = 3
[styles.paragraph.Spacer]
based-on = "Body"
space-after = "150pt"
[styles.paragraph.Entry]
based-on = "Body"
keep-together = true
[styles.paragraph.Free]
based-on = "Heading2"
keep-with-next = false
+++
{.Spacer}
Spacer.

# Letter

{.Entry}
Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor
incididunt ut labore et dolore magna aliqua. Ut enim ad minim veniam, quis nostrud
exercitation ullamco laboris nisi ut aliquip ex ea commodo consequat. Duis aute irure
dolor in reprehenderit in voluptate velit esse cillum dolore eu fugiat nulla pariatur.

{keep-together=true}
A paragraph kept together of its own.

::: {keep-together=true}
First of the div.

Last of the div.
:::
`

// Keeps checks that keeps come back from an office file (export it,
// read it back with read) and that LibreOffice honours them: the
// heading and its entry both on page 2.
func Keeps(t *testing.T, ext string, export func(*bundle.Bundle) ([]byte, error), read func([]byte) (*bundle.Bundle, error)) {
	t.Helper()
	b, err := bundle.Parse(KeepsSource)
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
	keepsBack(t, ext, back)
	pages := LibreOfficeText(t, data, ext)
	if len(pages) < 2 {
		t.Fatalf("%s: LibreOffice printed %d pages", ext, len(pages))
	}
	if strings.Contains(pages[0], "Letter") || strings.Contains(pages[0], "Lorem") {
		t.Errorf("%s: LibreOffice left the heading or the entry on page 1:\n%s", ext, pages[0])
	}
	if !strings.Contains(pages[1], "Letter") || !strings.Contains(pages[1], "pariatur") {
		t.Errorf("%s: LibreOffice's page 2 lacks the heading or the entry's end:\n%s", ext, pages[1])
	}
}

// keepsBack checks the keeps of KeepsSource read back.
func keepsBack(t *testing.T, ext string, back *bundle.Bundle) {
	t.Helper()
	body := back.Styles.Resolve("paragraph", "Body")
	if body.Widows == nil || *body.Widows != 3 || body.Orphans == nil || *body.Orphans != 3 {
		t.Errorf("%s: Body's widows %v orphans %v", ext, body.Widows, body.Orphans)
	}
	if e := back.Styles.Resolve("paragraph", "Entry"); e.KeepTogether == nil || !*e.KeepTogether {
		t.Errorf("%s: Entry not kept together", ext)
	}
	if f := back.Styles.Resolve("paragraph", "Free"); f.KeepWithNext == nil || *f.KeepWithNext {
		t.Errorf("%s: Free kept with next: %v", ext, f.KeepWithNext)
	}
	if n := back.Styles.Resolve("paragraph", "Normal"); n.Widows == nil || *n.Widows != 2 {
		t.Errorf("%s: Normal's widows %v", ext, n.Widows)
	}
	var paras []*model.Block
	model.Walk(back.Doc.Blocks, func(x, _ *model.Block) bool {
		if x.Kind == model.Para {
			paras = append(paras, x)
		}
		return true
	})
	want := map[string][2]string{"A paragraph kept": {"true", ""}, "First of the div": {"true", "true"}, "Last of the div": {"true", ""}}
	for _, p := range paras {
		for text, w := range want {
			if strings.HasPrefix(model.BlockText(p), text) {
				if got := [2]string{p.Attr.Get("keep-together"), p.Attr.Get("keep-with-next")}; got != w {
					t.Errorf("%s: %q keep-together, keep-with-next %v, want %v", ext, text, got, w)
				}
				delete(want, text)
			}
		}
	}
	if len(want) > 0 {
		t.Errorf("%s: paragraphs not read back: %v", ext, want)
	}
}
