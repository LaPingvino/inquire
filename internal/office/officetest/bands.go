package officetest

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
)

// BandsSource has frames on every page: a running head and a folio in
// the top and bottom margins with no region said, a second header frame,
// a frame flagged margin and one in the left margin with none.
const BandsSource = `+++
[layout.page]
paper = "432pt×648pt"
margins = "54pt"
page-numbers = false
[[layout.frames]]
name = "head"
anchor = "page"
page = 1
pages = "all"
x = "54pt"
y = "18pt"
w = "200pt"
h = "20pt"
[[layout.frames]]
name = "folio"
anchor = "page"
page = 1
pages = "all"
x = "54pt"
y = "610pt"
w = "324pt"
h = "20pt"
[[layout.frames]]
name = "tag"
region = "header"
anchor = "page"
page = 1
pages = "all"
x = "300pt"
y = "18pt"
w = "78pt"
h = "20pt"
[[layout.frames]]
name = "thumb"
region = "margin"
anchor = "page"
page = 1
pages = "all"
x = "396pt"
y = "300pt"
w = "30pt"
h = "40pt"
[[layout.frames]]
name = "side"
anchor = "page"
page = 1
pages = "all"
x = "8pt"
y = "200pt"
w = "36pt"
h = "40pt"
+++
::: {frame=head}
Running head
:::

::: {frame=folio}
Folio {{page}}
:::

::: {frame=tag}
Tagline
:::

::: {frame=thumb}
Th
:::

::: {frame=side}
Side
:::

# One

Text one.

{.PageBreak}
# Two

Text two.
`

// Bands checks that frames on every page go to the office file's header
// and footer (none in the body) and come back as running page frames in
// the region they sit in; LibreOffice prints them all on both pages.
func Bands(t *testing.T, ext string, export func(*bundle.Bundle) ([]byte, error), read func([]byte) (*bundle.Bundle, error)) {
	t.Helper()
	b, err := bundle.Parse(BandsSource)
	if err != nil {
		t.Fatal(err)
	}
	data, err := export(b)
	if err != nil {
		t.Fatal(err)
	}
	_, parts := Parts(t, data)
	body := string(parts["word/document.xml"]) + string(parts["content.xml"])
	for _, w := range []string{"Running head", "Folio", "Tagline", "Side"} {
		if strings.Contains(body, w) {
			t.Errorf("%s: %q in the body, not a header or footer", ext, w)
		}
	}
	back, err := read(data)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"Running head": "header", "Folio": "footer", "Tagline": "header", "Th": "margin", "Side": "margin"}
	got := map[string]string{}
	for _, top := range back.Doc.Blocks {
		name := top.Attr.Get("frame")
		if name == "" {
			continue
		}
		f, ok := back.Layout.Anchored(name)
		if !ok {
			continue
		}
		text := strings.TrimSpace(model.BlockText(top))
		for w := range want {
			if strings.HasPrefix(text, w) {
				if f.Anchor != layout.AnchorPage || f.Pages != "all" {
					t.Errorf("%s: %q read back as %s frame, pages %q", ext, w, f.Anchor, f.Pages)
				}
				got[w] = f.Region
			}
		}
	}
	for w, r := range want {
		if got[w] != r {
			t.Errorf("%s: %q read back in region %q, want %q", ext, w, got[w], r)
		}
	}
	pages := LibreOfficeText(t, data, ext)
	if len(pages) != 2 {
		t.Fatalf("%s: LibreOffice printed %d pages", ext, len(pages))
	}
	for i, p := range pages {
		for _, w := range []string{"Running head", "Tagline", "Th", "Side", "Folio " + string(rune('1'+i))} {
			if !strings.Contains(p, w) {
				t.Errorf("%s: LibreOffice's page %d lacks %q:\n%s", ext, i+1, w, p)
			}
		}
	}
}
