package fb2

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
)

func write(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := Write(ebooktest.Sample(), &buf, Options{}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestStructure checks the book is well-formed and has what FB2 asks
// for: a description with title-info (genre, author, book-title, lang)
// and document-info, a body of sections, notes, binaries.
func TestStructure(t *testing.T) {
	data := write(t)
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = true
	var path []string
	seen := map[string]bool{}
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("not well-formed: %v", err)
		}
		switch e := tok.(type) {
		case xml.StartElement:
			if len(path) == 0 && (e.Name.Space != NS || e.Name.Local != "FictionBook") {
				t.Fatalf("root %v", e.Name)
			}
			path = append(path, e.Name.Local)
			seen[strings.Join(path, "/")] = true
		case xml.EndElement:
			path = path[:len(path)-1]
		}
	}
	for _, want := range []string{"FictionBook/description/title-info/genre", "FictionBook/description/title-info/author",
		"FictionBook/description/title-info/book-title", "FictionBook/description/title-info/lang",
		"FictionBook/description/document-info/id", "FictionBook/body/section/title",
		"FictionBook/body/section/section/table", "FictionBook/binary", "FictionBook/body/section/section/p/style"} {
		if !seen[want] {
			t.Errorf("no %s", want)
		}
	}
	fb, err := parse(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	var check func(n *node)
	check = func(n *node) {
		secs, text := 0, 0
		for _, k := range n.kids {
			switch k.name {
			case "section":
				secs++
				check(k)
			case "p", "cite", "table", "image", "subtitle", "empty-line", "poem":
				text++
			}
		}
		if n.name == "section" && secs > 0 && text > 0 {
			t.Errorf("section %q holds both sections and text", n.get("id"))
		}
	}
	for _, b := range fb.all("body") {
		check(b)
	}
	out := string(data)
	for _, want := range []string{`<a l:href="#fn-one" type="note">[1]</a>`, `<body name="notes">`,
		`<section id="fn-two">`, `<binary id="dot.png" content-type="image/png">`, `<image l:href="#dot.png" alt="A dot"/>`,
		`<p id="lead" style="Lead">`, `<th align="right">Weeks</th>`, `<strikethrough>struck</strikethrough>`,
		`<a l:href="#budget">the table</a>`, `<first-name>Ana</first-name><last-name>Autora</last-name>`, "<p>• one</p>",
		"<p>1. first</p>", "<p>\u00a0\u00a0◦ nested</p>"} {
		if !strings.Contains(out, want) {
			t.Errorf("lacks %q", want)
		}
	}
}

func TestRoundTrip(t *testing.T) {
	data := write(t)
	b, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	// FB2 keeps no ids on spans, no link titles, no code language
	c := ebooktest.Compare{}
	want := c.Lines(ebooktest.Sample())
	got := c.Lines(b)
	for i := range want {
		want[i] = strings.Replace(want[i], "[Term]{.Term #t1}", "[Term]{.Term}", 1)
		want[i] = strings.Replace(want[i], "code | go |", "code |  |", 1)
		want[i] = strings.Replace(want[i], ` "Ex")`, ")", 1)
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("round trip:\n--- got\n%s\n--- want\n%s\n--- content\n%s", strings.Join(got, "\n"),
			strings.Join(want, "\n"), b.Content)
	}
	if b.Meta.Title != "Sample book" || b.Meta.Author != "Ana Autora" || b.Meta.Lang != "en" || b.Meta.Date != "2026-12-09" {
		t.Errorf("meta: %+v", b.Meta)
	}
	if !bytes.Equal(b.Files["assets/dot.png"], ebooktest.Dot()) {
		t.Errorf("picture missing")
	}
	if !strings.Contains(b.StylesTOML, "[paragraph.Lead]") || !strings.Contains(b.StylesTOML, "[character.Term]") {
		t.Errorf("styles:\n%s", b.StylesTOML)
	}
}

func TestPandocReads(t *testing.T) {
	pandoc := ebooktest.Pandoc()
	if pandoc == "" {
		t.Skip("pandoc not installed")
	}
	f := filepath.Join(t.TempDir(), "s.fb2")
	if err := os.WriteFile(f, write(t), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(pandoc, "-f", "fb2", "-t", "markdown", f).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	// (pandoc's FB2 reader skips tables, its own too)
	for _, want := range []string{"Introduction", "Acme & Co", "Twelve people", "The second note",
		"The first note", "fmt.Println", "nested", "Second chapter", "~~struck~~", "![A dot](dot.png)"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("pandoc's reading lacks %q:\n%s", want, out)
		}
	}
}

// TestReadPandoc reads a book pandoc wrote (made once from
// testdata/pandoc.md: `pandoc -s pandoc.md -t fb2 -o pandoc.fb2`).
func TestReadPandoc(t *testing.T) {
	data, err := os.ReadFile("testdata/pandoc.fb2")
	if err != nil {
		t.Fatal(err)
	}
	b, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if b.Meta.Title != "Fixture" || b.Meta.Author != "Pandoc Writer" || b.Meta.Lang != "en" {
		t.Errorf("meta %+v", b.Meta)
	}
	for _, want := range []string{"# Chapter one\n", "_emphasis_", "*strong*", "note.[^1]", "{-gone-}",
		"> Quoted.", "| a | b |", "[a link](https://example.org)", "## Section", "# Chapter two",
		"[^1]: A note.", "[^2]: Another note.", "![A dot](assets/"} {
		if !strings.Contains(b.Content, want) {
			t.Errorf("lacks %q:\n%s", want, b.Content)
		}
	}
	if len(b.Files) != 1 {
		t.Errorf("pictures: %d", len(b.Files))
	}
}

func TestWindows1251(t *testing.T) {
	// "Привет" in windows-1251
	data := append([]byte(`<?xml version="1.0" encoding="windows-1251"?><FictionBook xmlns="`+NS+`"><body><section><p>`),
		0xcf, 0xf0, 0xe8, 0xe2, 0xe5, 0xf2)
	data = append(data, []byte(`</p></section></body></FictionBook>`)...)
	b, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(b.Content) != "Привет" {
		t.Errorf("%q", b.Content)
	}
}

func TestListNumbers(t *testing.T) {
	data := []byte(`<FictionBook xmlns="` + NS + `"><body><section><p>1. one</p><p>2. two</p><p>5. five</p></section></body></FictionBook>`)
	b, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.Content, "1. one\n2. two") || !strings.Contains(b.Content, "5. five") {
		t.Errorf("%s", b.Content)
	}
}
