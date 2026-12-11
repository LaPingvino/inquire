package odf

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office/officetest"
)

// leadingSrc sets a leading on Normal and a picture in one paragraph.
const leadingSrc = `+++
[styles.paragraph.Normal]
font = "Arial"
size = "12pt"
leading = 1.04
+++

A paragraph of text.

{.Heading1}
A heading

A picture ![](pic.png){width=3cm} in a line.
`

// InQuire's leading (a multiple of the size) is written as an exact line
// height, so an office sets the lines as InQuire does, at least that for
// a paragraph holding a picture (an exact line would clip it); read back
// it is the leading again, and the paragraph has no line height of its
// own.
func TestLeadingExact(t *testing.T) {
	b, err := bundle.Parse(leadingSrc)
	if err != nil {
		t.Fatal(err)
	}
	b.Files = map[string][]byte{"pic.png": officetest.PNG(4, 4)}
	var out bytes.Buffer
	if err := Export(b, &out); err != nil {
		t.Fatal(err)
	}
	_, parts := officetest.Parts(t, out.Bytes())
	styles, content := string(parts["styles.xml"]), string(parts["content.xml"])
	for _, want := range []string{`<style:style style:name="Normal" style:family="paragraph"><style:paragraph-properties fo:line-height="12.48pt"/>`,
		`fo:line-height="20.8pt"`} { // Heading1: 20pt
		if !strings.Contains(styles, want) {
			t.Errorf("no %s in\n%.3000s", want, styles)
		}
	}
	if !strings.Contains(content, `style:line-height-at-least="12.48pt"`) {
		t.Errorf("the picture's paragraph not at least the line:\n%.2000s", content)
	}
	back, err := Read(out.Bytes(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(back.StylesTOML, "leading = 1.04") || strings.Contains(back.StylesTOML, "line-height") {
		t.Errorf("styles back:\n%s", back.StylesTOML)
	}
	if strings.Contains(back.Content, "line-height") {
		t.Errorf("a line height of the paragraph's own back:\n%s", back.Content)
	}
}
