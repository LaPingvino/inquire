//nolint:lll // XML samples read best on one line each
package pptx

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
)

// twoContentDeck is a deck as python-pptx's default template makes a
// Two Content slide: a layout whose two body placeholders differ only by
// idx (no type, sz="half"), a slide with text in each.
func twoContentDeck(t *testing.T) []byte {
	t.Helper()
	parts := map[string]string{}
	parts["[Content_Types].xml"] = xmlHead + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>` +
		`<Override PartName="/ppt/presentation.xml" ContentType="` + ctPres + `"/><Override PartName="/ppt/slideMasters/slideMaster1.xml" ContentType="` + ctMaster + `"/>` +
		`<Override PartName="/ppt/slideLayouts/slideLayout1.xml" ContentType="` + ctLayout + `"/>` +
		`<Override PartName="/ppt/slides/slide1.xml" ContentType="` + ctSlide + `"/><Override PartName="/ppt/theme/theme1.xml" ContentType="` + ctTheme + `"/></Types>`
	parts["_rels/.rels"] = xmlHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="` + relOffice + `" Target="ppt/presentation.xml"/></Relationships>`
	parts["ppt/presentation.xml"] = xmlHead + `<p:presentation ` + fNS + `><p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="rId1"/></p:sldMasterIdLst>` +
		`<p:sldIdLst><p:sldId id="256" r:id="rId2"/></p:sldIdLst><p:sldSz cx="9144000" cy="6858000"/><p:notesSz cx="6858000" cy="9144000"/></p:presentation>`
	parts["ppt/_rels/presentation.xml.rels"] = fRels("rId1", "slideMaster", "slideMasters/slideMaster1.xml", "rId2", "slide", "slides/slide1.xml", "rId3", "theme", "theme/theme1.xml")
	parts["ppt/theme/theme1.xml"] = theme("Calibri")
	parts["ppt/slideMasters/slideMaster1.xml"] = xmlHead + `<p:sldMaster ` + fNS + `><p:cSld><p:spTree>` + grp +
		ph("2", "Title Placeholder 1", `type="title"`, `<a:off x="457200" y="274638"/><a:ext cx="8229600" cy="1143000"/>`, `<a:p/>`) +
		ph("3", "Text Placeholder 2", `type="body" idx="1"`, `<a:off x="457200" y="1600200"/><a:ext cx="8229600" cy="4525963"/>`, `<a:p/>`) +
		`</p:spTree></p:cSld>` + clrMap + `<p:sldLayoutIdLst><p:sldLayoutId id="2147483649" r:id="rId1"/></p:sldLayoutIdLst></p:sldMaster>`
	parts["ppt/slideMasters/_rels/slideMaster1.xml.rels"] = fRels("rId1", "slideLayout", "../slideLayouts/slideLayout1.xml", "rId2", "theme", "../theme/theme1.xml")
	parts["ppt/slideLayouts/slideLayout1.xml"] = xmlHead + `<p:sldLayout ` + fNS + ` type="twoObj" preserve="1"><p:cSld name="Two Content"><p:spTree>` + grp +
		ph("2", "Title 1", `type="title"`, "", `<a:p/>`) +
		ph("3", "Content Placeholder 2", `sz="half" idx="1"`, `<a:off x="457200" y="1600200"/><a:ext cx="4038600" cy="4525963"/>`, `<a:p/>`) +
		ph("4", "Content Placeholder 3", `sz="half" idx="2"`, `<a:off x="4648200" y="1600200"/><a:ext cx="4038600" cy="4525963"/>`, `<a:p/>`) +
		`</p:spTree></p:cSld></p:sldLayout>`
	parts["ppt/slideLayouts/_rels/slideLayout1.xml.rels"] = fRels("rId1", "slideMaster", "../slideMasters/slideMaster1.xml")
	parts["ppt/slides/slide1.xml"] = xmlHead + `<p:sld ` + fNS + `><p:cSld><p:spTree>` + grp +
		ph("2", "Title 1", `type="title"`, "", `<a:p><a:r><a:rPr lang="en-US"/><a:t>Two columns</a:t></a:r></a:p>`) +
		ph("3", "Content Placeholder 2", `sz="half" idx="1"`, "", `<a:p><a:r><a:rPr lang="en-US"/><a:t>Left column text.</a:t></a:r></a:p>`) +
		ph("4", "Content Placeholder 3", `sz="half" idx="2"`, "", `<a:p><a:r><a:rPr lang="en-US"/><a:t>Right column text.</a:t></a:r></a:p>`) +
		`</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sld>`
	parts["ppt/slides/_rels/slide1.xml.rels"] = fRels("rId1", "slideLayout", "../slideLayouts/slideLayout1.xml")
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	names := []string{"[Content_Types].xml"}
	for n := range parts {
		if n != names[0] {
			names = append(names, n)
		}
	}
	for _, n := range names {
		w, _ := z.Create(n)
		_, _ = w.Write([]byte(parts[n]))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const twoContentWant = `## Two columns {#s1 master=TwoContent}

{#s1-1}
- Left column text.

{#s1-2 frame=body2}
- Right column text.
`

// TestTwoContent: a layout's two body placeholders (told apart only by
// idx) stay two frames, each slide placeholder's text in its own, also
// through a fresh PPTX written from the text.
func TestTwoContent(t *testing.T) {
	b, err := Read(twoContentDeck(t))
	if err != nil {
		t.Fatal(err)
	}
	if b.Content != twoContentWant {
		t.Fatalf("content:\n%s\nwant:\n%s", b.Content, twoContentWant)
	}
	checkTwoFrames(t, b.Layout)
	// unedited: the parts as they were
	var out bytes.Buffer
	if err := Export(b, &out); err != nil {
		t.Fatal(err)
	}
	if back, err := Read(out.Bytes()); err != nil || back.Content != twoContentWant {
		t.Fatalf("patched back (%v):\n%s", err, back.Content)
	}
	// written anew, as from a .dj without the source
	fresh := bundle.New("slides")
	fresh.Meta = b.Meta
	fresh.Content, fresh.LayoutTOML, fresh.Layout = b.Content, b.LayoutTOML, b.Layout
	fresh.Reparse()
	data, err := Write(fresh)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := office.OpenPackage(data)
	if err != nil {
		t.Fatal(err)
	}
	slide, _ := pkg.Read("ppt/slides/slide1.xml")
	if !strings.Contains(string(slide), `idx="2"`) || strings.Count(string(slide), "<p:sp>") != 3 {
		t.Errorf("fresh slide: want a title and two body placeholders (idx 1 and 2):\n%s", slide)
	}
	back, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	if back.Content != twoContentWant {
		t.Errorf("written anew and read back:\n%s\nwant:\n%s", back.Content, twoContentWant)
	}
	checkTwoFrames(t, back.Layout)
}

func checkTwoFrames(t *testing.T, l *layout.Layout) {
	t.Helper()
	body, ok1 := l.Frame("TwoContent", "body")
	body2, ok2 := l.Frame("TwoContent", "body2")
	if !ok1 || !ok2 || body2.X.Pt() <= body.X.Pt()+body.W.Pt()/2 {
		t.Errorf("TwoContent frames: %+v", l.Frames("TwoContent"))
	}
}
