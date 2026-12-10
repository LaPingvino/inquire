package odf

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/edit"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/internal/office/officetest"
	"github.com/LaPingvino/inquire/style"
)

// masthead is a small newsletter: its default paragraph style in Times
// New Roman 12pt, a header whose first paragraph sets a crest and a logo
// box as characters with tabs between them (the logo box raised by its
// y, a picture anchored inside it, an empty line keeping an 11pt
// span), a title frame as wide as its text, a line of white text spread
// by a centre and a right tab stop; the body's paragraphs with
// automatic styles (direct formatting) and a span in a declared font.
func masthead(t *testing.T) []byte {
	png := officetest.PNG(40, 20)
	content := `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content ` + rootNS + `>
  <office:font-face-decls><style:font-face style:name="Sans1" svg:font-family="Arial" style:font-family-generic="swiss"/></office:font-face-decls>
  <office:automatic-styles>
    <style:style style:name="P1" style:family="paragraph" style:parent-style-name="Body"><style:paragraph-properties fo:text-align="center" fo:line-height="150%"/><style:text-properties fo:font-size="14pt" fo:color="#336699"/></style:style>
    <style:style style:name="P2" style:family="paragraph" style:parent-style-name="Body"/>
    <style:style style:name="T1" style:family="text"><style:text-properties style:font-name="Sans1" fo:font-size="8pt"/></style:style>
  </office:automatic-styles>
  <office:body>
    <office:text>
      <text:p text:style-name="P1">A centred lead in blue.</text:p>
      <text:p text:style-name="P2">Plain body text with <text:span text:style-name="T1">small print</text:span> in it.</text:p>
      <text:p text:style-name="Standard">The default style's paragraph.</text:p>
    </office:text>
  </office:body>
</office:document-content>`
	styles := `<?xml version="1.0" encoding="UTF-8"?>
<office:document-styles ` + rootNS + `>
<office:font-face-decls><style:font-face style:name="Arial" svg:font-family="Arial"/><style:font-face style:name="Times New Roman" svg:font-family="'Times New Roman'"/></office:font-face-decls>
<office:styles>
<style:default-style style:family="paragraph"><style:paragraph-properties style:tab-stop-distance="1.25cm"/><style:text-properties style:font-name="Times New Roman" fo:font-size="12pt"/></style:default-style>
<style:style style:name="Standard" style:family="paragraph"/>
<style:style style:name="Body" style:family="paragraph" style:parent-style-name="Standard"><style:text-properties style:font-name="Arial" fo:font-size="9pt"/></style:style>
<style:style style:name="Header" style:family="paragraph" style:parent-style-name="Standard"><style:paragraph-properties><style:tab-stops><style:tab-stop style:position="8.5cm" style:type="center"/><style:tab-stop style:position="17cm" style:type="right"/></style:tab-stops></style:paragraph-properties></style:style>
<style:style style:name="Frame" style:family="graphic"/>
</office:styles>
<office:automatic-styles>
<style:style style:name="MP1" style:family="paragraph" style:parent-style-name="Header"><style:paragraph-properties><style:tab-stops><style:tab-stop style:position="8.5cm" style:type="center"/><style:tab-stop style:position="16.9cm" style:type="right"/></style:tab-stops></style:paragraph-properties></style:style>
<style:style style:name="MP2" style:family="paragraph" style:parent-style-name="Standard"><style:paragraph-properties fo:text-align="end" fo:line-height="150%"/><style:text-properties style:font-name="Arial" fo:font-size="28pt" fo:font-weight="bold"/></style:style>
<style:style style:name="MP3" style:family="paragraph" style:parent-style-name="Header"><style:text-properties fo:color="#ffffff" fo:font-size="10pt"/></style:style>
<style:style style:name="MT1" style:family="text"><style:text-properties fo:font-size="11pt"/></style:style>
<style:page-layout style:name="pm1"><style:page-layout-properties fo:page-width="21cm" fo:page-height="29.7cm" fo:margin-top="2cm" fo:margin-bottom="2cm" fo:margin-left="2cm" fo:margin-right="2cm"/><style:header-style><style:header-footer-properties fo:min-height="0cm" fo:margin-bottom="0.5cm"/></style:header-style></style:page-layout>
</office:automatic-styles>
<office:master-styles>
<style:master-page style:name="Standard" style:page-layout-name="pm1"><style:header><text:p text:style-name="MP1"><draw:frame draw:style-name="Frame" draw:name="Title box" text:anchor-type="paragraph" svg:x="10cm" svg:y="1.5cm" fo:min-width="1.7cm" draw:z-index="3"><draw:text-box fo:min-height="0.5cm"><text:p text:style-name="MP2">Gazette</text:p></draw:text-box></draw:frame><draw:frame draw:style-name="Frame" draw:name="Crest" text:anchor-type="as-char" svg:width="3cm" draw:z-index="1"><draw:text-box fo:min-height="3cm"><text:p text:style-name="Header">Townsville</text:p></draw:text-box></draw:frame><text:tab/><text:tab/><draw:frame draw:style-name="Frame" draw:name="Logo box" text:anchor-type="as-char" svg:y="-3.5cm" svg:width="6cm" draw:z-index="2"><draw:text-box fo:min-height="3cm"><text:p text:style-name="Header"><draw:frame draw:name="Logo" text:anchor-type="paragraph" svg:x="-1.5cm" svg:y="0cm" svg:width="7.5cm" svg:height="1cm"><draw:image xlink:href="Pictures/logo.png" xlink:type="simple" xlink:show="embed" xlink:actuate="onLoad"/></draw:frame></text:p><text:p text:style-name="MP2"><text:span text:style-name="MT1"/></text:p><text:p text:style-name="MP2"><text:span text:style-name="MT1">example.org</text:span></text:p></draw:text-box></draw:frame></text:p><text:p text:style-name="MP3">Volume 3<text:tab/>Issue 2<text:tab/>May</text:p></style:header></style:master-page>
</office:master-styles></office:document-styles>`
	manifest := `<?xml version="1.0" encoding="UTF-8"?>
<manifest:manifest xmlns:manifest="` + Manifest + `" manifest:version="1.3"><manifest:file-entry manifest:full-path="/" manifest:media-type="` + mimeODT + `"/><manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/><manifest:file-entry manifest:full-path="styles.xml" manifest:media-type="text/xml"/><manifest:file-entry manifest:full-path="Pictures/logo.png" manifest:media-type="image/png"/></manifest:manifest>`
	return officetest.Zip(t, true,
		office.Part{Name: "mimetype", Data: []byte(mimeODT)},
		office.Part{Name: "content.xml", Data: []byte(content)},
		office.Part{Name: "styles.xml", Data: []byte(styles)},
		office.Part{Name: "Pictures/logo.png", Data: png},
		office.Part{Name: "META-INF/manifest.xml", Data: []byte(manifest)})
}

func TestDirectFormattingImport(t *testing.T) {
	b, err := Read(masthead(t), Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"{.Body #p1 size=14pt color=\"#336699\" align=center line-height=150%}\nA centred lead in blue.",
		"{.Body #p2}\nPlain body text with [small print]{font=Arial size=8pt} in it.",
		"{#p3}\nThe default style's paragraph.",
		// the header's first line: its frames where they stand, its tabs
		"{.Header #Header_Standard-p1 tabs=\"8.5cm center; 16.9cm right\"}\n[]{frame=Crest}\t\t[]{frame=Logo_box}",
		// the empty line keeps its span's 11pt
		"{=raw #Logo_box-p2 kind=text:p font=Arial size=11pt bold=true align=right line-height=150%}",
		"![](assets/logo.png){width=7.5cm height=1cm anchor=paragraph x=-1.5cm y=0cm}",
		"{.Header #Header_Standard-p2 size=10pt color=\"#ffffff\"}\nVolume 3\tIssue 2\tMay",
	} {
		if !strings.Contains(b.Content, want) {
			t.Errorf("content lacks\n%s\nin\n%s", want, b.Content)
		}
	}
	// the default paragraph style is Normal, over the document's defaults
	n := b.Styles.Resolve(style.Paragraph, "Normal")
	if n.Font == nil || *n.Font != "Times New Roman" || n.Size == nil || n.Size.Pt() != 12 || n.LineHeight == nil || *n.LineHeight != "100%" ||
		n.SpaceAfter == nil || n.SpaceAfter.Pt() != 0 || n.TabDistance == nil {
		t.Errorf("Normal: %+v", n)
	}
	if h := b.Styles.Get(style.Paragraph, "Header"); h == nil || h.BasedOn != "Normal" || h.Tabs == nil || *h.Tabs != "8.5cm center; 17cm right" {
		t.Errorf("Header: %+v", h)
	}
	title, _ := b.Layout.Anchored("Title_box")
	if !title.FitWidth || title.W.Pt() < 48 || title.W.Pt() > 49 {
		t.Errorf("title box: %+v", title)
	}
	if b.Layout.Page.PageNumbers == nil || *b.Layout.Page.PageNumbers || !b.Layout.Page.SpaceAtTop {
		t.Errorf("page: %+v", b.Layout.Page)
	}
}

func TestDirectFormattingUnchangedIsIdentical(t *testing.T) {
	src := masthead(t)
	b, err := Read(src, Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := Export(b, &buf); err != nil {
		t.Fatal(err)
	}
	officetest.SameParts(t, src, buf.Bytes())
}

// An edit to a paragraph's text keeps its automatic style; an edit to its
// direct formatting writes a new one over its named style.
func TestDirectFormattingEdit(t *testing.T) {
	src := masthead(t)
	removed, added, _ := edited(t, src, func(b *bundle.Bundle) {
		if err := edit.Set(b, "p1", "{.Body size=14pt color=\"#336699\" align=center line-height=150%}\nA new lead."); err != nil {
			t.Fatal(err)
		}
	})
	was, is := changed(t, removed, added)
	if !strings.Contains(is, `text:style-name="P1"`) || strings.Replace(was, "A centred lead in blue.", "A new lead.", 1) != is {
		t.Errorf("the text edit changed more:\n%s\n%s", was, is)
	}
	removed, added, out := edited(t, src, func(b *bundle.Bundle) {
		if err := edit.Set(b, "p1", "{.Body size=16pt}\nA bigger lead."); err != nil {
			t.Fatal(err)
		}
	})
	_, is = changed(t, removed, added)
	if strings.Contains(is, `"P1"`) {
		t.Errorf("a new size kept the old style: %s", is)
	}
	_, parts := officetest.Parts(t, out)
	if c := string(parts["content.xml"]); !strings.Contains(c, `style:parent-style-name="Body"><style:text-properties fo:font-size="16pt"/>`) {
		t.Errorf("no automatic style with the new size:\n%s", c)
	}
}

// A fresh ODT keeps the direct formatting, the tab stops, the frames set
// as characters (where their paragraph marks them) and the frame as wide
// as its text.
func TestDirectFormattingFresh(t *testing.T) {
	b, err := Read(masthead(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	b2, err := Read(export(t, b), Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"size=14pt color=\"#336699\" align=center line-height=150%}\nA centred lead in blue.",
		"[small print]{font=Arial size=8pt}",
		"[]{frame=Crest}\t\t[]{frame=Logo_box}",
		"Volume 3\tIssue 2\tMay",
	} {
		if !strings.Contains(b2.Content, want) {
			t.Errorf("read back lacks\n%s\nin\n%s", want, b2.Content)
		}
	}
	// the header, a frame on the page, before the first paragraph, where
	// office readers look for it
	_, parts := officetest.Parts(t, export(t, b))
	c := string(parts["content.xml"])
	if i, j := strings.Index(c, `text:anchor-type="page"`), strings.Index(c, "A centred lead"); i < 0 || i > j {
		t.Errorf("the page frame does not come first:\n%s", c)
	}
}
