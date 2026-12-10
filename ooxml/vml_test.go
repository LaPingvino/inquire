package ooxml

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/internal/office"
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
