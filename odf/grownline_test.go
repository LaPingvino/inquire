package odf

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office/officetest"
	"github.com/LaPingvino/inquire/style"
)

// grownSrc gives Normal an exact line (a body grid); a heading's bigger
// size under it would be clipped by it.
const grownSrc = `+++
[styles.paragraph.Normal]
size = "12pt"
line-height = "14pt"

[styles.paragraph.Caption]
based-on = "Normal"
size = "9pt"
+++

{.Heading1}
A heading long enough to take two lines of the page, so the line under it shows

A paragraph.

{size="18pt"}
A big paragraph.
`

// A style with a bigger size than the exact line it inherits is written
// with at least that line (an exact inherited one would clip it), a
// smaller one keeps it, and read back the bigger one inherits again.
func TestGrownLine(t *testing.T) {
	b, err := bundle.Parse(grownSrc)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Export(b, &out); err != nil {
		t.Fatal(err)
	}
	_, parts := officetest.Parts(t, out.Bytes())
	h := styleEl(string(parts["styles.xml"]), "Heading1")
	if !strings.Contains(h, `style:line-height-at-least="14pt"`) {
		t.Errorf("Heading 1 not at least the line:\n%s", h)
	}
	if c := styleEl(string(parts["styles.xml"]), "Caption"); strings.Contains(c, "line-height") {
		t.Errorf("Caption has a line of its own:\n%s", c)
	}
	if c := string(parts["content.xml"]); strings.Count(c, `style:line-height-at-least="14pt"`) != 1 {
		t.Errorf("the big paragraph not at least the line:\n%.3000s", c)
	}
	back, err := Read(out.Bytes(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if h, n := back.Styles.Get(style.Paragraph, "Heading1"), back.Styles.Get(style.Paragraph, "Normal"); h.LineHeight != nil || n.LineHeight == nil || *n.LineHeight != "14pt" {
		t.Errorf("styles back:\n%s", back.StylesTOML)
	}
	if strings.Contains(back.Content, "line-height") || !strings.Contains(back.Content, "18pt") {
		t.Errorf("content back:\n%s", back.Content)
	}
}
