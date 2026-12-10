package ooxml

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/internal/office/officetest"
)

// docxOf is a minimal DOCX around a body; ns is the main namespace
// (transitional or Strict) and rels the relationships namespace.
func docxOf(t *testing.T, body, ns, rels string) []byte {
	t.Helper()
	doc := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="` + ns + `" xmlns:r="` + rels + `"><w:body>` + body + `</w:body></w:document>`
	relType := strings.TrimSuffix(rels, "relationships") + "relationships/officeDocument"
	if strings.Contains(rels, "2006") {
		relType = relDoc
	}
	ct := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="` + CT + `"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`
	rootRels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="` + PR + `"><Relationship Id="rId1" Type="` + relType + `" Target="word/document.xml"/></Relationships>`
	return officetest.Zip(t, false,
		office.Part{Name: "[Content_Types].xml", Data: []byte(ct)},
		office.Part{Name: "_rels/.rels", Data: []byte(rootRels)},
		office.Part{Name: "word/document.xml", Data: []byte(doc)})
}

func readBody(t *testing.T, body string) string {
	t.Helper()
	b, err := Read(docxOf(t, body, W, R), Options{})
	if err != nil {
		t.Fatal(err)
	}
	return b.Content
}

// Ruby: the base text, the reading as an attribute.
func TestRuby(t *testing.T) {
	got := readBody(t, `<w:p><w:r><w:ruby><w:rubyPr><w:hps w:val="11"/></w:rubyPr><w:rt><w:r><w:t>とうきょう</w:t></w:r></w:rt><w:rubyBase><w:r><w:t>東京</w:t></w:r></w:rubyBase></w:ruby></w:r><w:r><w:t>へ</w:t></w:r></w:p>`)
	if !strings.Contains(got, "[東京]{ruby=とうきょう}へ") {
		t.Errorf("ruby:\n%s", got)
	}
}

// A bookmark Word hides (_Ref…, _Toc…) becomes an id when a link or a
// reference field points to it; HYPERLINK and REF \h fields become links.
func TestReferencedBookmarks(t *testing.T) {
	got := readBody(t, `<w:p><w:bookmarkStart w:id="1" w:name="_Ref100"/><w:r><w:t>Target</w:t></w:r><w:bookmarkEnd w:id="1"/></w:p>`+
		`<w:p><w:bookmarkStart w:id="2" w:name="_GoBack"/><w:r><w:t>Unreferenced</w:t></w:r><w:bookmarkEnd w:id="2"/></w:p>`+
		`<w:p><w:r><w:t xml:space="preserve">see </w:t></w:r><w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText xml:space="preserve"> REF _Ref100 \h </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r><w:t>Target</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r></w:p>`+
		`<w:p><w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText xml:space="preserve"> HYPERLINK "https://example.org/" \o "tip" </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r><w:t>site</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r></w:p>`+
		`<w:p><w:r><w:t xml:space="preserve">note </w:t></w:r><w:fldSimple w:instr=" NOTEREF _Ref100 \h "><w:r><w:t>1</w:t></w:r></w:fldSimple></w:p>`)
	for _, want := range []string{"{#_Ref100}\nTarget", "see [Target](#_Ref100)", "[site](https://example.org/)", "note [1](#_Ref100)"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "_GoBack") {
		t.Errorf("unreferenced hidden bookmark kept:\n%s", got)
	}
}

// ISO Strict OOXML: other namespaces, lengths with units.
func TestStrict(t *testing.T) {
	data := docxOf(t, `<w:p><w:pPr><w:spacing w:after="6pt"/></w:pPr><w:r><w:t>Strict text</w:t></w:r></w:p>`+
		`<w:sectPr><w:pgSz w:w="595.35pt" w:h="841.95pt"/><w:pgMar w:top="36pt" w:right="36pt" w:bottom="36pt" w:left="36pt"/></w:sectPr>`,
		"http://purl.oclc.org/ooxml/wordprocessingml/main", "http://purl.oclc.org/ooxml/officeDocument/relationships")
	b, err := Read(data, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.Content, "Strict text") {
		t.Errorf("content:\n%s", b.Content)
	}
	if p := b.Styles.Page; p["paper"] != "a4" || p["margins"] != "36pt" {
		t.Errorf("page %v", p)
	}
}
