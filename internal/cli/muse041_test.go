package cli

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Muĉjo's findings on 0.4.1: round trips through DOCX and ODT.

// officeTrip converts src (a .dj file or a bundle) to ext (".docx",
// ".odt") and that back to a .dj: the .dj's text and the office file.
func officeTrip(t *testing.T, src, ext string) (dj, office string) {
	t.Helper()
	dir := t.TempDir()
	office = filepath.Join(dir, "out"+ext)
	if _, e, code := run(t, "", "convert", src, office); code != 0 {
		t.Fatalf("convert %s → %s: %s", src, ext, e)
	}
	back := filepath.Join(dir, "back.dj")
	if _, e, code := run(t, "", "convert", office, back); code != 0 {
		t.Fatalf("convert %s → .dj: %s", ext, e)
	}
	data, err := os.ReadFile(back)
	if err != nil {
		t.Fatal(err)
	}
	return string(data), office
}

// part is one part of a zip package.
func part(t *testing.T, pkg, name string) string {
	t.Helper()
	z, err := zip.OpenReader(pkg)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	for _, f := range z.File {
		if f.Name == name {
			r, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			data, _ := io.ReadAll(r)
			return string(data)
		}
	}
	return ""
}

// The document's language goes into DOCX (core.xml's dc:language, the
// default runs' w:lang, the theme fonts' language) and ODT (meta.xml's
// dc:language, the default style's fo:language and fo:country), and
// comes back.
func TestMuseLangRoundTrip(t *testing.T) {
	src := writeDJ(t, "lang.dj", "+++\n[meta]\ntitle = \"Um teste\"\nlang = \"pt-BR\"\n+++\n\nOlá mundo.\n")
	for ext, want := range map[string][]string{
		".docx": {"docProps/core.xml", "<dc:language>pt-BR</dc:language>", "word/styles.xml", `<w:lang w:val="pt-BR"/>`,
			"word/settings.xml", `<w:themeFontLang w:val="pt-BR"/>`},
		".odt": {"meta.xml", "<dc:language>pt-BR</dc:language>", "styles.xml", `fo:language="pt" fo:country="BR"`},
	} {
		dj, pkg := officeTrip(t, src, ext)
		if !strings.Contains(dj, `lang = "pt-BR"`) {
			t.Errorf("%s: the language did not come back:\n%s", ext, dj)
		}
		for i := 0; i < len(want); i += 2 {
			if p := part(t, pkg, want[i]); !strings.Contains(p, want[i+1]) {
				t.Errorf("%s: %s has no %s:\n%s", ext, want[i], want[i+1], p)
			}
		}
	}
}

// A bundle's meta reaches DOCX's core.xml and ODT's meta.xml in every
// bundle form (a folder with data.toml, a folder whose content.dj has
// front matter, a .inq), and the meta a package has no element for comes
// back from custom properties.
func TestMuseBundleMeta(t *testing.T) {
	const meta = "title = \"Folder title\"\nauthor = \"Ana Autora\"\ndate = \"2026-11-30\"\nlang = \"nl\"\nkind = \"document\"\nslide-level = 2\n"
	dir := t.TempDir()
	folder := filepath.Join(dir, "folder")
	front := filepath.Join(dir, "front")
	for _, d := range []string{folder, front} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(p, s string) {
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(folder, "content.dj"), "# Report\n\nText.\n")
	write(filepath.Join(folder, "data.toml"), "[meta]\n"+meta)
	write(filepath.Join(front, "content.dj"), "+++\n[meta]\n"+meta+"+++\n# Report\n\nText.\n")
	inq := filepath.Join(dir, "zipped.inq")
	if _, e, code := run(t, "", "convert", folder, inq); code != 0 {
		t.Fatalf("convert to .inq: %s", e)
	}
	for _, src := range []string{folder, front, inq} {
		for ext, want := range map[string][]string{
			".docx": {"docProps/core.xml", "<dc:title>Folder title</dc:title>", "<dc:creator>Ana Autora</dc:creator>", "2026-11-30"},
			".odt":  {"meta.xml", "<dc:title>Folder title</dc:title>", "<meta:initial-creator>Ana Autora</meta:initial-creator>", "2026-11-30"},
		} {
			dj, pkg := officeTrip(t, src, ext)
			p := part(t, pkg, want[0])
			for _, w := range want[1:] {
				if !strings.Contains(p, w) {
					t.Errorf("%s %s: %s has no %s:\n%s", filepath.Base(src), ext, want[0], w, p)
				}
			}
			for _, line := range strings.Split(strings.TrimSpace(meta), "\n") {
				if !strings.Contains(dj, line) {
					t.Errorf("%s %s: %q did not come back:\n%s", filepath.Base(src), ext, line, dj)
				}
			}
		}
	}
}

// pngFile writes a small picture.
func pngFile(t *testing.T, p string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for i := range img.Pix {
		img.Pix[i] = 0xc0
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A frame's z keeps its sign and order through DOCX (behindDoc) and ODT
// (run-through background, z-index), whatever its wrapping: text frames
// and a picture frame.
func TestMuseFrameZ(t *testing.T) {
	dir := t.TempDir()
	pngFile(t, filepath.Join(dir, "assets", "p.png"))
	frames := map[string]string{"Under": "none", "Deeper": "around", "Left": "left", "Through": "through", "Over": "none", "Pic": "through"}
	z := map[string]int{"Under": -1, "Deeper": -2, "Left": -3, "Through": -4, "Over": 3, "Pic": -5}
	var src strings.Builder
	src.WriteString("+++\n")
	names := []string{"Under", "Deeper", "Left", "Through", "Over", "Pic"}
	for _, n := range names {
		fmt.Fprintf(&src, "[[layout.frames]]\nname = %q\nanchor = \"page\"\npage = 1\nx = \"2cm\"\ny = \"3cm\"\nw = \"5cm\"\nh = \"2cm\"\nwrap = %q\nz = %d\n\n",
			n, frames[n], z[n])
	}
	src.WriteString("+++\n")
	for _, n := range names[:5] {
		fmt.Fprintf(&src, "::: {frame=%s}\nIn %s.\n:::\n\n", n, n)
	}
	src.WriteString("{frame=Pic}\n![](assets/p.png){width=2cm height=2cm}\n\nBody.\n")
	doc := filepath.Join(dir, "z.dj")
	if err := os.WriteFile(doc, []byte(src.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{".docx", ".odt"} {
		dj, _ := officeTrip(t, doc, ext)
		for _, n := range names {
			i := strings.Index(dj, fmt.Sprintf("name = %q", n))
			if i < 0 {
				t.Errorf("%s: frame %s lost:\n%s", ext, n, dj)
				continue
			}
			block := dj[i:]
			if j := strings.Index(block, "[[layout.frames]]"); j > 0 {
				block = block[:j]
			}
			if want := fmt.Sprintf("z = %d\n", z[n]); !strings.Contains(block, want) {
				t.Errorf("%s: frame %s: want %q:\n%s", ext, n, want, block)
			}
		}
	}
}

// A frame's id comes back, the same as its name or not, and a frame
// without one gets none.
func TestMuseFrameIDs(t *testing.T) {
	var src strings.Builder
	src.WriteString("+++\n")
	for _, n := range []string{"DateBox", "Side", "Bare"} {
		fmt.Fprintf(&src, "[[layout.frames]]\nname = %q\nanchor = \"page\"\npage = 1\nx = \"2cm\"\ny = \"3cm\"\nw = \"5cm\"\nh = \"2cm\"\n\n", n)
	}
	src.WriteString("+++\n::: {#DateBox frame=DateBox}\n10 December\n:::\n\n::: {#Other frame=Side}\nSide text\n:::\n\n" +
		"::: {frame=Bare}\nNo id\n:::\n\nBody.\n")
	doc := writeDJ(t, "ids.dj", src.String())
	for _, ext := range []string{".docx", ".odt"} {
		dj, _ := officeTrip(t, doc, ext)
		for _, want := range []string{"::: {#DateBox frame=DateBox}", "::: {#Other frame=Side}", "::: {frame=Bare}"} {
			if !strings.Contains(dj, want) {
				t.Errorf("%s: no %q:\n%s", ext, want, dj)
			}
		}
	}
}

// Only what the document said comes back: page-numbers = false through
// DOCX too, no default page (A4, an inch) and no word-processor page
// settings an InQuire file did not have.
func TestMusePageSettings(t *testing.T) {
	plain := writeDJ(t, "plain.dj", "# Title\n\nText.\n")
	flags := writeDJ(t, "flags.dj", "+++\n[layout.page]\npage-numbers = false\nspace-at-top = true\n+++\n# Title\n\nText.\n")
	for _, ext := range []string{".docx", ".odt"} {
		dj, _ := officeTrip(t, plain, ext)
		for _, no := range []string{"[styles.page]", "[layout.page]", "page-numbers", "space-at-top", "margins", "paper"} {
			if strings.Contains(dj, no) {
				t.Errorf("%s: a plain document came back with %s:\n%s", ext, no, dj)
			}
		}
		dj, _ = officeTrip(t, flags, ext)
		for _, want := range []string{"page-numbers = false", "space-at-top = true"} {
			if !strings.Contains(dj, want) {
				t.Errorf("%s: no %s:\n%s", ext, want, dj)
			}
		}
	}
}

// A layout master's background picture and colour, and layout.toml's
// page size and margins, reach DOCX (sectPr, a behind-text picture in
// the header, the document's background) and ODT (the page layout) and
// come back as the master.
func TestMuseLayoutMaster(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "bun")
	pngFile(t, filepath.Join(dir, "assets", "bg.png"))
	write := func(name, s string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("content.dj", "# Report\n\nBody text.\n")
	write("layout.toml", "[page]\npaper = \"a5\"\nmargins = \"2cm\"\n\n[master.Default]\nimage = \"assets/bg.png\"\nbackground = \"#E4F2F4\"\n")
	for ext, want := range map[string][]string{
		".docx": {"word/document.xml", `<w:pgSz w:w="8391" w:h="11906"/>`, `w:top="1134"`, `<w:headerReference w:type="default"`,
			`<w:background w:color="E4F2F4"/>`, "word/header1.xml", `behindDoc="1"`, `name="inquire:master:Default"`},
		".odt": {"styles.xml", `fo:page-width="419.53pt"`, `fo:margin-top="56.69pt"`, `fo:background-color="#E4F2F4"`,
			`<style:background-image xlink:href="Pictures/bg.png"`},
	} {
		dj, pkg := officeTrip(t, dir, ext)
		p := ""
		for _, w := range want {
			if strings.HasSuffix(w, ".xml") {
				p = part(t, pkg, w)
				continue
			}
			if !strings.Contains(p, w) {
				t.Errorf("%s: no %s", ext, w)
			}
		}
		for _, w := range []string{`paper = "a5"`, `margins = "2cm"`, `background = "#E4F2F4"`, `image = "assets/bg.png"`} {
			if !strings.Contains(dj, w) {
				t.Errorf("%s: %s did not come back:\n%s", ext, w, dj)
			}
		}
	}
}

// A master not named Default comes back under its name, as page 1's.
func TestMuseNamedMaster(t *testing.T) {
	doc := writeDJ(t, "named.dj", "+++\n[layout.master.Cover]\nbackground = \"#112233\"\n\n[[layout.sequence]]\nmaster = \"Cover\"\n+++\n# Report\n")
	for _, ext := range []string{".docx", ".odt"} {
		dj, _ := officeTrip(t, doc, ext)
		for _, w := range []string{`[layout.master."Cover"]`, `background = "#112233"`, `master = "Cover"`} {
			if !strings.Contains(dj, w) {
				t.Errorf("%s: no %s:\n%s", ext, w, dj)
			}
		}
	}
}

// Colours keep their case through DOCX as through ODT.
func TestMuseColourCase(t *testing.T) {
	doc := writeDJ(t, "colour.dj", "+++\n[styles.paragraph.Heading1]\nbased-on = \"Normal\"\ncolor = \"#1F3A5F\"\nbackground = \"#abcDEF\"\n\n"+
		"[[layout.frames]]\nname = \"Box\"\nanchor = \"page\"\npage = 1\nx = \"2cm\"\ny = \"3cm\"\nw = \"5cm\"\nh = \"2cm\"\nbackground = \"#E4f2F4\"\n+++\n"+
		"# Title\n\n::: {frame=Box}\nBoxed\n:::\n")
	for _, ext := range []string{".docx", ".odt"} {
		dj, _ := officeTrip(t, doc, ext)
		for _, w := range []string{`"#1F3A5F"`, `"#abcDEF"`, `"#E4f2F4"`} {
			if !strings.Contains(dj, w) {
				t.Errorf("%s: no %s:\n%s", ext, w, dj)
			}
		}
	}
}

// minimalDocx is a DOCX around a body.
func minimalDocx(t *testing.T, body string, extra ...[2]string) []byte {
	t.Helper()
	const w = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
	doc := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n" + `<w:document xmlns:w="` + w +
		`" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><w:body>` + body + `</w:body></w:document>`
	ct := `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>` +
		`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`
	rels := `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, p := range append([][2]string{{"[Content_Types].xml", ct}, {"_rels/.rels", rels}, {"word/document.xml", doc}}, extra...) {
		f, err := z.Create(p[0])
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.Write([]byte(p[1]))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// What a read cannot model is never dropped in silence: its text stays
// in the .dj as a plain paragraph (unmapped=), and convert and check say
// what was kept so or left out (an object without text). Word's table
// of contents is read as a toc block, its own paragraphs in it.
func TestMuseNothingDroppedSilently(t *testing.T) {
	body := `<w:p><w:r><w:t>Opening.</w:t></w:r></w:p>` +
		`<w:sdt><w:sdtPr><w:docPartObj><w:docPartGallery w:val="Table of Contents"/></w:docPartObj></w:sdtPr><w:sdtContent>` +
		`<w:p><w:r><w:t>Contents</w:t></w:r></w:p></w:sdtContent></w:sdt>` +
		`<w:customXml w:element="note"><w:p><w:r><w:t>Text in a custom element.</w:t></w:r></w:p></w:customXml>` +
		`<w:p><w:r><w:object w:dxaOrig="100" w:dyaOrig="100"/></w:r></w:p>` +
		`<w:p><w:r><w:t>Closing.</w:t></w:r></w:p>`
	dir := t.TempDir()
	in := filepath.Join(dir, "foreign.docx")
	if err := os.WriteFile(in, minimalDocx(t, body), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "foreign.dj")
	_, stderr, code := run(t, "", "convert", in, out)
	if code != 0 {
		t.Fatalf("convert: %s", stderr)
	}
	dj, _ := os.ReadFile(out)
	if !strings.Contains(string(dj), "{unmapped=w:customXml}\nText in a custom element.") {
		t.Errorf("the custom element's text is not in the .dj:\n%s", dj)
	}
	if !strings.Contains(string(dj), "::: toc\nContents\n:::") {
		t.Errorf("the table of contents is not a toc block:\n%s", dj)
	}
	for _, want := range []string{"w:customXml", "embedded object"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("convert does not say %q:\n%s", want, stderr)
		}
	}
	chk, _, _ := run(t, "", "check", out)
	if !strings.Contains(chk, "unmapped") {
		t.Errorf("check of the .dj: %s", chk)
	}
	chk, _, _ = run(t, "", "check", in)
	if !strings.Contains(chk, "raw_text") {
		t.Errorf("check of the .docx: %s", chk)
	}
}

// A Word file's headers and footers (page 1's own too, with a page
// field) read as header and footer frames, and a fresh DOCX or ODT
// writes those as its headers and footers again.
func TestMuseHeadersFooters(t *testing.T) {
	const w = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
	xmlPart := func(el, body string) string {
		return `<?xml version="1.0" encoding="UTF-8"?><w:` + el + ` xmlns:w="` + w + `">` + body + `</w:` + el + `>`
	}
	page := `<w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText> PAGE </w:instrText></w:r>` +
		`<w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r><w:t>1</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r>`
	rel := func(id, typ, target string) string {
		return `<Relationship Id="` + id + `" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/` + typ + `" Target="` + target + `"/>`
	}
	docRels := `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		rel("rId2", "header", "header1.xml") + rel("rId3", "header", "header2.xml") + rel("rId4", "footer", "footer1.xml") + `</Relationships>`
	body := `<w:p><w:r><w:t>Body text.</w:t></w:r></w:p><w:sectPr><w:headerReference w:type="default" r:id="rId2"/>` +
		`<w:headerReference w:type="first" r:id="rId3"/><w:footerReference w:type="default" r:id="rId4"/>` +
		`<w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440" w:header="708" w:footer="708" w:gutter="0"/><w:titlePg/></w:sectPr>`
	data := minimalDocx(t, body, [2]string{"word/_rels/document.xml.rels", docRels},
		[2]string{"word/header1.xml", xmlPart("hdr", `<w:p><w:r><w:t xml:space="preserve">Report header, page </w:t></w:r>`+page+`</w:p>`)},
		[2]string{"word/header2.xml", xmlPart("hdr", `<w:p><w:r><w:t>Cover header</w:t></w:r></w:p>`)},
		[2]string{"word/footer1.xml", xmlPart("ftr", `<w:p><w:r><w:t>Footer text</w:t></w:r></w:p>`)})
	dir := t.TempDir()
	// an even pages' header: no place in the model, and convert says so
	evenBody := strings.Replace(body, `<w:footerReference w:type="default" r:id="rId4"/>`,
		`<w:footerReference w:type="default" r:id="rId4"/><w:headerReference w:type="even" r:id="rId2"/>`, 1)
	even := filepath.Join(dir, "even.docx")
	if err := os.WriteFile(even, minimalDocx(t, evenBody, [2]string{"word/_rels/document.xml.rels", docRels},
		[2]string{"word/header1.xml", xmlPart("hdr", `<w:p><w:r><w:t>Even</w:t></w:r></w:p>`)}), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, e, code := run(t, "", "convert", even, filepath.Join(dir, "even.dj")); code != 0 || !strings.Contains(e, "even pages' header") {
		t.Errorf("the even pages' header not said (%d): %s", code, e)
	}
	in := filepath.Join(dir, "hf.docx")
	if err := os.WriteFile(in, data, 0o644); err != nil {
		t.Fatal(err)
	}
	dj := filepath.Join(dir, "hf.dj")
	if _, e, code := run(t, "", "convert", in, dj); code != 0 {
		t.Fatal(e)
	}
	got, _ := os.ReadFile(dj)
	check := func(what, text string) {
		t.Helper()
		for _, want := range []string{"Report header, page {{page}}", "Cover header", "Footer text", `region = "header"`, `region = "footer"`} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: no %q:\n%s", what, want, text)
			}
		}
		if strings.Count(text, `pages = "after"`) != 2 { // page 1: its own header, no footer
			t.Errorf("%s: page 1's own header and footer:\n%s", what, text)
		}
	}
	check("docx → dj", string(got))
	for _, ext := range []string{".docx", ".odt"} {
		back, pkg := officeTrip(t, dj, ext)
		check(ext, back)
		if ext == ".docx" && !strings.Contains(part(t, pkg, "word/document.xml"), "<w:titlePg/>") {
			t.Error("docx: no titlePg")
		}
	}
	// imported with passthrough: an edit to a header goes into its part,
	// the others stay as they were; so does a translation through XLIFF
	bdir := filepath.Join(dir, "hf")
	if _, e, code := run(t, "", "convert", in, bdir); code != 0 {
		t.Fatal(e)
	}
	content := filepath.Join(bdir, "content.dj")
	c, _ := os.ReadFile(content)
	if err := os.WriteFile(content, []byte(strings.Replace(string(c), "Cover header", "Cover header, edited", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "edited.docx")
	if _, e, code := run(t, "", "convert", bdir, out); code != 0 {
		t.Fatal(e)
	}
	if h := part(t, out, "word/header2.xml"); !strings.Contains(h, "Cover header, edited") {
		t.Errorf("the edit is not in the header part:\n%s", h)
	}
	for _, name := range []string{"word/document.xml", "word/header1.xml", "word/footer1.xml"} {
		if part(t, out, name) != part(t, in, name) {
			t.Errorf("%s changed", name)
		}
	}
	xlf := filepath.Join(dir, "hf.xlf")
	if _, e, code := run(t, "", "convert", in, xlf, "--target-lang", "nl"); code != 0 {
		t.Fatal(e)
	}
	x, _ := os.ReadFile(xlf)
	tr := strings.Replace(string(x), `<source xml:space="preserve">Footer text</source>`,
		`<source xml:space="preserve">Footer text</source><target>Voettekst</target>`, 1)
	if err := os.WriteFile(xlf, []byte(tr), 0o644); err != nil {
		t.Fatal(err)
	}
	nl := filepath.Join(dir, "nl.docx")
	if _, e, code := run(t, "", "merge", xlf, "--like", in, "-o", nl); code != 0 {
		t.Fatal(e)
	}
	if f := part(t, nl, "word/footer1.xml"); !strings.Contains(f, "Voettekst") {
		t.Errorf("the translated footer is not in its part:\n%s\n%s", f, x)
	}
}

// A DrawingML text box without a wp:extent takes its shape's size, and
// a frame without a width goes to ODT as wide as the text area, never 0pt.
func TestMuseBoxWidth(t *testing.T) {
	box := `<w:p><w:r><w:drawing><wp:inline xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing">` +
		`<wp:docPr id="1" name="Box"/><a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">` +
		`<a:graphicData uri="http://schemas.microsoft.com/office/word/2010/wordprocessingShape">` +
		`<wps:wsp xmlns:wps="http://schemas.microsoft.com/office/word/2010/wordprocessingShape"><wps:spPr><a:xfrm><a:off x="0" y="0"/>` +
		`<a:ext cx="1828800" cy="457200"/></a:xfrm></wps:spPr><wps:txbx><w:txbxContent><w:p><w:r><w:t>Boxed words.</w:t></w:r></w:p>` +
		`</w:txbxContent></wps:txbx><wps:bodyPr/></wps:wsp></a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>`
	dir := t.TempDir()
	in := filepath.Join(dir, "box.docx")
	if err := os.WriteFile(in, minimalDocx(t, box), 0o644); err != nil {
		t.Fatal(err)
	}
	dj := filepath.Join(dir, "box.dj")
	if _, e, code := run(t, "", "convert", in, dj); code != 0 {
		t.Fatal(e)
	}
	got, _ := os.ReadFile(dj)
	if !strings.Contains(string(got), `w = "5.08cm"`) || !strings.Contains(string(got), "Boxed words.") {
		t.Errorf("the box's size:\n%s", got)
	}
	src := filepath.Join(dir, "nowidth.dj")
	if err := os.WriteFile(src, []byte("+++\n[[layout.frames]]\nname = \"Note\"\nanchor = \"paragraph\"\n+++\n::: {frame=Note}\nA note.\n:::\n\nText.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	odt := filepath.Join(dir, "nowidth.odt")
	if _, e, code := run(t, "", "convert", src, odt); code != 0 {
		t.Fatal(e)
	}
	if c := part(t, odt, "content.xml"); strings.Contains(c, `svg:width="0pt"`) || !strings.Contains(c, `svg:width="451.28pt"`) {
		t.Errorf("a frame without a width:\n%s", c)
	}
}

// check warns about a bundle's .toml file that is no layer (meta.toml)
// and about [meta] keys that are no metadata.
func TestMuseLayerTraps(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "b")
	files := map[string]string{
		"content.dj": "# Notes\n\nText.\n",
		"meta.toml":  "[meta]\ntitle = \"Lost\"\n",
		"data.toml":  "[meta]\ntitle = \"Kept\"\nsubtitle = \"Odd\"\n",
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for n, c := range files {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	o, e, _ := run(t, "", "check", dir)
	for _, want := range []string{"unknown_layer meta.toml", "unknown_meta data.toml: [meta] subtitle"} {
		if !strings.Contains(o+e, want) {
			t.Errorf("no %q:\n%s%s", want, o, e)
		}
	}
	single := filepath.Join(t.TempDir(), "s.dj")
	if err := os.WriteFile(single, []byte("+++\n[meta]\ntitle = \"T\"\nkeywords = \"x\"\n+++\nText.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	o, e, _ = run(t, "", "check", single)
	if !strings.Contains(o+e, "unknown_meta front matter: [meta] keywords") {
		t.Errorf("front matter:\n%s%s", o, e)
	}
}

// Styles come back from DOCX and ODT with their lengths in readable
// units (valid for check), without the default styles the file carries,
// and a quote in a style of its own keeps it; the second trip is
// byte-stable.
func TestMuseStylesBack(t *testing.T) {
	src := "+++\n[styles.paragraph.Body]\nbased-on = \"Normal\"\nsize = 13\nspace-before = \"1cm\"\nindent-left = \"6pt\"\n" +
		"[styles.paragraph.Pull]\nbased-on = \"Quote\"\nitalic = true\n+++\n{.Body}\nText.\n\n> A plain quote.\n\n{.Pull}\n> A pulled quote.\n\nEnd.\n"
	dir := t.TempDir()
	dj := filepath.Join(dir, "s.dj")
	if err := os.WriteFile(dj, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{".docx", ".odt"} {
		back, _ := officeTrip(t, dj, ext)
		for _, want := range []string{`size = "13pt"`, `space-before = "1cm"`, `indent-left = "6pt"`, "> A plain quote.", "{.Pull}\n> A pulled quote."} {
			if !strings.Contains(back, want) {
				t.Errorf("%s: no %q:\n%s", ext, want, back)
			}
		}
		for _, not := range []string{"[styles.paragraph.Normal]", "[styles.paragraph.Code]", "[styles.paragraph.SlideBody]", "{.Quote}"} {
			if strings.Contains(back, not) {
				t.Errorf("%s: %q:\n%s", ext, not, back)
			}
		}
		once := filepath.Join(dir, "once"+ext+".dj")
		if err := os.WriteFile(once, []byte(back), 0o644); err != nil {
			t.Fatal(err)
		}
		if o, e, code := run(t, "", "check", once); code != 0 || !strings.HasPrefix(o, "ok") {
			t.Errorf("%s: check: %s%s", ext, o, e)
		}
		if twice, _ := officeTrip(t, once, ext); twice != back {
			t.Errorf("%s: second trip differs:\n%s\nfirst:\n%s", ext, twice, back)
		}
	}
}

// Word's bibliography: the sources part reads as data's references
// (cited or not), a CITATION field in its content control as [@key]
// (a page too); a fresh DOCX writes the sources part again.
func TestMuseWordSources(t *testing.T) {
	const b = "http://schemas.openxmlformats.org/officeDocument/2006/bibliography"
	sources := `<?xml version="1.0" encoding="UTF-8"?><b:Sources xmlns:b="` + b + `" xmlns="` + b + `">` +
		`<b:Source><b:Tag>Mar2019</b:Tag><b:SourceType>Book</b:SourceType><b:Author><b:Author><b:NameList>` +
		`<b:Person><b:Last>Marlow</b:Last><b:First>Ines</b:First></b:Person></b:NameList></b:Author></b:Author>` +
		`<b:Title>Rivers of the plain</b:Title><b:Year>2019</b:Year><b:City>Ostrava</b:City><b:Publisher>Lindenhof</b:Publisher></b:Source>` +
		`<b:Source><b:Tag>Pel2021</b:Tag><b:SourceType>JournalArticle</b:SourceType><b:Author><b:Author><b:NameList>` +
		`<b:Person><b:Last>Pellar</b:Last><b:First>Tom</b:First></b:Person></b:NameList></b:Author></b:Author>` +
		`<b:Title>Silt and season</b:Title><b:JournalName>Delta Notes</b:JournalName><b:Year>2021</b:Year></b:Source></b:Sources>`
	cite := func(instr, result string) string {
		return `<w:sdt><w:sdtPr><w:citation/></w:sdtPr><w:sdtContent><w:p><w:r><w:fldChar w:fldCharType="begin"/></w:r>` +
			`<w:r><w:instrText xml:space="preserve"> ` + instr + ` </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r>` +
			`<w:r><w:t>` + result + `</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r></w:p></w:sdtContent></w:sdt>`
	}
	body := `<w:p><w:r><w:t xml:space="preserve">As Marlow showed </w:t></w:r>` + cite(`CITATION Mar2019 \l 1033 \p 12`, "(Marlow, 2019, p. 12)") +
		`<w:r><w:t xml:space="preserve">, and an unknown one </w:t></w:r>` + cite(`CITATION Nobody99 \l 1033`, "(Nobody, 1999)") +
		`<w:r><w:t>.</w:t></w:r></w:p>` +
		// Word's bibliography: a field over two paragraphs, an entry each
		`<w:p><w:r><w:t>Works</w:t></w:r></w:p><w:p><w:r><w:fldChar w:fldCharType="begin"/></w:r>` +
		`<w:r><w:instrText xml:space="preserve"> BIBLIOGRAPHY </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r>` +
		`<w:r><w:t>Marlow, I. (2019). Rivers of the plain.</w:t></w:r></w:p>` +
		`<w:p><w:r><w:t>Pellar, T. (2021). Silt and season.</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r></w:p>` +
		`<w:p><w:r><w:t>After the list.</w:t></w:r></w:p>`
	dir := t.TempDir()
	in := filepath.Join(dir, "src.docx")
	if err := os.WriteFile(in, minimalDocx(t, body, [2]string{"customXml/item1.xml", sources}), 0o644); err != nil {
		t.Fatal(err)
	}
	dj := filepath.Join(dir, "src.dj")
	if _, e, code := run(t, "", "convert", in, dj); code != 0 {
		t.Fatal(e)
	}
	got, _ := os.ReadFile(dj)
	for _, want := range []string{"As Marlow showed [@Mar2019, p. 12], and an unknown one (Nobody, 1999).",
		"[data.references.Mar2019]", `title = "Rivers of the plain"`, `author = "Marlow, Ines"`, "[data.references.Pel2021]", `journal = "Delta Notes"`} {
		if !strings.Contains(string(got), want) {
			t.Errorf("no %q:\n%s", want, got)
		}
	}
	for _, want := range []string{"Works\n\n::: {#refs}\n:::\n\nAfter the list.", `nocite = "@*"`} {
		if !strings.Contains(string(got), want) {
			t.Errorf("Word's bibliography: no %q:\n%s", want, got)
		}
	}
	if strings.Contains(string(got), "Pellar, T. (2021)") {
		t.Errorf("Word's rendered list kept beside the document's:\n%s", got)
	}
	// the document's bibliography in its place: every source once, the uncited too
	txt := filepath.Join(dir, "src.txt")
	if _, e, code := run(t, "", "convert", dj, txt); code != 0 {
		t.Fatal(e)
	}
	tx, _ := os.ReadFile(txt)
	if strings.Count(string(tx), "Rivers of the plain") != 1 || strings.Count(string(tx), "Silt and season") != 1 ||
		strings.Index(string(tx), "Silt and season") > strings.Index(string(tx), "After the list.") {
		t.Errorf("the bibliography:\n%s", tx)
	}
	// with passthrough Word's citations and list stay as they were
	same := filepath.Join(dir, "same.docx")
	if _, e, code := run(t, "", "convert", in, same); code != 0 {
		t.Fatal(e)
	}
	if part(t, same, "word/document.xml") != part(t, in, "word/document.xml") {
		t.Error("an unedited passthrough changed the body")
	}
	if o, e, _ := run(t, "", "check", dj); strings.Contains(o+e, "Mar2019") {
		t.Errorf("check: %s%s", o, e)
	}
	_, pkg := officeTrip(t, dj, ".docx")
	if s := part(t, pkg, "customXml/item1.xml"); !strings.Contains(s, "<b:Tag>Pel2021</b:Tag>") || !strings.Contains(s, "<b:Last>Marlow</b:Last>") {
		t.Errorf("the sources part:\n%s", s)
	}
	back, _ := officeTrip(t, dj, ".docx")
	if !strings.Contains(back, "[data.references.Pel2021]") {
		t.Errorf("the sources do not read back:\n%s", back)
	}
}
