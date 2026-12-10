package odf

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/check"
	"github.com/LaPingvino/inquire/edit"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/internal/office/officetest"
	"github.com/LaPingvino/inquire/layout"
)

// headed is a small ODT whose first page has a master of its own (a
// header with a logo set as a character and a line of text, a footer)
// and whose other pages go on with a master that has a header only.
func headed(t *testing.T) []byte {
	png := officetest.PNG(40, 20)
	content := `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content ` + rootNS + `>
  <office:automatic-styles>
    <style:style style:name="P1" style:family="paragraph" style:parent-style-name="Standard" style:master-page-name="First_20_Page"/>
  </office:automatic-styles>
  <office:body>
    <office:text>
      <text:p text:style-name="P1">The first paragraph.</text:p>
      <text:p text:style-name="Standard">The second.</text:p>
    </office:text>
  </office:body>
</office:document-content>`
	styles := `<?xml version="1.0" encoding="UTF-8"?>
<office:document-styles ` + rootNS + `><office:styles>
<style:style style:name="Standard" style:family="paragraph"><style:text-properties fo:font-size="11pt"/></style:style>
</office:styles>
<office:automatic-styles>
<style:page-layout style:name="pm1"><style:page-layout-properties fo:page-width="21cm" fo:page-height="29.7cm" fo:margin-top="2cm" fo:margin-bottom="2cm" fo:margin-left="2cm" fo:margin-right="2cm"/><style:header-style><style:header-footer-properties fo:min-height="1cm" fo:margin-bottom="0.5cm"/></style:header-style><style:footer-style><style:header-footer-properties fo:min-height="0cm" fo:margin-top="0.4cm"/></style:footer-style></style:page-layout>
</office:automatic-styles>
<office:master-styles>
<style:master-page style:name="Standard" style:page-layout-name="pm1"><style:header><text:p text:style-name="Standard">Running head</text:p></style:header></style:master-page>
<style:master-page style:name="First_20_Page" style:display-name="First Page" style:page-layout-name="pm1" style:next-style-name="Standard"><style:header><text:p text:style-name="Standard"><draw:frame draw:name="Logo box" text:anchor-type="as-char" svg:width="3cm" draw:z-index="1"><draw:text-box fo:min-height="1cm"><text:p text:style-name="Standard"><draw:frame draw:name="Logo" text:anchor-type="as-char" svg:width="1cm" svg:height="0.5cm"><draw:image xlink:href="Pictures/logo.png" xlink:type="simple" xlink:show="embed" xlink:actuate="onLoad"/></draw:frame></text:p><text:p text:style-name="Standard">Town Hall</text:p></draw:text-box></draw:frame></text:p><text:p text:style-name="Standard">Issue 4, May</text:p></style:header><style:footer><text:p text:style-name="Standard">Editor: A. Writer</text:p></style:footer></style:master-page>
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

func TestHeadersImport(t *testing.T) {
	b, err := Read(headed(t), Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"::: {#Header_First frame=Header_First}\n::: {#Logo_box frame=Logo_box}\n",
		"Town Hall\n:::\n\n",
		"Issue 4, May\n:::",
		"::: {#Footer_First frame=Footer_First}\n",
		"::: {#Header frame=Header}\n",
	} {
		if !strings.Contains(b.Content, want) {
			t.Errorf("content lacks\n%s\nin\n%s", want, b.Content)
		}
	}
	h, _ := b.Layout.Anchored("Header_First")
	if h.Anchor != layout.AnchorPage || h.Page != 1 || h.Pages != "" || h.Region != layout.RegionHeader || layout.Cm(h.Y) != "2cm" ||
		layout.Cm(h.W) != "17cm" || !h.Grow || h.Wrap != layout.WrapNone || h.Margin != "0cm 0cm 0.5cm 0cm" {
		t.Errorf("first page's header: %+v", h)
	}
	f, _ := b.Layout.Anchored("Footer_First")
	if f.VPos != "bottom" || f.VRel != "margin" || f.Region != layout.RegionFooter {
		t.Errorf("footer: %+v", f)
	}
	s, _ := b.Layout.Anchored("Header")
	if s.Pages != "after" || s.Page != 1 {
		t.Errorf("the other pages' header: %+v", s)
	}
	logo, _ := b.Layout.Anchored("Logo_box")
	if logo.Anchor != layout.AnchorChar || layout.Cm(logo.W) != "3cm" {
		t.Errorf("logo box: %+v", logo)
	}
}

func TestHeadersUnchangedIsIdentical(t *testing.T) {
	src := headed(t)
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

// An edit to a header is not exported (styles.xml is not patched):
// content.xml and styles.xml stay as they were, and check says so.
func TestHeaderEditIsRefused(t *testing.T) {
	src := headed(t)
	var b *bundle.Bundle
	removed, added, out := edited(t, src, func(bb *bundle.Bundle) {
		if err := edit.Set(bb, "Header_First-p2", "Issue 5, June"); err != nil {
			t.Fatal(err)
		}
		b = bb
	})
	if len(removed)+len(added) != 0 {
		t.Errorf("the body changed:\n%v\n%v", removed, added)
	}
	_, before := officetest.Parts(t, src)
	_, after := officetest.Parts(t, out)
	for _, part := range []string{"content.xml", "styles.xml"} {
		if !bytes.Equal(before[part], after[part]) {
			t.Errorf("%s changed", part)
		}
	}
	found := false
	for _, p := range check.Run(b) {
		if p.Code == "passthrough_lost" && p.Address == "#Header_First" {
			found = true
		}
	}
	if !found {
		t.Error("check does not warn of the header's edit")
	}
}

// A header and footer keep their names through ODT (Muĉjo's 052: they
// came back Header_Standard and Footer_Standard).
func TestHeaderNamesKept(t *testing.T) {
	src := "+++\n[[layout.frames]]\nname = \"Header\"\nanchor = \"page\"\npage = 1\npages = \"all\"\nregion = \"header\"\n\n" +
		"[[layout.frames]]\nname = \"Footer\"\nanchor = \"page\"\npage = 1\npages = \"all\"\nregion = \"footer\"\n+++\n" +
		"::: {frame=Header}\nRunning head\n:::\n\n::: {frame=Footer}\nRunning foot\n:::\n\nBody text.\n"
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := Export(b, &buf); err != nil {
		t.Fatal(err)
	}
	back, err := Read(buf.Bytes(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"{frame=Header}\nRunning head", "{frame=Footer}\nRunning foot"} {
		if !strings.Contains(back.Content, want) {
			t.Errorf("no %q in:\n%s", want, back.Content)
		}
	}
}

// A frame's radius is kept in ODT (draw:corner-radius).
func TestODTFrameRadius(t *testing.T) {
	b, err := bundle.Parse("+++\n[[layout.frames]]\nname = \"box\"\nanchor = \"paragraph\"\nw = \"8cm\"\nh = \"3cm\"\nradius = \"0.5cm\"\nwrap = \"none\"\n+++\n::: {frame=box}\nRounded.\n:::\n")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Export(b, &out); err != nil {
		t.Fatal(err)
	}
	back, err := Read(out.Bytes(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if f, ok := back.Layout.Anchored("box"); !ok || layout.Cm(f.Radius) != "0.5cm" {
		t.Errorf("read back: %+v", f)
	}
}
