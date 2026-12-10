package epub

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

func epubOf(t *testing.T, files map[string]string, spine []string) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	add := func(name, data string) {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	add("mimetype", "application/epub+zip")
	add("META-INF/container.xml", `<?xml version="1.0"?><container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`)
	var items, refs strings.Builder
	for i, name := range spine {
		mt := "application/xhtml+xml"
		if strings.HasSuffix(name, ".svg") {
			mt = "image/svg+xml"
		}
		id := "i" + string(rune('a'+i))
		items.WriteString(`<item id="` + id + `" href="` + name + `" media-type="` + mt + `"/>`)
		refs.WriteString(`<itemref idref="` + id + `"/>`)
	}
	add("OEBPS/content.opf", `<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>T</dc:title></metadata><manifest>`+
		items.String()+`</manifest><spine>`+refs.String()+`</spine></package>`)
	for name, data := range files {
		add("OEBPS/"+name, data)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func page(body string) string {
	return `<?xml version="1.0"?><html xmlns="http://www.w3.org/1999/xhtml"><head><title>p</title></head><body>` + body + `</body></html>`
}

// A link to a spine page without a fragment points to the page's first
// block; an SVG spine item is a picture page.
func TestReadSpineLinksAndSVG(t *testing.T) {
	data := epubOf(t, map[string]string{
		"a.xhtml": page(`<p>Go to <a href="b.xhtml">the next page</a>.</p>`),
		"b.xhtml": page(`<p>Plain first paragraph.</p>`),
		"c.svg":   `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><rect width="10" height="10"/></svg>`,
	}, []string{"a.xhtml", "b.xhtml", "c.svg"})
	b, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"[the next page](#b)", "{#b}\nPlain first paragraph.", "![](assets/c.svg)"} {
		if !strings.Contains(b.Content, want) {
			t.Errorf("missing %q in\n%s", want, b.Content)
		}
	}
	if _, ok := b.Files["assets/c.svg"]; !ok {
		t.Errorf("files %v", keys(b.Files))
	}
}

// A link to a page that reads as nothing (a title page) goes to the next
// page's first block.
func TestReadLinkToEmptyPage(t *testing.T) {
	data := epubOf(t, map[string]string{
		"a.xhtml": page(`<p>See <a href="t.xhtml">the title</a> and <a href="b.xhtml">b</a>.</p>`),
		"t.xhtml": page(`<div epub:type="titlepage"><p>Title</p></div>`),
		"b.xhtml": page(`<p>After.</p>`),
	}, []string{"a.xhtml", "t.xhtml", "b.xhtml"})
	b, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.Content, "[the title](#t) and [b](#t)") || !strings.Contains(b.Content, "{#t}\nAfter.") {
		t.Errorf("content:\n%s", b.Content)
	}
}
