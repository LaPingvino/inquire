package cli

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestTranslateRoundTrip: the filled workbook out to XLIFF, translated
// (every unit but the quotation), merged back into the workbook, and
// checked against a glossary.
func TestTranslateRoundTrip(t *testing.T) {
	dir := t.TempDir()
	book := "../../testdata/templates/workbook-filled.docx"
	xlf := filepath.Join(dir, "book.xlf")
	if _, e, code := run(t, "", "convert", book, xlf, "--target-lang", "nl"); code != 0 {
		t.Fatalf("convert: %s", e)
	}
	data, err := os.ReadFile(xlf)
	if err != nil {
		t.Fatal(err)
	}
	x := string(data)
	if !strings.Contains(x, `trgLang="nl"`) || !strings.Contains(x, "The Little River") {
		t.Fatalf("xlf:\n%s", x)
	}
	// the "translator": a target for each translatable unit, "NL:" before it;
	// the quotation (translate="no") left alone
	unit := regexp.MustCompile(`(?s)<unit id="[^"]*"( translate="no")?.*?</unit>`)
	src := regexp.MustCompile(`(?s)<source xml:space="preserve">(.*?)</source>`)
	x = unit.ReplaceAllStringFunc(x, func(u string) string {
		if strings.Contains(u, `translate="no"`) {
			return u
		}
		return src.ReplaceAllString(u, `$0<target xml:space="preserve">NL: $1</target>`)
	})
	x = strings.ReplaceAll(x, "NL: The Little River", "NL: De kleine rivier")
	if err := os.WriteFile(xlf, []byte(x), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "boek.docx")
	o, e, code := run(t, "", "merge", xlf, "--like", book, "-o", out)
	if code != 0 {
		t.Fatalf("merge: %s", e)
	}
	if !strings.Contains(o, "places translated into nl") || !strings.Contains(o, "quotations still to get") {
		t.Errorf("report:\n%s", o)
	}
	parts := func(name string) map[string][]byte {
		z, err := zip.OpenReader(name)
		if err != nil {
			t.Fatal(err)
		}
		defer z.Close()
		m := map[string][]byte{}
		for _, f := range z.File {
			rc, _ := f.Open()
			m[f.Name], _ = io.ReadAll(rc)
			rc.Close()
		}
		return m
	}
	was, now := parts(book), parts(out)
	for name, b := range was {
		// the body, the header and footer, the language in the styles, and
		// their relationships (a picture in a translated paragraph is named
		// anew) change
		switch name {
		case "word/document.xml", "word/styles.xml", "word/_rels/document.xml.rels",
			"word/header1.xml", "word/_rels/header1.xml.rels", "word/footer1.xml":
			continue
		}
		if !bytes.Equal(now[name], b) {
			t.Errorf("%s changed", name)
		}
	}
	for _, p := range []string{"word/header1.xml", "word/footer1.xml"} {
		if !strings.Contains(string(now[p]), "NL: ") {
			t.Errorf("%s not translated:\n%s", p, now[p])
		}
	}
	body := string(now["word/document.xml"])
	for _, want := range []string{"NL: De kleine rivier", `w:val="nl"`, "A river never hurries"} {
		if !strings.Contains(body, want) {
			t.Errorf("no %q in the body", want)
		}
	}
	gl := filepath.Join(dir, "terms.toml")
	if err := os.WriteFile(gl, []byte("[nl]\n\"river\" = \"rivier*\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	o, _, code = run(t, "", "check", xlf, "--glossary", gl)
	if code != 0 || !strings.Contains(o, "glossary") || !strings.Contains(o, `"river"`) {
		t.Errorf("check --glossary (%d):\n%s", code, o)
	}
	if strings.Contains(o, "#p1 ") {
		t.Errorf("the title uses the term:\n%s", o)
	}
}
