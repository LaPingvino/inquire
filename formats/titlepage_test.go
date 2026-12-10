package formats

import (
	"archive/zip"
	"bytes"
	"io"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

// A title page (layout.toml's title-page) in the paged formats: the
// title and the author first, centred, the text on the next page. The
// program that wrote the file is named as SetGenerator says.
func TestTitlePageAndGenerator(t *testing.T) {
	src := "+++\n[meta]\ntitle = \"The Lighthouse\"\nauthor = \"A. Keeper\"\n[layout.page]\ntitle-page = true\n+++\n# One\n\nText.\n"
	SetGenerator("Lexington")
	defer SetGenerator("InQuire")
	for _, name := range []string{"docx", "odt", "rtf", "html"} {
		b, err := bundle.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		f, _ := Lookup(name)
		var out bytes.Buffer
		if err := f.Write(b, &out, Options{}); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		back, err := f.Read(bytes.NewReader(out.Bytes()), int64(out.Len()), Options{})
		if err != nil {
			t.Fatalf("%s: read back: %v", name, err)
		}
		bs := back.Doc.Blocks
		if len(bs) < 3 {
			t.Fatalf("%s: %d blocks", name, len(bs))
		}
		got := []string{model.PlainText(bs[0].Inlines), model.PlainText(bs[1].Inlines), model.PlainText(bs[2].Inlines)}
		if got[0] != "The Lighthouse" || got[1] != "A. Keeper" || got[2] != "One" {
			t.Errorf("%s: the title page's lines not first: %q", name, got)
		}
		if (name == "docx" || name == "odt") && bs[2].Attr.Get("page-break-before") != "true" {
			t.Errorf("%s: the text does not start on a page of its own: %v", name, bs[2].Attr)
		}
		if name == "rtf" && !bytes.Contains(out.Bytes(), []byte(`\pagebb`)) {
			t.Errorf("rtf: no page break before the text")
		}
		if name == "docx" || name == "odt" {
			if !bytes.Contains(unzipAll(t, out.Bytes()), []byte("Lexington")) {
				t.Errorf("%s: the generator not named", name)
			}
		}
	}
}

// unzipAll is a zip's files' bytes, one after another.
func unzipAll(t *testing.T, data []byte) []byte {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var all []byte
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r)
		r.Close()
		all = append(all, b...)
	}
	return all
}
