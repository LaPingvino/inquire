package formats

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/biblio"
	"github.com/LaPingvino/inquire/bundle"
)

// citedDoc cites a work in a file beside it and one written in data, has
// a quote with its source and a quote in another language.
const citedDoc = `+++
[meta]
title = "Cited"
lang = "pt-PT"
bibliography = "refs.bib"

[data.references.reis1950]
author = ["Reis, Tomas", "Lopes, Ana"]
title = "Sayings of the Harbour"
publisher = "Tide Books"
year = 1950
+++
# Citado

As lâmpadas importam [@varela1931, p. 12], e o pão também [see @reis1950].

{lang=en source="Ines Varela, The Lamp and the Road"}
> Let every house keep one lamp burning toward the road.
`

const refsBib = `@book{varela1931,
  author = {Varela, Ines},
  title = {The Lamp and the Road},
  publisher = {Harbour Press},
  year = {1931}
}
`

func citedBundle(t *testing.T) *bundle.Bundle {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "cited.dj")
	if err := os.WriteFile(p, []byte(citedDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "refs.bib"), []byte(refsBib), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := bundle.Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := b.Files["refs.bib"]; !ok {
		t.Fatal("the bibliography beside the file is not loaded")
	}
	return b
}

func written(t *testing.T, b *bundle.Bundle, name string) []byte {
	t.Helper()
	f, ok := Lookup(name)
	if !ok {
		t.Fatalf("no format %s", name)
	}
	var buf bytes.Buffer
	if err := f.Write(b, &buf, Options{}); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return buf.Bytes()
}

func part(t *testing.T, data []byte, name string) string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var all strings.Builder
	for _, f := range z.File {
		if f.Name == name || name == "*" && strings.HasSuffix(f.Name, "html") {
			r, _ := f.Open()
			d, _ := io.ReadAll(r)
			r.Close()
			all.Write(d)
		}
	}
	return all.String()
}

// Citations are set in the style, the bibliography follows the text,
// the quote's source stands under it and the English quote says it is
// English, in every format that sets them; Markdown and LaTeX keep the
// citations for pandoc and BibTeX's \cite and still list the works.
func TestCitationsSourcesLang(t *testing.T) {
	b := citedBundle(t)
	before := b.Content
	cited := []string{"(Varela 1931, 12)", "(see Reis and Lopes 1950)", "Referências", "Sayings of the Harbour", "— Ines Varela, The Lamp and the Road"}
	for _, c := range []struct {
		format, part string
		lang         []string
	}{
		{"html", "", []string{`<blockquote lang="en" xml:lang="en">`}},
		{"epub", "*", []string{`lang="en"`}},
		{"docx", "word/document.xml", []string{`<w:lang w:val="en"/>`}},
		{"odt", "content.xml", []string{`fo:language="en"`}},
		{"fb2", "", nil},
		{"rtf", "", nil},
	} {
		out := written(t, b, c.format)
		text := string(out)
		if c.part != "" {
			text = part(t, out, c.part)
		}
		if c.format == "rtf" {
			text = strings.ReplaceAll(text, `舒?`, "—")
		}
		for _, want := range append(cited, c.lang...) {
			if c.format == "rtf" && (strings.Contains(want, "ê") || strings.Contains(want, "—")) {
				continue
			}
			if !strings.Contains(text, want) {
				t.Errorf("%s: no %q", c.format, want)
			}
		}
		if strings.Contains(text, "[@varela1931") {
			t.Errorf("%s: a citation is left as written", c.format)
		}
	}
	md := string(written(t, b, "markdown"))
	for _, want := range []string{"bibliography: refs.bib", "[@varela1931, p. 12]", "## Referências", "*The Lamp and the Road*", "— Ines Varela"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown: no %q\n%s", want, md)
		}
	}
	tex := string(written(t, b, "latex"))
	for _, want := range []string{`\cite[p.~12]{varela1931}`, `\begin{thebibliography}{2}`, `\bibitem{varela1931} Varela, Ines. 1931.`} {
		if !strings.Contains(tex, want) {
			t.Errorf("latex: no %q\n%s", want, tex)
		}
	}
	if q := b.Doc.Blocks[len(b.Doc.Blocks)-1]; b.Content != before || len(b.Doc.Blocks) != 3 || q.Attr.Get("source") == "" || len(q.Children) != 1 {
		t.Errorf("writing changed the document: %d blocks", len(b.Doc.Blocks))
	}
	// in a style by name: numbered
	b.Meta.CSL = "ieee"
	if html := string(written(t, b, "html")); !strings.Contains(html, "[1]") {
		t.Errorf("ieee: %s", html)
	}
}

// A document with nothing for biblio to do is the same document: an
// imported office file's blocks stay byte for byte.
func TestViewNoOp(t *testing.T) {
	b, err := ReadFile(filepath.Join("..", "internal", "office", "testdata", "client.docx"), Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, hd := range []bool{false, true} {
		for _, m := range []biblio.Mode{biblio.Resolve, biblio.Keep, biblio.KeepLaTeX} {
			if v := biblio.View(b, m, hd); v != b {
				t.Errorf("mode %d: a copy of a document with no citations, sources or lang", m)
			}
		}
	}
	src, _ := os.ReadFile(filepath.Join("..", "internal", "office", "testdata", "client.docx"))
	out := written(t, b, "docx")
	if part(t, out, "word/document.xml") != part(t, src, "word/document.xml") {
		t.Error("an unedited DOCX is no longer written back byte for byte")
	}
}
