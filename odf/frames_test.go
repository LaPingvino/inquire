package odf

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/edit"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/internal/office/officetest"
	"github.com/LaPingvino/inquire/layout"
)

// framed is a small ODT with a frame of each anchor: a text frame on
// the page (a body element of its own, the text wrapping on its left), a
// text frame anchored to a paragraph of text, a picture anchored to a
// paragraph that holds nothing else, a picture set as a character.
func framed(t *testing.T) []byte {
	png := officetest.PNG(40, 20)
	content := `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content ` + rootNS + `>
  <office:automatic-styles>
    <style:style style:name="fr1" style:family="graphic" style:parent-style-name="Frame"><style:graphic-properties style:wrap="left" style:vertical-pos="from-top" style:vertical-rel="page" style:horizontal-pos="from-left" style:horizontal-rel="page" fo:background-color="#e4f2f4" fo:padding="0.15cm" fo:border="0.035cm solid #469fbe"/></style:style>
    <style:style style:name="fr2" style:family="graphic" style:parent-style-name="Frame"><style:graphic-properties style:wrap="none" style:vertical-pos="from-top" style:vertical-rel="paragraph" style:horizontal-pos="center" style:horizontal-rel="paragraph" fo:margin-top="0.2cm" fo:margin-bottom="0.2cm"/></style:style>
    <style:style style:name="fr3" style:family="graphic" style:parent-style-name="Graphics"><style:graphic-properties style:wrap="run-through" style:run-through="background"/></style:style>
  </office:automatic-styles>
  <office:body>
    <office:text>
      <text:sequence-decls><text:sequence-decl text:display-outline-level="0" text:name="Text"/></text:sequence-decls>
      <draw:frame draw:style-name="fr1" draw:name="Sidebar" text:anchor-type="page" text:anchor-page-number="1" svg:x="13.5cm" svg:y="5cm" svg:width="5.5cm" svg:height="12cm" draw:z-index="2"><draw:text-box><text:p text:style-name="Standard">Councillors</text:p><text:p text:style-name="Standard">Ana, Ben and Carl.</text:p></draw:text-box></draw:frame>
      <text:h text:style-name="Heading_20_1" text:outline-level="1">From the chair</text:h>
      <text:p text:style-name="Standard">First paragraph of the article.</text:p>
      <text:p text:style-name="Standard"><draw:frame draw:style-name="fr2" draw:name="Photo frame" text:anchor-type="paragraph" svg:y="0.3cm" svg:width="4.7cm" draw:z-index="3"><draw:text-box fo:min-height="3cm"><text:p text:style-name="Standard"><draw:frame draw:style-name="fr3" draw:name="Pic" text:anchor-type="paragraph" svg:width="4.7cm" svg:height="2.35cm"><draw:image xlink:href="Pictures/bar.png" xlink:type="simple" xlink:show="embed" xlink:actuate="onLoad"/></draw:frame>Photo: Dana</text:p></draw:text-box></draw:frame>Looking and doing</text:p>
      <text:p text:style-name="Standard"><draw:frame draw:style-name="fr3" draw:name="Bar" text:anchor-type="paragraph" svg:x="0cm" svg:y="0cm" svg:width="17cm" svg:height="0.7cm" draw:z-index="0"><draw:image xlink:href="Pictures/bar.png" xlink:type="simple" xlink:show="embed" xlink:actuate="onLoad"/></draw:frame></text:p>
      <text:p text:style-name="Standard">A logo <draw:frame draw:name="Logo" text:anchor-type="as-char" svg:width="1cm" svg:height="0.5cm" draw:z-index="4"><draw:image xlink:href="Pictures/bar.png" xlink:type="simple" xlink:show="embed" xlink:actuate="onLoad"/></draw:frame> in the line.</text:p>
      <text:p text:style-name="Standard">The end.</text:p>
    </office:text>
  </office:body>
</office:document-content>`
	styles := `<?xml version="1.0" encoding="UTF-8"?>
<office:document-styles ` + rootNS + `><office:styles>
<style:style style:name="Standard" style:family="paragraph"><style:text-properties fo:font-size="11pt"/></style:style>
<style:style style:name="Heading_20_1" style:display-name="Heading 1" style:family="paragraph" style:parent-style-name="Standard" style:default-outline-level="1"><style:text-properties fo:font-size="16pt" fo:font-weight="bold"/></style:style>
<style:style style:name="Frame" style:family="graphic"><style:graphic-properties style:wrap="parallel"/></style:style>
<style:style style:name="Graphics" style:family="graphic"><style:graphic-properties style:wrap="none"/></style:style>
</office:styles></office:document-styles>`
	manifest := `<?xml version="1.0" encoding="UTF-8"?>
<manifest:manifest xmlns:manifest="` + Manifest + `" manifest:version="1.3"><manifest:file-entry manifest:full-path="/" manifest:media-type="` + mimeODT + `"/><manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/><manifest:file-entry manifest:full-path="styles.xml" manifest:media-type="text/xml"/><manifest:file-entry manifest:full-path="Pictures/bar.png" manifest:media-type="image/png"/></manifest:manifest>`
	return officetest.Zip(t, true,
		office.Part{Name: "mimetype", Data: []byte(mimeODT)},
		office.Part{Name: "content.xml", Data: []byte(content)},
		office.Part{Name: "styles.xml", Data: []byte(styles)},
		office.Part{Name: "Pictures/bar.png", Data: png},
		office.Part{Name: "META-INF/manifest.xml", Data: []byte(manifest)})
}

func TestFramesImport(t *testing.T) {
	b, err := Read(framed(t), Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"::: {#Sidebar frame=Sidebar}\n{#Sidebar-p1}\nCouncillors\n\n{#Sidebar-p2}\nAna, Ben and Carl.\n:::",
		"::: {#Photo_frame frame=Photo_frame}\n{#Photo_frame-p1}\n![](assets/bar.png){width=4.7cm anchor=paragraph x=0cm y=0cm wrap=through}Photo: Dana\n:::\n\n{#p4}\nLooking and doing",
		"{#Bar frame=Bar}\n![](assets/bar.png)",
		"A logo ![](assets/bar.png){width=1cm} in the line.",
	} {
		if !strings.Contains(b.Content, want) {
			t.Errorf("content lacks\n%s\nin\n%s", want, b.Content)
		}
	}
	side, ok := b.Layout.Anchored("Sidebar")
	if !ok || side.Anchor != layout.AnchorPage || side.Page != 1 || side.Wrap != layout.WrapLeft || layout.Cm(side.X) != "13.5cm" ||
		side.Background != "#e4f2f4" || side.Border != "0.035cm #469fbe" || side.Z != 2 {
		t.Errorf("Sidebar: %+v", side)
	}
	photo, _ := b.Layout.Anchored("Photo_frame")
	if photo.Anchor != layout.AnchorParagraph || photo.HPos != "center" || !photo.Grow || layout.Cm(photo.H) != "3cm" || photo.Wrap != layout.WrapNone {
		t.Errorf("Photo frame: %+v", photo)
	}
	if bar, _ := b.Layout.Anchored("Bar"); bar.Wrap != layout.WrapThrough || layout.Cm(bar.W) != "17cm" || bar.Z >= 0 { // behind the text
		t.Errorf("Bar: %+v", bar)
	}
	if _, ok := b.Layout.Anchored("Logo"); ok {
		t.Error("a picture set as a character became a frame")
	}
}

func TestFramesUnchangedIsIdentical(t *testing.T) {
	src := framed(t)
	b, err := Read(src, Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := Export(b, &buf); err != nil {
		t.Fatal(err)
	}
	officetest.SameParts(t, src, buf.Bytes())
	// and through the bundle zipped and read again, as a user keeps it
	var z bytes.Buffer
	if err := b.WriteZip(&z); err != nil {
		t.Fatal(err)
	}
	b2, err := bundle.ReadZip(bytes.NewReader(z.Bytes()), int64(z.Len()))
	if err != nil {
		t.Fatal(err)
	}
	buf.Reset()
	if err := Export(b2, &buf); err != nil {
		t.Fatal(err)
	}
	officetest.SameParts(t, src, buf.Bytes())
}

// changed is the one element of the body that changed and what it
// became.
func changed(t *testing.T, removed, added []string) (string, string) {
	t.Helper()
	if len(removed) != 1 || len(added) != 1 {
		t.Fatalf("removed %d, added %d:\n%v\n%v", len(removed), len(added), removed, added)
	}
	return removed[0], added[0]
}

func TestFrameEditChangesItsText(t *testing.T) {
	src := framed(t)
	t.Run("page frame", func(t *testing.T) {
		removed, added, _ := edited(t, src, func(b *bundle.Bundle) {
			if err := edit.Set(b, "Sidebar-p2", "Ana, Ben, Carl and Dana."); err != nil {
				t.Fatal(err)
			}
		})
		was, is := changed(t, removed, added)
		if strings.Replace(was, "Ana, Ben and Carl.", "Ana, Ben, Carl and Dana.", 1) != is {
			t.Errorf("more than the paragraph changed:\n%s\n%s", was, is)
		}
	})
	t.Run("frame in a paragraph", func(t *testing.T) {
		removed, added, _ := edited(t, src, func(b *bundle.Bundle) {
			if err := edit.Set(b, "Photo_frame-p1", "![](assets/bar.png){width=4.7cm anchor=paragraph x=0cm y=0cm wrap=through}Photo: Dana Smith"); err != nil {
				t.Fatal(err)
			}
		})
		was, is := changed(t, removed, added)
		if strings.Replace(was, "Photo: Dana<", "Photo: Dana Smith<", 1) != is {
			t.Errorf("more than the caption changed:\n%s\n%s", was, is)
		}
	})
	t.Run("the frame's host", func(t *testing.T) {
		removed, added, _ := edited(t, src, func(b *bundle.Bundle) {
			if err := edit.Set(b, "p4", "Looking and doing, again"); err != nil {
				t.Fatal(err)
			}
		})
		was, is := changed(t, removed, added)
		if strings.Replace(was, "Looking and doing<", "Looking and doing, again<", 1) != is {
			t.Errorf("the host lost its frame or more:\n%s\n%s", was, is)
		}
	})
	t.Run("frame and host", func(t *testing.T) {
		removed, added, _ := edited(t, src, func(b *bundle.Bundle) {
			if err := edit.Set(b, "Photo_frame-p1", "![](assets/bar.png){width=4.7cm anchor=paragraph x=0cm y=0cm wrap=through}Photo: Dana Smith"); err != nil {
				t.Fatal(err)
			}
			if err := edit.Set(b, "p4", "Looking and doing, again"); err != nil {
				t.Fatal(err)
			}
		})
		was, is := changed(t, removed, added)
		want := strings.Replace(strings.Replace(was, "Photo: Dana<", "Photo: Dana Smith<", 1), "Looking and doing<", "Looking and doing, again<", 1)
		if want != is {
			t.Errorf("frame and host edited:\n%s\n%s", was, is)
		}
	})
	t.Run("deleted", func(t *testing.T) {
		removed, added, _ := edited(t, src, func(b *bundle.Bundle) {
			if err := edit.Delete(b, "Photo_frame"); err != nil {
				t.Fatal(err)
			}
		})
		was, is := changed(t, removed, added)
		if strings.Contains(is, "draw:frame") || !strings.Contains(was, "draw:frame") || !strings.Contains(is, "Looking and doing") {
			t.Errorf("frame not dropped from its host:\n%s\n%s", was, is)
		}
	})
}

func TestFramesFresh(t *testing.T) {
	b, err := Read(framed(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	b.Layout.Page.Columns, b.Layout.Page.ColumnGap = 2, 12
	out := export(t, b)
	b2, err := Read(out, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Sidebar", "Photo_frame", "Bar"} {
		f1, _ := b.Layout.Anchored(name)
		f2, ok := b2.Layout.Anchored(name)
		if !ok || f1.Anchor != f2.Anchor || f1.Wrap != f2.Wrap || layout.Cm(f1.W) != layout.Cm(f2.W) || f1.HPos != f2.HPos {
			t.Errorf("%s: %+v, read back %+v", name, f1, f2)
		}
	}
	if b2.Layout.Page.Columns != 2 || layout.Cm(b2.Layout.Page.ColumnGap) != layout.Cm(12) {
		t.Errorf("columns read back: %+v", b2.Layout.Page)
	}
	if b.Content != b2.Content {
		t.Errorf("content changed:\n%s\n---\n%s", b.Content, b2.Content)
	}
}
