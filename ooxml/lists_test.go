package ooxml

import (
	"bytes"
	"strconv"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
)

// listsDocx is a foreign DOCX with the lists Word makes (041-lists): a
// mixed four-level list (decimal, lowerLetter "%2)", Wingdings bullet,
// upperRoman), the same numbering again after a plain paragraph (it goes
// on counting), a num restarting at 5, a num whose lvlOverride redefines
// level 0 as a "–" bullet, a Symbol bullet.
func listsDocx(t *testing.T) []byte {
	t.Helper()
	li := func(num, lvl int, text string) string {
		return `<w:p><w:pPr><w:numPr><w:ilvl w:val="` + itoa(lvl) + `"/><w:numId w:val="` + itoa(num) + `"/></w:numPr></w:pPr><w:r><w:t>` + text + `</w:t></w:r></w:p>`
	}
	p := func(text string) string { return `<w:p><w:r><w:t>` + text + `</w:t></w:r></w:p>` }
	body := p("Before") +
		li(1, 0, "First top") + li(1, 1, "First sub") + li(1, 1, "Second sub") + li(1, 2, "Deep bullet") + li(1, 3, "Deep roman") +
		li(1, 0, "Second top") + li(1, 0, "Third top") +
		p("A paragraph between") +
		li(1, 0, "Fourth top") + li(1, 0, "Fifth top") +
		p("Restart") +
		li(2, 0, "Five") + li(2, 0, "Six") +
		p("Override") +
		li(3, 0, "Should be a bullet") + li(3, 0, "Another") +
		p("Symbol") +
		li(4, 0, "Plain bullet")
	lvl := func(i int, fmtV, text, font string) string {
		rpr := ""
		if font != "" {
			rpr = `<w:rPr><w:rFonts w:ascii="` + font + `" w:hAnsi="` + font + `" w:hint="default"/></w:rPr>`
		}
		return `<w:lvl w:ilvl="` + itoa(i) + `"><w:start w:val="1"/><w:numFmt w:val="` + fmtV + `"/><w:lvlText w:val="` + text + `"/>` + rpr + `</w:lvl>`
	}
	numbering := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:numbering xmlns:w="` + W + `"><w:abstractNum w:abstractNumId="0">` +
		lvl(0, "decimal", "%1.", "") + lvl(1, "lowerLetter", "%2)", "") + lvl(2, "bullet", "", "Wingdings") + lvl(3, "upperRoman", "%4.", "") +
		`</w:abstractNum><w:abstractNum w:abstractNumId="1">` + lvl(0, "bullet", "", "Symbol") + `</w:abstractNum>` +
		`<w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num>` +
		`<w:num w:numId="2"><w:abstractNumId w:val="0"/><w:lvlOverride w:ilvl="0"><w:startOverride w:val="5"/></w:lvlOverride></w:num>` +
		`<w:num w:numId="3"><w:abstractNumId w:val="0"/><w:lvlOverride w:ilvl="0">` + lvl(0, "bullet", "–", "Arial") + `</w:lvlOverride></w:num>` +
		`<w:num w:numId="4"><w:abstractNumId w:val="1"/></w:num></w:numbering>`
	docRels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="` + PR + `"><Relationship Id="rId2" Type="` + relNumbering + `" Target="numbering.xml"/></Relationships>`
	return docxOf(t, body, W, R,
		office.Part{Name: "word/_rels/document.xml.rels", Data: []byte(docRels)},
		office.Part{Name: "word/numbering.xml", Data: []byte(numbering)})
}

func itoa(n int) string { return strconv.Itoa(n) }

func TestListNumberingFromWord(t *testing.T) {
	b, err := Read(listsDocx(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"1. First top", "   a) First sub", "   b) Second sub",
		"{bullet=➢}", "- Deep bullet", "I. Deep roman", // the Wingdings arrowhead as Unicode
		"2. Second top", "3. Third top",
		"4. Fourth top", "5. Fifth top", // the same numbering goes on after the paragraph
		"{list=list-1}\n1. First top", "{list=list-1}\n4. Fourth top", // and the two are one named list
		"5. Five", "6. Six", // the num's startOverride
		"{bullet=–}", "- Should be a bullet", // the lvlOverride's own w:lvl
		"- Plain bullet",
	} {
		if !strings.Contains(b.Content, want) {
			t.Errorf("no %q in\n%s", want, b.Content)
		}
	}
	if strings.Contains(b.Content, "") || strings.Contains(b.Content, `bullet="•"`) {
		t.Errorf("Symbol's usual bullet kept as a custom one:\n%s", b.Content)
	}
	// written and read back: the same text
	var buf bytes.Buffer
	if err := Export(b, &buf); err != nil {
		t.Fatal(err)
	}
	checkPackage(t, buf.Bytes())
	back, err := Read(buf.Bytes(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if back.Content != b.Content { // the named list written as one num again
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
