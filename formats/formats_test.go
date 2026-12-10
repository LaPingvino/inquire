package formats

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

func TestLookup(t *testing.T) {
	for _, q := range []string{"docx", ".docx", "DOCX", "application/vnd.openxmlformats-officedocument.wordprocessingml.document"} {
		if f, ok := Lookup(q); !ok || f.Name != "docx" {
			t.Errorf("Lookup(%q) = %q, %v", q, f.Name, ok)
		}
	}
	if f, ok := ForPath("/x/Book.EPUB"); !ok || f.Name != "epub" {
		t.Errorf("ForPath: %q %v", f.Name, ok)
	}
	if f, ok := ByMIME("text/html; charset=utf-8"); !ok || f.Name != "html" {
		t.Errorf("ByMIME: %q %v", f.Name, ok)
	}
	if _, ok := Lookup("nonsense"); ok {
		t.Error("found nonsense")
	}
	if f, _ := Lookup("pdf"); !f.CanRead() || !f.CanWrite() {
		t.Error("pdf reads and writes")
	}
	names := map[string]bool{}
	exts := map[string]string{}
	for _, f := range All() {
		if names[f.Name] {
			t.Errorf("%s twice", f.Name)
		}
		names[f.Name] = true
		if !f.CanRead() && !f.CanWrite() {
			t.Errorf("%s does nothing", f.Name)
		}
		for _, e := range f.Extensions {
			if other, ok := exts[e]; ok {
				t.Errorf("%s: %s and %s", e, other, f.Name)
			}
			exts[e] = f.Name
		}
	}
}

const sample = "# Title\n\nSome *strong* and _emph_ text.[^n]\n\n- one\n- two\n\n[^n]: A note.\n"

// Every writer takes the same document, and every format that reads
// what it writes gets the text back.
func TestEveryFormat(t *testing.T) {
	b, err := bundle.Parse(sample)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range All() {
		if !f.CanWrite() {
			continue
		}
		var buf bytes.Buffer
		if err := f.Write(b, &buf, Options{}); err != nil {
			t.Errorf("%s: %v", f.Name, err)
			continue
		}
		if buf.Len() == 0 {
			t.Errorf("%s wrote nothing", f.Name)
		}
		if !f.CanRead() || f.Name == "beamer" || f.Name == "latex" {
			continue
		}
		back, err := f.Read(bytes.NewReader(buf.Bytes()), int64(buf.Len()), Options{})
		if err != nil {
			t.Errorf("%s back: %v", f.Name, err)
			continue
		}
		if !strings.Contains(back.Content, "strong") || !strings.Contains(back.Content, "two") {
			t.Errorf("%s back:\n%s", f.Name, back.Content)
		}
	}
}

func TestConvertFiles(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "a.dj")
	if err := os.WriteFile(in, []byte(sample), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{"a.docx", "a.html", "a.inq", "folder"} {
		if err := Convert(in, filepath.Join(dir, out), Options{}); err != nil {
			t.Fatalf("%s: %v", out, err)
		}
		b, err := ReadFile(filepath.Join(dir, out), Options{Passthrough: true})
		if err != nil {
			t.Fatalf("%s back: %v", out, err)
		}
		if !strings.Contains(b.Content, "two") {
			t.Errorf("%s back: %s", out, b.Content)
		}
	}
	if err := Convert(in, filepath.Join(dir, "a.xyz"), Options{}); err == nil || !strings.Contains(err.Error(), "cannot write .xyz") {
		t.Errorf("xyz: %v", err)
	}
}

// Pictures come in from beside the input, never from outside its
// folder, and go out beside the output.
func TestAssets(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "in")
	if err := os.MkdirAll(filepath.Join(sub, "img"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "img", "a.png"), []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "secret.png"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(sub, "d.md")
	if err := os.WriteFile(in, []byte("![A](img/a.png) ![B](../secret.png)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := ReadFile(in, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if string(b.Files["img/a.png"]) != "png" {
		t.Errorf("not gathered: %v", b.Files)
	}
	for name, data := range b.Files {
		if string(data) == "secret" {
			t.Errorf("read from outside the folder: %s", name)
		}
	}
	got := map[string]string{}
	opt := Options{WriteAsset: func(name string, data []byte) (string, error) { got[name] = string(data); return "", nil }}
	var buf bytes.Buffer
	f, _ := Lookup("beamer")
	if err := f.Write(b, &buf, opt); err != nil {
		t.Fatal(err)
	}
	if got["img/a.png"] != "png" {
		t.Errorf("asset not handed out: %v", got)
	}
}

// An office file's passthrough blocks and parts stay out of a text
// format.
func TestOfficeToMarkdown(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "a.dj")
	if err := os.WriteFile(in, []byte(sample+"\n| a | b |\n|---|---|\n| 1 | 2 |\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Convert(in, filepath.Join(dir, "a.docx"), Options{}); err != nil {
		t.Fatal(err)
	}
	b, err := ReadFile(filepath.Join(dir, "a.docx"), Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	f, _ := Lookup("markdown")
	files := map[string]bool{}
	if err := f.Write(b, &buf, Options{Portable: true, WriteAsset: func(name string, _ []byte) (string, error) { files[name] = true; return "", nil }}); err != nil {
		t.Fatal(err)
	}
	md := buf.String()
	for _, bad := range []string{"{=", "passthrough", "{#p"} {
		if strings.Contains(md, bad) {
			t.Errorf("markdown has %q:\n%s", bad, md)
		}
	}
	for _, good := range []string{"# Title", "**strong**", "[^", "| 1 | 2 |"} {
		if !strings.Contains(md, good) {
			t.Errorf("markdown lacks %q:\n%s", good, md)
		}
	}
	for name := range files {
		if !strings.HasPrefix(name, "assets/") {
			t.Errorf("handed out %s", name)
		}
	}
}

// .tex is Beamer for slides and an article for documents; an article
// is not read as slides.
func TestTeX(t *testing.T) {
	f, _ := Lookup(".tex")
	write := func(src string) string {
		b, err := bundle.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := f.Write(b, &buf, Options{}); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}
	doc := write(sample)
	if !strings.Contains(doc, `\documentclass{article}`) || !strings.Contains(doc, `\section{Title}`) {
		t.Errorf("document:\n%s", doc)
	}
	deck := write("+++\n[meta]\nkind = \"slides\"\n+++\n# A\n\n## B\n\n- x\n")
	if !strings.Contains(deck, `\documentclass{beamer}`) {
		t.Errorf("slides:\n%s", deck)
	}
	if _, err := f.Read(strings.NewReader(doc), int64(len(doc)), Options{}); err == nil || !strings.Contains(err.Error(), "not built") {
		t.Errorf("article read: %v", err)
	}
	if b, err := f.Read(strings.NewReader(deck), int64(len(deck)), Options{}); err != nil || !b.Meta.Slides() {
		t.Errorf("beamer read: %v", err)
	}
}

// WriteAsset may give a picture another address (a data: URI, another
// folder): the output names it so, and the document is left as it was.
func TestAssetRenamed(t *testing.T) {
	b, err := bundle.Parse("![A](assets/a.png)\n")
	if err != nil {
		t.Fatal(err)
	}
	b.Files["assets/a.png"] = []byte("png")
	f, _ := Lookup("markdown")
	var buf bytes.Buffer
	opt := Options{WriteAsset: func(name string, data []byte) (string, error) { return "data:image/png;base64,cG5n", nil }}
	if err := f.Write(b, &buf, opt); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "(data:image/png;base64,cG5n)") {
		t.Errorf("not renamed: %s", buf.String())
	}
	if !strings.Contains(djotOf(b), "(assets/a.png)") {
		t.Error("the document changed")
	}
}

func djotOf(b *bundle.Bundle) string {
	var sb strings.Builder
	model.WalkInlines(b.Doc.Blocks, func(in *model.Inline) { sb.WriteString("(" + in.URL + ")") })
	return sb.String()
}

// Word saves RTF and DOCX under .doc too: they are read as what they
// are.
func TestDocHandOff(t *testing.T) {
	f, _ := Lookup("doc")
	rtfText := `{\rtf1\ansi Hello {\b bold}.\par}`
	b, err := f.Read(strings.NewReader(rtfText), int64(len(rtfText)), Options{})
	if err != nil || !strings.Contains(b.Content, "Hello *bold*.") {
		t.Errorf("rtf as .doc: %v %v", err, b)
	}
	src, _ := bundle.Parse(sample)
	var buf bytes.Buffer
	dx, _ := Lookup("docx")
	if err := dx.Write(src, &buf, Options{}); err != nil {
		t.Fatal(err)
	}
	b, err = f.Read(bytes.NewReader(buf.Bytes()), int64(buf.Len()), Options{})
	if err != nil || !strings.Contains(b.Content, "two") {
		t.Errorf("docx as .doc: %v", err)
	}
}

// A picture an office file links (not embeds) stays a link, and is read
// from beside the file when it is there and is a picture: a file that is
// no picture, or one outside the folder, is not taken in.
func TestLinkedPicturesBeside(t *testing.T) {
	src, dir := t.TempDir(), t.TempDir()
	in := filepath.Join(src, "a.dj")
	if err := os.WriteFile(in, []byte("![star](star.png) ![notes](notes.png)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var png bytes.Buffer
	if err := pngEncode(&png); err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{".docx", ".odt"} {
		out := filepath.Join(dir, "a"+ext)
		if err := Convert(in, out, Options{}); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "star.png"), png.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "notes.png"), []byte("not a picture"), 0o644); err != nil {
			t.Fatal(err)
		}
		b, err := ReadFile(out, Options{})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(b.Content, "![star](star.png)") || !strings.Contains(b.Content, "![notes](notes.png)") {
			t.Errorf("%s: the links are not kept:\n%s", ext, b.Content)
		}
		if !bytes.Equal(b.Files["star.png"], png.Bytes()) {
			t.Errorf("%s: the picture beside is not read", ext)
		}
		if _, ok := b.Files["notes.png"]; ok {
			t.Errorf("%s: a file that is no picture was taken in", ext)
		}
		for _, f := range []string{"star.png", "notes.png", "a" + ext} {
			_ = os.Remove(filepath.Join(dir, f))
		}
	}
}

func pngEncode(w *bytes.Buffer) error {
	return png.Encode(w, image.NewGray(image.Rect(0, 0, 2, 2)))
}
