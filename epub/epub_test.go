package epub

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"io"
	"os"
	"os/exec"
	"path"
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

func wellFormed(t *testing.T, name string, data []byte) {
	t.Helper()
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = true
	for {
		_, err := d.Token()
		if err == io.EOF {
			return
		}
		if err != nil {
			t.Errorf("%s not well-formed: %v", name, err)
			return
		}
	}
}

// TestStructure checks the container: epubcheck is not available here,
// so the rules it would check first are checked by hand.
func TestStructure(t *testing.T) {
	data := write(t)
	// mimetype: the first entry, stored, no data descriptor, no extra field
	if string(data[30:38]) != "mimetype" || string(data[38:58]) != MediaType {
		t.Fatalf("mimetype is not first: %q", data[30:58])
	}
	if flags := binary.LittleEndian.Uint16(data[6:8]); flags&0x8 != 0 {
		t.Error("mimetype has a data descriptor")
	}
	if method := binary.LittleEndian.Uint16(data[8:10]); method != 0 {
		t.Error("mimetype is compressed")
	}
	if extra := binary.LittleEndian.Uint16(data[28:30]); extra != 0 {
		t.Error("mimetype has an extra field")
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, f := range z.File {
		rc, _ := f.Open()
		files[f.Name], _ = io.ReadAll(rc)
		rc.Close()
	}
	for name, d := range files {
		switch path.Ext(name) {
		case ".xml", ".xhtml", ".opf", ".ncx":
			wellFormed(t, name, d)
		}
	}
	var c container
	if err := xml.Unmarshal(files["META-INF/container.xml"], &c); err != nil || len(c.Rootfiles) != 1 {
		t.Fatalf("container: %v", err)
	}
	opfPath := c.Rootfiles[0].FullPath
	var p pkg
	if err := xml.Unmarshal(files[opfPath], &p); err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	nav := false
	for _, it := range p.Items {
		ids[it.ID] = true
		if files[path.Join(path.Dir(opfPath), it.Href)] == nil {
			t.Errorf("manifest item %s missing", it.Href)
		}
		nav = nav || it.Properties == "nav"
	}
	if !nav {
		t.Error("no nav document")
	}
	for _, ref := range p.Spine {
		if !ids[ref.IDRef] {
			t.Errorf("spine refers to %s: not in the manifest", ref.IDRef)
		}
	}
	if len(p.Spine) != 2 {
		t.Errorf("chapters: %d", len(p.Spine))
	}
	opf := string(files[opfPath])
	for _, want := range []string{"<dc:title>Sample book</dc:title>", "<dc:creator id=\"creator\">Ana Autora</dc:creator>",
		"<dc:language>en</dc:language>", `<meta property="dcterms:modified">2026-12-09T00:00:00Z</meta>`,
		`<dc:identifier id="bookid">urn:uuid:`, `media-type="image/png"`} {
		if !strings.Contains(opf, want) {
			t.Errorf("opf lacks %q", want)
		}
	}
	ch1, ch2 := string(files["EPUB/ch001.xhtml"]), string(files["EPUB/ch002.xhtml"])
	for _, want := range []string{`epub:type="noteref"`, `<aside id="fn-one" class="footnote" epub:type="footnote"`,
		`<img src="assets/dot.png" alt="A dot"/>`, `<a href="#budget">`} {
		if !strings.Contains(ch1, want) {
			t.Errorf("chapter 1 lacks %q", want)
		}
	}
	if !strings.Contains(ch2, `<a href="ch001.xhtml#intro">`) || !strings.Contains(ch2, `id="fn-two"`) {
		t.Errorf("chapter 2: cross-chapter link or note:\n%s", ch2)
	}
	navDoc := string(files["EPUB/nav.xhtml"])
	if !strings.Contains(navDoc, `<a href="ch001.xhtml#details">Details</a>`) ||
		!strings.Contains(string(files["EPUB/toc.ncx"]), `<content src="ch002.xhtml"/>`) {
		t.Errorf("toc:\n%s", navDoc)
	}
	if !bytes.Equal(write(t), data) {
		t.Error("writing twice gives different books")
	}
}

func TestRoundTrip(t *testing.T) {
	data := write(t)
	b, err := Read(bytes.NewReader(data), int64(len(data)))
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
	if !bytes.Equal(b.Files["assets/dot.png"], ebooktest.Dot()) {
		t.Errorf("picture missing: %s", b.Content)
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
	f := filepath.Join(t.TempDir(), "s.epub")
	if err := os.WriteFile(f, write(t), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(pandoc, "-f", "epub", "-t", "markdown", f).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for _, want := range []string{"Introduction", "Acme & Co", "Twelve people", "Pilot", "The second note",
		"The first note", "fmt.Println", "nested", "Second chapter", "dot.png"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("pandoc's reading lacks %q:\n%s", want, out)
		}
	}
}

// TestReadPandoc reads books pandoc wrote (made once from
// testdata/pandoc.md: `pandoc -s pandoc.md -t epub3 -o pandoc3.epub`,
// and -t epub2).
func TestReadPandoc(t *testing.T) {
	for _, name := range []string{"pandoc3.epub", "pandoc2.epub"} {
		data, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		b, err := Read(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if b.Meta.Title != "Fixture" || b.Meta.Author != "Pandoc Writer" || b.Meta.Lang != "en" {
			t.Errorf("%s: meta %+v", name, b.Meta)
		}
		for _, want := range []string{"# Chapter one\n", "_emphasis_", "*strong*", "note.[^1]", "{-gone-}",
			"- item one", "> Quoted.", "| a | b |", "[a link](https://example.org)", "![A dot](assets/file0.png)",
			"## Section {#sec}", "[back](#sec)", "# Chapter two", "[the section](#sec)", "again.[^1-2]",
			"[^1]: A note.", "[^1-2]: Another note."} {
			if !strings.Contains(b.Content, want) {
				t.Errorf("%s lacks %q:\n%s", name, want, b.Content)
			}
		}
		if strings.Contains(b.Content, "Pandoc Writer") || strings.Count(b.Content, "A dot") != 1 {
			t.Errorf("%s: title page or caption repeated:\n%s", name, b.Content)
		}
		if !bytes.Equal(b.Files["assets/file0.png"], ebooktest.Dot()) {
			t.Errorf("%s: picture", name)
		}
	}
}

// TestPicturesAndCover: a picture outside assets/ (as a single .dj file
// loads one) is carried; a file named cover.* is the cover and reads back.
func TestPicturesAndCover(t *testing.T) {
	b := ebooktest.Sample()
	b.Content = strings.Replace(b.Content, "assets/dot.png", "pic.png", 1)
	b.Reparse()
	b.Files["pic.png"] = b.Files["assets/dot.png"]
	delete(b.Files, "assets/dot.png")
	b.Files["../evil.png"] = ebooktest.Dot()
	b.Content += "\n![Evil](../evil.png)\n"
	b.Reparse()
	b.Files["assets/cover.png"] = ebooktest.Dot()
	var buf bytes.Buffer
	if err := Write(b, &buf, Options{}); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	var opf, ch string
	for _, f := range z.File {
		names[f.Name] = true
		rc, _ := f.Open()
		data, _ := io.ReadAll(rc)
		rc.Close()
		switch f.Name {
		case "EPUB/content.opf":
			opf = string(data)
		case "EPUB/ch001.xhtml":
			ch = string(data)
		}
	}
	if !names["EPUB/pic.png"] || !names["EPUB/assets/evil.png"] || names["evil.png"] {
		t.Errorf("files: %v", names)
	}
	if !strings.Contains(ch, `src="pic.png"`) {
		t.Error("picture's src")
	}
	if !strings.Contains(opf, `href="pic.png"`) || !strings.Contains(opf, `properties="cover-image"`) ||
		!strings.Contains(opf, `<meta name="cover" content="i-assets_cover.png"/>`) {
		t.Errorf("opf:\n%s", opf)
	}
	back, err := Read(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if back.Files["assets/cover.png"] == nil || back.Files["assets/pic.png"] == nil {
		t.Errorf("read back: %v", keys(back.Files))
	}
}

func keys(m map[string][]byte) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}
