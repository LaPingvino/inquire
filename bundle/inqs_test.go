package bundle

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/sexpr"
)

const layered = `+++
[meta]
title = "Pilot"
lang = "nl"

[data]
client = "Acme"
when = 2024-05-01
rows = [{ name = "a", n = 1 }, { name = "b", n = 2.5 }]

[styles.paragraph.Lead]
based-on = "Body"
size = 13

[[layout.frames]]
name = "logo"
x = "1cm"
y = "1cm"
w = "3cm"
h = "2cm"
+++
# Pilot {#top}

1. one

   a. sub

2. two
`

func layeredBundle(t *testing.T) *Bundle {
	t.Helper()
	b, err := Parse(layered)
	if err != nil {
		t.Fatal(err)
	}
	b.Files["assets/x.png"] = []byte("\x89PNG not really")
	b.Files["passthrough/source.docx"] = bytes.Repeat([]byte{0, 1, 2, 250}, 100)
	return b
}

// sameBundle fails with the first structural difference of two bundles.
func sameBundle(t *testing.T, what string, a, b *Bundle) {
	t.Helper()
	if d := sexpr.Diff(a.Node(Hashed), b.Node(Hashed)); d != "" {
		t.Errorf("%s: %s", what, d)
	}
}

// The three forms hold the same bundle: .inqs (one text, files
// embedded), .inq (content.inqs and the files), a folder (Djot, TOML).
func TestInqsForms(t *testing.T) {
	b := layeredBundle(t)
	dir := t.TempDir()
	one := filepath.Join(dir, "a.inqs")
	if err := b.SaveAs(one, Inqs); err != nil {
		t.Fatal(err)
	}
	text, _ := os.ReadFile(one)
	if i, j := strings.Index(string(text), "(doc"), strings.Index(string(text), "(assets"); i < 0 || j < i {
		t.Error("the document should come before the assets")
	}
	fromOne, err := Load(one)
	if err != nil {
		t.Fatal(err)
	}
	sameBundle(t, ".inqs", b, fromOne)

	zipped := filepath.Join(dir, "a.inq")
	if err := fromOne.SaveAs(zipped, Zip); err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(zipped)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range z.File {
		names = append(names, f.Name)
	}
	z.Close()
	if got := strings.Join(names, " "); got != "content.inqs assets/x.png passthrough/source.docx" {
		t.Errorf("zip holds %s", got)
	}
	fromZip, err := Load(zipped)
	if err != nil {
		t.Fatal(err)
	}
	sameBundle(t, ".inq", b, fromZip)

	folder := filepath.Join(dir, "a")
	if err := fromZip.SaveAs(folder, Folder); err != nil {
		t.Fatal(err)
	}
	fromFolder, err := Load(folder)
	if err != nil {
		t.Fatal(err)
	}
	sameBundle(t, "folder", b, fromFolder)

	// unedited, a .inqs is written back byte for byte
	again := filepath.Join(dir, "again.inqs")
	if err := fromOne.SaveAs(again, Inqs); err != nil {
		t.Fatal(err)
	}
	if text2, _ := os.ReadFile(again); !bytes.Equal(text, text2) {
		t.Error(".inqs not written back as it was read")
	}
}

// An .inq written before content.inqs (content.dj and TOML layers)
// still reads, and is written in the new layout.
func TestOldZipReads(t *testing.T) {
	b := layeredBundle(t)
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, data := range b.files() {
		w, _ := z.Create(name)
		_, _ = w.Write(data)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	old, err := ReadZip(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	sameBundle(t, "old .inq", b, old)
	buf.Reset()
	if err := old.WriteZip(&buf); err != nil {
		t.Fatal(err)
	}
	now, err := ReadZip(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := now.Files[ContentFile]; ok {
		t.Error("the new zip still holds content.dj")
	}
	sameBundle(t, "upgraded .inq", b, now)
}

// An edit to a bundle read from .inqs is saved; the tree it was read
// from is no longer what it holds.
func TestInqsEdited(t *testing.T) {
	b, err := ParseInqs(layeredBundle(t).Inqs(Embedded))
	if err != nil {
		t.Fatal(err)
	}
	b.Content = strings.Replace(b.Content, "two", "three", 1)
	b.Reparse()
	if !strings.Contains(b.Inqs(Embedded), `"three"`) {
		t.Error("the edit is not in the .inqs")
	}
}

func TestInqsMarkdownDialect(t *testing.T) {
	b, err := ParseAs("# T\n\n- a\n", Markdown)
	if err != nil {
		t.Fatal(err)
	}
	back, err := ParseInqs(b.Inqs(Embedded))
	if err != nil {
		t.Fatal(err)
	}
	if back.Dialect != Markdown {
		t.Error("dialect lost")
	}
	sameBundle(t, "markdown", b, back)
}
