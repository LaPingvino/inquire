package odf

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office/officetest"
	"github.com/LaPingvino/inquire/layout"
)

// A picture frame first in a flow under a reserve is written as a
// character in a paragraph of its own (LibreOffice draws a paragraph
// frame there over the reserve), and reads back as the paragraph frame
// it was, the paragraph gone; only there: in the flow it stays a
// paragraph frame.
func TestLiftedFirstFrame(t *testing.T) {
	src, err := os.ReadFile("testdata/reserve-photo.dj")
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		doc    string
		lifted bool
	}{"first": {photoFirst(string(src)), true}, "in the flow": {string(src), false}} {
		t.Run(name, func(t *testing.T) {
			b, err := bundle.Parse(c.doc)
			if err != nil {
				t.Fatal(err)
			}
			b.Files = map[string][]byte{"photo.png": officetest.PNG(5, 4)}
			var out bytes.Buffer
			if err := Export(b, &out); err != nil {
				t.Fatal(err)
			}
			_, parts := officetest.Parts(t, out.Bytes())
			content := string(parts["content.xml"])
			asChar := strings.Contains(content, `draw:name="Photo" text:anchor-type="as-char"`)
			if asChar != c.lifted || strings.Contains(string(parts["meta.xml"]), "inquire:lifted:Photo") != c.lifted {
				t.Errorf("as a character %v, want %v:\n%.2000s", asChar, c.lifted, content)
			}
			back, err := Read(out.Bytes(), Options{})
			if err != nil {
				t.Fatal(err)
			}
			f, ok := back.Layout.Anchored("Photo")
			if !ok || f.Anchor != layout.AnchorParagraph || f.HPos != "center" || f.Wrap != layout.WrapNone {
				t.Errorf("frame back as %+v", f)
			}
			var kinds []string
			for _, bl := range back.Doc.Blocks[:3] {
				kinds = append(kinds, layout.FrameOf(bl)+"/"+strings.SplitN(bl.Text+bl.ID(), " ", 2)[0])
			}
			if c.lifted && (layout.FrameOf(back.Doc.Blocks[1]) != "Photo" || layout.FrameOf(back.Doc.Blocks[2]) != "" ||
				strings.Contains(back.Content, "]{frame=Photo}")) {
				t.Errorf("blocks back: %v\n%s", kinds, back.Content)
			}
			pass, err := Read(out.Bytes(), Options{Passthrough: true})
			if err != nil {
				t.Fatal(err)
			}
			var again bytes.Buffer
			if err := Export(pass, &again); err != nil {
				t.Fatal(err)
			}
			officetest.SameParts(t, out.Bytes(), again.Bytes())
		})
	}
}
