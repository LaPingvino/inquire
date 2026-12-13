package formats

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/style"
)

// A callout (a div of a box style, docs/DESIGN.md §4.4) goes to each
// format as its nearest: .dj, .md and .inqs keep it as it is; HTML and
// EPUB as a div whose class's CSS draws the box (its badge a ::before);
// ODT and DOCX as its paragraphs in its style, whose borders, padding and
// shading are native and whose radius and badge travel in a custom
// property. Each reads back with the box's properties.
func TestCalloutRoundTrip(t *testing.T) {
	src := `+++
[styles.paragraph.Tip]
background = "#EEF6F3"
border-left = "4pt #007A33"
padding = "6pt 8pt"
radius = "4pt"
badge = "💡"
badge-fill = "#007A33"
+++
::: Tip
Inside the tip.

A second paragraph.
:::
`
	dir := t.TempDir()
	in := filepath.Join(dir, "a.dj")
	if err := os.WriteFile(in, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{"md", "inqs", "html", "epub", "odt", "docx"} {
		out := filepath.Join(dir, "a."+ext)
		if err := Convert(in, out, Options{}); err != nil {
			t.Fatalf("%s: %v", ext, err)
		}
		b, err := ReadFile(out, Options{})
		if err != nil {
			t.Fatalf("%s: %v", ext, err)
		}
		p := b.Styles.Get(style.Paragraph, "Tip")
		if p == nil {
			t.Errorf("%s: no Tip style read back", ext)
			continue
		}
		got := style.BoxMarkText(*p) + fmt.Sprintf("\nborder-left=%s\npadding=%v", deref(p.BorderLeft), style.BoxPadding(*p))
		for _, want := range []string{"border-left=4pt #007", "padding=[6 8 6 8]", "radius=4pt", "badge=💡"} {
			if !strings.Contains(strings.ToLower(got), strings.ToLower(want)) {
				t.Errorf("%s: the Tip's box read back as %q: no %q", ext, got, want)
			}
		}
		tips := 0
		for _, bl := range b.Doc.Blocks {
			if bl.Attr.Style() == "Tip" {
				tips++
			}
		}
		if tips == 0 {
			t.Errorf("%s: nothing of style Tip read back", ext)
		}
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
