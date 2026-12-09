package html

import (
	"bytes"
	"encoding/xml"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/internal/ebooktest"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
)

func write(t *testing.T, opt Options) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := Write(ebooktest.Sample(), &buf, opt); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// wellFormed checks that data is well-formed XML.
func wellFormed(t *testing.T, data []byte) {
	t.Helper()
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = true
	for {
		_, err := d.Token()
		if err == io.EOF {
			return
		}
		if err != nil {
			t.Fatalf("not well-formed: %v", err)
		}
	}
}

func TestWrite(t *testing.T) {
	out := string(write(t, Options{}))
	wellFormed(t, []byte(out))
	for _, want := range []string{
		`<title>Sample book</title>`, `<meta name="author" content="Ana Autora"/>`,
		`<h1 id="intro">Introduction</h1>`, `<p id="lead" class="Lead">This book is for Acme &amp; Co`,
		`<span id="t1" class="Term">Term</span>`, `<s>struck</s>`, `H<sub>2</sub>O`, `<code>code &lt;b&gt;</code>`,
		`<a href="https://example.org" title="Ex">link</a>`, `Twelve people`, `<table id="budget">`,
		`<th style="text-align: right">Weeks</th>`, `src="data:image/png;base64,`, `<code class="language-go">`,
		`<li id="fn-one">`, `class="footnote-back"`, `.Lead { font-size: 1.182em; font-style: italic; color: #334455;`,
		`.Term { font-style: italic; color: #225588; }`, `<a href="#budget">the table</a>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, not := range []string{"Ten", "check", "{{"} {
		if strings.Contains(out, not) {
			t.Errorf("has %q", not)
		}
	}
	shown := string(write(t, Options{ShowChanges: true}))
	if !strings.Contains(shown, `<del data-author="Muse">Ten</del><ins data-author="Muse">Twelve</ins>`) {
		t.Error("ShowChanges: no <del>/<ins>")
	}
}

func TestRoundTrip(t *testing.T) {
	out := write(t, Options{})
	b, err := Read(bytes.NewReader(out), int64(len(out)), ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := ebooktest.Compare{}.Lines(ebooktest.Sample())
	got := ebooktest.Compare{}.Lines(b)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("round trip:\n--- got\n%s\n--- want\n%s\n--- content\n%s", strings.Join(got, "\n"),
			strings.Join(want, "\n"), b.Content)
	}
	if b.Meta.Title != "Sample book" || b.Meta.Author != "Ana Autora" || b.Meta.Lang != "en" || b.Meta.Date != "2026-12-09" {
		t.Errorf("meta: %+v", b.Meta)
	}
	if !bytes.Equal(b.Files["assets/image1.png"], ebooktest.Dot()) {
		t.Errorf("picture: %v", keys(b.Files))
	}
	lead := b.Styles.Resolve(style.Paragraph, "Lead")
	if lead.Size == nil || lead.Size.Pt() != 13 || lead.Italic == nil || !*lead.Italic || *lead.Color != "#334455" {
		t.Errorf("Lead: %+v\n%s", lead, b.StylesTOML)
	}
	if p := b.Styles.Get(style.Character, "Term"); p == nil || p.Color == nil || *p.Color != "#225588" {
		t.Errorf("Term: %s", b.StylesTOML)
	}
	if !strings.Contains(b.StylesTOML, "Lead") || strings.Contains(b.StylesTOML, "Heading1") {
		t.Errorf("styles.toml:\n%s", b.StylesTOML)
	}
}

func keys(m map[string][]byte) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func readString(t *testing.T, s string) *model.Doc {
	t.Helper()
	b, err := Read(strings.NewReader(s), int64(len(s)), ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return b.Doc
}

func TestReadXHTMLSelfClosing(t *testing.T) {
	d := readString(t, `<?xml version="1.0"?><html xmlns="http://www.w3.org/1999/xhtml"><head><title/></head>`+
		`<body><p>One <a id="x"/>two</p><p>Three<br/>four</p></body></html>`)
	if len(d.Blocks) != 2 || model.PlainText(d.Blocks[0].Inlines) != "One two" {
		t.Fatalf("blocks: %+v", d.Blocks)
	}
	if ins := d.Blocks[1].Inlines; len(ins) < 2 || ins[1].Kind != model.HardBreak {
		t.Errorf("br: %+v", d.Blocks[1].Inlines)
	}
}

func TestReadWhiteSpace(t *testing.T) {
	d := readString(t, "<p>  a <em> b </em>c\n  d<strong>e</strong> </p><ul><li>x</li><li><p>y</p><p>z</p></li></ul>")
	got := model.PlainText(d.Blocks[0].Inlines)
	if got != "a b c de" {
		t.Errorf("text %q", got)
	}
	if em := d.Blocks[0].Inlines[1]; em.Kind != model.Emph || em.Children[0].Text != "b" {
		t.Errorf("emphasis %+v", d.Blocks[0].Inlines)
	}
	if l := d.Blocks[1]; l.Kind != model.List || !l.Loose || len(l.Children[1].Children) != 2 {
		t.Errorf("list %+v", l)
	}
}

func TestReadAssets(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "p.png"), ebooktest.Dot(), 0o644); err != nil {
		t.Fatal(err)
	}
	s := `<p><img src="p.png" alt="P"/></p>`
	b, err := Read(strings.NewReader(s), int64(len(s)), ReadOptions{Asset: func(name string) ([]byte, bool) {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		return data, err == nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if b.Files["assets/p.png"] == nil || !strings.Contains(b.Content, "![P](assets/p.png)") {
		t.Errorf("%q %v", b.Content, keys(b.Files))
	}
}

// TestPandocReads checks that pandoc reads the output and finds the text.
func TestPandocReads(t *testing.T) {
	pandoc := ebooktest.Pandoc()
	if pandoc == "" {
		t.Skip("pandoc not installed")
	}
	f := filepath.Join(t.TempDir(), "s.html")
	if err := os.WriteFile(f, write(t, Options{}), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(pandoc, "-f", "html", "-t", "markdown", f).Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# Introduction", "Acme & Co", "Twelve people", "Pilot", "The second note",
		"[the table](#budget)", "fmt.Println", "nested"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("pandoc's reading lacks %q:\n%s", want, out)
		}
	}
}

// TestReadPandoc reads HTML pandoc wrote (testdata/pandoc.html, made once
// with `pandoc -s testdata/pandoc.md -o testdata/pandoc.html`).
func TestReadPandoc(t *testing.T) {
	data, err := os.ReadFile("testdata/pandoc.html")
	if err != nil {
		t.Fatal(err)
	}
	b, err := Read(bytes.NewReader(data), int64(len(data)), ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	checkPandocFixture(t, b.Content, b.Meta.Title)
}

// checkPandocFixture checks what the fixture made from pandoc.md reads as.
func checkPandocFixture(t *testing.T, content, title string) {
	t.Helper()
	if title != "Fixture" {
		t.Errorf("title %q", title)
	}
	for _, want := range []string{"# Chapter one", "_emphasis_", "*strong*", "[^1]", "[^1]: A note.",
		"| a | b |", "- item one", "> Quoted.", "[a link](https://example.org)", "{-gone-}", "## Section {#sec}",
		"[back](#sec)"} {
		if !strings.Contains(content, want) {
			t.Errorf("lacks %q:\n%s", want, content)
		}
	}
}

func TestReadNotesFallThrough(t *testing.T) {
	s := `<p>Body.</p><section class="footnotes"><hr/><p>Extra text.</p><ol><li id="fn1">Uncited.</li></ol></section>` +
		`<ul><li><p>a</p></li><li><p>b</p></li></ul>`
	b, err := Read(strings.NewReader(s), int64(len(s)), ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Extra text.", "[^1]: Uncited.", "- a\n\n- b"} {
		if !strings.Contains(b.Content, want) {
			t.Errorf("lacks %q:\n%s", want, b.Content)
		}
	}
	if strings.Contains(b.Content, "* * *") {
		t.Errorf("the notes' rule stayed:\n%s", b.Content)
	}
}
