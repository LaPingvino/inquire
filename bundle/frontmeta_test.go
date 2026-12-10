package bundle

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A changed title and lang are written into the front matter where they
// stand; everything else in it stays as written.
func TestFrontMetaWrittenAgain(t *testing.T) {
	const in = `+++
# the book
[meta]
title = "A Walk by the River"  # working title
weird = 1
lang = "en"

[data]
place = "Garden"

[styles.paragraph.Lead]
size = 13
+++
# A Walk by the River
`
	b, err := Parse(in)
	if err != nil {
		t.Fatal(err)
	}
	if b.Text() != in {
		t.Fatalf("unedited, not the same bytes:\n%s", b.Text())
	}
	b.Meta.Title, b.Meta.Lang, b.Meta.Author = "Um passeio junto ao rio", "pt", "Ana"
	want := strings.NewReplacer(
		`title = "A Walk by the River"  # working title`, `title = "Um passeio junto ao rio"  # working title`,
		`lang = "en"`, "lang = \"pt\"\nauthor = \"Ana\"").Replace(in)
	if got := b.Text(); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	back, err := Parse(b.Text())
	if err != nil || back.Meta != b.Meta || back.Data["place"] != "Garden" || !back.Styles.Has("paragraph", "Lead") {
		t.Errorf("read back: %+v %v", back.Meta, err)
	}
	b.Meta.Author = ""
	if strings.Contains(b.Text(), "author") {
		t.Errorf("an unset key stays:\n%s", b.Text())
	}
}

// No [meta] (or no front matter at all): one is made for what changed.
func TestFrontMetaMade(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"# Hi\n", "+++\n[meta]\nlang = \"pt\"\n+++\n# Hi\n"},
		{"+++\n[data]\nx = 1\n+++\n# Hi\n", "+++\n[meta]\nlang = \"pt\"\n\n[data]\nx = 1\n+++\n# Hi\n"},
	} {
		b, err := Parse(c.in)
		if err != nil {
			t.Fatal(err)
		}
		b.Meta.Lang = "pt"
		if got := b.Text(); got != c.want {
			t.Errorf("%q: got\n%s", c.in, got)
		}
	}
}

// A multi-line value can't be swapped line by line: the values are
// encoded again, none lost.
func TestFrontMetaReencoded(t *testing.T) {
	b, err := Parse("+++\n[meta]\ntitle = \"\"\"\nA\nB\"\"\"\n[data]\nx = 1\n+++\nHi\n")
	if err != nil {
		t.Fatal(err)
	}
	b.Meta.Title = "C"
	back, err := Parse(b.Text())
	if err != nil || back.Meta.Title != "C" || back.Data["x"] != int64(1) {
		t.Errorf("got %v\n%s", err, b.Text())
	}
}

// Markdown's YAML front matter: the key's line (and its continuation)
// written again.
func TestFrontMetaYAML(t *testing.T) {
	const in = "---\ntitle: A Walk\nauthor:\n  - Ana\n  - Ben\nfoo: bar # kept\n---\n# A Walk\n"
	b, err := ParseAs(in, Markdown)
	if err != nil {
		t.Fatal(err)
	}
	if b.Text() != in {
		t.Fatalf("unedited:\n%s", b.Text())
	}
	b.Meta.Title, b.Meta.Author, b.Meta.Lang = "Um passeio", "Ana", "pt"
	want := "---\ntitle: Um passeio\nauthor: Ana\nfoo: bar # kept\nlang: pt\n---\n# A Walk\n"
	if got := b.Text(); got != want {
		t.Errorf("got\n%s", got)
	}
}

// A folder whose content.dj carries the front matter writes the change
// there; the other files are not touched.
func TestFrontMetaInFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "fb")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ContentFile), []byte("+++\n[meta]\ntitle = \"A\" # t\n+++\n# A\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	b.Meta.Title = "B"
	out := filepath.Join(t.TempDir(), "out")
	if err := b.SaveAs(out, Folder); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(out, ContentFile))
	if string(got) != "+++\n[meta]\ntitle = \"B\" # t\n+++\n# A\n" {
		t.Errorf("got\n%s", got)
	}
}

// Keys outside any table in +++ front matter are read as its YAML twin's
// are: a meta key is metadata ([meta] first), any other a field; a
// change is written where the key stands.
func TestFrontTopLevelKeys(t *testing.T) {
	const in = "+++\ntitle = \"A Walk\"\nauthor = \"Ana\"\nlang = \"en\"\nplace = \"Garden\"\n\n[meta]\nauthor = \"Ben\"\n+++\n# A Walk\n"
	b, err := Parse(in)
	if err != nil {
		t.Fatal(err)
	}
	if b.Meta.Title != "A Walk" || b.Meta.Lang != "en" || b.Meta.Author != "Ben" || b.Data["place"] != "Garden" {
		t.Errorf("meta %+v data %v", b.Meta, b.Data)
	}
	if b.Text() != in {
		t.Errorf("unedited:\n%s", b.Text())
	}
	b.Meta.Title, b.Meta.Lang, b.Meta.Date = "Um passeio", "pt", "2026-12-10"
	want := "+++\ntitle = \"Um passeio\"\nauthor = \"Ana\"\nlang = \"pt\"\nplace = \"Garden\"\n\n[meta]\nauthor = \"Ben\"\ndate = \"2026-12-10\"\n+++\n# A Walk\n"
	if got := b.Text(); got != want {
		t.Errorf("got\n%s", got)
	}
	// with no [meta], a new key goes with the others outside any table
	b, _ = Parse("+++\ntitle = \"A\"\n+++\nx\n")
	b.Meta.Lang = "pt"
	if got := b.Text(); got != "+++\ntitle = \"A\"\nlang = \"pt\"\n+++\nx\n" {
		t.Errorf("got\n%s", got)
	}
}

// Top-level values TOML types (a date unquoted, a list of authors) are
// read as text, as their YAML twin's.
func TestFrontTopLevelTyped(t *testing.T) {
	b, err := Parse("+++\ndate = 2026-12-10\nauthor = [\"Ana\", \"Ben\"]\nslide-level = 2\n+++\nx\n")
	if err != nil {
		t.Fatal(err)
	}
	if b.Meta.Date != "2026-12-10" || b.Meta.Author != "Ana, Ben" || b.Meta.SlideLevel != 2 {
		t.Errorf("meta %+v", b.Meta)
	}
}

// YAML with a meta: table as well as top-level keys: which counts is
// not sure line by line, so the values are encoded again.
func TestFrontMetaYAMLWithMetaTable(t *testing.T) {
	b, err := ParseAs("---\ntitle: A\nmeta:\n  title: A\n  lang: en\n---\nx\n", Markdown)
	if err != nil {
		t.Fatal(err)
	}
	b.Meta.Title = "B"
	for range 20 {
		back, err := ParseAs(b.Text(), Markdown)
		if err != nil || back.Meta.Title != "B" || back.Meta.Lang != "en" {
			t.Fatalf("got %v\n%s", err, b.Text())
		}
	}
}
