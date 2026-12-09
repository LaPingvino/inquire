package bundle

import (
	"os"
	"path/filepath"
	"testing"
)

const single = `+++
[meta]
title = "Pilot"
kind = "slides"

[data]
client = "Acme"
team = { lead = "Ana" }

[styles.paragraph.Lead]
based-on = "Body"
size = 13
+++
# Pilot

For {{data.client}}, led by {{data.team.lead}}.
`

func TestSingleFileFrontMatter(t *testing.T) {
	b, err := Parse(single)
	if err != nil {
		t.Fatal(err)
	}
	if b.Meta.Title != "Pilot" || !b.Meta.Slides() {
		t.Errorf("meta %+v", b.Meta)
	}
	if v, ok := b.Field("data.team.lead"); !ok || v != "Ana" {
		t.Errorf("field: %q %v", v, ok)
	}
	if !b.Styles.Has("paragraph", "Lead") || b.Styles.Resolve("paragraph", "Lead").Size.Pt() != 13 {
		t.Error("front-matter style not read")
	}
	if b.Text() != single {
		t.Errorf("single file not kept byte for byte:\n%s", b.Text())
	}
	if len(b.Doc.Blocks) != 2 {
		t.Errorf("blocks: %d", len(b.Doc.Blocks))
	}
}

// A single file split into a folder and a zip, and joined again, keeps
// its content, meta, data and styles.
func TestShapesRoundTrip(t *testing.T) {
	dir := t.TempDir()
	b, err := Parse(single)
	if err != nil {
		t.Fatal(err)
	}
	b.Files["assets/x.txt"] = []byte("asset")
	folder := filepath.Join(dir, "deck")
	if err := b.SaveAs(folder, Folder); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{ContentFile, StylesFile, DataFile, "assets/x.txt"} {
		if _, err := os.Stat(filepath.Join(folder, f)); err != nil {
			t.Errorf("folder lacks %s", f)
		}
	}
	zipped := filepath.Join(dir, "deck.inq")
	f, err := Load(folder)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.SaveAs(zipped, Zip); err != nil {
		t.Fatal(err)
	}
	z, err := Load(zipped)
	if err != nil {
		t.Fatal(err)
	}
	joined := filepath.Join(dir, "again.dj")
	if err := z.SaveAs(joined, Single); err != nil {
		t.Fatal(err)
	}
	s, err := Load(joined)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []*Bundle{f, z, s} {
		if x.Content != b.Content || x.Meta != b.Meta || !x.Styles.Has("paragraph", "Lead") {
			t.Errorf("%v lost something: meta %+v", x.Path, x.Meta)
		}
		if v, _ := x.Field("data.client"); v != "Acme" {
			t.Errorf("%v lost data", x.Path)
		}
	}
	if string(z.Files["assets/x.txt"]) != "asset" {
		t.Error("zip lost the asset")
	}
}
