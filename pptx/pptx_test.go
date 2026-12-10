package pptx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"image"
	"image/color"
	"image/png"
	"io"
	"path"
	"regexp"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

const deck = `+++
[meta]
title = "Pilot plan"
author = "Ana"
kind = "slides"
+++
# Pilot plan {master=Title}

Ana Souza · December 2026

# Part one

## Why a pilot {#why}

{.incremental}
- Six _weeks_ & *two* teams
  1. nested ` + "`code`" + `
- See [the site](https://example.org/?a=1&b=2)

. . .

After the pause.[^n]

::: notes
Stress the *review*.
:::

## Budget

| Item | Cost |
|---|--:|
| Pilot | 6 |

![Cost per week](assets/cost.png)

## Columns

::: columns
::: column
Left
:::
::: column
- Right
:::
:::

[^n]: A footnote.
`

func pngBytes(t *testing.T) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	img.Set(1, 1, color.RGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func build(t *testing.T) map[string][]byte {
	t.Helper()
	b, err := bundle.Parse(deck)
	if err != nil {
		t.Fatal(err)
	}
	b.Files["assets/cost.png"] = pngBytes(t)
	data, err := Write(b)
	if err != nil {
		t.Fatal(err)
	}
	return unzip(t, data)
}

// anyOrder: packages other writers made may put any part first
var anyOrder = false

func unzip(t *testing.T, data []byte) map[string][]byte {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if z.File[0].Name != "[Content_Types].xml" && !anyOrder {
		t.Errorf("first part %s", z.File[0].Name)
	}
	parts := map[string][]byte{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		parts[f.Name], _ = io.ReadAll(r)
		r.Close()
	}
	return parts
}

func wellFormed(t *testing.T, name string, data []byte) {
	t.Helper()
	d := xml.NewDecoder(bytes.NewReader(data))
	for {
		_, err := d.Token()
		if err == io.EOF {
			return
		}
		if err != nil {
			t.Errorf("%s: not well-formed: %v", name, err)
			return
		}
	}
}

type relsXML struct {
	Rels []struct {
		ID     string `xml:"Id,attr"`
		Type   string `xml:"Type,attr"`
		Target string `xml:"Target,attr"`
		Mode   string `xml:"TargetMode,attr"`
	} `xml:"Relationship"`
}

type typesXML struct {
	Defaults []struct {
		Ext string `xml:"Extension,attr"`
	} `xml:"Default"`
	Overrides []struct {
		Part string `xml:"PartName,attr"`
	} `xml:"Override"`
}

var ridRE = regexp.MustCompile(`r:(?:id|embed)="([^"]+)"`)

// The package is structurally valid: well-formed XML, every relationship
// target exists, every r:id a part uses is in its relationships, every
// part has a content type, and the parts PowerPoint needs are there.
func TestStructure(t *testing.T) {
	parts := build(t)
	var types typesXML
	if err := xml.Unmarshal(parts["[Content_Types].xml"], &types); err != nil {
		t.Fatal(err)
	}
	defaults, overrides := map[string]bool{}, map[string]bool{}
	for _, d := range types.Defaults {
		defaults[d.Ext] = true
	}
	for _, o := range types.Overrides {
		overrides[o.Part] = true
		if _, ok := parts[strings.TrimPrefix(o.Part, "/")]; !ok {
			t.Errorf("content type for a missing part %s", o.Part)
		}
	}
	for name, data := range parts {
		if strings.HasSuffix(name, ".xml") || strings.HasSuffix(name, ".rels") {
			wellFormed(t, name, data)
		}
		if name != "[Content_Types].xml" && !overrides["/"+name] && !defaults[strings.TrimPrefix(path.Ext(name), ".")] {
			t.Errorf("no content type for %s", name)
		}
	}
	for _, need := range []string{"_rels/.rels", "ppt/presentation.xml", "ppt/slideMasters/slideMaster1.xml", "ppt/theme/theme1.xml",
		"ppt/notesMasters/notesMaster1.xml", "docProps/core.xml", "docProps/app.xml", "ppt/slideLayouts/slideLayout3.xml",
		"ppt/slides/slide5.xml", "ppt/notesSlides/notesSlide3.xml", "ppt/media/image1.png"} {
		if _, ok := parts[need]; !ok {
			t.Errorf("missing part %s", need)
		}
	}
	if _, ok := parts["ppt/slides/slide6.xml"]; ok {
		t.Error("too many slides")
	}
	for name, data := range parts {
		if !strings.HasSuffix(name, ".rels") {
			continue
		}
		var rs relsXML
		if err := xml.Unmarshal(data, &rs); err != nil {
			t.Fatal(err)
		}
		dir := path.Dir(path.Dir(name)) // the part's folder
		source := path.Join(dir, strings.TrimSuffix(path.Base(name), ".rels"))
		ids := map[string]bool{}
		for _, r := range rs.Rels {
			if ids[r.ID] {
				t.Errorf("%s: duplicate %s", name, r.ID)
			}
			ids[r.ID] = true
			if r.Mode == "External" {
				continue
			}
			target := path.Clean(path.Join(dir, r.Target))
			if dir == "." {
				target = r.Target
			}
			if _, ok := parts[target]; !ok {
				t.Errorf("%s: %s points to missing %s", name, r.ID, target)
			}
		}
		for _, m := range ridRE.FindAllStringSubmatch(string(parts[source]), -1) {
			if !ids[m[1]] {
				t.Errorf("%s uses %s, not in %s", source, m[1], name)
			}
		}
	}
}

func TestContent(t *testing.T) {
	parts := build(t)
	pres := string(parts["ppt/presentation.xml"])
	if !strings.Contains(pres, `<p:sldSz cx="12192000" cy="6858000"/>`) {
		t.Errorf("slide size: %s", pres)
	}
	s1 := string(parts["ppt/slides/slide1.xml"])
	if !strings.Contains(s1, `<p:ph type="ctrTitle"/>`) || !strings.Contains(s1, `<p:ph type="subTitle" idx="1"/>`) ||
		!strings.Contains(s1, "Ana Souza · December 2026") {
		t.Errorf("title slide: %s", s1)
	}
	if r := string(parts["ppt/slides/_rels/slide1.xml.rels"]); !strings.Contains(r, "slideLayout1.xml") {
		t.Errorf("title slide layout: %s", r)
	}
	if r := string(parts["ppt/slides/_rels/slide2.xml.rels"]); !strings.Contains(r, "slideLayout2.xml") {
		t.Errorf("section slide layout: %s", r)
	}
	s3 := string(parts["ppt/slides/slide3.xml"])
	for _, want := range []string{
		`<a:t>Why a pilot</a:t>`,
		`<a:buChar char="•"/>`, `<a:t>Six </a:t>`, `<a:rPr lang="en-US" i="1" dirty="0"/><a:t>weeks</a:t>`, `<a:t> &amp; </a:t>`,
		`<a:rPr lang="en-US" b="1" dirty="0"/><a:t>two</a:t>`,
		`lvl="1"`, `<a:buAutoNum type="arabicPeriod"/>`, `<a:latin typeface="Courier New"/>`,
		`<a:hlinkClick r:id="`, `baseline="30000"`, `A footnote.`,
		`<p:timing>`, `<p:pRg st="0" end="1"/>`, `<p:pRg st="2" end="2"/>`, `<p:pRg st="3" end="3"/>`, `build="p"`,
	} {
		if !strings.Contains(s3, want) {
			t.Errorf("slide 3 lacks %s", want)
		}
	}
	if r := string(parts["ppt/slides/_rels/slide3.xml.rels"]); !strings.Contains(r, `Target="https://example.org/?a=1&amp;b=2" TargetMode="External"`) ||
		!strings.Contains(r, "notesSlide3.xml") {
		t.Errorf("slide 3 rels: %s", r)
	}
	if n := string(parts["ppt/notesSlides/notesSlide3.xml"]); !strings.Contains(n, `<a:t>Stress the </a:t>`) || !strings.Contains(n, `<a:t>review</a:t>`) {
		t.Errorf("notes: %s", n)
	}
	s4 := string(parts["ppt/slides/slide4.xml"])
	for _, want := range []string{`<a:tbl>`, `firstRow="1"`, `<a:gridCol w=`, `<a:pPr marL="0" lvl="0" indent="0" algn="r">`, `<p:pic>`, `r:embed="rId2"`, `descr="Cost per week"`} {
		if !strings.Contains(s4, want) {
			t.Errorf("slide 4 lacks %s", want)
		}
	}
	s5 := string(parts["ppt/slides/slide5.xml"])
	if strings.Count(s5, "<p:sp>") != 3 || !strings.Contains(s5, `txBox="1"`) {
		t.Errorf("columns: %s", s5)
	}
	layout := string(parts["ppt/slideLayouts/slideLayout3.xml"])
	if !strings.Contains(layout, `type="obj"`) || !strings.Contains(layout, `<a:fld id=`) || !strings.Contains(layout, `<p:cSld name="Content">`) {
		t.Errorf("content layout: %s", layout)
	}
}

// A shape id is unique on its slide.
func TestShapeIDs(t *testing.T) {
	re := regexp.MustCompile(`<p:cNvPr id="(\d+)"`)
	for name, data := range build(t) {
		if !strings.HasPrefix(name, "ppt/slides/slide") {
			continue
		}
		seen := map[string]bool{}
		for _, m := range re.FindAllStringSubmatch(string(data), -1) {
			if seen[m[1]] {
				t.Errorf("%s: shape id %s twice", name, m[1])
			}
			seen[m[1]] = true
		}
	}
}
