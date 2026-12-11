package ooxml

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/edit"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/internal/office/officetest"
	"github.com/LaPingvino/inquire/layout"
)

// regionsSrc is a document with a coloured header frame and a rounded,
// bordered footer frame on every page.
const regionsSrc = `+++
[layout.page]
paper = "a4"
margins = "2.5cm 2cm 2.5cm 2cm"
page-numbers = false

[[layout.frames]]
name = "Head"
anchor = "page"
region = "header"
pages = "all"
x = "2cm"
y = "1cm"
w = "17cm"
h = "1cm"
background = "#ffcc00"
padding = "0.1cm"

[[layout.frames]]
name = "Foot"
anchor = "page"
region = "footer"
pages = "all"
x = "2cm"
y = "27.5cm"
w = "17cm"
h = "1cm"
background = "#99ccff"
border = "1pt #336699"
radius = "0.3cm"
padding = "0.1cm"
+++

::: {#Head frame=Head}
{#head-text}
Header text
:::

::: {#Foot frame=Foot}
Footer text
:::

Body text.
`

// A header or footer frame with a fill, border or corners is a box on
// the page in its part, its look its own; read back it is the frame
// again, named, placed and coloured as it was, and an edit to its text
// keeps the box.
func TestRegionBoxesDOCX(t *testing.T) {
	b, err := bundle.Parse(regionsSrc)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Export(b, &out); err != nil {
		t.Fatal(err)
	}
	_, parts := officetest.Parts(t, out.Bytes())
	var hdr, ftr string
	for name, data := range parts {
		switch {
		case strings.HasPrefix(name, "word/header"):
			hdr = string(data)
		case strings.HasPrefix(name, "word/footer"):
			ftr = string(data)
		}
	}
	if !strings.Contains(hdr, "<wps:txbx") || !strings.Contains(hdr, `<a:srgbClr val="ffcc00"/>`) || !strings.Contains(hdr, `name="Head"`) {
		t.Errorf("header without its box:\n%.1500s", hdr)
	}
	if !strings.Contains(ftr, `prst="roundRect"`) || !strings.Contains(ftr, `<a:srgbClr val="99ccff"/>`) {
		t.Errorf("footer without its rounded box:\n%.1500s", ftr)
	}
	back, err := Read(out.Bytes(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []layout.Frame{b.Layout.AnchoredFrames[0], b.Layout.AnchoredFrames[1]} {
		f, ok := back.Layout.Anchored(want.Name)
		if !ok {
			t.Fatalf("no frame %s back:\n%s", want.Name, back.Layout.Encode())
		}
		if f.Region != want.Region || f.Pages != "all" || layout.Cm(f.Y) != layout.Cm(want.Y) || layout.Cm(f.H) != layout.Cm(want.H) ||
			f.Background != want.Background || (want.Radius > 0) != (f.Radius > 0) {
			t.Errorf("frame %s back as %+v, want %+v", want.Name, f, want)
		}
	}
	src := out.Bytes()
	_, _, edited := edited(t, src, func(b *bundle.Bundle) {
		var id string
		for _, bl := range b.Doc.Blocks {
			if layout.FrameOf(bl) == "Head" && len(bl.Children) > 0 {
				id = bl.Children[0].ID()
			}
		}
		if id == "" {
			t.Fatal("no header text")
		}
		if err := edit.Set(b, "#"+id, "New header"); err != nil {
			t.Fatal(err)
		}
	})
	_, after := officetest.Parts(t, edited)
	for name, data := range after {
		if strings.HasPrefix(name, "word/header") {
			h := string(data)
			if !strings.Contains(h, "New header") || strings.Contains(h, "Header text") || !strings.Contains(h, "<wps:txbx") ||
				!strings.Contains(h, `<a:srgbClr val="ffcc00"/>`) {
				t.Errorf("header edited:\n%.1500s", h)
			}
		}
	}
}

// Text without a colour in a DOCX with a filled frame (a header on a
// dark fill) is black, as in InQuire, not Word's automatic colour
// (LibreOffice 24.2 drew it white on the fill, Normal without a
// colour); the colour reads back as none, unless changed.
func TestInkDOCX(t *testing.T) {
	src := "+++\n[styles.paragraph.Normal]\nfont = \"Arial\"\n[[layout.frames]]\nname = \"Head\"\nanchor = \"page\"\npage = 1\npages = \"all\"\nregion = \"header\"\n" +
		"x = \"2cm\"\ny = \"1cm\"\nw = \"17cm\"\nh = \"1cm\"\nbackground = \"#3366cc\"\n+++\n\n::: {#Head frame=Head}\nHEADER\n:::\n\nBody.\n"
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	out := export(t, b)
	names, parts := officetest.Parts(t, out)
	st := string(parts["word/styles.xml"])
	if !strings.Contains(st, `<w:rPrDefault><w:rPr><w:color w:val="000000"/>`) {
		t.Errorf("no black in docDefaults:\n%.600s", st)
	}
	back, err := Read(out, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if c := back.Styles.Resolve("paragraph", "Normal").Color; c != nil {
		t.Errorf("the black read back: %s", *c)
	}
	plain, err := bundle.Parse("Body.\n")
	if err != nil {
		t.Fatal(err)
	}
	if _, p := officetest.Parts(t, export(t, plain)); strings.Contains(string(p["word/styles.xml"]), "<w:rPrDefault><w:rPr><w:color") {
		t.Error("black written without a filled frame")
	}
	var ps []office.Part
	for _, n := range names {
		d := parts[n]
		if n == "word/styles.xml" {
			d = []byte(strings.Replace(st, `<w:rPrDefault><w:rPr><w:color w:val="000000"/>`, `<w:rPrDefault><w:rPr><w:color w:val="333333"/>`, 1))
		}
		ps = append(ps, office.Part{Name: n, Data: d})
	}
	if back, err = Read(officetest.Zip(t, false, ps...), Options{}); err != nil {
		t.Fatal(err)
	}
	if c := back.Styles.Resolve("paragraph", "Normal").Color; c == nil || *c != "#333333" {
		t.Errorf("a changed default colour read back as %v", c)
	}
}
