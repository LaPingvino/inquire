package odf

import (
	"bytes"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/internal/office/officetest"
)

// A translation merged into an ODT changes its title and language: the
// package says so (meta.xml, the default paragraph style), so it reads
// back in the translation's language; an unchanged one keeps its parts.
func TestPassthroughWritesMeta(t *testing.T) {
	b0, err := bundle.Parse("+++\n[meta]\ntitle = \"The river\"\nlang = \"en\"\n+++\nThe river runs.\n")
	if err != nil {
		t.Fatal(err)
	}
	var src bytes.Buffer
	if err := Export(b0, &src); err != nil {
		t.Fatal(err)
	}
	b, err := Read(src.Bytes(), Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	var same bytes.Buffer
	if err := Export(b, &same); err != nil {
		t.Fatal(err)
	}
	officetest.SameParts(t, src.Bytes(), same.Bytes())

	b.Meta.Title, b.Meta.Lang = "O rio & a ponte", "pt-BR"
	var out bytes.Buffer
	if err := Export(b, &out); err != nil {
		t.Fatal(err)
	}
	back, err := Read(out.Bytes(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if back.Meta.Title != "O rio & a ponte" || back.Meta.Lang != "pt-BR" {
		t.Errorf("read back: title %q, lang %q", back.Meta.Title, back.Meta.Lang)
	}
	pkg, _ := office.OpenPackage(out.Bytes())
	st, _ := pkg.Read("styles.xml")
	if !bytes.Contains(st, []byte(`fo:language="pt"`)) || !bytes.Contains(st, []byte(`fo:country="BR"`)) || bytes.Contains(st, []byte(`fo:language="en"`)) {
		t.Errorf("the default paragraph style's language not set:\n%s", st)
	}
}
