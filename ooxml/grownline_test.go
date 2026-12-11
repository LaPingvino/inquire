package ooxml

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office/officetest"
	"github.com/LaPingvino/inquire/style"
)

// As ODT's TestGrownLine: a bigger size under an inherited exact line
// gets at least that line, and reads back inheriting it.
func TestGrownLineDOCX(t *testing.T) {
	b, err := bundle.Parse("+++\n[styles.paragraph.Normal]\nsize = \"12pt\"\nline-height = \"14pt\"\n" +
		"[styles.paragraph.Caption]\nbased-on = \"Normal\"\nsize = \"9pt\"\n+++\n\n{.Heading1}\nA heading\n\nA paragraph.\n")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Export(b, &out); err != nil {
		t.Fatal(err)
	}
	_, parts := officetest.Parts(t, out.Bytes())
	s := string(parts["word/styles.xml"])
	if h := styleEl(s, "Heading1"); !strings.Contains(h, `w:line="280" w:lineRule="atLeast"`) {
		t.Errorf("Heading 1 not at least the line:\n%s", h)
	}
	if c := styleEl(s, "Caption"); strings.Contains(c, "w:line=") {
		t.Errorf("Caption has a line of its own:\n%s", c)
	}
	back, err := Read(out.Bytes(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if h, n := back.Styles.Get(style.Paragraph, "Heading1"), back.Styles.Get(style.Paragraph, "Normal"); h.LineHeight != nil || n.LineHeight == nil || *n.LineHeight != "14pt" {
		t.Errorf("styles back:\n%s", back.StylesTOML)
	}
}
