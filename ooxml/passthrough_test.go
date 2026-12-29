package ooxml

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/check"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
)

const carriedBody = `<w:p><w:r><w:t xml:space="preserve">A </w:t></w:r><w:fldSimple w:instr=" XEPHYR 42 "><w:r><w:t>seven</w:t></w:r></w:fldSimple><w:r><w:t xml:space="preserve"> B</w:t></w:r></w:p>` +
	`<w:p><w:r><w:t xml:space="preserve">Index: </w:t></w:r><w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText xml:space="preserve"> XE "entry" </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r><w:t>ix</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r></w:p>` +
	`<w:p><w:bookmarkStart w:id="7" w:name="my mark"/><w:r><w:t>Marked</w:t></w:r><w:bookmarkEnd w:id="7"/></w:p>` +
	`<w:p><w:r><w:drawing><wp:inline xmlns:wp="` + WP + `"><a:graphic xmlns:a="` + A + `"><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/chart"><c:chart xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart" r:id="rId9"/></a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>`

// Pieces InQuire cannot map — an unknown field (simple and complex),
// a bookmark it cannot name, a drawing that is no picture — are
// carried as opaque inlines: an edit of their paragraph keeps them,
// in place, on export.
func TestCarriedPiecesSurviveEdit(t *testing.T) {
	b, err := Read(docxOf(t, carriedBody, W, R), Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"field:XEPHYR 42 (start)", "field:XE \"entry\" (start)", "bookmark:my mark (start)", "w:drawing"} {
		if !strings.Contains(b.Content, "inquire:"+want) {
			t.Errorf("piece %q not carried in the text:\n%s", want, b.Content)
		}
	}
	idx, err := office.ReadIndex(b.Files[office.IndexFile])
	if err != nil {
		t.Fatal(err)
	}
	var carried []string
	for _, e := range idx.Blocks {
		carried = append(carried, e.Carried...)
	}
	if len(carried) < 7 {
		t.Errorf("index carries %v, want the fields', bookmark's and drawing's pieces", carried)
	}
	// edit a neighbouring run in the first and third paragraphs
	for _, p := range []int{0, 2} {
		blk := b.Doc.Blocks[p]
		for i, in := range blk.Inlines {
			if in.Kind == model.Text && strings.Contains(in.Text, "A ") {
				blk.Inlines[i].Text = "An "
			}
			if in.Kind == model.Text && in.Text == "Marked" {
				blk.Inlines[i].Text = "Marked!"
			}
		}
	}
	var buf bytes.Buffer
	if err := Export(b, &buf); err != nil {
		t.Fatal(err)
	}
	pkg, err := office.OpenPackage(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := pkg.Read("word/document.xml")
	doc := string(raw)
	for _, want := range []string{
		`<w:fldSimple w:instr=" XEPHYR 42 ">`, "</w:fldSimple>",
		` XE "entry" `, `<w:fldChar w:fldCharType="begin"/>`, `<w:fldChar w:fldCharType="end"/>`,
		`<w:bookmarkStart w:id="7" w:name="my mark"/>`, `<w:bookmarkEnd w:id="7"/>`,
		`a:graphicData`, "An ", "Marked!",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("export lost %q:\n%s", want, doc)
		}
	}
	if at, seven := strings.Index(doc, "fldSimple"), strings.Index(doc, "seven"); seven < at {
		t.Error("the simple field's result is not inside it")
	}
	// nothing lost: check is quiet about the carried pieces
	for _, p := range check.Run(b) {
		if p.Code == "passthrough_lost" {
			t.Errorf("unedited pieces reported lost: %s", p.Message)
		}
	}
	// drop the bookmark's inlines: check names them
	blk := b.Doc.Blocks[2]
	kept := blk.Inlines[:0]
	for _, in := range blk.Inlines {
		if in.Kind == model.RawInline && strings.Contains(in.Text, "bookmark:") {
			continue
		}
		kept = append(kept, in)
	}
	blk.Inlines = kept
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
