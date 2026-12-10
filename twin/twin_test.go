package twin

import (
	"bytes"
	"strings"
	"testing"
)

const dj = `+++
[meta]
title = "Pilot"
+++
# Pilot {#top}

{.Lead}
Some *strong*, _emph_ and {++new++} text.[^1]

[^1]: A note.
`

func TestConvert(t *testing.T) {
	md, err := ToMarkdown(dj)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md, "Some **strong**, *emph* and {++new++} text.[^1]") || !strings.HasPrefix(md, "+++\n[meta]") {
		t.Errorf("md:\n%s", md)
	}
	back, err := ToDjot(md)
	if err != nil {
		t.Fatal(err)
	}
	if back != dj {
		t.Errorf("back:\n%s", back)
	}
	yaml := "---\ntitle: Pilot\n---\n# Pilot\n\n*Hi*.\n"
	got, err := ToDjot(yaml)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "title = \"Pilot\"") || !strings.HasSuffix(got, "# Pilot\n\n_Hi_.\n") {
		t.Errorf("yaml → dj:\n%s", got)
	}
	if DialectOf("a/b.MD") != Markdown || DialectOf("x.dj") != Djot {
		t.Error("DialectOf")
	}
}

func TestRender(t *testing.T) {
	md, _ := ToMarkdown(dj)
	var html bytes.Buffer
	if err := Render(md, Markdown, "html", &html, Options{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html.String(), "<strong>strong</strong>") || !strings.Contains(html.String(), "<em>emph</em>") {
		t.Errorf("html: %s", html.String())
	}
	var pdf bytes.Buffer
	if err := Render(md, Markdown, ".pdf", &pdf, Options{}); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pdf.Bytes(), []byte("%PDF")) {
		t.Errorf("pdf: %q", pdf.Bytes()[:20])
	}
	ps, err := Check("Djot's {-x-} in Markdown.\n", Markdown)
	if err != nil || len(ps) != 1 || ps[0].Code != "dialect_spelling" {
		t.Errorf("check: %v %v", ps, err)
	}
}
