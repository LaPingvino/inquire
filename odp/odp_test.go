package odp

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"image"
	"image/png"
	"io"
	"regexp"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

const testDeck = `+++
[meta]
title = "Pilot plan"
kind = "slides"
+++
# Pilot plan {master=Title}

Ana Souza

## Why a pilot

{.incremental}
- Six _weeks_ &  *two*   teams

  3. nested ` + "`code`" + `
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

[^n]: A footnote.
`

func build(t *testing.T) []byte {
	t.Helper()
	b, err := bundle.Parse(testDeck)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 40, 20))); err != nil {
		t.Fatal(err)
	}
	b.Files["assets/cost.png"] = buf.Bytes()
	data, err := Write(b)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// The mimetype entry is first, stored, without an extra field, so that
// its bytes stand at offset 30 (ODF 1.3 part 3, 3.3).
func TestMimetypeFirst(t *testing.T) {
	data := build(t)
	if string(data[:4]) != "PK\x03\x04" {
		t.Fatal("not a zip")
	}
	method := binary.LittleEndian.Uint16(data[8:])
	flags := binary.LittleEndian.Uint16(data[6:])
	nameLen := binary.LittleEndian.Uint16(data[26:])
	extraLen := binary.LittleEndian.Uint16(data[28:])
	if method != 0 || flags&0x8 != 0 || nameLen != 8 || extraLen != 0 {
		t.Errorf("method %d flags %x name %d extra %d", method, flags, nameLen, extraLen)
	}
	if got := string(data[30 : 38+len(MimeType)]); got != "mimetype"+MimeType {
		t.Errorf("at 30: %q", got)
	}
}

type manifest struct {
	Entries []struct {
		Path string `xml:"full-path,attr"`
		Type string `xml:"media-type,attr"`
	} `xml:"file-entry"`
}

func parts(t *testing.T) map[string][]byte {
	t.Helper()
	data := build(t)
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, f := range z.File {
		r, _ := f.Open()
		out[f.Name], _ = io.ReadAll(r)
		r.Close()
	}
	return out
}

// Every file is in the manifest and every manifest entry is a file;
// every part is well-formed; every style, master page, picture and
// animation target a part names exists.
func TestStructure(t *testing.T) {
	ps := parts(t)
	var m manifest
	if err := xml.Unmarshal(ps["META-INF/manifest.xml"], &m); err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, e := range m.Entries {
		listed[e.Path] = true
		if e.Path != "/" {
			if _, ok := ps[e.Path]; !ok {
				t.Errorf("manifest lists missing %s", e.Path)
			}
		} else if e.Type != MimeType {
			t.Errorf("root type %s", e.Type)
		}
	}
	for name, data := range ps {
		if name != "mimetype" && name != "META-INF/manifest.xml" && !listed[name] {
			t.Errorf("%s not in the manifest", name)
		}
		if strings.HasSuffix(name, ".xml") {
			d := xml.NewDecoder(bytes.NewReader(data))
			for {
				_, err := d.Token()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Errorf("%s: %v", name, err)
					break
				}
			}
		}
	}
	all := string(ps["content.xml"]) + string(ps["styles.xml"])
	defined := map[string]bool{}
	for _, mm := range regexp.MustCompile(`style:name="([^"]+)"`).FindAllStringSubmatch(all, -1) {
		defined[mm[1]] = true
	}
	for _, attr := range []string{"text:style-name", "draw:style-name", "presentation:style-name", "draw:master-page-name", "style:page-layout-name"} {
		for _, mm := range regexp.MustCompile(attr+`="([^"]+)"`).FindAllStringSubmatch(all, -1) {
			if !defined[mm[1]] {
				t.Errorf("%s=%q is not defined", attr, mm[1])
			}
		}
	}
	for _, mm := range regexp.MustCompile(`xlink:href="(Pictures/[^"]+)"`).FindAllStringSubmatch(all, -1) {
		if _, ok := ps[mm[1]]; !ok {
			t.Errorf("missing picture %s", mm[1])
		}
	}
	ids := map[string]bool{}
	for _, mm := range regexp.MustCompile(`xml:id="([^"]+)"`).FindAllStringSubmatch(all, -1) {
		if ids[mm[1]] {
			t.Errorf("xml:id %s twice", mm[1])
		}
		ids[mm[1]] = true
	}
	for _, mm := range regexp.MustCompile(`smil:targetElement="([^"]+)"`).FindAllStringSubmatch(all, -1) {
		if !ids[mm[1]] {
			t.Errorf("animation target %s missing", mm[1])
		}
	}
}

func TestContent(t *testing.T) {
	ps := parts(t)
	c := string(ps["content.xml"])
	for _, want := range []string{
		`<draw:page draw:name="page1" draw:style-name="dp1" draw:master-page-name="Title">`,
		`presentation:class="subtitle"`, `<text:p>Ana Souza</text:p>`,
		`draw:master-page-name="Content"`, `presentation:class="outline"`,
		`<text:list text:style-name="L1"><text:list-item><text:p xml:id="s2e1">Six `,
		`Six <text:span text:style-name="T1">weeks</text:span> &amp; <text:s text:c="1"/>`,
		`<text:list text:style-name="L2"><text:list-item text:start-value="3">`,
		`fo:font-family=&apos;Courier New&apos;`[:0] + `fo:font-family="'Courier New'"`,
		`<text:a xlink:type="simple" xlink:href="https://example.org/?a=1&amp;b=2">`,
		`style:text-position="super 58%"`, `A footnote.`,
		`<anim:par presentation:node-type="timing-root">`, `smil:targetElement="s2e1"`, `presentation:preset-id="ooo-entrance-appear"`,
		`<presentation:notes draw:style-name="dp1">`, `presentation:class="notes"`, `Stress the`,
		`<table:table-header-rows><table:table-row>`, `<draw:image xlink:href="Pictures/image1.png"`, `<svg:desc>Cost per week</svg:desc>`,
	} {
		if !strings.Contains(c, want) {
			t.Errorf("content lacks %s", want)
		}
	}
	if strings.Count(c, "<draw:page ") != 3 {
		t.Errorf("%d pages", strings.Count(c, "<draw:page "))
	}
	s := string(ps["styles.xml"])
	for _, want := range []string{`<style:master-page style:name="Title"`, `<style:master-page style:name="Section"`, `<style:master-page style:name="Content"`,
		`fo:page-width="33.867cm" fo:page-height="19.050cm"`, `<text:page-number>`} {
		if !strings.Contains(s, want) {
			t.Errorf("styles lack %s", want)
		}
	}
}
