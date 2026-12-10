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

// river is a small document to translate: a title, a paragraph using a
// glossary term, a quotation from a published source, and a paragraph
// left untranslated.
const river = `+++
[meta]
title = "A Walk by the River"
lang = "en"
+++
# A Walk by the River

The river is calm today.

{source="João, Mills, p. 12"}
> We walked along the river.

Left alone by the river.
`

// riverPT are the Portuguese targets for river's texts (the paragraph
// using "ribeiro", against the glossary's "rio").
var riverPT = map[string]string{
	"A Walk by the River":      "Um passeio junto ao rio",
	"The river is calm today.": "O ribeiro está calmo hoje.",
}

// translateInto writes like out to XLIFF for pt, puts in the targets for
// the units whose source text they name, and merges the file back into
// like as out; it gives merge's report and exit code.
func translateInto(t *testing.T, like, out string, targets map[string]string) (string, int) {
	t.Helper()
	xlf := filepath.Join(t.TempDir(), "t.xlf")
	if _, e, code := run(t, "", "convert", like, xlf, "--target-lang", "pt"); code != 0 {
		t.Fatalf("convert: %s", e)
	}
	data, err := os.ReadFile(xlf)
	if err != nil {
		t.Fatal(err)
	}
	x := string(data)
	for s, tr := range targets {
		src := `<source xml:space="preserve">` + s + `</source>`
		if !strings.Contains(x, src) {
			t.Fatalf("no unit for %q:\n%s", s, x)
		}
		x = strings.ReplaceAll(x, src, src+`<target xml:space="preserve">`+tr+`</target>`)
	}
	if err := os.WriteFile(xlf, []byte(x), 0o644); err != nil {
		t.Fatal(err)
	}
	o, e, code := run(t, "", "merge", xlf, "--like", like, "-o", out)
	return o + e, code
}

// TestTranslateDjotTitle: on the .dj path the translated title and the
// target language reach the front matter, so the glossary check reads
// the merged file as Portuguese.
func TestTranslateDjotTitle(t *testing.T) {
	dir := t.TempDir()
	doc, out := filepath.Join(dir, "doc.dj"), filepath.Join(dir, "doc-pt.dj")
	if err := os.WriteFile(doc, []byte(river), 0o644); err != nil {
		t.Fatal(err)
	}
	if o, code := translateInto(t, doc, out, riverPT); code != 0 {
		t.Fatalf("merge: %s", o)
	}
	got, _ := os.ReadFile(out)
	if !strings.HasPrefix(string(got), "+++\n[meta]\ntitle = \"Um passeio junto ao rio\"\nlang = \"pt\"\n+++\n") {
		t.Errorf("front matter:\n%s", got)
	}
	gl := filepath.Join(dir, "terms.toml")
	if err := os.WriteFile(gl, []byte("[pt]\n\"river\" = \"rio\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	o, e, _ := run(t, "", "check", out, "--glossary", gl, "--source", doc)
	if !strings.Contains(o, "glossary #b2") || strings.Contains(o+e, "no terms") {
		t.Errorf("check --glossary:\n%s%s", o, e)
	}
}

// TestTranslateTopLevelFront: title and lang written outside [meta]
// (Hugo's way) are the document's metadata: the XLIFF knows the source
// language, and the merged title is written where the key stands.
func TestTranslateTopLevelFront(t *testing.T) {
	dir := t.TempDir()
	doc, out := filepath.Join(dir, "doc.dj"), filepath.Join(dir, "doc-pt.dj")
	top := strings.Replace(river, "[meta]\n", "", 1)
	if err := os.WriteFile(doc, []byte(top), 0o644); err != nil {
		t.Fatal(err)
	}
	xlf := filepath.Join(dir, "doc.xlf")
	if _, e, code := run(t, "", "convert", doc, xlf); code != 0 {
		t.Fatalf("convert: %s", e)
	}
	if x, _ := os.ReadFile(xlf); !strings.Contains(string(x), `srcLang="en"`) {
		t.Errorf("source language:\n%s", x)
	}
	if o, code := translateInto(t, doc, out, riverPT); code != 0 {
		t.Fatalf("merge: %s", o)
	}
	got, _ := os.ReadFile(out)
	if !strings.HasPrefix(string(got), "+++\ntitle = \"Um passeio junto ao rio\"\nlang = \"pt\"\n+++\n") {
		t.Errorf("front matter:\n%s", got)
	}
}

// TestTranslateQuotationRefused: merge says a quotation's target was
// ignored, and lists the quotation as still to get its authorised
// translation.
func TestTranslateQuotationRefused(t *testing.T) {
	dir := t.TempDir()
	doc, out := filepath.Join(dir, "doc.dj"), filepath.Join(dir, "doc-pt.dj")
	if err := os.WriteFile(doc, []byte(river), 0o644); err != nil {
		t.Fatal(err)
	}
	o, code := translateInto(t, doc, out, map[string]string{"We walked along the river.": "Caminhámos ao longo do rio."})
	if code != 0 || !strings.Contains(o, "quotations still to get their authorised translation (1): b3.1") ||
		!strings.Contains(o, "targets ignored: a quotation from a published source takes its authorised translation, not a new one (1): b3.1") {
		t.Errorf("report:\n%s", o)
	}
	if got, _ := os.ReadFile(out); strings.Contains(string(got), "Caminhámos") {
		t.Errorf("the quotation translated anew:\n%s", got)
	}
}
