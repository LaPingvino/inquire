// Package officetest holds what the DOCX and ODT tests share: the rich
// sample bundle and structural checks of a package.
package officetest

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office"
)

// Rich is the rich sample (testdata/rich.dj) as a bundle with its
// picture, data and a style of its own.
func Rich(t testing.TB) *bundle.Bundle {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	src, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "testdata", "rich.dj"))
	if err != nil {
		t.Fatal(err)
	}
	text := "+++\n[meta]\ntitle = \"Proposal\"\nauthor = \"Muse\"\n\n[data]\nclient = \"Ana Souza\"\n\n" +
		"[styles.paragraph.Lead]\nbased-on = \"Normal\"\nsize = 13.0\nitalic = true\ncolor = \"#334455\"\n\n" +
		"[styles.character.Term]\nitalic = true\ncolor = \"#225588\"\n+++\n" + string(src)
	b, err := bundle.Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	b.Files["assets/cost.png"] = PNG(40, 20)
	return b
}

// PNG is a small picture.
func PNG(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := range w {
		img.Set(x, h/2, color.RGBA{200, 30, 30, 255})
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// Parts are a package's entries by name, in order.
func Parts(t testing.TB, data []byte) ([]string, map[string][]byte) {
	t.Helper()
	p, err := office.OpenPackage(data)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string][]byte{}
	for _, n := range p.Names() {
		d, err := p.Read(n)
		if err != nil {
			t.Fatal(err)
		}
		m[n] = d
	}
	return p.Names(), m
}

// WellFormed fails for every XML part that does not parse.
func WellFormed(t testing.TB, parts map[string][]byte) {
	t.Helper()
	for n, d := range parts {
		if filepath.Ext(n) == ".xml" || filepath.Ext(n) == ".rels" {
			if err := office.WellFormed(d); err != nil {
				t.Errorf("%s: not well-formed: %v", n, err)
			}
		}
	}
}

// Pandoc converts a file with pandoc (the test is skipped without it).
func Pandoc(t testing.TB, data []byte, from, to string, args ...string) string {
	t.Helper()
	bin, err := exec.LookPath("pandoc")
	if err != nil {
		t.Skip("pandoc not on PATH")
	}
	in := filepath.Join(t.TempDir(), "in."+from)
	if err = os.WriteFile(in, data, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, append([]string{"-f", from, "-t", to, in}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("pandoc: %v\n%s", err, out)
	}
	return string(out)
}

// Zip builds a package from parts in order (the first stored when
// stored is set, as ODF's mimetype).
func Zip(t testing.TB, stored bool, parts ...office.Part) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for i, p := range parts {
		if err := office.AddPart(z, p.Name, p.Data, stored && i == 0); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// SameParts fails for every entry that differs between two packages
// (names, order and bytes).
func SameParts(t testing.TB, a, b []byte) {
	t.Helper()
	na, pa := Parts(t, a)
	nb, pb := Parts(t, b)
	if strings.Join(na, " ") != strings.Join(nb, " ") {
		t.Errorf("parts differ:\n%v\n%v", na, nb)
	}
	for n, d := range pa {
		if !bytes.Equal(d, pb[n]) {
			t.Errorf("%s differs", n)
		}
	}
}

// Children are the raw bytes of the child elements of the first element
// space:local in an XML part.
func Children(t testing.TB, data []byte, space, local string) []string {
	t.Helper()
	tree, err := office.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	n := tree.Find(space, local)
	if n == nil {
		t.Fatalf("no %s", local)
	}
	var out []string
	for _, e := range n.Elements() {
		out = append(out, string(data[e.Start:e.End]))
	}
	return out
}

// Diff counts the elements of b not in a and of a not in b, by position
// after the longest common subsequence.
func Diff(a, b []string) (removed, added []string) {
	m := office.Match(a, b)
	matched := map[int]bool{}
	for j, i := range m {
		if i >= 0 {
			matched[i] = true
		} else {
			added = append(added, b[j])
		}
	}
	for i := range a {
		if !matched[i] {
			removed = append(removed, a[i])
		}
	}
	return removed, added
}

// Unique fails when a value pattern's first group captures the same
// value twice in data (names and ids that must not repeat).
func Unique(t testing.TB, what string, data []byte, pattern string) {
	t.Helper()
	seen := map[string]bool{}
	for _, m := range regexp.MustCompile(pattern).FindAllSubmatch(data, -1) {
		v := string(m[1])
		if seen[v] {
			t.Errorf("%s: %q twice", what, v)
		}
		seen[v] = true
	}
}

// PictureDeck is a deck whose pictures a slide writer must place: one in
// a paragraph's text, one in a link (a badge), one named by URL, one by
// a path the bundle lacks, metafiles (EMF, WMF, SVM), an SVG, one in a
// table cell, one in the title and one in the notes. Alts lists their
// descriptions, none of which may show as text.
func PictureDeck(t testing.TB) (b *bundle.Bundle, alts []string) {
	t.Helper()
	b, err := bundle.Parse("+++\n[meta]\nkind = \"slides\"\n+++\n" +
		"## Opening\n\nWords before ![inline alt](assets/p.png) words after.\n\n" +
		"[![badge alt](https://img.example.org/badge.svg)](https://ci.example.org/run)\n\n" +
		"## Remote ![title alt](assets/p.png)\n\n![remote alt](https://example.org/r.png)\n\n![missing alt](images/gone.png)\n\n" +
		"## Metafiles\n\n![emf alt](assets/m.emf)\n\n![wmf alt](assets/m.wmf)\n\n![svm alt](assets/o.svm)\n\n![svg alt](assets/d.svg)\n\n" +
		"## Table\n\n| Name | Logo |\n|---|---|\n| Cell | ![cell alt](assets/p.png) |\n\n::: notes\nSay this ![notes alt](assets/p.png).\n:::\n")
	if err != nil {
		t.Fatal(err)
	}
	emf := make([]byte, 88) // EMR_HEADER: bounds 0,0–200,100
	emf[0] = 1
	emf[16], emf[20] = 200, 100
	wmf := []byte{0xD7, 0xCD, 0xC6, 0x9A, 0, 0, 0, 0, 0, 0, 200, 0, 100, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	b.Files["assets/p.png"] = PNG(40, 20)
	b.Files["assets/m.emf"] = emf
	b.Files["assets/m.wmf"] = wmf
	b.Files["assets/o.svm"] = []byte("VCLMTF\x01\x00")
	b.Files["assets/d.svg"] = []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 20" width="40" height="20">` +
		`<rect width="40" height="20" fill="red"/></svg>`)
	return b, []string{"inline alt", "badge alt", "title alt", "remote alt", "missing alt", "emf alt", "wmf alt", "svm alt", "svg alt",
		"cell alt", "notes alt"}
}
