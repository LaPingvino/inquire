package ooxml

import (
	"os"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/edit"
	"github.com/LaPingvino/inquire/internal/office/officetest"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

func client(t *testing.T) []byte {
	data, err := os.ReadFile("../internal/office/testdata/client.docx")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestEditListItem(t *testing.T) {
	removed, added, _ := edited(t, client(t), func(b *bundle.Bundle) {
		b.Content = strings.Replace(b.Content, "- Third finding", "- Third *finding*, revised", 1)
		b.Reparse()
	})
	if len(removed) != 1 || len(added) != 1 || !strings.Contains(added[0], "revised") || !strings.Contains(added[0], "<w:numPr>") {
		t.Errorf("removed %v\nadded %v", removed, added)
	}
}

func TestInsertAndDelete(t *testing.T) {
	removed, added, out := edited(t, client(t), func(b *bundle.Bundle) {
		if err := edit.Delete(b, "#p14"); err != nil {
			t.Fatal(err)
		}
		if err := edit.Insert(b, "#p4", "{#fresh}\nA new paragraph with [a link](https://inquire.example) and a note.[^9]"+
			"{>>Check this<<}{author=Muse}\n\n- new list\n- of two\n\n[^9]: The new note.", true); err != nil {
			t.Fatal(err)
		}
	})
	if len(removed) != 1 || !strings.Contains(removed[0], "Closing paragraph") {
		t.Errorf("removed %v", removed)
	}
	if len(added) != 3 {
		t.Fatalf("added %d: %v", len(added), added)
	}
	md := officetest.Pandoc(t, out, "docx", "markdown", "--track-changes=all", "--wrap=none")
	for _, want := range []string{"A new paragraph with [a link](https://inquire.example)", "The new note.", "Check this",
		"- new list", "A footnote with *emphasis*"} {
		if !strings.Contains(md, want) {
			t.Errorf("lacks %q:\n%s", want, md)
		}
	}
	if strings.Contains(md, "Closing paragraph") {
		t.Error("deleted paragraph still there")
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
	rowsBefore, rowsAfter := strings.Split(removed[0], "<w:tr>"), strings.Split(added[0], "<w:tr>")
	r, a := officetest.Diff(rowsBefore, rowsAfter)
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
	h := b.Styles.Get(style.Paragraph, "Heading1")
	size := units.Length(30)
	h.Size = &size
	b.Styles.Set(style.Paragraph, "Heading1", h)
	out := export(t, b)
	_, before := officetest.Parts(t, src)
	_, after := officetest.Parts(t, out)
	r, a := officetest.Diff(officetest.Children(t, before["word/styles.xml"], W, "styles"),
		officetest.Children(t, after["word/styles.xml"], W, "styles"))
	if len(r) != 1 || len(a) != 1 || !strings.Contains(a[0], `w:styleId="Heading1"`) || !strings.Contains(a[0], `<w:sz w:val="60"/>`) {
		t.Errorf("styles changed: %v → %v", r, a)
	}
	if string(before["word/document.xml"]) != string(after["word/document.xml"]) {
		t.Error("document.xml changed")
	}
}

func TestOtherFormatFresh(t *testing.T) {
	b, err := Read(client(t), Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	delete(b.Files, Source)
	out := export(t, b)
	md := officetest.Pandoc(t, out, "docx", "markdown", "--wrap=none")
	for _, want := range []string{"# Introduction", "- Second finding", "1.  detail one", "North", "A footnote with *emphasis*"} {
		if !strings.Contains(md, want) {
			t.Errorf("lacks %q:\n%s", want, md)
		}
	}
}
