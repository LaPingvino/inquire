package ooxml

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/internal/office/officetest"
	"github.com/LaPingvino/inquire/style"
)

// masthead is a small DOCX: a masthead style with a centre and a right
// tab stop; a line spread by them with an exact line height, its last
// run in white Arial 10pt; an empty paragraph whose mark is 11pt; a
// contents line with a dotted right tab and a least line height.
func masthead(t *testing.T) []byte {
	styles := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:styles xmlns:w="` + W + `"><w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:sz w:val="24"/></w:rPr></w:rPrDefault><w:pPrDefault><w:pPr><w:spacing w:after="0"/></w:pPr></w:pPrDefault></w:docDefaults>
<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style>
<w:style w:type="paragraph" w:styleId="Masthead"><w:name w:val="Masthead"/><w:basedOn w:val="Normal"/><w:pPr><w:tabs><w:tab w:val="center" w:pos="4819"/><w:tab w:val="right" w:pos="9638"/></w:tabs></w:pPr></w:style>
</w:styles>`
	body := `<w:p><w:pPr><w:pStyle w:val="Masthead"/><w:spacing w:line="360" w:lineRule="exact"/><w:jc w:val="center"/></w:pPr><w:r><w:t>Volume 3</w:t></w:r><w:r><w:tab/><w:t>Issue 2</w:t></w:r><w:r><w:tab/></w:r><w:r><w:rPr><w:rFonts w:ascii="Arial" w:hAnsi="Arial"/><w:color w:val="FFFFFF"/><w:sz w:val="20"/></w:rPr><w:t>May</w:t></w:r></w:p>` +
		`<w:p><w:pPr><w:rPr><w:sz w:val="22"/></w:rPr></w:pPr></w:p>` +
		`<w:p><w:pPr><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9638"/></w:tabs><w:spacing w:line="240" w:lineRule="atLeast"/></w:pPr><w:r><w:t>Chapter one</w:t></w:r><w:r><w:tab/><w:t>7</w:t></w:r></w:p>` +
		`<w:p><w:r><w:t>Plain.</w:t></w:r></w:p>`
	return docxOf(t, body, W, R, office.Part{Name: "word/styles.xml", Data: []byte(styles)})
}

const mastheadWant = `{.Masthead #p1 align=center line-height=18pt}
Volume 3	Issue 2	[May]{font=Arial size=10pt color="#FFFFFF"}

{=raw #p2 kind=w:p size=11pt}

{#p3 line-height="at-least 12pt" tabs="17cm right ."}
Chapter one	7

{#p4}
Plain.
`

func TestDirectFormattingImport(t *testing.T) {
	b, err := Read(masthead(t), Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	if b.Content != mastheadWant {
		t.Errorf("content:\n%s\nwant:\n%s", b.Content, mastheadWant)
	}
	if m := b.Styles.Get(style.Paragraph, "Masthead"); m == nil || m.Tabs == nil || *m.Tabs != "8.5cm center; 17cm right" {
		t.Errorf("Masthead: %+v", m)
	}
}

func TestDirectFormattingUnchangedIsIdentical(t *testing.T) {
	src := masthead(t)
	b, err := Read(src, Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := Export(b, &buf); err != nil {
		t.Fatal(err)
	}
	officetest.SameParts(t, src, buf.Bytes())
}

// A new alignment changes the paragraph's jc and nothing else of its
// properties; a span's new colour its run's.
func TestDirectFormattingEdit(t *testing.T) {
	removed, added, _ := edited(t, masthead(t), func(b *bundle.Bundle) {
		b.Content = strings.Replace(b.Content, "align=center line-height=18pt", "align=right line-height=18pt", 1)
		b.Content = strings.Replace(b.Content, `color="#FFFFFF"`, `color="#FF0000"`, 1)
		b.Reparse()
	})
	if len(removed) != 1 || len(added) != 1 {
		t.Fatalf("removed %d, added %d", len(removed), len(added))
	}
	for _, want := range []string{`<w:pPr><w:pStyle w:val="Masthead"/><w:spacing w:line="360" w:lineRule="exact"/><w:jc w:val="right"/></w:pPr>`,
		`<w:color w:val="FF0000"/><w:sz w:val="20"/>`} {
		if !strings.Contains(added[0], want) {
			t.Errorf("no %s in\n%s", want, added[0])
		}
	}
}

// A fresh DOCX keeps the tab stops, line heights and direct formatting.
func TestDirectFormattingFresh(t *testing.T) {
	b, err := Read(masthead(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	b2, err := Read(export(t, b), Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"align=center line-height=18pt}\nVolume 3\tIssue 2\t[May]{font=Arial size=10pt color=\"#FFFFFF\"}",
		"line-height=\"at-least 12pt\" tabs=\"17cm right .\"}\nChapter one\t7"} {
		if !strings.Contains(b2.Content, want) {
			t.Errorf("read back lacks\n%s\nin\n%s", want, b2.Content)
		}
	}
}
