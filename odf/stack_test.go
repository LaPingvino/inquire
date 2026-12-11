package odf

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office/officetest"
)

// stackDoc is a masthead over a white reserve, a rounded colophon over
// both late in the document (the 0.9.0 report: LibreOffice 24.2 drew
// the reserve over the masthead), a frame behind the text and pictures
// in lines.
const stackDoc = `+++
[[layout.frames]]
name = "Reserve"
anchor = "page"
page = 1
x = "2cm"
y = "2cm"
w = "17cm"
h = "4cm"
wrap = "none"
background = "#ffffff"
[[layout.frames]]
name = "Title"
anchor = "page"
page = 1
x = "2cm"
y = "2cm"
w = "17cm"
h = "2cm"
wrap = "through"
z = 3
[[layout.frames]]
name = "Bar"
anchor = "page"
page = 1
x = "2cm"
y = "4.5cm"
w = "17cm"
h = "1cm"
wrap = "through"
z = 3
[[layout.frames]]
name = "Watermark"
anchor = "page"
page = 1
x = "2cm"
y = "10cm"
w = "17cm"
h = "5cm"
z = -1
[[layout.frames]]
name = "Colophon"
anchor = "page"
page = 1
x = "10cm"
y = "2.5cm"
w = "8cm"
h = "3cm"
wrap = "none"
z = 2
background = "#ddef4a"
radius = "0.15cm"
+++

::: {#Title frame=Title}
TITLE
:::

::: {#Bar frame=Bar}
![](pic.png){width=1cm}
:::

::: {#Reserve frame=Reserve}
:::

::: {#Watermark frame=Watermark}
DRAFT
:::

Body text with ![](pic.png){width=1cm} a picture.

::: {#Colophon frame=Colophon}
COLOPHON
:::
`

// A fresh ODT leaves LibreOffice nothing to sort: every drawing object
// has a draw:z-index, unique and dense from 0, the frames' in InQuire's
// order (z, then the document's), the page frames written in it, those
// in front of the text saying so; reading back gives each frame's z.
func TestStackOrder(t *testing.T) {
	b, err := bundle.Parse(stackDoc)
	if err != nil {
		t.Fatal(err)
	}
	b.Files = map[string][]byte{"pic.png": officetest.PNG(4, 4)}
	var out bytes.Buffer
	if err := Export(b, &out); err != nil {
		t.Fatal(err)
	}
	_, parts := officetest.Parts(t, out.Bytes())
	content := string(parts["content.xml"])
	if strings.Contains(content, zToken) {
		t.Fatal("a placeholder left")
	}
	tags := regexp.MustCompile(`<draw:(frame|custom-shape)\b[^>]*>`).FindAllString(content, -1)
	attr := func(tag, name string) string {
		m := regexp.MustCompile(` ` + name + `="([^"]*)"`).FindStringSubmatch(tag)
		if m == nil {
			return ""
		}
		return m[1]
	}
	seen := map[int]bool{}
	rank := map[string]int{}
	var pageOrder []int
	for _, tag := range tags {
		z, err := strconv.Atoi(attr(tag, "draw:z-index"))
		if err != nil {
			t.Fatalf("no z-index: %s", tag)
		}
		if seen[z] {
			t.Errorf("z-index %d twice", z)
		}
		seen[z] = true
		rank[attr(tag, "draw:name")] = z
		if attr(tag, "text:anchor-type") == "page" {
			pageOrder = append(pageOrder, z)
		}
		st := attr(tag, "draw:style-name")
		want := `style:run-through="foreground"`
		if attr(tag, "draw:name") == "Watermark" {
			want = `style:run-through="background"`
		}
		if attr(tag, "text:anchor-type") == "page" && !regexp.MustCompile(`<style:style style:name="`+st+`"[^>]*><style:graphic-properties[^>]*`+want).MatchString(content) {
			t.Errorf("%s: its style does not say %s", attr(tag, "draw:name"), want)
		}
	}
	for z := range len(tags) {
		if !seen[z] {
			t.Errorf("z-index %d missing (not dense): %v", z, rank)
		}
	}
	for i := 1; i < len(pageOrder); i++ {
		if pageOrder[i] < pageOrder[i-1] {
			t.Errorf("page frames not written in their stacking order: %v", pageOrder)
		}
	}
	order := []string{"Watermark", "Reserve", "Colophon", "Title", "Bar"} // z -1, 0, 2, 3, 3 (Title first in the document)
	for i := 1; i < len(order); i++ {
		if rank[order[i]] <= rank[order[i-1]] {
			t.Errorf("%s (%d) not over %s (%d)", order[i], rank[order[i]], order[i-1], rank[order[i-1]])
		}
	}
	back, err := Read(out.Bytes(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	for name, z := range map[string]int{"Reserve": 0, "Title": 3, "Bar": 3, "Colophon": 2, "Watermark": -1} {
		if f, ok := back.Layout.Anchored(name); !ok || f.Z != z {
			t.Errorf("%s read back with z %d, want %d", name, f.Z, z)
		}
	}
}

// In LibreOffice the rounded colophon stands over the white reserve, as
// in InQuire (a shape whose style did not say it stands in front of the
// text went behind it, under the reserve).
func TestStackLibreOffice(t *testing.T) {
	b, err := bundle.Parse(stackDoc)
	if err != nil {
		t.Fatal(err)
	}
	b.Files = map[string][]byte{"pic.png": officetest.PNG(4, 4)}
	var out bytes.Buffer
	if err := Export(b, &out); err != nil {
		t.Fatal(err)
	}
	img := officetest.LibreOfficePage(t, out.Bytes(), ".odt", "30")
	px := func(cm float64) int { return int(cm / 2.54 * 30) }
	r, g, bl, _ := img.At(px(17), px(3.5)).RGBA()
	if r>>8 < 180 || g>>8 < 180 || bl>>8 > 140 {
		t.Errorf("the colophon is not over the reserve: %d,%d,%d", r>>8, g>>8, bl>>8)
	}
}
