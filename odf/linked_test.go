package odf

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/internal/office/officetest"
)

// A linked picture (linked=true, its file beside the document) stays a
// link though the bundle holds its bytes, and reads back linked.
func TestLinkedPictureStaysLinked(t *testing.T) {
	b, err := bundle.Parse("A star: ![star](pics/star.png){linked=true}\n")
	if err != nil {
		t.Fatal(err)
	}
	b.Files["pics/star.png"] = officetest.PNG(4, 4)
	var buf bytes.Buffer
	if err := Export(b, &buf); err != nil {
		t.Fatal(err)
	}
	pkg, err := office.OpenPackage(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	c, _ := pkg.Read("content.xml")
	if !strings.Contains(string(c), `xlink:href="../pics/star.png"`) {
		t.Errorf("not linked:\n%s", c)
	}
	back, err := Read(buf.Bytes(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(back.Content, "](pics/star.png){linked=true") {
		t.Errorf("read back:\n%s", back.Content)
	}
}
