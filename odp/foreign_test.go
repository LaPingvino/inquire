package odp

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

const foreignNS = `xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" ` +
	`xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" ` +
	`xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0" xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0" ` +
	`xmlns:xlink="http://www.w3.org/1999/xlink" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:meta="urn:oasis:names:tc:opendocument:xmlns:meta:1.0" ` +
	`xmlns:presentation="urn:oasis:names:tc:opendocument:xmlns:presentation:1.0" xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0" office:version="1.3"`

// foreignContent is a LibreOffice-like content.xml: automatic styles for
// bold and italic, an outline placeholder with a list that goes a level
// down LibreOffice's way, notes, a picture, a footer, an empty
// placeholder and a custom shape with text.
const foreignContent = `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content ` + foreignNS + `><office:automatic-styles>` +
	`<style:style style:name="dp1" style:family="drawing-page"/>` +
	`<style:style style:name="pr1" style:family="presentation" style:parent-style-name="Title_20_and_20_Content-title"/>` +
	`<style:style style:name="P1" style:family="paragraph"><style:paragraph-properties fo:text-align="start"/></style:style>` +
	`<style:style style:name="T1" style:family="text"><style:text-properties fo:font-weight="bold" style:font-weight-asian="bold"/></style:style>` +
	`<style:style style:name="T2" style:family="text"><style:text-properties fo:font-style="italic"/></style:style>` +
	`<text:list-style style:name="L1"><text:list-level-style-bullet text:level="1" text:bullet-char="●"/><text:list-level-style-bullet text:level="2" text:bullet-char="–"/></text:list-style>` +
	`</office:automatic-styles><office:body><office:presentation>` +
	`<draw:page draw:name="Opening" draw:style-name="dp1" draw:master-page-name="Title_20_Slide">` +
	`<draw:frame draw:name="Title 1" presentation:style-name="pr1" svg:width="20cm" svg:height="3cm" svg:x="2cm" svg:y="4cm" presentation:class="title"><draw:text-box><text:p text:style-name="P1">Foreign deck</text:p></draw:text-box></draw:frame>` +
	`<draw:frame draw:name="Subtitle 2" svg:width="20cm" svg:height="3cm" svg:x="2cm" svg:y="8cm" presentation:class="subtitle"><draw:text-box><text:p>Subtitle line</text:p></draw:text-box></draw:frame>` +
	`<draw:frame draw:name="Footer 3" svg:width="8cm" svg:height="1cm" svg:x="10cm" svg:y="14cm" presentation:class="footer"><draw:text-box><text:p>Company footer</text:p></draw:text-box></draw:frame>` +
	`<presentation:notes draw:style-name="dp1"><draw:frame svg:width="17cm" svg:height="12cm" svg:x="2cm" svg:y="13cm" presentation:class="notes" presentation:placeholder="true"><draw:text-box/></draw:frame></presentation:notes>` +
	`</draw:page>` +
	`<draw:page draw:name="Second page" draw:style-name="dp1" draw:master-page-name="Title_20_and_20_Content">` +
	`<draw:frame draw:name="Title 1" presentation:style-name="pr1" svg:width="20cm" svg:height="2cm" svg:x="1cm" svg:y="1cm" presentation:class="title"><draw:text-box><text:p>Second</text:p></draw:text-box></draw:frame>` +
	`<draw:frame draw:name="Content 2" svg:width="20cm" svg:height="8cm" svg:x="1cm" svg:y="4cm" presentation:class="outline">` +
	`<draw:text-box><text:list text:style-name="L1"><text:list-item><text:p>First <text:span text:style-name="T1">bold</text:span></text:p></text:list-item>` +
	`<text:list-item><text:list><text:list-item><text:p>Nested</text:p></text:list-item></text:list></text:list-item></text:list>` +
	`<text:p text:style-name="P1">A plain paragraph</text:p><text:p/></draw:text-box></draw:frame>` +
	`<draw:frame draw:name="Picture 3" svg:width="4cm" svg:height="2cm" svg:x="16cm" svg:y="10cm"><draw:image xlink:href="Pictures/logo.png" xlink:type="simple" xlink:show="embed" xlink:actuate="onLoad"><text:p/></draw:image><svg:desc>Logo</svg:desc></draw:frame>` +
	`<presentation:notes draw:style-name="dp1"><draw:page-thumbnail svg:width="14cm" svg:height="8cm" svg:x="3cm" svg:y="2cm" draw:page-number="2" presentation:class="page"/>` +
	`<draw:frame svg:width="17cm" svg:height="12cm" svg:x="2cm" svg:y="13cm" presentation:class="notes"><draw:text-box><text:p>Speak <text:span text:style-name="T2">slowly</text:span>.</text:p></draw:text-box></draw:frame></presentation:notes>` +
	`</draw:page>` +
	`<draw:page draw:name="Third page" draw:style-name="dp1" draw:master-page-name="Title_20_and_20_Content">` +
	`<draw:frame svg:width="20cm" svg:height="2cm" svg:x="1cm" svg:y="1cm" presentation:class="title"><draw:text-box><text:p>Third</text:p></draw:text-box></draw:frame>` +
	`<draw:frame svg:width="20cm" svg:height="8cm" svg:x="1cm" svg:y="4cm" presentation:class="outline" presentation:placeholder="true"><draw:text-box/></draw:frame>` +
	`<draw:custom-shape draw:id="id7" svg:width="5cm" svg:height="3cm" svg:x="2cm" svg:y="5cm"><text:p>Shape text</text:p><draw:enhanced-geometry draw:type="ellipse"/></draw:custom-shape>` +
	`</draw:page>` +
	`<presentation:settings presentation:mouse-visible="false"/></office:presentation></office:body></office:document-content>`

const foreignStyles = `<?xml version="1.0" encoding="UTF-8"?>
<office:document-styles ` + foreignNS + `><office:styles>` +
	`<style:style style:name="Title_20_and_20_Content-title" style:display-name="Title and Content-title" style:family="presentation"/>` +
	`<style:style style:name="Title_20_and_20_Content-outline1" style:display-name="Title and Content-outline1" style:family="presentation"/>` +
	`<style:style style:name="Title_20_and_20_Content-notes" style:display-name="Title and Content-notes" style:family="presentation"/>` +
	`</office:styles><office:automatic-styles>` +
	`<style:page-layout style:name="PM1"><style:page-layout-properties fo:page-width="28cm" fo:page-height="15.75cm"/></style:page-layout>` +
	`<style:style style:name="Mpr1" style:family="presentation"/>` +
	`</office:automatic-styles><office:master-styles>` +
	`<style:master-page style:name="Title_20_Slide" style:display-name="Title Slide" style:page-layout-name="PM1">` +
	`<draw:frame presentation:style-name="Mpr1" svg:width="20cm" svg:height="3cm" svg:x="2cm" svg:y="4cm" presentation:class="title" presentation:placeholder="true"><draw:text-box/></draw:frame>` +
	`<draw:frame svg:width="20cm" svg:height="3cm" svg:x="2cm" svg:y="8cm" presentation:class="subtitle" presentation:placeholder="true"><draw:text-box/></draw:frame>` +
	`</style:master-page>` +
	`<style:master-page style:name="Title_20_and_20_Content" style:page-layout-name="PM1">` +
	`<draw:frame presentation:style-name="Mpr1" svg:width="20cm" svg:height="2cm" svg:x="1cm" svg:y="1cm" presentation:class="title" presentation:placeholder="true"><draw:text-box/></draw:frame>` +
	`<draw:frame svg:width="20cm" svg:height="8cm" svg:x="1cm" svg:y="4cm" presentation:class="outline" presentation:placeholder="true"><draw:text-box/></draw:frame>` +
	`</style:master-page></office:master-styles></office:document-styles>`

const foreignMeta = `<?xml version="1.0" encoding="UTF-8"?>
<office:document-meta ` + foreignNS + `><office:meta><dc:title>Foreign</dc:title><dc:creator>Someone</dc:creator></office:meta></office:document-meta>`

func foreignODP(t *testing.T) []byte {
	t.Helper()
	return foreignODPWith(t, foreignContent, nil)
}

// foreignODPWith is the foreign deck with another content.xml and more
// parts.
func foreignODPWith(t *testing.T, content string, extra map[string][]byte) []byte {
	t.Helper()
	man := `<?xml version="1.0" encoding="UTF-8"?>
<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0" manifest:version="1.3">` +
		`<manifest:file-entry manifest:full-path="/" manifest:media-type="` + MimeType + `"/>` +
		`<manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/>` +
		`<manifest:file-entry manifest:full-path="styles.xml" manifest:media-type="text/xml"/>` +
		`<manifest:file-entry manifest:full-path="meta.xml" manifest:media-type="text/xml"/>` +
		`<manifest:file-entry manifest:full-path="Pictures/logo.png" manifest:media-type="image/png"/>` +
		`</manifest:manifest>`
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, f := range []struct {
		name string
		data []byte
	}{{"mimetype", []byte(MimeType)}, {"content.xml", []byte(content)}, {"styles.xml", []byte(foreignStyles)},
		{"meta.xml", []byte(foreignMeta)}, {"Pictures/logo.png", pngBytes(t)}, {"META-INF/manifest.xml", []byte(man)}} {
		m := zip.Deflate
		if f.name == "mimetype" {
			m = zip.Store
		}
		w, err := z.CreateHeader(&zip.FileHeader{Name: f.name, Method: m})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(f.data); err != nil {
			t.Fatal(err)
		}
	}
	for name, data := range extra {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestReadForeign: a LibreOffice-like deck reads into slides, masters by
// their display names, lists, looks, notes, a picture, a raw block for
// the custom shape, and no footer.
func TestReadForeign(t *testing.T) {
	b, err := Read(foreignODP(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"## Foreign deck {#s1 master=TitleSlide}", "{#s1-1}\nSubtitle line",
		"## Second {#s2 master=TitleAndContent}", "- First *bold*\n  - Nested", "{#s2-2}\nA plain paragraph",
		"![Logo](assets/logo.png)", "::: notes\nSpeak _slowly_.\n:::",
		"## Third {#s3 master=TitleAndContent}", "kind=custom-shape", "Shape text",
	} {
		if !strings.Contains(b.Content, want) {
			t.Errorf("no %q in:\n%s", want, b.Content)
		}
	}
	if strings.Contains(b.Content, "Company footer") {
		t.Errorf("footer read as content:\n%s", b.Content)
	}
	for _, m := range []string{"TitleSlide", "TitleAndContent"} {
		if b.Layout.Masters[m] == nil || len(b.Layout.Masters[m].Frames) != 2 {
			t.Errorf("master %s: %+v\n%s", m, b.Layout.Masters[m], b.LayoutTOML)
		}
	}
	if b.Meta.Title != "Foreign" || b.Meta.Author != "Someone" {
		t.Errorf("meta %+v", b.Meta)
	}
	if b.Files["assets/logo.png"] == nil {
		t.Error("picture not in assets")
	}
}

// A table frame with a preview picture is a table; an object's
// replacement picture gets a name with an extension.
func TestReadTableAndObjectFrames(t *testing.T) {
	content := strings.Replace(foreignContent, `<draw:custom-shape`,
		`<draw:frame svg:width="8cm" svg:height="2cm" svg:x="1cm" svg:y="1cm"><table:table><table:table-column/><table:table-row><table:table-cell><text:p>Cell</text:p></table:table-cell></table:table-row></table:table>`+
			`<draw:image xlink:href="Pictures/TablePreview1.svm"/></draw:frame>`+
			`<draw:frame draw:name="Object 1" svg:width="8cm" svg:height="2cm" svg:x="1cm" svg:y="4cm"><draw:object xlink:href="./Object 1"/><draw:image xlink:href="./ObjectReplacements/Object 1"/></draw:frame>`+
			`<draw:custom-shape`, 1)
	b, err := Read(foreignODPWith(t, content, map[string][]byte{"ObjectReplacements/Object 1": []byte("VCLMTF\x01\x00")}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.Content, "| Cell |") || strings.Contains(b.Content, "![]()") {
		t.Errorf("table frame:\n%s", b.Content)
	}
	if !strings.Contains(b.Content, "(assets/Object-1.svm)") || b.Files["assets/Object-1.svm"] == nil {
		t.Errorf("object picture:\n%s", b.Content)
	}
}
