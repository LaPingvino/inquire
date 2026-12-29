package odf

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/check"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/internal/office/officetest"
	"github.com/LaPingvino/inquire/model"
)

func carriedODT(t *testing.T) []byte {
	t.Helper()
	content := `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content ` + rootNS + `>
  <office:body>
    <office:text>
      <text:p>Before <text:date text:date-value="2026-05-01">1 May 2026</text:date> after.</text:p>
      <text:p><text:bookmark-start text:name="my mark"/>Marked<text:bookmark-end text:name="my mark"/></text:p>
      <text:p>A chart: <draw:frame draw:name="Chart 1" text:anchor-type="as-char"><chart:chart xmlns:chart="urn:oasis:names:tc:opendocument:xmlns:chart:1.0"/></draw:frame></text:p>
    </office:text>
  </office:body>
</office:document-content>`
	manifest := `<?xml version="1.0" encoding="UTF-8"?>
<manifest:manifest xmlns:manifest="` + Manifest + `" manifest:version="1.3"><manifest:file-entry manifest:full-path="/" manifest:media-type="` + mimeODT + `"/><manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/></manifest:manifest>`
	return officetest.Zip(t, true,
		office.Part{Name: "mimetype", Data: []byte(mimeODT)},
		office.Part{Name: "content.xml", Data: []byte(content)},
		office.Part{Name: "META-INF/manifest.xml", Data: []byte(manifest)})
}

// Pieces InQuire cannot map — a field it does not know, a bookmark it
// cannot name, a frame that is no picture — are carried as opaque
// inlines: an edit of their paragraph keeps them, in place, on export.
func TestCarriedPiecesSurviveEdit(t *testing.T) {
	b, err := Read(carriedODT(t), Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"text:date (start)", "bookmark:my mark (start)", "draw:frame"} {
		if !strings.Contains(b.Content, "inquire:"+want) {
			t.Errorf("piece %q not carried in the text:\n%s", want, b.Content)
		}
	}
	// edit a neighbouring word in the first two paragraphs
	for i, blk := range b.Doc.Blocks {
		for j, in := range blk.Inlines {
			if in.Kind == model.Text && strings.Contains(in.Text, "Before") {
				blk.Inlines[j].Text = "Until "
			}
			if in.Kind == model.Text && in.Text == "Marked" {
				blk.Inlines[j].Text = "Marked!"
			}
		}
		_ = i
	}
	var buf bytes.Buffer
	if err := Export(b, &buf); err != nil {
		t.Fatal(err)
	}
	pkg, err := office.OpenPackage(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := pkg.Read("content.xml")
	doc := string(raw)
	for _, want := range []string{
		`<text:date text:date-value="2026-05-01">`, "1 May 2026", "</text:date>",
		`<text:bookmark-start text:name="my mark"/>`, `<text:bookmark-end text:name="my mark"/>`,
		"chart:chart", "Until ", "Marked!",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("export lost %q:\n%s", want, doc)
		}
	}
	for _, p := range check.Run(b) {
		if p.Code == "passthrough_lost" {
			t.Errorf("unedited pieces reported lost: %s", p.Message)
		}
	}
	// drop the bookmark's inlines: check names them
	for _, blk := range b.Doc.Blocks {
		kept := blk.Inlines[:0]
		for _, in := range blk.Inlines {
			if in.Kind == model.RawInline && strings.Contains(in.Text, "bookmark:") {
				continue
			}
			kept = append(kept, in)
		}
		blk.Inlines = kept
	}
	found := false
	for _, p := range check.Run(b) {
		if p.Code == "passthrough_lost" && strings.Contains(p.Message, "bookmark:my mark") {
			found = true
		}
	}
	if !found {
		t.Error("the dropped bookmark was not named by check")
	}
}
