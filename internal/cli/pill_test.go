package cli

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const pillSrc = "+++\n[styles.character.Pill]\nbackground = \"#C61D23\"\ncolor = \"#FFFFFF\"\nbold = true\n" +
	"padding = \"1pt 4pt\"\nradius = \"6pt\"\n+++\nBefore [4600]{.Pill} and [own]{background=\"#1A2E6E\" color=\"#FFFFFF\"} after.\n"

// zipPart is one part of a zip file.
func zipPart(t *testing.T, file, name string) string {
	t.Helper()
	z, err := zip.OpenReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	for _, f := range z.File {
		if f.Name == name {
			rc, _ := f.Open()
			data, _ := io.ReadAll(rc)
			rc.Close()
			return string(data)
		}
	}
	t.Fatalf("%s has no %s", file, name)
	return ""
}

// A character style's background is its runs' shading in DOCX (w:shd in
// the style's w:rPr) and its text's background in ODT
// (fo:background-color in style:text-properties), a span's own the same
// in its run or automatic style; the pill's padding and radius, which
// neither says, ride along as a custom property: all read back.
func TestCharacterBackgroundOffice(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "p.dj")
	if err := os.WriteFile(src, []byte(pillSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ ext, part, style, span string }{
		{"docx", "word/styles.xml", `<w:shd w:val="clear" w:color="auto" w:fill="C61D23"/>`, `w:fill="1A2E6E"`},
		{"odt", "styles.xml", `fo:background-color="#C61D23"`, `fo:background-color="#1A2E6E"`},
	} {
		out := filepath.Join(dir, "p."+c.ext)
		if _, errs, code := run(t, "", "convert", src, out); code != 0 {
			t.Fatalf("%s: %s", c.ext, errs)
		}
		if s := zipPart(t, out, c.part); !strings.Contains(s, c.style) {
			t.Errorf("%s: the style's background is not written (%s)", c.ext, c.style)
		}
		body := zipPart(t, out, map[string]string{"docx": "word/document.xml", "odt": "content.xml"}[c.ext])
		if !strings.Contains(body, c.span) {
			t.Errorf("%s: the span's own background is not written", c.ext)
		}
		back := filepath.Join(dir, "back-"+c.ext+".dj")
		if _, errs, code := run(t, "", "convert", out, back); code != 0 {
			t.Fatalf("%s back: %s", c.ext, errs)
		}
		data, _ := os.ReadFile(back)
		for _, want := range []string{`background = "#C61D23"`, `padding = "1pt 4pt"`, `radius = "6pt"`, `background="#1A2E6E"`} {
			if !strings.Contains(string(data), want) {
				t.Errorf("%s: %s not read back:\n%s", c.ext, want, data)
			}
		}
	}
}

// White text on a background too pale for it, or on the white page,
// warns low_contrast; the red pill passes.
func TestLowContrast(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "c.dj")
	src := "+++\n[styles.character.Pale]\nbackground = \"#FDB71A\"\ncolor = \"#FFFFFF\"\n" +
		"[styles.character.Ghost]\ncolor = \"#FFFFFF\"\n[styles.character.Red]\nbackground = \"#C61D23\"\ncolor = \"#FFFFFF\"\n+++\n" +
		"[a]{.Pale} [b]{.Ghost} [c]{.Red} [d]{color=\"#eeeeee\"}\n"
	if err := os.WriteFile(doc, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, _ := run(t, "", "check", doc)
	for _, want := range []string{"character.Pale", "character.Ghost", "#eeeeee"} {
		if !strings.Contains(out, "low_contrast") || !strings.Contains(out, want) {
			t.Errorf("no low_contrast for %s:\n%s", want, out)
		}
	}
	if strings.Contains(out, "character.Red") {
		t.Errorf("the red pill (5.6:1) warned:\n%s", out)
	}
}
