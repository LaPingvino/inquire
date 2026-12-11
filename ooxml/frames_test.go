package ooxml

import (
	"bytes"
	"strconv"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/edit"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/internal/office/officetest"
	"github.com/LaPingvino/inquire/layout"
)

// framedDocx is a small DOCX with a drawing of each kind: a text box
// anchored to a paragraph of text (the shape and its VML fallback, as
// Word writes them), a picture anchored to the page in a paragraph that
// holds nothing else, a picture in the line.
func framedDocx(t *testing.T) []byte {
	png := officetest.PNG(40, 20)
	pic := func(id, name, rid string, cx, cy int) string {
		return `<a:graphic><a:graphicData uri="` + PIC + `"><pic:pic><pic:nvPicPr><pic:cNvPr id="` + id + `" name="` + name + `"/><pic:cNvPicPr/></pic:nvPicPr>` +
			`<pic:blipFill><a:blip r:embed="` + rid + `"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill><pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="` +
			strconv.Itoa(cx) + `" cy="` + strconv.Itoa(cy) + `"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr></pic:pic></a:graphicData></a:graphic>`
	}
	box := `<w:p><w:r><w:t>Councillors</w:t></w:r></w:p><w:p><w:r><w:t>Ana, Ben and Carl.</w:t></w:r></w:p>`
	doc := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="` + W + `" xmlns:r="` + R + `" xmlns:wp="` + WP + `" xmlns:a="` + A + `" xmlns:pic="` + PIC + `" xmlns:mc="` + MC + `" xmlns:wps="` + WPS + `" xmlns:v="` + VML + `" mc:Ignorable="wps">
  <w:body>
    <w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>From the chair</w:t></w:r></w:p>
    <w:p><w:r><mc:AlternateContent><mc:Choice Requires="wps"><w:drawing><wp:anchor distT="0" distB="0" distL="114300" distR="114300" simplePos="0" relativeHeight="3" behindDoc="0" locked="0" layoutInCell="1" allowOverlap="1"><wp:simplePos x="0" y="0"/><wp:positionH relativeFrom="margin"><wp:align>right</wp:align></wp:positionH><wp:positionV relativeFrom="paragraph"><wp:posOffset>127000</wp:posOffset></wp:positionV><wp:extent cx="1980000" cy="1080000"/><wp:effectExtent l="0" t="0" r="0" b="0"/><wp:wrapSquare wrapText="left"/><wp:docPr id="1" name="Sidebar"/><wp:cNvGraphicFramePr/><a:graphic><a:graphicData uri="` + WPS + `"><wps:wsp><wps:cNvSpPr txBox="1"/><wps:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="1980000" cy="1080000"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:solidFill><a:srgbClr val="E4F2F4"/></a:solidFill><a:ln w="12700"><a:solidFill><a:srgbClr val="469FBE"/></a:solidFill></a:ln></wps:spPr><wps:txbx><w:txbxContent>` + box + `</w:txbxContent></wps:txbx><wps:bodyPr><a:spAutoFit/></wps:bodyPr></wps:wsp></a:graphicData></a:graphic></wp:anchor></w:drawing></mc:Choice><mc:Fallback><w:pict><v:rect style="position:absolute;width:155.9pt;height:85pt"><v:textbox><w:txbxContent>` + box + `</w:txbxContent></v:textbox></v:rect></w:pict></mc:Fallback></mc:AlternateContent></w:r><w:r><w:t>First paragraph of the article.</w:t></w:r></w:p>
    <w:p><w:r><w:drawing><wp:anchor distT="0" distB="0" distL="0" distR="0" simplePos="0" relativeHeight="1" behindDoc="1" locked="0" layoutInCell="1" allowOverlap="1"><wp:simplePos x="0" y="0"/><wp:positionH relativeFrom="page"><wp:posOffset>0</wp:posOffset></wp:positionH><wp:positionV relativeFrom="page"><wp:posOffset>2113280</wp:posOffset></wp:positionV><wp:extent cx="7560000" cy="252000"/><wp:effectExtent l="0" t="0" r="0" b="0"/><wp:wrapNone/><wp:docPr id="2" name="Bar"/><wp:cNvGraphicFramePr/>` + pic("2", "bar.png", "rId9", 7560000, 252000) + `</wp:anchor></w:drawing></w:r></w:p>
    <w:p><w:r><w:t xml:space="preserve">A logo </w:t></w:r><w:r><w:drawing><wp:inline distT="0" distB="0" distL="0" distR="0"><wp:extent cx="360000" cy="180000"/><wp:docPr id="3" name="Logo"/>` + pic("3", "bar.png", "rId9", 360000, 180000) + `</wp:inline></w:drawing></w:r><w:r><w:t xml:space="preserve"> in the line.</w:t></w:r></w:p>
    <w:p><w:r><w:t>The end.</w:t></w:r></w:p>
    <w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1134" w:right="1134" w:bottom="1134" w:left="1134" w:header="720" w:footer="720" w:gutter="0"/></w:sectPr>
  </w:body>
</w:document>`
	styles := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:styles xmlns:w="` + W + `"><w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style>
<w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:basedOn w:val="Normal"/><w:pPr><w:outlineLvl w:val="0"/></w:pPr><w:rPr><w:b/><w:sz w:val="32"/></w:rPr></w:style></w:styles>`
	ct := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="` + CT + `"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Default Extension="png" ContentType="image/png"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/><Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/></Types>`
	rootRels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="` + PR + `"><Relationship Id="rId1" Type="` + relDoc + `" Target="word/document.xml"/></Relationships>`
	docRels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="` + PR + `"><Relationship Id="rId1" Type="` + relStyles + `" Target="styles.xml"/><Relationship Id="rId9" Type="` + relImage + `" Target="media/bar.png"/></Relationships>`
	return officetest.Zip(t, false,
		office.Part{Name: "[Content_Types].xml", Data: []byte(ct)},
		office.Part{Name: "_rels/.rels", Data: []byte(rootRels)},
		office.Part{Name: "word/document.xml", Data: []byte(doc)},
		office.Part{Name: "word/_rels/document.xml.rels", Data: []byte(docRels)},
		office.Part{Name: "word/styles.xml", Data: []byte(styles)},
		office.Part{Name: "word/media/bar.png", Data: png})
}

func TestDocxFramesImport(t *testing.T) {
	b, err := Read(framedDocx(t), Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"::: {#Sidebar frame=Sidebar}\n{#Sidebar-p1}\nCouncillors\n\n{#Sidebar-p2}\nAna, Ben and Carl.\n:::\n\n{#p2}\nFirst paragraph of the article.",
		"{#Bar frame=Bar}\n![](assets/bar.png)",
		"A logo ![](assets/bar.png){width=1cm} in the line.",
	} {
		if !strings.Contains(b.Content, want) {
			t.Errorf("content lacks\n%s\nin\n%s", want, b.Content)
		}
	}
	if strings.Count(b.Content, "Councillors") != 1 {
		t.Errorf("text box read twice:\n%s", b.Content)
	}
	side, ok := b.Layout.Anchored("Sidebar")
	if !ok || side.Anchor != layout.AnchorParagraph || side.HPos != "right" || side.HRel != "margin" || layout.Cm(side.Y) != "0.353cm" ||
		layout.Cm(side.W) != "5.5cm" || side.Wrap != layout.WrapLeft || !side.Grow || side.Background != "#E4F2F4" || side.Border != "1pt #469FBE" ||
		layout.CmBox(side.Padding) != "0.127cm 0.254cm" {
		t.Errorf("Sidebar: %+v", side)
	}
	bar, _ := b.Layout.Anchored("Bar")
	if bar.HRel != "page" || bar.VRel != "page" || layout.Cm(bar.Y) != "5.87cm" || bar.Wrap != layout.WrapThrough || bar.Z >= 0 {
		t.Errorf("Bar: %+v", bar)
	}
}

func TestDocxFramesUnchangedIsIdentical(t *testing.T) {
	identical(t, framedDocx(t))
}

func TestDocxFrameEdit(t *testing.T) {
	src := framedDocx(t)
	t.Run("text box", func(t *testing.T) {
		removed, added, _ := edited(t, src, set(t, "#Sidebar-p2", "Ana, Ben, Carl and *Eve*."))
		if len(removed) != 1 || len(added) != 1 {
			t.Fatalf("removed %d, added %d:\n%v\n%v", len(removed), len(added), removed, added)
		}
		if strings.Count(added[0], "Eve") != 2 || strings.Count(added[0], "Councillors") != 2 || !strings.Contains(added[0], "First paragraph") ||
			!strings.Contains(added[0], `<wp:align>right</wp:align>`) || !strings.Contains(added[0], "<v:textbox>") {
			t.Errorf("host paragraph %s", added[0])
		}
	})
	t.Run("host", func(t *testing.T) {
		removed, added, _ := edited(t, src, set(t, "#p2", "A new first paragraph."))
		if len(removed) != 1 || len(added) != 1 || !strings.Contains(added[0], "A new first") || strings.Count(added[0], "Councillors") != 2 {
			t.Fatalf("removed %v\nadded %v", removed, added)
		}
	})
	t.Run("frame and host", func(t *testing.T) {
		removed, added, _ := edited(t, src, func(b *bundle.Bundle) {
			set(t, "#Sidebar-p1", "Members")(b)
			set(t, "#p2", "A new first paragraph.")(b)
		})
		if len(removed) != 1 || len(added) != 1 || !strings.Contains(added[0], "A new first") ||
			strings.Count(added[0], "Members") != 2 || strings.Contains(added[0], "Councillors") {
			t.Fatalf("removed %v\nadded %v", removed, added)
		}
	})
	t.Run("deleted", func(t *testing.T) {
		removed, added, _ := edited(t, src, func(b *bundle.Bundle) {
			if err := edit.Delete(b, "#Bar"); err != nil {
				t.Fatal(err)
			}
		})
		if len(removed) != 1 || len(added) != 1 || strings.Contains(added[0], "drawing") {
			t.Fatalf("removed %v\nadded %v", removed, added)
		}
	})
}

func TestDocxFramesFresh(t *testing.T) {
	b, err := Read(framedDocx(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	b.Layout.Page.Columns, b.Layout.Page.ColumnGap = 2, 12
	var buf bytes.Buffer
	if err := Export(b, &buf); err != nil {
		t.Fatal(err)
	}
	checkPackage(t, buf.Bytes())
	back, err := Read(buf.Bytes(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"::: {frame=Sidebar}\nCouncillors", "{frame=Bar}\n![](assets/", "First paragraph"} {
		if !strings.Contains(back.Content, want) {
			t.Errorf("fresh export reads back without %q:\n%s", want, back.Content)
		}
	}
	if back.Layout.Page.Columns != 2 || layout.Cm(back.Layout.Page.ColumnGap) != layout.Cm(12) {
		t.Errorf("columns read back: %+v", back.Layout.Page)
	}
	side, _ := back.Layout.Anchored("Sidebar")
	if side.HPos != "right" || side.Wrap != layout.WrapLeft || side.Background != "#E4F2F4" {
		t.Errorf("Sidebar back: %+v", side)
	}
}

// A text box whose file gives no size (no wp:extent, no a:xfrm) reads
// as a frame that grows, with no width; written anew it is as wide as
// the column, never a zero-wide box.
func TestDocxFrameWithoutSize(t *testing.T) {
	body := `<w:p><w:r><w:t>Before.</w:t></w:r></w:p><w:p><w:r><w:drawing xmlns:wp="` + WP + `" xmlns:a="` + A + `" xmlns:wps="` + WPS + `">` +
		`<wp:anchor distT="0" distB="0" distL="0" distR="0" simplePos="0" relativeHeight="2" behindDoc="0" locked="0" layoutInCell="1" allowOverlap="1">` +
		`<wp:simplePos x="0" y="0"/><wp:positionH relativeFrom="column"><wp:posOffset>0</wp:posOffset></wp:positionH>` +
		`<wp:positionV relativeFrom="paragraph"><wp:posOffset>0</wp:posOffset></wp:positionV><wp:wrapTopAndBottom/><wp:docPr id="1" name=""/>` +
		`<a:graphic><a:graphicData uri="` + WPS + `"><wps:wsp><wps:spPr/><wps:txbx><w:txbxContent><w:p><w:r><w:t>Boxed text.</w:t></w:r></w:p>` +
		`</w:txbxContent></wps:txbx><wps:bodyPr/></wps:wsp></a:graphicData></a:graphic></wp:anchor></w:drawing></w:r></w:p>`
	b, err := Read(docxOf(t, body, W, R), Options{})
	if err != nil {
		t.Fatal(err)
	}
	f, ok := b.Layout.Anchored("frame1")
	if !ok || f.W != 0 || !f.Grow {
		t.Fatalf("frame: %+v\n%s", f, b.Content)
	}
	var out bytes.Buffer
	if err := Export(b, &out); err != nil {
		t.Fatal(err)
	}
	pkg, err := office.OpenPackage(out.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := pkg.Read("word/document.xml")
	if bytes.Contains(doc, []byte(`<wp:extent cx="0"`)) || !bytes.Contains(doc, []byte("<a:spAutoFit/>")) {
		t.Errorf("written:\n%s", doc)
	}
}

// A frame's radius is Word's rounded rectangle (its corners a share of
// the shorter side) and reads back as the radius.
func TestDocxFrameRadius(t *testing.T) {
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
