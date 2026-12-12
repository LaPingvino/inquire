package ooxml

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

const colorSrc = `+++
[layout.page]
background = "linear-gradient(to bottom, cmyk(100%, 60%, 0%, 40%), #000000 60%, #ffffff)"
[[layout.frames]]
name = "Box"
anchor = "page"
page = 1
x = "2cm"
y = "2cm"
w = "4cm"
h = "2cm"
background = "linear-gradient(to right, cmyk(0, 100%, 100%, 0), #0000ff)"
[styles.paragraph.Normal]
color = "cmyk(0, 100%, 100%, 0)"
+++
::: {#Box frame=Box}
Text in the box.
:::

Body with [a span]{color="cmyk(0, 0, 100%, 0)"}.
`

func part(t *testing.T, data []byte, name string) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	f, err := zr.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	x, _ := io.ReadAll(f)
	return string(x)
}

// CMYK colours go out as their RGB stand-ins, gradients as DrawingML's
// a:gradFill (a frame) and VML's (the page, two colours); a style's, a frame's and the page's come back as given
// (custom properties), a span's own CMYK colour is said lost.
func TestColorsRoundTrip(t *testing.T) {
	b, err := bundle.Parse(colorSrc)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Export(b, &out); err != nil {
		t.Fatal(err)
	}
	doc := part(t, out.Bytes(), "word/document.xml")
	for _, want := range []string{`<a:gradFill`, `<a:lin ang="0"`, `<v:fill type="gradient" color2="#ffffff" angle="0"`} {
		if !strings.Contains(doc, want) {
			t.Errorf("document.xml has no %s", want)
		}
	}
	if !strings.Contains(part(t, out.Bytes(), "word/styles.xml"), `<w:color w:val="ff0000"/>`) {
		t.Errorf("Normal's colour is not its RGB stand-in")
	}
	back, err := Read(out.Bytes(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if c := back.Styles.Get("paragraph", "Normal").Color; c == nil || *c != "cmyk(0, 100%, 100%, 0)" {
		t.Errorf("Normal's colour read back as %v", c)
	}
	if got := back.Layout.Page.Background; got != b.Layout.Page.Background || len(back.Layout.Masters) > 0 {
		t.Errorf("page background read back as %q (masters %v)", got, back.Layout.Masters)
	}
	if fr, ok := back.Layout.Anchored("Box"); !ok || fr.Background != "linear-gradient(to right, cmyk(0, 100%, 100%, 0), #0000ff)" {
		t.Errorf("frame background read back as %q", fr.Background)
	}
	if l := strings.Join(WriteLosses(b), "\n"); !strings.Contains(l, `color=cmyk(0, 0, 100%, 0)`) || !strings.Contains(l, "3 colours") {
		t.Errorf("the span's CMYK colour is not said lost: %q", l)
	}
}
