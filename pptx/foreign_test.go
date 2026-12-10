//nolint:lll // XML samples read best on one line each
package pptx

import (
	"archive/zip"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/slides"
)

const fNS = `xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"`

func fRels(rs ...string) string {
	var b strings.Builder
	b.WriteString(xmlHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for i := 0; i+2 < len(rs)+1; i += 3 {
		b.WriteString(`<Relationship Id="` + rs[i] + `" Type="` + nsRel + "/" + rs[i+1] + `" Target="` + rs[i+2] + `"`)
		if strings.HasPrefix(rs[i+2], "http") {
			b.WriteString(` TargetMode="External"`)
		}
		b.WriteString(`/>`)
	}
	b.WriteString(`</Relationships>`)
	return b.String()
}

func ph(id, name, phAttrs, xfrm, body string) string {
	sp := `<p:spPr/>`
	if xfrm != "" {
		sp = `<p:spPr><a:xfrm>` + xfrm + `</a:xfrm></p:spPr>`
	}
	return `<p:sp><p:nvSpPr><p:cNvPr id="` + id + `" name="` + name + `"/><p:cNvSpPr/><p:nvPr><p:ph ` + phAttrs + `/></p:nvPr></p:nvSpPr>` + sp +
		`<p:txBody><a:bodyPr/><a:lstStyle/>` + body + `</p:txBody></p:sp>`
}

const grp = `<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>`

// foreignDeck is a small deck shaped as PowerPoint writes one: slides in
// an order other than their part names, layouts named "Title Slide" and
// "Title and Content" with placeholders placed by the master, bullets
// inherited from the body placeholder, text split over runs, a line
// break, a slide number field, a link, a chart, a group with text, a
// connector, a date placeholder, and notes with the slide image and
// number placeholders.
func foreignDeck(t *testing.T) []byte { return foreignDeckWith(t, "") }

// foreignDeckWith is foreignDeck with more shapes at the end of the
// content slide's tree.
func foreignDeckWith(t *testing.T, extra string) []byte {
	t.Helper()
	parts := map[string]string{}
	parts["[Content_Types].xml"] = xmlHead + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>` +
		`<Override PartName="/ppt/presentation.xml" ContentType="` + ctPres + `"/><Override PartName="/ppt/slideMasters/slideMaster1.xml" ContentType="` + ctMaster + `"/>` +
		`<Override PartName="/ppt/slideLayouts/slideLayout1.xml" ContentType="` + ctLayout + `"/><Override PartName="/ppt/slideLayouts/slideLayout2.xml" ContentType="` + ctLayout + `"/>` +
		`<Override PartName="/ppt/slides/slide1.xml" ContentType="` + ctSlide + `"/><Override PartName="/ppt/slides/slide2.xml" ContentType="` + ctSlide + `"/>` +
		`<Override PartName="/ppt/notesSlides/notesSlide1.xml" ContentType="` + ctNotes + `"/><Override PartName="/ppt/notesMasters/notesMaster1.xml" ContentType="` + ctNotesM + `"/>` +
		`<Override PartName="/ppt/theme/theme1.xml" ContentType="` + ctTheme + `"/><Override PartName="/docProps/core.xml" ContentType="` + ctCore + `"/></Types>`
	parts["_rels/.rels"] = xmlHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="` + relOffice + `" Target="ppt/presentation.xml"/><Relationship Id="rId2" Type="` + relCore + `" Target="docProps/core.xml"/></Relationships>`
	parts["docProps/core.xml"] = xmlHead + `<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Quarterly</dc:title><dc:creator>Someone</dc:creator></cp:coreProperties>`
	// slide2.xml is the first slide
	parts["ppt/presentation.xml"] = xmlHead + `<p:presentation ` + fNS + `><p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="rId1"/></p:sldMasterIdLst>` +
		`<p:notesMasterIdLst><p:notesMasterId r:id="rId5"/></p:notesMasterIdLst><p:sldIdLst><p:sldId id="300" r:id="rId3"/><p:sldId id="301" r:id="rId2"/></p:sldIdLst>` +
		`<p:sldSz cx="12192000" cy="6858000"/><p:notesSz cx="6858000" cy="9144000"/></p:presentation>`
	parts["ppt/_rels/presentation.xml.rels"] = fRels("rId1", "slideMaster", "slideMasters/slideMaster1.xml", "rId2", "slide", "slides/slide1.xml",
		"rId3", "slide", "slides/slide2.xml", "rId4", "theme", "theme/theme1.xml", "rId5", "notesMaster", "notesMasters/notesMaster1.xml")
	parts["ppt/theme/theme1.xml"] = theme("Calibri")
	parts["ppt/slideMasters/slideMaster1.xml"] = xmlHead + `<p:sldMaster ` + fNS + `><p:cSld><p:spTree>` + grp +
		ph("2", "Title Placeholder 1", `type="title"`, `<a:off x="838200" y="365125"/><a:ext cx="10515600" cy="1325563"/>`, `<a:p/>`) +
		ph("3", "Text Placeholder 2", `type="body" idx="1"`, `<a:off x="838200" y="1825625"/><a:ext cx="10515600" cy="4351338"/>`, `<a:p/>`) +
		`</p:spTree></p:cSld>` + clrMap + `<p:sldLayoutIdLst><p:sldLayoutId id="2147483649" r:id="rId1"/><p:sldLayoutId id="2147483650" r:id="rId2"/></p:sldLayoutIdLst></p:sldMaster>`
	parts["ppt/slideMasters/_rels/slideMaster1.xml.rels"] = fRels("rId1", "slideLayout", "../slideLayouts/slideLayout1.xml", "rId2", "slideLayout", "../slideLayouts/slideLayout2.xml", "rId3", "theme", "../theme/theme1.xml")
	parts["ppt/slideLayouts/slideLayout1.xml"] = xmlHead + `<p:sldLayout ` + fNS + ` type="title"><p:cSld name="Title Slide"><p:spTree>` + grp +
		ph("2", "Title 1", `type="ctrTitle"`, `<a:off x="1524000" y="1122363"/><a:ext cx="9144000" cy="2387600"/>`, `<a:p/>`) +
		ph("3", "Subtitle 2", `type="subTitle" idx="1"`, `<a:off x="1524000" y="3602038"/><a:ext cx="9144000" cy="1655762"/>`, `<a:p/>`) +
		`</p:spTree></p:cSld></p:sldLayout>`
	parts["ppt/slideLayouts/_rels/slideLayout1.xml.rels"] = fRels("rId1", "slideMaster", "../slideMasters/slideMaster1.xml")
	parts["ppt/slideLayouts/slideLayout2.xml"] = xmlHead + `<p:sldLayout ` + fNS + ` type="obj"><p:cSld name="Title and Content"><p:spTree>` + grp +
		ph("2", "Title 1", `type="title"`, "", `<a:p/>`) + ph("3", "Content Placeholder 2", `idx="1"`, "", `<a:p/>`) +
		ph("4", "Date Placeholder 3", `type="dt" sz="half" idx="10"`, "", `<a:p/>`) +
		`</p:spTree></p:cSld></p:sldLayout>`
	parts["ppt/slideLayouts/_rels/slideLayout2.xml.rels"] = fRels("rId1", "slideMaster", "../slideMasters/slideMaster1.xml")
	// the title slide (part slide2.xml)
	parts["ppt/slides/slide2.xml"] = xmlHead + `<p:sld ` + fNS + `><p:cSld><p:spTree>` + grp +
		ph("2", "Title 1", `type="ctrTitle"`, "", `<a:p><a:r><a:rPr lang="en-US" dirty="0"/><a:t>Quarterly </a:t></a:r><a:r><a:rPr lang="en-US" b="1" dirty="0"/><a:t>review</a:t></a:r></a:p>`) +
		ph("3", "Subtitle 2", `type="subTitle" idx="1"`, "", `<a:p><a:r><a:rPr lang="en-US"/><a:t>First line</a:t></a:r><a:br><a:rPr lang="en-US"/></a:br><a:r><a:rPr lang="en-US"/><a:t>second line</a:t></a:r></a:p>`) +
		`</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sld>`
	parts["ppt/slides/_rels/slide2.xml.rels"] = fRels("rId1", "slideLayout", "../slideLayouts/slideLayout1.xml")
	// the content slide (part slide1.xml)
	parts["ppt/slides/slide1.xml"] = xmlHead + `<p:sld ` + fNS + `><p:cSld><p:spTree>` + grp +
		ph("2", "Title 1", `type="title"`, "", `<a:p><a:r><a:rPr lang="en-US"/><a:t>Results</a:t></a:r></a:p>`) +
		ph("3", "Content Placeholder 2", `idx="1"`, "",
			`<a:p><a:r><a:rPr lang="en-US"/><a:t>Sales </a:t></a:r><a:r><a:rPr lang="en-US" i="1"/><a:t>up</a:t></a:r></a:p>`+
				`<a:p><a:pPr lvl="1"/><a:r><a:rPr lang="en-US"/><a:t>in the north</a:t></a:r></a:p>`+
				`<a:p><a:endParaRPr lang="en-US"/></a:p>`+
				`<a:p><a:r><a:rPr lang="en-US"><a:hlinkClick r:id="rId3"/></a:rPr><a:t>Details</a:t></a:r></a:p>`+
				`<a:p><a:pPr marL="0" indent="0"><a:buNone/></a:pPr><a:r><a:rPr lang="en-US"/><a:t>A plain line, slide </a:t></a:r><a:fld id="{1}" type="slidenum"><a:rPr lang="en-US"/><a:t>2</a:t></a:fld></a:p>`) +
		ph("4", "Date Placeholder 3", `type="dt" sz="half" idx="10"`, "", `<a:p><a:fld id="{2}" type="datetime1"><a:rPr lang="en-US"/><a:t>1/1/2026</a:t></a:fld></a:p>`) +
		`<p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="5" name="Chart 4"/><p:cNvGraphicFramePr/><p:nvPr/></p:nvGraphicFramePr><p:xfrm><a:off x="0" y="0"/><a:ext cx="100" cy="100"/></p:xfrm>` +
		`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/chart"><c:chart xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart" r:id="rId4"/></a:graphicData></a:graphic></p:graphicFrame>` +
		`<p:grpSp><p:nvGrpSpPr><p:cNvPr id="6" name="Group 5"/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>` +
		`<p:sp><p:nvSpPr><p:cNvPr id="7" name="Box"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/><a:p><a:r><a:t>In a group</a:t></a:r></a:p></p:txBody></p:sp></p:grpSp>` +
		`<p:cxnSp><p:nvCxnSpPr><p:cNvPr id="8" name="Connector 7"/><p:cNvCxnSpPr/><p:nvPr/></p:nvCxnSpPr><p:spPr/></p:cxnSp>` + extra +
		`</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sld>`
	parts["ppt/slides/_rels/slide1.xml.rels"] = fRels("rId1", "slideLayout", "../slideLayouts/slideLayout2.xml", "rId2", "notesSlide", "../notesSlides/notesSlide1.xml",
		"rId3", "hyperlink", "https://example.org/", "rId4", "chart", "../charts/chart1.xml")
	parts["ppt/notesSlides/notesSlide1.xml"] = xmlHead + `<p:notes ` + fNS + `><p:cSld><p:spTree>` + grp +
		`<p:sp><p:nvSpPr><p:cNvPr id="2" name="Slide Image Placeholder 1"/><p:cNvSpPr/><p:nvPr><p:ph type="sldImg"/></p:nvPr></p:nvSpPr><p:spPr/></p:sp>` +
		ph("3", "Notes Placeholder 2", `type="body" idx="1"`, "", `<a:p><a:r><a:rPr lang="en-US"/><a:t>Mention the north.</a:t></a:r></a:p>`) +
		ph("4", "Slide Number Placeholder 3", `type="sldNum" idx="5"`, "", `<a:p><a:fld id="{3}" type="slidenum"><a:t>2</a:t></a:fld></a:p>`) +
		`</p:spTree></p:cSld></p:notes>`
	parts["ppt/notesSlides/_rels/notesSlide1.xml.rels"] = fRels("rId1", "notesMaster", "../notesMasters/notesMaster1.xml", "rId2", "slide", "../slides/slide1.xml")
	parts["ppt/notesMasters/notesMaster1.xml"] = notesMaster(960, 540)
	parts["ppt/notesMasters/_rels/notesMaster1.xml.rels"] = fRels("rId1", "theme", "../theme/theme1.xml")
	parts["ppt/charts/chart1.xml"] = xmlHead + `<c:chartSpace xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart"/>`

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

func TestReadForeign(t *testing.T) {
	src := foreignDeck(t)
	b, err := Read(src)
	if err != nil {
		t.Fatal(err)
	}
	want := `## Quarterly *review* {#s1}

{#s1-1}
First line\
second line

## Results {#s2}

{#s2-1}
- Sales _up_
  - in the north
- [Details](https://example.org/)

{#s2-2}
A plain line, slide {{page}}

{=pptx #s2-x5 kind=chart name="Chart 4"}

{#s2-3}
In a group

::: notes
Mention the north.
:::
`
	if b.Content != want {
		t.Errorf("content:\n%s\nwant:\n%s", b.Content, want)
	}
	if b.Meta.Title != "Quarterly" || b.Meta.Author != "Someone" {
		t.Errorf("meta %+v", b.Meta)
	}
	ss := slides.Split(b)
	if len(ss) != 2 || ss[0].Master != "Title" || ss[1].Master != "Content" {
		t.Errorf("masters: %s", summary(ss))
	}
	if f, ok := b.Layout.Frame("Content", "body"); !ok || f.Y.Pt() < 100 {
		t.Errorf("Content's body frame from the master: %+v\n%s", f, b.LayoutTOML)
	}

	// unedited: the same package
	if d := diffParts(t, src, export(t, b)); len(d) > 0 {
		t.Errorf("unedited export changed %v", d)
	}
	// an edit in the inherited-bullet list keeps the bullets inherited
	edited(t, b, "  - in the north", "  - in the north and east")
	out := export(t, b)
	if d := strings.Join(diffParts(t, src, out), " "); d != "~ppt/slides/slide1.xml" {
		t.Errorf("changed %s", d)
	}
	x := string(unzip(t, out)["ppt/slides/slide1.xml"])
	if !strings.Contains(x, `<a:p><a:pPr lvl="1"/><a:r><a:rPr lang="en-US"/><a:t>in the north and east</a:t></a:r></a:p>`) {
		t.Errorf("edited item:\n%s", x)
	}
	for _, keep := range []string{"Chart 4", "Group 5", "Connector 7", "Date Placeholder 3", "<a:endParaRPr lang=\"en-US\"/>"} {
		if !strings.Contains(x, keep) {
			t.Errorf("lost %s", keep)
		}
	}
	// deleting the chart's line removes the chart
	edited(t, b, `{=pptx #s2-x5 kind=chart name="Chart 4"}`, "")
	x = string(unzip(t, export(t, b))["ppt/slides/slide1.xml"])
	if strings.Contains(x, "Chart 4") || !strings.Contains(x, "Group 5") {
		t.Error("chart not removed alone")
	}
}

func summary(ss []slides.Slide) string {
	var out []string
	for _, s := range ss {
		out = append(out, s.Master+" "+s.TitleText())
	}
	return strings.Join(out, "; ")
}

// TestReadPandoc reads a deck pandoc made (when pandoc is there): a
// writer other than InQuire's.
func TestReadPandoc(t *testing.T) {
	anyOrder = true
	defer func() { anyOrder = false }()
	if _, err := exec.LookPath("pandoc"); err != nil {
		t.Skip("no pandoc")
	}
	dir := t.TempDir()
	md := filepath.Join(dir, "in.md")
	out := filepath.Join(dir, "out.pptx")
	text := "---\ntitle: Pandoc deck\n---\n\n# One\n\n- alpha *em*\n- beta\n    - nested\n\n::: notes\nSpeak up.\n:::\n\n# Two\n\n| a | b |\n|---|---|\n| 1 | 2 |\n"
	if err := os.WriteFile(md, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if msg, err := exec.Command("pandoc", md, "-o", out).CombinedOutput(); err != nil {
		t.Skipf("pandoc: %v %s", err, msg)
	}
	src, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Read(src)
	if err != nil {
		t.Fatal(err)
	}
	ss := slides.Split(b)
	var titles []string
	for _, s := range ss {
		titles = append(titles, s.TitleText())
	}
	if strings.Join(titles, "|") != "Pandoc deck|One|Two" {
		t.Errorf("titles %q\n%s", titles, b.Content)
	}
	for _, want := range []string{"- alpha _em_", "  - nested", "Speak up.", "| 1 | 2 |"} {
		if !strings.Contains(b.Content, want) {
			t.Errorf("no %q in\n%s", want, b.Content)
		}
	}
	if d := diffParts(t, src, export(t, b)); len(d) > 0 {
		t.Errorf("unedited export changed %v", d)
	}
	edited(t, b, "- beta", "- beta, edited")
	data := export(t, b)
	nb, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(nb.Content, "- beta, edited") || !strings.Contains(nb.Content, "  - nested") {
		t.Errorf("edit read back:\n%s", nb.Content)
	}
	var lists int
	model.Walk(nb.Doc.Blocks, func(bl, _ *model.Block) bool {
		if bl.Kind == model.List {
			lists++
		}
		return true
	})
	if lists < 2 {
		t.Errorf("lists flattened:\n%s", nb.Content)
	}
}

// Shapes with no id (alternate content) and shapes that share one (copied
// shapes) each keep their own place: an edit elsewhere on the slide
// leaves them all.
func TestForeignShapeKeys(t *testing.T) {
	alt := func(n string) string {
		return `<mc:AlternateContent xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"><mc:Choice Requires="p14"><p:sp><p:txBody><a:p><a:r><a:t>` +
			n + `</a:t></a:r></a:p></p:txBody></p:sp></mc:Choice></mc:AlternateContent>`
	}
	dup := func(n string) string {
		return `<p:grpSp><p:nvGrpSpPr><p:cNvPr id="6" name="Copy"/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/><p:sp><p:txBody><a:p><a:r><a:t>` +
			n + `</a:t></a:r></a:p></p:txBody></p:sp></p:grpSp>`
	}
	src := foreignDeckWith(t, alt("Alt one")+alt("Alt two")+dup("Copied group"))
	b, err := Read(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Alt one", "Alt two", "Copied group", "In a group"} {
		if strings.Count(b.Content, want) != 1 {
			t.Errorf("%q not once in\n%s", want, b.Content)
		}
	}
	edited(t, b, "A plain line", "An edited line")
	x := string(unzip(t, export(t, b))["ppt/slides/slide1.xml"])
	for _, keep := range []string{"Alt one", "Alt two", "Copied group", "In a group", "An edited line"} {
		if !strings.Contains(x, keep) {
			t.Errorf("lost %q", keep)
		}
	}
}

// A group's shapes are read as the slide's own; an edit to one keeps it
// inside its group.
func TestForeignGroupEdit(t *testing.T) {
	b, err := Read(foreignDeck(t))
	if err != nil {
		t.Fatal(err)
	}
	edited(t, b, "In a group", "Edited in a group")
	x := string(unzip(t, export(t, b))["ppt/slides/slide1.xml"])
	if !strings.Contains(x, `<p:grpSp><p:nvGrpSpPr><p:cNvPr id="6" name="Group 5"/>`) || !strings.Contains(x, "Edited in a group</a:t></a:r></a:p></p:txBody></p:sp></p:grpSp>") {
		t.Errorf("group:\n%s", x)
	}
}

// Alternate content reads as the choice PowerPoint shows; its Office Math
// as LaTeX.
func TestForeignMathChoice(t *testing.T) {
	b, err := Read(foreignDeckWith(t, `<mc:AlternateContent xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006">`+
		`<mc:Choice xmlns:a14="http://schemas.microsoft.com/office/drawing/2010/main" Requires="a14"><p:sp><p:nvSpPr><p:cNvPr id="9" name="Math"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr/>`+
		`<p:txBody><a:bodyPr/><a:p><a:r><a:t>So </a:t></a:r><a14:m><m:oMath xmlns:m="http://schemas.openxmlformats.org/officeDocument/2006/math"><m:r><m:t>E</m:t></m:r></m:oMath></a14:m></a:p></p:txBody></p:sp></mc:Choice>`+
		`<mc:Fallback><p:sp><p:txBody><a:p><a:r><a:t>Picture of math</a:t></a:r></a:p></p:txBody></p:sp></mc:Fallback></mc:AlternateContent>`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.Content, "So `$E$`{=latex}") || strings.Contains(b.Content, "Picture of math") {
		t.Errorf("content:\n%s", b.Content)
	}
}
