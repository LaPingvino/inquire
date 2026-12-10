package cli

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Muĉjo's findings on 0.4.1: round trips through DOCX and ODT.

// officeTrip converts src (a .dj file or a bundle) to ext (".docx",
// ".odt") and that back to a .dj: the .dj's text and the office file.
func officeTrip(t *testing.T, src, ext string) (dj, office string) {
	t.Helper()
	dir := t.TempDir()
	office = filepath.Join(dir, "out"+ext)
	if _, e, code := run(t, "", "convert", src, office); code != 0 {
		t.Fatalf("convert %s → %s: %s", src, ext, e)
	}
	back := filepath.Join(dir, "back.dj")
	if _, e, code := run(t, "", "convert", office, back); code != 0 {
		t.Fatalf("convert %s → .dj: %s", ext, e)
	}
	data, err := os.ReadFile(back)
	if err != nil {
		t.Fatal(err)
	}
	return string(data), office
}

// part is one part of a zip package.
func part(t *testing.T, pkg, name string) string {
	t.Helper()
	z, err := zip.OpenReader(pkg)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	for _, f := range z.File {
		if f.Name == name {
			r, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			data, _ := io.ReadAll(r)
			return string(data)
		}
	}
	return ""
}

// The document's language goes into DOCX (core.xml's dc:language, the
// default runs' w:lang, the theme fonts' language) and ODT (meta.xml's
// dc:language, the default style's fo:language and fo:country), and
// comes back.
func TestMuseLangRoundTrip(t *testing.T) {
	src := writeDJ(t, "lang.dj", "+++\n[meta]\ntitle = \"Um teste\"\nlang = \"pt-BR\"\n+++\n\nOlá mundo.\n")
	for ext, want := range map[string][]string{
		".docx": {"docProps/core.xml", "<dc:language>pt-BR</dc:language>", "word/styles.xml", `<w:lang w:val="pt-BR"/>`,
			"word/settings.xml", `<w:themeFontLang w:val="pt-BR"/>`},
		".odt": {"meta.xml", "<dc:language>pt-BR</dc:language>", "styles.xml", `fo:language="pt" fo:country="BR"`},
	} {
		dj, pkg := officeTrip(t, src, ext)
		if !strings.Contains(dj, `lang = "pt-BR"`) {
			t.Errorf("%s: the language did not come back:\n%s", ext, dj)
		}
		for i := 0; i < len(want); i += 2 {
			if p := part(t, pkg, want[i]); !strings.Contains(p, want[i+1]) {
				t.Errorf("%s: %s has no %s:\n%s", ext, want[i], want[i+1], p)
			}
		}
	}
}
