package formats

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/markdown"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/plaintext"
)

// (These carry over what prose's own Word and ODT tests checked, before
// its readers and writers went: the registry's now do it.)

// roundTrip writes b as name and reads it back.
func roundTrip(t *testing.T, name string, b *bundle.Bundle) *bundle.Bundle {
	t.Helper()
	f, _ := Lookup(name)
	var out bytes.Buffer
	if err := f.Write(b, &out, Options{}); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	back, err := f.Read(bytes.NewReader(out.Bytes()), int64(out.Len()), Options{})
	if err != nil {
		t.Fatalf("%s: read back: %v", name, err)
	}
	return back
}

// A list item with a second paragraph stays one item, and the list goes
// on counting after it; a page in Latin-1 is read as Latin-1.
func TestListsGoOn(t *testing.T) {
	for _, name := range []string{"docx", "odt"} {
		b, err := markdown.Import("1. First.\n\n   More of the first.\n\n2. Second.\n")
		if err != nil {
			t.Fatal(err)
		}
		bs := roundTrip(t, name, b).Doc.Blocks
		if len(bs) != 1 || bs[0].Kind != model.List || !bs[0].Ordered || len(bs[0].Children) != 2 ||
			len(bs[0].Children[0].Children) != 2 {
			t.Errorf("%s: %s", name, plaintext.Plain(&model.Doc{Blocks: bs}))
		}
	}
	page := "<html><head><meta charset=\"iso-8859-1\"></head><body><p>Caf\xe9</p></body></html>"
	f, _ := Lookup("html")
	b, err := f.Read(strings.NewReader(page), int64(len(page)), Options{})
	if err != nil || strings.TrimSpace(plaintext.Plain(b.Doc)) != "Café" {
		t.Errorf("%v %v", b, err)
	}
}

// What Word writes that InQuire does not: a heading style in another
// language (found by its outline level), bold switched off, tracked
// changes, a content control, a picture without its file.
func TestDOCXWordsOwn(t *testing.T) {
	w := `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" ` +
		`xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"`
	var z bytes.Buffer
	zw := zip.NewWriter(&z)
	for name, body := range map[string]string{
		"[Content_Types].xml": `<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
			`<Default Extension="xml" ContentType="application/xml"/>` +
			`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>` +
			`</Types>`,
		"_rels/.rels": `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>` +
			`</Relationships>`,
		"word/_rels/document.xml.rels": `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>` +
			`</Relationships>`,
		"word/styles.xml": `<w:styles ` + w + `><w:style w:type="paragraph" w:styleId="berschrift1">` +
			`<w:name w:val="Kopfzeile Eins"/>` +
			`<w:pPr><w:outlineLvl w:val="0"/></w:pPr><w:rPr><w:b/></w:rPr></w:style>` +
			`<w:style w:type="character" w:styleId="Fett"><w:name w:val="Strong"/></w:style></w:styles>`,
		"word/document.xml": `<w:document ` + w + `><w:body>` +
			`<w:p><w:pPr><w:pStyle w:val="berschrift1"/></w:pPr><w:r><w:t>Kapitel</w:t></w:r></w:p>` +
			`<w:p><w:r><w:rPr><w:b/></w:rPr><w:t xml:space="preserve">bold </w:t></w:r><w:r><w:rPr><w:b w:val="0"/></w:rPr>` +
			`<w:t>plain</w:t></w:r>` +
			`<w:del><w:r><w:delText>gone</w:delText></w:r></w:del><w:ins><w:r><w:t xml:space="preserve"> added</w:t></w:r>` +
			`</w:ins>` +
			`<w:r><w:rPr><w:rStyle w:val="Fett"/></w:rPr><w:t xml:space="preserve"> strong</w:t></w:r></w:p>` +
			`<w:sdt><w:sdtContent><w:p><w:r><w:t>In a control.</w:t></w:r><w:r><w:drawing><wp:inline>` +
			`<wp:docPr id="1" name="Bild 1" descr="a map"/></wp:inline></w:drawing></w:r></w:p></w:sdtContent></w:sdt>` +
			`</w:body></w:document>`,
	} {
		fw, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f, _ := Lookup("docx")
	b, err := f.Read(bytes.NewReader(z.Bytes()), int64(z.Len()), Options{})
	if err != nil {
		t.Fatal(err)
	}
	bs := b.Doc.Blocks
	if len(bs) < 3 || bs[0].Kind != model.Heading || bs[0].Level != 1 {
		t.Fatalf("the heading in another language: %+v", bs)
	}
	var bold []string
	model.WalkInlines(bs[1:2], func(in *model.Inline) {
		if in.Kind == model.Strong {
			bold = append(bold, strings.TrimSpace(model.PlainText(in.Children)))
		}
	})
	if got := strings.Join(bold, "|"); got != "bold" && got != "bold|strong" {
		t.Errorf("bold: %q", got)
	}
	if got := strings.Join(strings.Fields(plaintext.Plain(b.Doc)), " "); !strings.Contains(got, "bold plain added strong") ||
		strings.Contains(got, "gone") || !strings.Contains(got, "In a control.") {
		t.Errorf("text: %q", got)
	}
}

// Word and ODT carry the pictures: their files in the document, read back
// with their alt text and their data.
func TestImagesInWordAndODT(t *testing.T) {
	pic := func(w, h int) []byte {
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		for i := range img.Pix {
			img.Pix[i] = 200
		}
		img.Set(0, 0, color.NRGBA{30, 90, 160, 255})
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	files := map[string][]byte{"assets/harbour.png": pic(800, 400), "dot.png": pic(20, 20)}
	md := "# Pictures\n\n![The harbour at dawn](assets/harbour.png \"The harbour, 1920\")\n\n" +
		"A dot ![dot](dot.png) in a line.\n\n![A lost one](nowhere/lost.png)\n"
	for _, name := range []string{"docx", "odt"} {
		b, err := markdown.ImportWith(md, func(n string) ([]byte, bool) { d, ok := files[n]; return d, ok })
		if err != nil {
			t.Fatal(err)
		}
		f, _ := Lookup(name)
		var out bytes.Buffer
		if err := f.Write(b, &out, Options{}); err != nil {
			t.Fatal(err)
		}
		zr, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, zf := range zr.File {
			if strings.HasPrefix(zf.Name, "word/media/") || strings.HasPrefix(zf.Name, "Pictures/") {
				n++
			}
		}
		if n != 2 {
			t.Errorf("%s: %d pictures in the file, want 2", name, n)
		}
		back, err := f.Read(bytes.NewReader(out.Bytes()), int64(out.Len()), Options{})
		if err != nil {
			t.Fatal(err)
		}
		var alts []string
		model.WalkInlines(back.Doc.Blocks, func(in *model.Inline) {
			if in.Kind == model.Image {
				alts = append(alts, in.Text)
			}
		})
		if got := strings.Join(alts, "|"); !strings.Contains(got, "The harbour at dawn") || !strings.Contains(got, "dot") {
			t.Errorf("%s: pictures read back: %q", name, got)
		}
		if len(back.Files) < 2 {
			t.Errorf("%s: %d assets read back", name, len(back.Files))
		}
	}
}
