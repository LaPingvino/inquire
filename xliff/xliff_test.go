package xliff

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/ooxml"
)

const workbook = `+++
[meta]
title = "The Lamp Workbook"
lang = "en"
+++
# Lesson one {#l1}

The *lamp* is _lit_ at dusk; see [the map](https://example.org/map).[^n1]

{source="Ines Varela, The Lamp and the Road, ch. 2"}
> Let every house keep one lamp burning toward the road.

- Fill in: the lamp is ____.
- Draw the road.

| Word | Meaning |
|---|---|
| lamp | a light |

` + "```" + `
code stays
` + "```" + `

[^n1]: A note with {{page}}.
`

func load(t *testing.T) *bundle.Bundle {
	t.Helper()
	b, err := bundle.Parse(workbook)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestRoundTrip(t *testing.T) {
	b := load(t)
	var out bytes.Buffer
	if err := Write(b, &out, Options{TrgLang: "nl", Original: "book.dj"}); err != nil {
		t.Fatal(err)
	}
	x := out.String()
	for _, want := range []string{`version="2.1"`, `srcLang="en"`, `trgLang="nl"`, `translate="no"`, "authorised translation",
		`subType="xlf:b"`, `type="link"`, `disp="[note n1]"`, `<unit id="l1"`} {
		if !strings.Contains(x, want) {
			t.Errorf("no %q in\n%s", want, x)
		}
	}
	f, err := Parse(out.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	got := djot.Write(f.Doc().Blocks)
	for _, want := range []string{"*lamp*", "_lit_", "[the map](https://example.org/map)", "[^n1]", "{{page}}",
		"source=", "> Let every house", "- Fill in", "| lamp", "code stays", "# Lesson one"} {
		if !strings.Contains(got, want) {
			t.Errorf("read back: no %q in\n%s", want, got)
		}
	}
}

func TestApply(t *testing.T) {
	b := load(t)
	var out bytes.Buffer
	if err := Write(b, &out, Options{TrgLang: "nl"}); err != nil {
		t.Fatal(err)
	}
	// a translator fills in the targets of two units, moving the bold
	x := strings.Replace(out.String(), `<source xml:space="preserve">Lesson one</source>`,
		`<source xml:space="preserve">Lesson one</source><target>Les één</target>`, 1)
	i := strings.Index(x, `<source xml:space="preserve">The <pc`)
	j := strings.Index(x[i:], "</source>") + i + len("</source>")
	src := x[i:j]
	tgt := strings.Replace(strings.Replace(src, "source", "target", 2), "The ", "De ", 1)
	tgt = strings.Replace(tgt, "lamp", "lamp", 1)
	x = x[:j] + tgt + x[j:]
	f, err := Parse([]byte(x))
	if err != nil {
		t.Fatal(err)
	}
	r := Apply(b, f)
	if len(r.Translated) != 2 {
		t.Errorf("translated %v", r.Translated)
	}
	if len(r.Quotations) != 1 {
		t.Errorf("quotations left %v", r.Quotations)
	}
	if b.Meta.Lang != "nl" {
		t.Errorf("lang %q", b.Meta.Lang)
	}
	c := b.Content
	for _, want := range []string{"Les één", "De *lamp*", "lang=nl", "lang=en", "[^n1]"} {
		if !strings.Contains(c, want) {
			t.Errorf("no %q in\n%s", want, c)
		}
	}
}

// TestDocxBack: a Word file out to XLIFF, every unit given a target,
// back into the same file through its package; only the text changes.
func TestDocxBack(t *testing.T) {
	data, err := os.ReadFile("../testdata/corpus/docx/poi-complex-numbered-lists.docx")
	if err != nil {
		t.Fatal(err)
	}
	b, err := ooxml.Read(data, ooxml.Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Write(b, &out, Options{SrcLang: "en", TrgLang: "eo"}); err != nil {
		t.Fatal(err)
	}
	// the "translator": every source copied as an upper-case target
	re := regexp.MustCompile(`<source xml:space="preserve">([^<]*)</source>`)
	x := re.ReplaceAllStringFunc(out.String(), func(s string) string {
		m := re.FindStringSubmatch(s)
		return s + "<target>" + strings.ToUpper(m[1]) + "</target>"
	})
	f, err := Parse([]byte(x))
	if err != nil {
		t.Fatal(err)
	}
	b2, err := ooxml.Read(data, ooxml.Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	r := Apply(b2, f)
	if len(r.Untranslated)+len(r.Unknown)+len(r.Missing) > 0 || len(r.Translated) == 0 {
		t.Fatalf("report %+v", r)
	}
	var docx bytes.Buffer
	if err := ooxml.Export(b2, &docx); err != nil {
		t.Fatal(err)
	}
	parts := func(data []byte) map[string]string {
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]string{}
		for _, f := range z.File {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			m[f.Name] = string(b)
		}
		return m
	}
	was, now := parts(data), parts(docx.Bytes())
	for name, s := range was {
		// the body, the language in the styles and the properties change
		if name != "word/document.xml" && name != "word/styles.xml" && name != "docProps/core.xml" && now[name] != s {
			t.Errorf("%s changed", name)
		}
	}
	if !strings.Contains(now["docProps/core.xml"], "<dc:language>eo</dc:language>") {
		t.Errorf("core.xml:\n%s", now["docProps/core.xml"])
	}
	if !strings.Contains(now["word/document.xml"], `w:val="eo"`) {
		t.Errorf("no w:lang eo in the body")
	}
	b3, err := ooxml.Read(docx.Bytes(), ooxml.Options{})
	if err != nil {
		t.Fatal(err)
	}
	got := model.PlainText(nil)
	for _, bl := range b3.Doc.Blocks {
		got += model.BlockText(bl) + "\n"
	}
	for _, want := range []string{"ENTRY #2, WITH CHILDREN", "2-B", "ALL DONE!"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "All done!") {
		t.Errorf("untranslated text left:\n%s", got)
	}
}

// TestQuotationTargetIgnored: a target on a quotation from a published
// source is not put in, whether the unit still says translate="no" or
// the translator took that off: the place stays in the source
// language, among the quotations still to get their authorised
// translation, and the report says the target was ignored.
func TestQuotationTargetIgnored(t *testing.T) {
	const quote = "Let every house keep one lamp burning toward the road."
	for _, flag := range []string{` translate="no"`, ""} {
		b := load(t)
		var out bytes.Buffer
		if err := Write(b, &out, Options{TrgLang: "nl"}); err != nil {
			t.Fatal(err)
		}
		x := out.String()
		if !strings.Contains(x, ` translate="no" inq:kind="para"`) {
			t.Fatalf("the quotation is not translate=no:\n%s", x)
		}
		x = strings.Replace(x, ` translate="no" inq:kind="para"`, flag+` inq:kind="para"`, 1)
		x = strings.Replace(x, quote+"</source>", quote+`</source><target>Laat elk huis een lamp branden.</target>`, 1)
		f, err := Parse([]byte(x))
		if err != nil {
			t.Fatal(err)
		}
		if ps := f.Pairs(); flag != "" && slicesHasTarget(ps, "Laat elk huis") {
			t.Errorf("the glossary check would read the ignored target: %v", ps)
		}
		r := Apply(b, f)
		if len(r.Ignored) != 1 || len(r.Quotations) != 1 || r.Ignored[0] != r.Quotations[0] || len(r.Translated) != 0 {
			t.Errorf("%q: report %+v", flag, r)
		}
		if strings.Contains(b.Content, "Laat elk huis") || !strings.Contains(b.Content, quote) {
			t.Errorf("%q: the quotation:\n%s", flag, b.Content)
		}
		if flag != "" {
			rb, err := f.Bundle()
			if err != nil || len(rb.Notes) != 1 || !strings.Contains(djot.Write(rb.Doc.Blocks), quote) {
				t.Errorf("read on its own: %v %v", rb.Notes, err)
			}
		}
	}
}

func slicesHasTarget(ps []Pair, s string) bool {
	for _, p := range ps {
		if strings.Contains(p.Target, s) {
			return true
		}
	}
	return false
}
