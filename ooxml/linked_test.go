package ooxml

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/internal/office"
)

// A picture Word links and does not embed (a:blip r:link to a file beside
// the document, no r:embed) is read as a picture by that file's address,
// not dropped, and written back as a link.
func TestLinkOnlyPicture(t *testing.T) {
	drawing := `<w:p><w:r><w:drawing><wp:inline xmlns:wp="` + WP + `"><wp:extent cx="720000" cy="720000"/><wp:docPr id="1" name="Picture 1" descr="a star"/>` +
		`<a:graphic xmlns:a="` + A + `"><a:graphicData uri="` + PIC + `"><pic:pic xmlns:pic="` + PIC + `"><pic:nvPicPr><pic:cNvPr id="0" name="star.png"/><pic:cNvPicPr/></pic:nvPicPr>` +
		`<pic:blipFill><a:blip r:link="rId9"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill><pic:spPr/></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>`
	rels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="` + PR + `">` +
		`<Relationship Id="rId9" Type="` + relImage + `" Target="pics/my%20star.png" TargetMode="External"/></Relationships>`
	data := docxOf(t, drawing, W, R, office.Part{Name: "word/_rels/document.xml.rels", Data: []byte(rels)})
	b, err := Read(data, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.Content, "![a star](<pics/my star.png>)") && !strings.Contains(b.Content, "![a star](pics/my star.png)") &&
		!strings.Contains(b.Content, "![a star](pics/my%20star.png)") {
		t.Fatalf("the linked picture is not read:\n%s", b.Content)
	}
	var out bytes.Buffer
	if err := Export(b, &out); err != nil {
		t.Fatal(err)
	}
	pkg, err := office.OpenPackage(out.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := pkg.Read("word/document.xml")
	rl, _ := pkg.Read("word/_rels/document.xml.rels")
	if !strings.Contains(string(doc), `r:link="`) || !strings.Contains(string(rl), `Target="pics/my%20star.png" TargetMode="External"`) {
		t.Errorf("not written back as a link:\n%s\n%s", doc, rl)
	}
}
