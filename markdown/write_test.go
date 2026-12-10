package markdown

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/model"
)

func every(t *testing.T) *bundle.Bundle {
	t.Helper()
	data, err := os.ReadFile("testdata/every.dj")
	if err != nil {
		t.Fatal(err)
	}
	b, err := bundle.Parse(string(data))
	if err != nil {
		t.Fatal(err)
	}
	b.Meta = bundle.Meta{Title: `A "quoted" title`, Author: "Ana", Date: "2026"}
	return b
}

func write(t *testing.T, b *bundle.Bundle, opt WriteOptions) string {
	t.Helper()
	var buf bytes.Buffer
	if err := Write(b, &buf, opt); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// With every attribute kept, Markdown out reads back to the same
// content.
func TestWriteRoundTrip(t *testing.T) {
	b := every(t)
	md := write(t, b, WriteOptions{Attributes: true})
	back, err := Import(md)
	if err != nil {
		t.Fatal(err)
	}
	want := djot.Write(b.Doc.Blocks)
	if got := djot.Write(back.Doc.Blocks); got != want {
		t.Errorf("round trip differs:\n--- markdown\n%s\n--- got\n%s\n--- want\n%s", md, got, want)
	}
	if back.Meta.Title != b.Meta.Title || back.Meta.Author != "Ana" || back.Meta.Date != "2026" {
		t.Errorf("meta: %+v", back.Meta)
	}
	// and again: a fixed point
	if again := write(t, back, WriteOptions{Attributes: true}); again != md {
		t.Errorf("second write differs:\n%s\n---\n%s", md, again)
	}
}

// Portable Markdown has no attribute lines and no span attributes, but
// keeps headings' ids, pictures' sizes and citations.
func TestWritePortable(t *testing.T) {
	md := write(t, every(t), WriteOptions{})
	for _, bad := range []string{"{.Lead", "{.Keyword}", "\\[@doe99"} {
		if strings.Contains(md, bad) {
			t.Errorf("has %q:\n%s", bad, md)
		}
	}
	for _, good := range []string{"# Every kind {#top}", "{width=50%}", "[@doe99, p. 3]", "H~2~O", "x^2^", "~~struck~~", "[^n1]: The note text.",
		"    Its second paragraph.", "| a \\| b |", "```{=latex}", "<div>raw</div>", "::: Note", ":::: ", "3. three", "\\$5"} {
		if !strings.Contains(md, good) {
			t.Errorf("lacks %q:\n%s", good, md)
		}
	}
}

func TestWriteChanges(t *testing.T) {
	b, err := bundle.Parse("Keep {++added++}{--gone--} text{>>a remark<<}.\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := write(t, b, WriteOptions{}); got != "Keep added text.\n" {
		t.Errorf("accepted: %q", got)
	}
	if got := write(t, b, WriteOptions{ShowChanges: true}); !strings.Contains(got, "{++added++}{--gone--}") || !strings.Contains(got, "{>>a remark<<}") {
		t.Errorf("shown: %q", got)
	}
}

// Line starts that would make a block are escaped; the reader gets the
// text back.
func TestWriteLineStarts(t *testing.T) {
	for _, text := range []string{"# not a heading", "- not a list", "1. not a list", "> not a quote", "::: not a div", ". . . not a pause",
		"===", "{.not-attr}", "+", "    four spaces"} {
		b := bundle.New("document")
		b.Doc.Blocks = []*model.Block{{Kind: model.Para, Inlines: []model.Inline{model.T("x"), {Kind: model.HardBreak}, model.T(text)}}}
		md := write(t, b, WriteOptions{})
		back, err := Import(md)
		if err != nil {
			t.Fatal(err)
		}
		bs := back.Doc.Blocks
		if len(bs) != 1 || bs[0].Kind != model.Para || !strings.HasSuffix(model.PlainText(bs[0].Inlines), strings.TrimSpace(text)) {
			t.Errorf("%q → %q → %q", text, md, back.Content)
		}
	}
}

// pandoc reads the Markdown with the structure meant.
func TestPandocReadsMarkdown(t *testing.T) {
	if _, err := exec.LookPath("pandoc"); err != nil {
		t.Skip("no pandoc")
	}
	md := write(t, every(t), WriteOptions{Attributes: true})
	cmd := exec.Command("pandoc", "-f", "markdown", "-t", "html")
	cmd.Stdin = strings.NewReader(md)
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	html := strings.ReplaceAll(string(out), "\n", " ")
	for _, want := range []string{`<h1 id="top">`, "<em>emph</em>", "<strong>strong</strong>", "<sub>2</sub>", "<sup>2</sup>", "<del>struck</del>",
		`<span class="Keyword">styled span</span>`, `class="footnote-ref"`, "<table", `<div class="Note">`, `<div class="Inner">`, "<div> raw </div>",
		`<img src="assets/pic.png"`, `width:50.0%`, `<ol start="3"`, "<blockquote>", `class="sourceCode go"`, "5 * 3 _ [x] #1 $5 ~ ^ &lt; &amp; &amp;amp;", `data-cites="doe99"`,
		"a | b", "<br />"} {
		if !strings.Contains(html, want) {
			t.Errorf("pandoc's HTML lacks %q:\n%s", want, html)
		}
	}
}

// Slides: the title slide comes from the front matter, the slide
// conventions survive.
func TestWriteSlidesRoundTrip(t *testing.T) {
	src := "---\ntitle: Pilot\nauthor: Ana\nslide-level: 1\n---\n\n# Why\n\n::: incremental\n- a\n- b\n:::\n\n. . .\n\n" +
		"::: notes\nSay it.\n:::\n\n# Budget {#budget}\n\n:::: columns\n::: column\nLeft\n:::\n\n::: column\nRight\n:::\n::::\n"
	b, err := Import(src)
	if err != nil {
		t.Fatal(err)
	}
	md := write(t, b, WriteOptions{Attributes: true})
	back, err := Import(md)
	if err != nil {
		t.Fatal(err)
	}
	if back.Content != b.Content || back.Meta != b.Meta {
		t.Errorf("slides differ:\n%s\n--- got\n%s %+v\n--- want\n%s %+v", md, back.Content, back.Meta, b.Content, b.Meta)
	}
}

// A superscript or subscript holding a link or emphasis is written as
// <sup>/<sub> HTML (^[x](u)^ would be pandoc's inline note, and ^…^
// holds text only), and reads back as one; plain ones stay ^x^.
func TestWriteSupWithLink(t *testing.T) {
	b, err := bundle.Parse("Text^[\\[3\\]](https://x.org/a)^, H~2~O, ^a b^ and ~_x_ y~.\n")
	if err != nil {
		t.Fatal(err)
	}
	md := write(t, b, WriteOptions{})
	if !strings.Contains(md, "Text<sup>[\\[3\\]](https://x.org/a)</sup>, H~2~O, ^a\\ b^ and <sub>*x* y</sub>.") {
		t.Errorf("markdown:\n%s", md)
	}
	back, err := Import(md)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := djot.Write(back.Doc.Blocks), djot.Write(b.Doc.Blocks); got != want {
		t.Errorf("round trip:\n%s\nwant\n%s", got, want)
	}
}
