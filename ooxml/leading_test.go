package ooxml

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"strconv"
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

// No leading becomes a Word auto line (a share of the font's line, read
// as an office line height): one with no size anywhere is exact for
// the body size, one under an inherited line height is kept in its
// mark; all read back as they were.
func TestLeadingNoAutoDOCX(t *testing.T) {
	b, err := bundle.Parse(`+++
[styles.paragraph.Normal]
leading = 1.3
[styles.paragraph.Tall]
based-on = "Normal"
line-height = "150%"
[styles.paragraph.Child]
based-on = "Tall"
leading = 1.1
+++

Text.

{.Child}
More.
`)
	if err != nil {
		t.Fatal(err)
	}
	out := export(t, b)
	_, parts := officetest.Parts(t, out)
	if s := string(parts["word/styles.xml"]); strings.Count(s, `w:lineRule="auto"`) != 1 { // Tall's 150%
		t.Errorf("auto lines:\n%.3000s", s)
	}
	back, err := Read(out, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, leading string }{{"Normal", "1.3"}, {"Child", "1.1"}} {
		p := back.Styles.Get(style.Paragraph, c.name)
		if p == nil || p.Leading == nil || p.LineHeight != nil || strconv.FormatFloat(*p.Leading, 'f', -1, 64) != c.leading {
			t.Errorf("%s back as %+v:\n%s", c.name, p, back.StylesTOML)
		}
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

// A leading an edit gives a style of someone else's file is patched in
// as an exact line with its custom property, and reads back as the
// leading; a patch no such edit asked for leaves the file as it was.
func TestLeadingAddedByPatch(t *testing.T) {
	src, err := os.ReadFile("../internal/office/testdata/client.docx")
	if err != nil {
		t.Fatal(err)
	}
	t.Run("custom.xml", func(t *testing.T) { leadingAddedByPatch(t, src) })
	t.Run("no custom.xml", func(t *testing.T) { leadingAddedByPatch(t, withoutCustom(t, src)) })
}

// withoutCustom is a package without docProps/custom.xml (its part, its
// relationship and its content type).
func withoutCustom(t *testing.T, src []byte) []byte {
	zr, err := zip.NewReader(bytes.NewReader(src), int64(len(src)))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	drop := regexp.MustCompile(`<(Relationship|Override)\b[^>]*custom\.xml"[^>]*/>`)
	for _, f := range zr.File {
		if f.Name == "docProps/custom.xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(rc)
		rc.Close()
		if f.Name == "_rels/.rels" || f.Name == "[Content_Types].xml" {
			data = drop.ReplaceAll(data, nil)
		}
		w, _ := zw.Create(f.Name)
		_, _ = w.Write(data)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func leadingAddedByPatch(t *testing.T, src []byte) {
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
	if !strings.Contains(string(parts["docProps/custom.xml"]), "inquire:leading:"+name) {
		t.Errorf("no mark for %s:\n%s", name, parts["docProps/custom.xml"])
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
	src, err := os.ReadFile("../internal/office/testdata/client.docx")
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
		i := strings.Index(s, `w:styleId="`+name+`"`)
		if i < 0 {
			return ""
		}
		s = s[i:]
		if j := strings.Index(s, "</w:style>"); j >= 0 {
			s = s[:j]
		}
		return s
	}
	norm := func(s string) string {
		return regexp.MustCompile(`<w:spacing\b[^>]*?/>`).ReplaceAllString(strings.ReplaceAll(s, "<w:pPr><w:spacing", "<w:spacing"), "")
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
			if el(string(before["word/styles.xml"]), n) != el(string(after["word/styles.xml"]), n) {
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
		if x := el(string(after["word/styles.xml"]), n); own.Size != nil &&
			!strings.Contains(x, fmt.Sprintf(`w:line="%d" w:lineRule="exact"`, int(math.Round(own.Size.Pt()*1.04*20)))) {
			t.Errorf("%s has no line of its own: %s", n, x)
		}
		if b, a := el(string(before["word/styles.xml"]), n), el(string(after["word/styles.xml"]), n); norm(a) != norm(b) { // its line only
			t.Errorf("%s changed beyond its line:\n%s\n%s", n, b, a)
		}
		if el(string(before["word/styles.xml"]), n) == el(string(after["word/styles.xml"]), n) {
			t.Errorf("%s keeps Normal's line", n)
		}
	}
	h := el(string(after["word/styles.xml"]), "Heading1") // what InQuire does not model, kept
	for _, k := range []string{"<w:keepLines", `w:asciiTheme="majorHAnsi"`, `<w:link w:val="Heading1Char"`} {
		if !strings.Contains(h, k) {
			t.Errorf("Heading1 lost %s: %s", k, h)
		}
	}
	if sized == 0 || kept == 0 {
		t.Errorf("%d sized styles, %d kept", sized, kept)
	}
}
