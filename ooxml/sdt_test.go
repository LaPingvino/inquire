package ooxml

import (
	"strings"
	"testing"
)

// A paragraph inside an inline content control (Word wraps every
// citation so) is read in its line, fields and all, with or without
// passthrough; one that holds nothing else is a paragraph of its own.
func TestNestedParagraphInContentControl(t *testing.T) {
	para := func(s string) string { return `<w:p>` + s + `</w:p>` }
	run := func(s string) string { return `<w:r><w:t xml:space="preserve">` + s + `</w:t></w:r>` }
	sdt := func(s string) string {
		return `<w:sdt><w:sdtPr><w:citation/></w:sdtPr><w:sdtContent>` + s + `</w:sdtContent></w:sdt>`
	}
	field := func(instr, result string) string {
		return `<w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText xml:space="preserve"> ` + instr +
			` </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r>` + run(result) + `<w:r><w:fldChar w:fldCharType="end"/></w:r>`
	}
	body := para(run("As Ana showed ")+sdt(para(field(`CITATION Ana2026 \l 1033`, "(Ana, 2026)")))+run(".")) +
		para(run("Page ")+sdt(para(field("PAGE", "7")))+run(" of the report.")) +
		para(run("C ")+sdt(para(run("nested text")))+run(" D.")) +
		para(sdt(para(run("Only nested."))+para(run("Second line."))))
	for _, pt := range []bool{false, true} {
		b, err := Read(docxOf(t, body, W, R), Options{Passthrough: pt})
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"As Ana showed (Ana, 2026).", "Page {{page}} of the report.", "C nested text D.", "Only nested.\\\nSecond line."} {
			if !strings.Contains(b.Content, want) {
				t.Errorf("passthrough %v: no %q in\n%s", pt, want, b.Content)
			}
		}
	}
}
