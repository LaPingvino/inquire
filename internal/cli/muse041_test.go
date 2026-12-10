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

// A bundle's meta reaches DOCX's core.xml and ODT's meta.xml in every
// bundle form (a folder with data.toml, a folder whose content.dj has
// front matter, a .inq), and the meta a package has no element for comes
// back from custom properties.
func TestMuseBundleMeta(t *testing.T) {
	const meta = "title = \"Folder title\"\nauthor = \"Ana Autora\"\ndate = \"2026-11-30\"\nlang = \"nl\"\nkind = \"document\"\nslide-level = 2\n"
	dir := t.TempDir()
	folder := filepath.Join(dir, "folder")
	front := filepath.Join(dir, "front")
	for _, d := range []string{folder, front} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(p, s string) {
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(folder, "content.dj"), "# Report\n\nText.\n")
	write(filepath.Join(folder, "data.toml"), "[meta]\n"+meta)
	write(filepath.Join(front, "content.dj"), "+++\n[meta]\n"+meta+"+++\n# Report\n\nText.\n")
	inq := filepath.Join(dir, "zipped.inq")
	if _, e, code := run(t, "", "convert", folder, inq); code != 0 {
		t.Fatalf("convert to .inq: %s", e)
	}
	for _, src := range []string{folder, front, inq} {
		for ext, want := range map[string][]string{
			".docx": {"docProps/core.xml", "<dc:title>Folder title</dc:title>", "<dc:creator>Ana Autora</dc:creator>", "2026-11-30"},
			".odt":  {"meta.xml", "<dc:title>Folder title</dc:title>", "<meta:initial-creator>Ana Autora</meta:initial-creator>", "2026-11-30"},
		} {
			dj, pkg := officeTrip(t, src, ext)
			p := part(t, pkg, want[0])
			for _, w := range want[1:] {
				if !strings.Contains(p, w) {
					t.Errorf("%s %s: %s has no %s:\n%s", filepath.Base(src), ext, want[0], w, p)
				}
			}
			for _, line := range strings.Split(strings.TrimSpace(meta), "\n") {
				if !strings.Contains(dj, line) {
					t.Errorf("%s %s: %q did not come back:\n%s", filepath.Base(src), ext, line, dj)
				}
			}
		}
	}
}
