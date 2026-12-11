package odf

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office/officetest"
	"github.com/LaPingvino/inquire/style"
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

// A frame standing in a paragraph's line as a character gets that line
// at least the leading's (an exact one clips it), and reads back without.
func TestLeadingCharFrame(t *testing.T) {
	b, err := bundle.Parse(`+++
[styles.paragraph.Normal]
size = "12pt"
leading = 1.04

[[layout.frames]]
name = "Box"
anchor = "char"
w = "4cm"
h = "3cm"
+++

::: {#Box frame=Box}
Box text
:::

The host paragraph.
`)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Export(b, &out); err != nil {
		t.Fatal(err)
	}
	_, parts := officetest.Parts(t, out.Bytes())
	if c := string(parts["content.xml"]); !strings.Contains(c, `style:line-height-at-least="12.48pt"`) {
		t.Errorf("the host's line exact:\n%.2000s", c)
	}
	back, err := Read(out.Bytes(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(back.Content, "line-height") {
		t.Errorf("back:\n%s", back.Content)
	}
}

// A leading an edit gives a style of someone else's file is patched in
// as an exact line with its custom property, and reads back as the
// leading; a patch no such edit asked for leaves the file as it was.
func TestLeadingAddedByPatch(t *testing.T) {
	src, err := os.ReadFile("../internal/office/testdata/client.odt")
	if err != nil {
		t.Fatal(err)
	}
	b, err := Read(src, Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	officetest.SameParts(t, src, export(t, b))
	name := ""
	for _, n := range b.Styles.Names(style.Paragraph) {
		if b.Styles.Own[style.Paragraph][n] && b.Styles.Get(style.Paragraph, n).LineHeight == nil {
			name = n
			break
		}
	}
	if name == "" {
		t.Fatalf("no style of its own:\n%s", b.StylesTOML)
	}
	p := *b.Styles.Get(style.Paragraph, name)
	lead := 1.3
	p.Leading = &lead
	b.Styles.Set(style.Paragraph, name, &p)
	out := export(t, b)
	_, parts := officetest.Parts(t, out)
	if !strings.Contains(string(parts["meta.xml"]), "inquire:leading:"+name) {
		t.Errorf("no mark for %s:\n%s", name, parts["meta.xml"])
	}
	back, err := Read(out, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if q := back.Styles.Get(style.Paragraph, name); q == nil || q.Leading == nil || *q.Leading != 1.3 || q.LineHeight != nil {
		t.Errorf("%s back as %+v", name, q)
	}
}

// A leading a patch gives Normal reaches the styles that size their text
// themselves: each gets its own exact line (an inherited one would clip
// a bigger size in the office program); the others stay as they were.
func TestLeadingPatchChildren(t *testing.T) {
	src, err := os.ReadFile("../internal/office/testdata/client.odt")
	if err != nil {
		t.Fatal(err)
	}
	b, err := Read(src, Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	_, before := officetest.Parts(t, src)
	p := *b.Styles.Get(style.Paragraph, "Normal")
	lead := 1.04
	p.Leading, p.LineHeight = &lead, nil // (a line height would rule over it)
	b.Styles.Set(style.Paragraph, "Normal", &p)
	out := export(t, b)
	_, after := officetest.Parts(t, out)
	el := func(s, name string) string {
		i := strings.Index(s, `style:name="`+name+`"`)
		if i < 0 {
			return ""
		}
		s = s[i:]
		if j := strings.Index(s, "</style:style>"); j >= 0 {
			s = s[:j]
		}
		return s
	}
	norm := func(s string) string {
		line := regexp.MustCompile(`\s+(fo:line-height|style:line-height-at-least|style:line-spacing)="[^"]*"`)
		return strings.ReplaceAll(line.ReplaceAllString(s, ""), "<style:paragraph-properties/>", "")
	}
	back, err := Read(out, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized, kept := 0, 0
	for _, n := range b.Styles.Names(style.Paragraph) {
		own, res := b.Styles.Get(style.Paragraph, n), b.Styles.Resolve(style.Paragraph, n)
		if n == "Normal" || !b.Styles.Own[style.Paragraph][n] || res.Leading == nil || res.LineHeight != nil {
			continue
		}
		if own.Size == nil && own.Leading == nil { // inherits Normal's line as it is: untouched
			if el(string(before["styles.xml"]), n) != el(string(after["styles.xml"]), n) {
				t.Errorf("%s rewritten", n)
			}
			kept++
			continue
		}
		sized++
		q := back.Styles.Resolve(style.Paragraph, n)
		if q.LineHeight != nil || q.Leading == nil || *q.Leading != 1.04 {
			t.Errorf("%s back as %+v", n, back.Styles.Get(style.Paragraph, n))
		}
		if x := el(string(after["styles.xml"]), n); own.Size != nil &&
			!strings.Contains(x, fmt.Sprintf(`fo:line-height="%gpt"`, math.Round(own.Size.Pt()*104)/100)) {
			t.Errorf("%s has no line of its own: %s", n, x)
		}
		if b, a := el(string(before["styles.xml"]), n), el(string(after["styles.xml"]), n); norm(a) != norm(b) { // its line only
			t.Errorf("%s changed beyond its line:\n%s\n%s", n, b, a)
		}
		if el(string(before["styles.xml"]), n) == el(string(after["styles.xml"]), n) {
			t.Errorf("%s keeps Normal's line", n)
		}
	}
	if sized == 0 || kept == 0 {
		t.Errorf("%d sized styles, %d kept", sized, kept)
	}
}
