package ooxml

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/internal/office/officetest"
	"github.com/LaPingvino/inquire/layout"
)

// A picture frame first in a flow under a reserve is written as an
// inline drawing in a paragraph of its own (LibreOffice draws an
// anchored one there over the reserve), and reads back as the paragraph
// frame it was, the paragraph gone; only there: in the flow it stays
// anchored.
func TestLiftedFirstFrameDOCX(t *testing.T) {
	for name, doc := range officetest.ReservePhotoDocs() {
		lifted := name == "first"
		t.Run(name, func(t *testing.T) {
			out := export(t, officetest.ReservePhotoBundle(t, doc))
			_, parts := officetest.Parts(t, out)
			inline := strings.Contains(string(parts["word/document.xml"]), `name="Photo"/>`) &&
				strings.Contains(string(parts["word/document.xml"]), `<wp:inline distT="72000"`)
			if inline != lifted || strings.Contains(string(parts["docProps/custom.xml"]), "inquire:lifted:Photo") != lifted {
				t.Errorf("inline %v, want %v:\n%.3000s", inline, lifted, parts["word/document.xml"])
			}
			back, err := Read(out, Options{})
			if err != nil {
				t.Fatal(err)
			}
			f, ok := back.Layout.Anchored("Photo")
			if !ok || f.Anchor != layout.AnchorParagraph || f.HPos != "center" || f.Wrap != layout.WrapNone ||
				fmt.Sprint(f.Margin) != "0.2cm 0cm 0.2cm 0cm" {
				t.Errorf("frame back as %+v", f)
			}
			if lifted && (layout.FrameOf(back.Doc.Blocks[1]) != "Photo" || layout.FrameOf(back.Doc.Blocks[2]) != "" ||
				!strings.HasPrefix(back.Doc.Blocks[2].Inlines[0].Text, "Lorem")) {
				t.Errorf("blocks back:\n%s", back.Content)
			}
			pass, err := Read(out, Options{Passthrough: true})
			if err != nil {
				t.Fatal(err)
			}
			officetest.SameParts(t, out, export(t, pass))
		})
	}
}

// The reserve fixture in LibreOffice from DOCX: the reserve stays clear,
// the picture below it.
func TestReservePhotoLibreOfficeDOCX(t *testing.T) {
	officetest.ReservePhotoLibreOffice(t, ".docx", func(b *bundle.Bundle) ([]byte, error) {
		var out bytes.Buffer
		err := Export(b, &out)
		return out.Bytes(), err
	})
}

// A text frame first in the flow (a picture and its caption) under a
// reserve and a page frame over it: the page frames' anchors stand in
// the lifted frame's paragraph, not in its text box (0.9.0 wrote them in
// its text, and they read back inside the frame), and the frame reads
// back aligned, with its z.
func TestLiftedTextFrameDOCX(t *testing.T) {
	doc := officetest.ReservePhotoDocs()["first"]
	for _, r := range [][2]string{
		{"margin = \"0.2cm 0cm 0.2cm 0cm\"\n", "margin = \"0.2cm 0cm 0.2cm 0cm\"\nz = 5\n\n[[layout.frames]]\nname = \"Title\"\nanchor = \"page\"\npage = 1\nx = \"2cm\"\ny = \"2cm\"\nw = \"17cm\"\nh = \"2cm\"\nwrap = \"through\"\nz = 3\n"},
		{"::: {#Reserve frame=Reserve}", "::: {#Title frame=Title}\nTITLE\n:::\n\n::: {#Reserve frame=Reserve}"},
		{"![](photo.png){width=5cm}\n", "![](photo.png){width=5cm}\n\nCaption.\n"},
	} {
		if !strings.Contains(doc, r[0]) {
			t.Fatalf("fixture changed: no %q", r[0])
		}
		doc = strings.Replace(doc, r[0], r[1], 1)
	}
	out := export(t, officetest.ReservePhotoBundle(t, doc))
	_, parts := officetest.Parts(t, out)
	d := string(parts["word/document.xml"])
	if i, j := strings.Index(d, "<w:txbxContent>"), strings.Index(d, `name="Reserve"`); i < 0 || j < 0 || j > i && j < strings.Index(d, "</w:txbxContent>") {
		t.Errorf("the reserve's anchor in a text box:\n%.3000s", d)
	}
	back, err := Read(out, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var top []string
	for _, b := range back.Doc.Blocks[:3] {
		top = append(top, layout.FrameOf(b))
	}
	photo := back.Doc.Blocks[2]
	if strings.Join(top, " ") != "Title Reserve Photo" || len(photo.Children) != 2 || layout.FrameOf(photo.Children[0]) != "" ||
		photo.Children[1].Inlines[0].Text != "Caption." {
		t.Errorf("blocks back %v:\n%s", top, back.Content)
	}
	f, ok := back.Layout.Anchored("Photo")
	if !ok || f.Anchor != layout.AnchorParagraph || f.HPos != "center" || f.Z != 5 {
		t.Errorf("frame back as %+v", f)
	}
}

// 0.9.0 wrote the page frames waiting for the first paragraph in the
// lifted text frame's text box: they read back before it, not inside.
func TestLiftedTextFrame090DOCX(t *testing.T) {
	doc := strings.Replace(officetest.ReservePhotoDocs()["first"], "![](photo.png){width=5cm}\n", "![](photo.png){width=5cm}\n\nCaption.\n", 1)
	out := export(t, officetest.ReservePhotoBundle(t, doc))
	names, parts := officetest.Parts(t, out)
	d := string(parts["word/document.xml"])
	body := strings.Index(d, "<w:body>")
	run := strings.Index(d[body:], "<w:r>") + body
	end := strings.Index(d[run:], "</w:r><w:r><mc:AlternateContent") + run + len("</w:r>")
	box := strings.Index(d[end:], "<w:txbxContent><w:p>") + end + len("<w:txbxContent><w:p>") // the photo's
	if run < body || end < run || box < end || !strings.Contains(d[run:end], `name="Reserve"`) {
		t.Fatalf("not the form expected:\n%.3000s", d)
	}
	if i := strings.Index(d[box:], "</w:pPr>"); i >= 0 && i < strings.Index(d[box:], "<w:r>") {
		box += i + len("</w:pPr>")
	}
	d = d[:run] + d[end:box] + d[run:end] + d[box:]
	var ps []office.Part
	for _, n := range names {
		data := parts[n]
		if n == "word/document.xml" {
			data = []byte(d)
		}
		ps = append(ps, office.Part{Name: n, Data: data})
	}
	back, err := Read(officetest.Zip(t, false, ps...), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if layout.FrameOf(back.Doc.Blocks[0]) != "Reserve" || layout.FrameOf(back.Doc.Blocks[1]) != "Photo" ||
		len(back.Doc.Blocks[1].Children) != 2 {
		t.Errorf("read back:\n%s", back.Content)
	}
}
