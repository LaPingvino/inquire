package ooxml

import (
	"bytes"
	"os"
	"path"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/edit"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/internal/office/officetest"
)

func export(t *testing.T, b *bundle.Bundle) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := Export(b, &buf); err != nil {
		t.Fatal(err)
	}
	checkPackage(t, buf.Bytes())
	return buf.Bytes()
}

// checkPackage checks a DOCX's structure: every XML part well-formed,
// every relationship's target there, every part with a content type.
func checkPackage(t *testing.T, data []byte) {
	t.Helper()
	names, parts := officetest.Parts(t, data)
	officetest.WellFormed(t, parts)
	ct, err := office.Parse(parts["[Content_Types].xml"])
	if err != nil {
		t.Fatal(err)
	}
	defaults, overrides := map[string]bool{}, map[string]bool{}
	for _, d := range ct.Root().Children(CT, "Default") {
		defaults[strings.ToLower(d.Get("", "Extension"))] = true
	}
	for _, o := range ct.Root().Children(CT, "Override") {
		overrides[o.Get("", "PartName")] = true
	}
	for _, n := range names {
		if n == "[Content_Types].xml" || strings.HasSuffix(n, "/") {
			continue
		}
		if !overrides["/"+n] && !defaults[strings.ToLower(strings.TrimPrefix(path.Ext(n), "."))] {
			t.Errorf("%s has no content type", n)
		}
	}
	for _, n := range names {
		if !strings.HasSuffix(n, ".rels") {
			continue
		}
		base := path.Dir(path.Dir(n))
		for _, r := range readRels(parts[n], "").items {
			if r.External {
				continue
			}
			target := path.Clean(path.Join(base, r.Target))
			if strings.HasPrefix(r.Target, "/") {
				target = strings.TrimPrefix(r.Target, "/")
			}
			if _, ok := parts[target]; !ok {
				t.Errorf("%s: relationship %s to missing %s", n, r.ID, target)
			}
		}
	}
	if !strings.Contains(string(parts["word/document.xml"]), "<w:body>") {
		t.Error("document.xml has no body")
	}
}

func TestOwnRoundTrip(t *testing.T) {
	b := officetest.Rich(t)
	data := export(t, b)
	back, err := Read(data, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if back.Content != b.Content {
		t.Errorf("content differs:\n--- written\n%s\n--- read back\n%s", b.Content, back.Content)
	}
	if back.Meta.Title != "Proposal" || back.Meta.Author != "Muse" {
		t.Errorf("meta %+v", back.Meta)
	}
	if v, _ := back.Field("data.client"); v != "Ana Souza" {
		t.Errorf("data.client = %q", v)
	}
	lead := back.Styles.Get("paragraph", "Lead")
	if lead == nil || lead.Size == nil || lead.Size.Pt() != 13 || lead.Italic == nil || !*lead.Italic || *lead.Color != "#334455" {
		t.Errorf("Lead style %+v", lead)
	}
	if back.Files["assets/cost.png"] == nil {
		t.Error("picture not read back")
	}
}

func TestPandocReadsExport(t *testing.T) {
	data := export(t, officetest.Rich(t))
	md := officetest.Pandoc(t, data, "docx", "markdown", "--track-changes=all", "--wrap=none")
	for _, want := range []string{"# Proposal", "## Summary", "*six weeks*", "For Ana Souza", "[^1]", "Costs are in the appendix",
		`{.insertion author="Muse"`, `{.deletion author="Muse"`, `.comment-start`, "is it final?", "-   nested", // pandoc pads bullet markers to four columns "3.  third",
		"> quoted", "Pilot", "![Cost]", "fmt.Println", "[the site](https://example.org)", "H~2~O", "x^2^", "~~struck~~"} {
		if !strings.Contains(md, want) {
			t.Errorf("pandoc's reading lacks %q:\n%s", want, md)
		}
	}
}

// identical imports a package and exports it unedited: every part must
// come back byte for byte.
func identical(t *testing.T, src []byte) *bundle.Bundle {
	t.Helper()
	b, err := Read(src, Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := Export(b, &buf); err != nil {
		t.Fatal(err)
	}
	officetest.SameParts(t, src, buf.Bytes())
	return b
}

func fixtures(t *testing.T) map[string][]byte {
	pandoc, err := os.ReadFile("../internal/office/testdata/client.docx")
	if err != nil {
		t.Fatal(err)
	}
	edge, err := os.ReadFile("../internal/office/testdata/edge.docx")
	if err != nil {
		t.Fatal(err)
	}
	return map[string][]byte{"own": export(t, officetest.Rich(t)), "pandoc": pandoc, "messy": messy(t), "edge": edge}
}

func TestUnchangedIsIdentical(t *testing.T) {
	for name, src := range fixtures(t) {
		t.Run(name, func(t *testing.T) { identical(t, src) })
	}
}

// edited applies an edit to an imported package and returns the body
// elements that went and came.
func edited(t *testing.T, src []byte, change func(b *bundle.Bundle)) (removed, added []string, out []byte) {
	t.Helper()
	b, err := Read(src, Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	change(b)
	out = export(t, b)
	_, before := officetest.Parts(t, src)
	_, after := officetest.Parts(t, out)
	removed, added = officetest.Diff(officetest.Children(t, before["word/document.xml"], W, "body"),
		officetest.Children(t, after["word/document.xml"], W, "body"))
	return removed, added, out
}

func set(t *testing.T, addr, text string) func(b *bundle.Bundle) {
	return func(b *bundle.Bundle) {
		if err := edit.Set(b, addr, text); err != nil {
			t.Fatal(err)
		}
	}
}

func TestOneEditOneParagraph(t *testing.T) {
	cases := map[string]string{"own": "#summary-text", "pandoc": "#p4", "messy": "#start", "edge": "#p2"}
	for name, src := range fixtures(t) {
		t.Run(name, func(t *testing.T) {
			removed, added, out := edited(t, src, set(t, cases[name], "A new *sentence* here."))
			if len(removed) != 1 || len(added) != 1 {
				t.Fatalf("removed %d, added %d:\n%v\n%v", len(removed), len(added), removed, added)
			}
			if !strings.Contains(added[0], "new ") || !strings.Contains(added[0], "<w:b/>") {
				t.Errorf("new paragraph %s", added[0])
			}
			if name == "messy" && (!strings.Contains(added[0], `<w:jc w:val="both"/>`) ||
				!strings.Contains(added[0], `<w:rPr><w:rFonts w:ascii="Georgia" w:hAnsi="Georgia"/><w:b/><w:sz w:val="24"/></w:rPr>`)) {
				t.Errorf("paragraph and run look not kept: %s", added[0])
			}
			_, a := officetest.Parts(t, src)
			_, c := officetest.Parts(t, out)
			for n := range a {
				if n != "word/document.xml" && !bytes.Equal(a[n], c[n]) {
					t.Errorf("%s changed too", n)
				}
			}
		})
	}
}

// Pandoc's harder output (edge.md: code, lists in quotes, definition
// lists, a picture, tables with and without header, cells of two
// paragraphs: a grid) reads; what does not map is raw.
func TestEdgeImport(t *testing.T) {
	data, err := os.ReadFile("../internal/office/testdata/edge.docx")
	if err != nil {
		t.Fatal(err)
	}
	b, err := Read(data, Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"```\nline one\nline two\nline three\n```", "- list in quote", "Definition here", "](assets/",
		"::: {table=cell}\ncell one\n\ntwo paras\n:::"} {
		if !strings.Contains(b.Content, want) {
			t.Errorf("lacks %q:\n%s", want, b.Content)
		}
	}
	if _, err := Read(data, Options{}); err != nil {
		t.Fatal(err)
	}
}
