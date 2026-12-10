package odf

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/internal/office/officetest"
	"github.com/LaPingvino/inquire/model"
)

// listsOdt is an ODT with the lists LibreOffice writes for a Word file's
// (041-lists): lettered and roman levels, a list continued after a plain
// paragraph (text:continue-numbering, and text:continue-list by xml:id),
// a Wingdings bullet and a Symbol one.
func listsOdt(t *testing.T) []byte {
	t.Helper()
	li := func(text string) string { return `<text:list-item><text:p>` + text + `</text:p></text:list-item>` }
	content := `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content ` + rootNS + `>
  <office:font-face-decls><style:font-face style:name="Wingdings" svg:font-family="Wingdings" xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0"/></office:font-face-decls>
  <office:automatic-styles>
    <text:list-style style:name="WWNum1">
      <text:list-level-style-number text:level="1" style:num-suffix="." style:num-format="1"/>
      <text:list-level-style-number text:level="2" style:num-suffix=")" style:num-format="a"/>
      <text:list-level-style-bullet text:level="3" text:bullet-char="` + "" + `"><style:list-level-properties/><style:text-properties style:font-name="Wingdings"/></text:list-level-style-bullet>
      <text:list-level-style-number text:level="4" style:num-prefix="(" style:num-suffix=")" style:num-format="I"/>
    </text:list-style>
    <text:list-style style:name="WWNum2">
      <text:list-level-style-bullet text:level="1" text:bullet-char="` + "" + `"><style:list-level-properties/><style:text-properties fo:font-family="Symbol"/></text:list-level-style-bullet>
    </text:list-style>
  </office:automatic-styles>
  <office:body>
    <office:text>
      <text:list xml:id="list1" text:style-name="WWNum1">` + li("First top") +
		`<text:list-item><text:p>Second top</text:p><text:list>` + li("Sub a") + li("Sub b") +
		`<text:list-item><text:p>Sub c</text:p><text:list>` + li("Deep bullet") +
		`<text:list-item><text:p>Bullet with roman under it</text:p><text:list>` + li("Roman one") + `</text:list></text:list-item>` +
		`</text:list></text:list-item></text:list></text:list-item>` + li("Third top") + `</text:list>
      <text:p>A paragraph between</text:p>
      <text:list text:style-name="WWNum1" text:continue-numbering="true">` + li("Fourth top") + li("Fifth top") + `</text:list>
      <text:p>Another</text:p>
      <text:list xml:id="list3" text:style-name="WWNum1" text:continue-list="list1">` + li("Sixth top") + `</text:list>
      <text:p>Fresh</text:p>
      <text:list text:style-name="WWNum1">` + li("One again") + `</text:list>
      <text:list text:style-name="WWNum2">` + li("Plain bullet") + `</text:list>
    </office:text>
  </office:body>
</office:document-content>`
	manifest := `<?xml version="1.0" encoding="UTF-8"?>
<manifest:manifest xmlns:manifest="` + Manifest + `" manifest:version="1.3"><manifest:file-entry manifest:full-path="/" manifest:media-type="` + mimeODT + `"/><manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/></manifest:manifest>`
	return officetest.Zip(t, true,
		office.Part{Name: "mimetype", Data: []byte(mimeODT)},
		office.Part{Name: "content.xml", Data: []byte(content)},
		office.Part{Name: "META-INF/manifest.xml", Data: []byte(manifest)})
}

func TestListNumberingFromODT(t *testing.T) {
	b, err := Read(listsOdt(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"1. First top", "2. Second top", "   a) Sub a", "   b) Sub b", "   c) Sub c",
		"{bullet=➢}", "- Deep bullet", "(I) Roman one", "3. Third top",
		"4. Fourth top", "5. Fifth top", // text:continue-numbering
		"6. Sixth top", // text:continue-list
		"1. One again",
		"- Plain bullet",
	} {
		if !strings.Contains(b.Content, want) {
			t.Errorf("no %q in\n%s", want, b.Content)
		}
	}
	if strings.Contains(b.Content, "") || strings.Contains(b.Content, "bullet=•") {
		t.Errorf("Symbol's usual bullet kept as a custom one:\n%s", b.Content)
	}
	var buf bytes.Buffer
	if err := Export(b, &buf); err != nil {
		t.Fatal(err)
	}
	checkPackage(t, buf.Bytes())
	back, err := Read(buf.Bytes(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if back.Content != b.Content {
		t.Errorf("round trip differs:\n--- read\n%s\n--- written and read back\n%s", b.Content, back.Content)
	}
}

// Sublists at one depth with different looks or first numbers keep
// each its own (L5): written "e) f)", "5. 6.", "e)", read back so.
func TestSublistsKeepTheirNumbering(t *testing.T) {
	src := "- b\n\n  e) first\n  f) second\n- d\n\n  5. five\n  6. six\n- g\n\n  e) again\n"
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := Export(b, &buf); err != nil {
		t.Fatal(err)
	}
	back, err := Read(buf.Bytes(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"  e) first\n  f) second\n", "  5. five\n  6. six\n", "  e) again\n"} {
		if !strings.Contains(back.Content, want) {
			t.Errorf("want %q in:\n%s", want, back.Content)
		}
	}
}

// Sublists side by side in one item stay lists of their own, each
// counted from its start (an alpha, a roman, an alpha again).
func TestSiblingSublists(t *testing.T) {
	src := "1. one\n\n   a. sub a\n   b. sub b\n\n   {% a new list %}\n   i. roman\n   ii. roman two\n\n   {% a new list %}\n   a. other a\n   b. other b\n"
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := Export(b, &buf); err != nil {
		t.Fatal(err)
	}
	back, err := Read(buf.Bytes(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	var lists []*model.Block
	for _, it := range back.Doc.Blocks[0].Children {
		for _, c := range it.Children {
			if c.Kind == model.List {
				lists = append(lists, c)
			}
		}
	}
	if len(lists) != 3 {
		t.Fatalf("%d sublists, want 3:\n%s", len(lists), back.Content)
	}
	for i, want := range []string{"a", "i", "a"} {
		if lists[i].Number != want || max(lists[i].Start, 1) != 1 || len(lists[i].Children) != 2 {
			t.Errorf("sublist %d: %q from %d, %d items; want %q from 1:\n%s", i+1, lists[i].Number, lists[i].Start, len(lists[i].Children), want, back.Content)
		}
	}
}
