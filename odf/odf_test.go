package odf

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/edit"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/internal/office/officetest"
	"github.com/LaPingvino/inquire/ooxml"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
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

// checkPackage checks an ODT's structure: the mimetype first and
// stored, every XML part well-formed, the manifest listing every part.
func checkPackage(t *testing.T, data []byte) {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if f := z.File[0]; f.Name != "mimetype" || f.Method != zip.Store || len(f.Extra) != 0 || f.Flags&0x8 != 0 {
		t.Errorf("first entry %q method %d extra %d flags %x", f.Name, f.Method, len(f.Extra), f.Flags)
	}
	if !bytes.HasPrefix(data[30:], []byte("mimetype"+mimeODT)) {
		t.Error("mimetype not readable at offset 30")
	}
	names, parts := officetest.Parts(t, data)
	officetest.WellFormed(t, parts)
	man, err := office.Parse(parts["META-INF/manifest.xml"])
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, e := range man.Root().Children(Manifest, "file-entry") {
		listed[e.Get(Manifest, "full-path")] = true
	}
	for _, n := range names {
		if n != "mimetype" && n != "META-INF/manifest.xml" && !strings.HasSuffix(n, "/") && !listed[n] {
			t.Errorf("%s not in the manifest", n)
		}
	}
	for p := range listed {
		if _, ok := parts[p]; !ok && p != "/" && !strings.HasSuffix(p, "/") {
			t.Errorf("manifest lists missing %s", p)
		}
	}
}

func TestOwnRoundTrip(t *testing.T) {
	b := officetest.Rich(t)
	back, err := Read(export(t, b), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if back.Content != b.Content {
		t.Errorf("content differs:\n--- written\n%s\n--- read back\n%s", b.Content, back.Content)
	}
	if v, _ := back.Field("data.client"); v != "Ana Souza" || back.Meta.Title != "Proposal" {
		t.Errorf("data.client %q, meta %+v", v, back.Meta)
	}
	lead := back.Styles.Get("paragraph", "Lead")
	if lead == nil || lead.Size == nil || lead.Size.Pt() != 13 || *lead.Color != "#334455" {
		t.Errorf("Lead style %+v", lead)
	}
}

func TestPandocReadsExport(t *testing.T) {
	md := officetest.Pandoc(t, export(t, officetest.Rich(t)), "odt", "markdown", "--wrap=none")
	for _, want := range []string{"Proposal", "*six weeks*", "Ana Souza", "[^1]", "Costs are in the appendix", "-   nested", // pandoc pads bullet markers to four columns
		"3.  third", "> quoted", "Pilot", "Pictures/cost.png", "fmt.Println", "[the site](https://example.org)", "H~2~O", "x^2^",
		"~~struck~~"} {
		if !strings.Contains(md, want) {
			t.Errorf("pandoc's reading lacks %q:\n%s", want, md)
		}
	}
}

func fixtures(t *testing.T) map[string][]byte {
	pandoc, err := os.ReadFile("../internal/office/testdata/client.odt")
	if err != nil {
		t.Fatal(err)
	}
	edge, err := os.ReadFile("../internal/office/testdata/edge.odt")
	if err != nil {
		t.Fatal(err)
	}
	return map[string][]byte{"own": export(t, officetest.Rich(t)), "pandoc": pandoc, "messy": messy(t), "edge": edge}
}

func TestUnchangedIsIdentical(t *testing.T) {
	for name, src := range fixtures(t) {
		t.Run(name, func(t *testing.T) {
			b, err := Read(src, Options{Passthrough: true})
			if err != nil {
				t.Fatal(err)
			}
			var buf bytes.Buffer
			if err := Export(b, &buf); err != nil {
				t.Fatal(err)
			}
			officetest.SameParts(t, src, buf.Bytes())
		})
	}
}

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
	removed, added = officetest.Diff(officetest.Children(t, before["content.xml"], Office, "text"),
		officetest.Children(t, after["content.xml"], Office, "text"))
	return removed, added, out
}

func TestOneEditOneParagraph(t *testing.T) {
	cases := map[string]string{"own": "#summary-text", "pandoc": "#p4", "messy": "#start", "edge": "#p2"}
	for name, src := range fixtures(t) {
		t.Run(name, func(t *testing.T) {
			removed, added, out := edited(t, src, func(b *bundle.Bundle) {
				if err := edit.Set(b, cases[name], "A new *sentence* here."); err != nil {
					t.Fatal(err)
				}
			})
			if len(removed) != 1 || len(added) != 1 {
				t.Fatalf("removed %d, added %d:\n%v\n%v", len(removed), len(added), removed, added)
			}
			if !strings.Contains(added[0], "new ") {
				t.Errorf("new paragraph %s", added[0])
			}
			if name == "messy" && !strings.HasPrefix(added[0], `<text:p text:style-name="P1">`) {
				t.Errorf("paragraph style not kept: %s", added[0])
			}
			_, a := officetest.Parts(t, src)
			_, c := officetest.Parts(t, out)
			for n := range a {
				if n != "content.xml" && !bytes.Equal(a[n], c[n]) {
					t.Errorf("%s changed too", n)
				}
			}
		})
	}
}

func client(t *testing.T) []byte {
	data, err := os.ReadFile("../internal/office/testdata/client.odt")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestInsertAndDelete(t *testing.T) {
	removed, added, out := edited(t, client(t), func(b *bundle.Bundle) {
		if err := edit.Delete(b, "#p10"); err != nil {
			t.Fatal(err)
		}
		if err := edit.Insert(b, "#p4", "{#fresh}\nA new paragraph with [a link](https://inquire.example) and a note.[^9]"+
			"{>>Check this<<}{author=Muse} {++Added++}{author=Muse}\n\n- new list\n- of two\n\n[^9]: The new note.", true); err != nil {
			t.Fatal(err)
		}
	})
	if len(removed) != 1 || !strings.Contains(removed[0], "Closing paragraph") || len(added) != 3 || !strings.HasPrefix(added[0], "<text:tracked-changes>") {
		t.Errorf("removed %v\nadded %v", removed, added)
	}
	md := officetest.Pandoc(t, out, "odt", "markdown", "--wrap=none")
	for _, want := range []string{"A new paragraph with [a link](https://inquire.example)", "The new note.", "-   new list",
		"A footnote with *emphasis*", "Added"} {
		if !strings.Contains(md, want) {
			t.Errorf("lacks %q:\n%s", want, md)
		}
	}
	back, err := Read(out, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(back.Content, "{>>Check this<<}{author=Muse}") || !strings.Contains(back.Content, "{++Added++}{author=Muse}") {
		t.Errorf("comment or change lost:\n%s", back.Content)
	}
}

func TestEditTableCell(t *testing.T) {
	removed, added, _ := edited(t, client(t), func(b *bundle.Bundle) {
		b.Content = strings.Replace(b.Content, "| South | 9 |", "| South | 10 |", 1)
		b.Reparse()
	})
	if len(removed) != 1 || len(added) != 1 {
		t.Fatalf("removed %d added %d", len(removed), len(added))
	}
	r, a := officetest.Diff(strings.Split(removed[0], "<table:table-row"), strings.Split(added[0], "<table:table-row"))
	if len(r) != 1 || len(a) != 1 || !strings.Contains(a[0], ">10<") {
		t.Errorf("rows changed: %v → %v", r, a)
	}
}

func TestStyleChange(t *testing.T) {
	src := client(t)
	b, err := Read(src, Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	h := b.Styles.Get(style.Paragraph, "Heading_20_1")
	if h == nil {
		t.Fatalf("no Heading_20_1 in %s", b.StylesTOML)
	}
	size := units.Length(30)
	h.Size = &size
	b.Styles.Set(style.Paragraph, "Heading_20_1", h)
	out := export(t, b)
	_, before := officetest.Parts(t, src)
	_, after := officetest.Parts(t, out)
	r, a := officetest.Diff(officetest.Children(t, before["styles.xml"], Office, "styles"),
		officetest.Children(t, after["styles.xml"], Office, "styles"))
	if len(r) != 1 || len(a) != 1 || !strings.Contains(a[0], `fo:font-size="30pt"`) {
		t.Errorf("styles changed: %v → %v", r, a)
	}
	if !bytes.Equal(before["content.xml"], after["content.xml"]) {
		t.Error("content.xml changed")
	}
}

// A DOCX's bundle written as ODT is generated fresh.
func TestFromDocx(t *testing.T) {
	data, err := os.ReadFile("../internal/office/testdata/client.docx")
	if err != nil {
		t.Fatal(err)
	}
	b, err := ooxml.Read(data, ooxml.Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	out := export(t, b)
	md := officetest.Pandoc(t, out, "odt", "markdown", "--wrap=none")
	for _, want := range []string{"Introduction", "-   Second finding", "1.  detail one", "North", "A footnote with *emphasis*"} {
		if !strings.Contains(md, want) {
			t.Errorf("lacks %q:\n%s", want, md)
		}
	}
	back, err := Read(out, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"{#p4}\nThis report covers _three_", "{#p12}\n| Area | Score |\n|:--|--:|", "{.Author #p2}"} {
		if !strings.Contains(back.Content, want) {
			t.Errorf("docx → odt → content lacks %q:\n%s", want, back.Content)
		}
	}
}

// Exporting a patched package again (the client sends it back, more is
// added) makes no name or id twice.
func TestSecondGeneration(t *testing.T) {
	src := client(t)
	add := func(b *bundle.Bundle, at string, n int) {
		b.Files["assets/new"+strconv.Itoa(n)+".png"] = officetest.PNG(20, 10)
		if err := edit.Insert(b, at, fmt.Sprintf("{#more%d}\nMore[^m%d]{>>Note %d<<}{author=Muse} {++added++}{author=Muse} "+
			"![pic](assets/new%d.png)\n\n- list %d\n- of two\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n[^m%d]: Note %d.", n, n, n, n, n, n, n), true); err != nil {
			t.Fatal(err)
		}
	}
	for n := range 2 {
		b, err := Read(src, Options{Passthrough: true})
		if err != nil {
			t.Fatal(err)
		}
		add(b, "#p4", n)
		src = export(t, b)
	}
	_, parts := officetest.Parts(t, src)
	content := parts["content.xml"]
	officetest.Unique(t, "style", content, `<style:style style:name="([^"]+)"`)
	officetest.Unique(t, "list style", content, `<text:list-style style:name="([^"]+)"`)
	officetest.Unique(t, "change", content, `<text:changed-region[^>]* text:id="([^"]+)"`)
	officetest.Unique(t, "note", content, `<text:note [^>]*text:id="([^"]+)"`)
	officetest.Unique(t, "table", content, `<table:table [^>]*table:name="([^"]+)"`)
	officetest.Unique(t, "bookmark", content, `<text:bookmark(?:-start)? text:name="([^"]+)"`)
	officetest.Unique(t, "frame", content, `<draw:frame [^>]*draw:name="([^"]+)"`)
	// every paragraph and text style used is defined
	defined := map[string]bool{}
	for _, part := range []string{"content.xml", "styles.xml"} {
		for _, m := range regexp.MustCompile(`<(?:style:style|text:list-style)[^>]* style:name="([^"]+)"`).FindAllSubmatch(parts[part], -1) {
			defined[string(m[1])] = true
		}
	}
	for _, m := range regexp.MustCompile(`text:style-name="([^"]+)"`).FindAllSubmatch(content, -1) {
		if !defined[string(m[1])] {
			t.Errorf("style %s used, not defined", m[1])
		}
	}
	back, err := Read(src, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"{#more0}", "{#more1}", "Note 0.", "Note 1.", "![pic](assets/new1.png)", "{>>Note 1<<}{author=Muse}"} {
		if !strings.Contains(back.Content, want) {
			t.Errorf("lacks %q:\n%s", want, back.Content)
		}
	}
}

// Pandoc's harder output (edge.md: code, lists in quotes, definition
// lists, a picture, tables with and without header, cells of two
// paragraphs: a grid) reads; what does not map is raw.
func TestEdgeImport(t *testing.T) {
	data, err := os.ReadFile("../internal/office/testdata/edge.odt")
	if err != nil {
		t.Fatal(err)
	}
	b, err := Read(data, Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"```\nline one\nline two\nline three\n```", "- list in quote", "Definition here", "](assets/",
		"::: {table=cell}\n{.Table_20_Contents}\ncell one\n\n{.Table_20_Contents}\ntwo paras\n:::"} {
		if !strings.Contains(b.Content, want) {
			t.Errorf("lacks %q:\n%s", want, b.Content)
		}
	}
	if _, err := Read(data, Options{}); err != nil {
		t.Fatal(err)
	}
}

// A list item holding a quote, a div, a table and a code block keeps all
// of it: the blocks' text is written (it was an empty paragraph), and a
// table, which ODF allows in no list item, closes the lists around it
// and they go on after it, so the reader reads the list instead of
// keeping it as an opaque block.
func TestListItemBlocks(t *testing.T) {
	b, err := bundle.Parse("1. first item\n\n   > quoted in the item\n\n   ::: Note\n   a div in the item\n   :::\n\n" +
		"   - nested\n\n     | a | b |\n     |---|---|\n     | cell1 | cell2 |\n\n     after the table\n\n" +
		"   ```\n   code line\n   ```\n\n2. second item[^n]\n\n[^n]: - in a note\n\n        | x |\n        |---|\n        | notecell |\n")
	if err != nil {
		t.Fatal(err)
	}
	data := export(t, b)
	_, parts := officetest.Parts(t, data)
	content := string(parts["content.xml"])
	// a note's body stands apart: its lists open and close inside it
	noteBody := regexp.MustCompile(`<text:note-body>.*?</text:note-body>`)
	for _, nb := range noteBody.FindAllString(content, -1) {
		if strings.Count(nb, "<text:list-item>")+strings.Count(nb, "<text:list-header>") !=
			strings.Count(nb, "</text:list-item>")+strings.Count(nb, "</text:list-header>") || !strings.Contains(nb, "notecell") {
			t.Errorf("a note's body closes lists outside it: %s", nb)
		}
	}
	content = noteBody.ReplaceAllString(content, "")
	depth := 0
	for _, m := range regexp.MustCompile(`<(/?)(text:list-item|text:list-header|table:table)[ >]`).FindAllStringSubmatch(content, -1) {
		switch {
		case m[2] == "table:table" && m[1] == "" && depth > 0:
			t.Errorf("a table inside a list item:\n%s", content)
		case m[2] != "table:table" && m[1] == "":
			depth++
		case m[2] != "table:table":
			depth--
		}
	}
	back, err := Read(data, Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"first item", "quoted in the item", "a div in the item", "nested", "| cell1 | cell2 |", "after the table", "code line", "second item"} {
		if !strings.Contains(back.Content, want) {
			t.Errorf("lost %q:\n%s", want, back.Content)
		}
	}
	if strings.Contains(back.Content, "{=raw") {
		t.Errorf("an opaque block:\n%s", back.Content)
	}
}
