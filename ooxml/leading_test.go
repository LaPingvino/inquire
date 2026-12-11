package ooxml

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office/officetest"
	"github.com/LaPingvino/inquire/style"
)

// InQuire's leading is an exact line in a fresh DOCX (at least that for a
// paragraph holding a picture), read back as the leading.
func TestLeadingExactDOCX(t *testing.T) {
	b, err := bundle.Parse(`+++
[styles.paragraph.Normal]
font = "Arial"
size = "12pt"
leading = 1.04
+++

A paragraph of text.

A picture ![](pic.png){width=3cm} in a line.
`)
	if err != nil {
		t.Fatal(err)
	}
	b.Files = map[string][]byte{"pic.png": officetest.PNG(4, 4)}
	out := export(t, b)
	_, parts := officetest.Parts(t, out)
	if s := string(parts["word/styles.xml"]); !strings.Contains(s, `<w:spacing w:line="250" w:lineRule="exact"/>`) {
		t.Errorf("Normal's line not exact:\n%.2000s", s)
	}
	if d := string(parts["word/document.xml"]); !strings.Contains(d, `w:line="250" w:lineRule="atLeast"`) {
		t.Errorf("the picture's paragraph not at least the line:\n%.2000s", d)
	}
	back, err := Read(out, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(back.StylesTOML, "leading = 1.04") || strings.Contains(back.StylesTOML, "line-height") ||
		strings.Contains(back.Content, "line-height") {
		t.Errorf("back:\n%s\n%s", back.StylesTOML, back.Content)
	}
}

// A Word file's styles keep their line spacing as Word has it when a
// patch rewrites one (only InQuire's own files have their leading as an
// exact line).
func TestLeadingForeignPatch(t *testing.T) {
	src := client(t)
	b, err := Read(src, Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	name := ""
	for _, n := range b.Styles.Names(style.Paragraph) {
		if p := b.Styles.Get(style.Paragraph, n); p != nil && p.LineHeight != nil && strings.HasSuffix(*p.LineHeight, "%") &&
			b.Styles.Own[style.Paragraph][n] {
			name = n
			break
		}
	}
	if name == "" { // Word's auto line is a share of the font's line: an office line height
		t.Fatalf("no style with an auto line spacing read as a share:\n%s", b.StylesTOML)
	}
	if p := b.Styles.Get(style.Paragraph, name); p.Leading != nil {
		t.Errorf("an auto line read as leading too: %+v", p)
	}
	p := *b.Styles.Get(style.Paragraph, name)
	red := "#aa0000"
	p.Color = &red
	b.Styles.Set(style.Paragraph, name, &p)
	_, after := officetest.Parts(t, export(t, b))
	s := string(after["word/styles.xml"])
	i := strings.Index(s, `w:styleId="`+name+`"`)
	if i < 0 {
		t.Fatalf("no style %s", name)
	}
	st := s[i:]
	st = st[:strings.Index(st, "</w:style>")]
	if !strings.Contains(st, `w:lineRule="auto"`) || strings.Contains(st, `w:lineRule="exact"`) {
		t.Errorf("style %s rewritten: %s", name, st)
	}
}
