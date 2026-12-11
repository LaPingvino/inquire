package sla

import (
	"bytes"
	"compress/gzip"
	"regexp"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

const sample = `+++
[meta]
title = "A sample"
author = "Ana"
lang = "en"

[data]
client = "Acme"
+++
# A heading

A paragraph with _emphasis_, *strong* text, H~2~O and a note.[^1]

- one
- two
  - nested

3. three
4. four

> A quote.

` + "```" + `
code line
  indented
` + "```" + `

| a | b |
|---|---|
| 1 | 2 |

Last words, for {{data.client}}: page {{page}}.

[^1]: The note's text.
`

func write(t *testing.T, b *bundle.Bundle) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := Write(b, &out, Options{}); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func parseSample(t *testing.T) *bundle.Bundle {
	t.Helper()
	b, err := bundle.Parse(sample)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// An unchanged file reads back as InQuire wrote it.
func TestRoundTrip(t *testing.T) {
	b := parseSample(t)
	data := write(t, b)
	got, err := Read(data, ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Content != b.Content {
		t.Errorf("content:\n%s\nwant:\n%s", got.Content, b.Content)
	}
	if got.Data["client"] != "Acme" || got.Meta.Title != "A sample" {
		t.Errorf("meta/data: %+v %v", got.Meta, got.Data)
	}
}

// Without what InQuire keeps in the file, the frames' structure is read.
func TestStructure(t *testing.T) {
	data := write(t, parseSample(t))
	data = regexp.MustCompile(`(?s)<PageItemAttributes>.*?</PageItemAttributes>`).ReplaceAll(data, nil)
	b, err := Read(data, ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[model.Kind]int{}
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool { kinds[bl.Kind]++; return true })
	for _, k := range []model.Kind{model.Heading, model.List, model.Quote, model.Code, model.Table, model.Footnote} {
		if kinds[k] == 0 {
			t.Errorf("no %v read:\n%s", k, b.Content)
		}
	}
	for _, s := range []string{"_emphasis_", "*strong*", "H~2~O", "[^1]", "- nested", "3. three", "{{page}}", "for Acme"} {
		if !strings.Contains(b.Content, s) {
			t.Errorf("%q not read:\n%s", s, b.Content)
		}
	}
	if b.Meta.Title != "A sample" || b.Meta.Lang != "en" {
		t.Errorf("meta %+v", b.Meta)
	}
}

// A file read with its source writes back as it was, and an edit changes
// only the story edited.
func TestPassthrough(t *testing.T) {
	data := write(t, parseSample(t))
	b, err := Read(data, ReadOptions{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	if again := write(t, b); !bytes.Equal(again, data) {
		t.Fatal("an unchanged document is not written back as it was")
	}
	edited, err := bundle.Parse(strings.Replace(b.Text(), "Last words", "Final words", 1))
	if err != nil {
		t.Fatal(err)
	}
	edited.Files = b.Files
	out := write(t, edited)
	if !bytes.Contains(out, []byte(`CH="Final words, for `)) {
		t.Error("the edit is not in the story")
	}
	back, err := Read(out, ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(back.Content, "Final words") || !strings.Contains(back.Content, "{{data.client}}") {
		t.Errorf("the edited file does not read back as edited:\n%s", back.Content)
	}
}

// Scribus's compressed files read as the plain ones.
func TestGzip(t *testing.T) {
	data := write(t, parseSample(t))
	var z bytes.Buffer
	zw := gzip.NewWriter(&z)
	_, _ = zw.Write(data)
	_ = zw.Close()
	b, err := Read(z.Bytes(), ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.Content, "# A heading") {
		t.Errorf("gzipped file read as:\n%s", b.Content)
	}
}

// Text in scripts the font has not is set in one that has them.
func TestScriptFonts(t *testing.T) {
	segs := scriptSegments("Hello مرحبا, 你好 world")
	var fams []string
	for _, s := range segs {
		fams = append(fams, s.family)
	}
	want := []string{"", "Noto Sans Arabic", "Noto Sans CJK SC", ""}
	if strings.Join(fams, "|") != strings.Join(want, "|") {
		t.Errorf("segments %q", segs)
	}
}

func TestNotSLA(t *testing.T) {
	if _, err := Read([]byte("<html/>"), ReadOptions{}); err == nil {
		t.Error("an HTML file read as Scribus")
	}
}
