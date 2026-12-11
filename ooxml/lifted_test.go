package ooxml

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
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
