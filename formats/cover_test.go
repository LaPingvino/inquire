package formats

import (
	"archive/zip"
	"bytes"
	"io"
	"regexp"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// A cover of page-anchored frames before text that starts with a page
// break gets an empty paragraph before the text in ODT and DOCX: office
// suites drop a break before a document's first paragraph.
func TestCoverKeptInOffice(t *testing.T) {
	src := `+++
[styles.paragraph.Break]
page-break-before = true
[[layout.frames]]
name = "Cover"
anchor = "page"
page = 1
x = "24pt"
y = "24pt"
w = "200pt"
h = "80pt"
+++
::: {#Cover frame=Cover}
COVER
:::

{.Break}
Flow text.
`
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	if i := heldBreak(b); i != 1 {
		t.Fatalf("heldBreak = %d, want 1", i)
	}
	plain, _ := bundle.Parse(strings.Replace(src, "{.Break}\n", "", 1))
	if i := heldBreak(plain); i != -1 {
		t.Errorf("no break: heldBreak = %d", i)
	}
	footer, _ := bundle.Parse(strings.Replace(src, "page = 1\n", "page = 1\nregion = \"footer\"\n", 1))
	if i := heldBreak(footer); i != -1 {
		t.Errorf("a first page's footer taken for a cover: heldBreak = %d", i)
	}
	for name, part := range map[string]string{"docx": "word/document.xml", "odt": "content.xml"} {
		f, _ := Lookup(name)
		var buf bytes.Buffer
		if err := f.Write(b, &buf, Options{}); err != nil {
			t.Fatal(err)
		}
		zr, _ := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		var xml string
		for _, zf := range zr.File {
			if zf.Name == part {
				rc, _ := zf.Open()
				d, _ := io.ReadAll(rc)
				xml = string(d)
			}
		}
		cover, flow := strings.Index(xml, "COVER"), strings.Index(xml, "Flow text")
		if cover < 0 || flow < 0 {
			t.Fatalf("%s: texts not found", name)
		}
		// a paragraph with no text between the cover's and the text's (in
		// DOCX the one the cover's frame is anchored in, not the text's)
		between := xml[cover:flow]
		empty := map[string]*regexp.Regexp{"docx": regexp.MustCompile(`</w:drawing>.*</w:p><w:p><w:pPr><w:pStyle w:val="Break"/>`),
			"odt": regexp.MustCompile(`<text:p[^>]*>\s*</text:p>|<text:p[^>/]*/>`)}
		ok := empty[name].MatchString(between)
		if !ok {
			t.Errorf("%s: no empty paragraph before the text:\n%s", name, between)
		}
	}
}
