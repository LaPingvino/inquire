package ooxml

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/internal/office/officetest"
	"github.com/LaPingvino/inquire/layout"
)

// A VML text box (w:pict, v:textbox) reads as a frame as a DrawingML one
// does; an unchanged import writes back byte for byte.
func TestVMLTextBox(t *testing.T) {
	body := `<w:p><w:r><w:t xml:space="preserve">Before the box. </w:t></w:r><w:r><w:pict xmlns:v="` + VML + `" xmlns:w10="` + W10 + `"><v:shape id="Box1" type="#_x0000_t202" ` +
		`style="position:absolute;margin-left:120pt;margin-top:30pt;width:155.9pt;height:85pt;z-index:251659264;mso-position-horizontal-relative:page;mso-position-vertical-relative:page" fillcolor="#E4F2F4">` +
		`<v:textbox><w:txbxContent><w:p><w:r><w:t>Text inside a floating box.</w:t></w:r></w:p></w:txbxContent></v:textbox>` +
		`<w10:wrap type="square"/></v:shape></w:pict></w:r></w:p><w:p><w:r><w:t>After.</w:t></w:r></w:p>`
	data := docxOf(t, body, W, R)
	for _, pt := range []bool{false, true} {
		b, err := Read(data, Options{Passthrough: pt})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(b.Content, "frame=frame1}") || strings.Count(b.Content, "floating box") != 1 {
			t.Errorf("passthrough %v:\n%s", pt, b.Content)
		}
		f, ok := b.Layout.Anchored("frame1")
		if !ok || layout.Cm(f.W) != "5.5cm" || f.HRel != "page" || f.Background != "#E4F2F4" || f.Wrap != layout.WrapAround {
			t.Errorf("frame: %+v", f)
		}
		if pt {
			var out bytes.Buffer
			if err := Export(b, &out); err != nil {
				t.Fatal(err)
			}
			pkg, err := office.OpenPackage(out.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			got, _ := pkg.Read("word/document.xml")
			if !bytes.Contains(got, []byte("<v:textbox>")) || bytes.Count(got, []byte("floating box")) != 1 {
				t.Errorf("patched:\n%s", got)
			}
		}
	}
}

// An embedded object reads as its fallback picture, named after its
// program; an unchanged import writes it back as it was.
func TestObjectFallbackPicture(t *testing.T) {
	body := `<w:p><w:r><w:object xmlns:v="` + VML + `" xmlns:o="urn:schemas-microsoft-com:office:office" w:dxaOrig="2880" w:dyaOrig="1440">` +
		`<v:shape id="_x0000_i1025" style="width:144pt;height:72pt"><v:imagedata r:id="rId7" o:title=""/></v:shape>` +
		`<o:OLEObject Type="Embed" ProgID="Excel.Sheet.12" ShapeID="_x0000_i1025" DrawAspect="Content" ObjectID="_1" r:id="rId8"/></w:object></w:r></w:p>`
	rels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="` + PR + `">` +
		`<Relationship Id="rId7" Type="` + relImage + `" Target="media/image1.png"/>` +
		`<Relationship Id="rId8" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/package" Target="embeddings/Sheet1.xlsx"/></Relationships>`
	data := docxOf(t, body, W, R, office.Part{Name: "word/_rels/document.xml.rels", Data: []byte(rels)},
		office.Part{Name: "word/media/image1.png", Data: officetest.PNG(4, 2)},
		office.Part{Name: "word/embeddings/Sheet1.xlsx", Data: []byte("PK not really")})
	for _, pt := range []bool{false, true} {
		b, err := Read(data, Options{Passthrough: pt})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(b.Content, "![embedded Excel.Sheet.12](assets/image1.png){width=2in}") {
			t.Errorf("passthrough %v:\n%s", pt, b.Content)
		}
		if pt {
			var out bytes.Buffer
			if err := Export(b, &out); err != nil {
				t.Fatal(err)
			}
			officetest.SameParts(t, data, out.Bytes())
		}
	}
}

// An edit to a VML text box's text is written into its v:textbox, the
// shape kept as it was: its paragraph is the one element that changes.
func TestVMLTextBoxEdit(t *testing.T) {
	body := `<w:p><w:r><w:t xml:space="preserve">Before the box. </w:t></w:r><w:r><w:pict xmlns:v="` + VML + `" xmlns:w10="` + W10 + `"><v:shape id="Box1" type="#_x0000_t202" ` +
		`style="position:absolute;margin-left:120pt;margin-top:30pt;width:155.9pt;height:85pt;z-index:251659264">` +
		`<v:textbox><w:txbxContent><w:p><w:r><w:t>Lorem ipsum dolor sit amet.</w:t></w:r></w:p></w:txbxContent></v:textbox>` +
		`<w10:wrap type="square"/></v:shape></w:pict></w:r></w:p><w:p><w:r><w:t>After.</w:t></w:r></w:p>`
	src := docxOf(t, body, W, R)
	removed, added, _ := edited(t, src, set(t, "#frame1-p1", "The new text of the box."))
	if len(removed) != 1 || len(added) != 1 {
		t.Fatalf("removed %d, added %d:\n%v\n%v", len(removed), len(added), removed, added)
	}
	if !strings.Contains(added[0], "The new text of the box.") || strings.Contains(added[0], "Lorem") ||
		!strings.Contains(added[0], `<v:shape id="Box1"`) || !strings.Contains(added[0], "Before the box.") {
		t.Errorf("host paragraph %s", added[0])
	}
}
