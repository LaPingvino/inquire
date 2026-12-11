package odf

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office/officetest"
	"github.com/LaPingvino/inquire/layout"
)

// A header or footer frame's height is written with the room to the text
// (LibreOffice's region box is its height less that room), as a least
// height, so the frame sits whole and grows rather than clip its text;
// a frame of a fixed height reads back fixed, where it was.
func TestRegionHeights(t *testing.T) {
	src := `+++
[layout.page]
paper = "a4"
margins = "2.5cm 2cm 2.5cm 2cm"
page-numbers = false

[[layout.frames]]
name = "Head"
anchor = "page"
region = "header"
pages = "all"
x = "2cm"
y = "1cm"
w = "17cm"
h = "1cm"
background = "#ffcc00"
padding = "0.35cm"

[[layout.frames]]
name = "Foot"
anchor = "page"
region = "footer"
pages = "all"
x = "2cm"
y = "27.5cm"
w = "17cm"
h = "1cm"
background = "#99ccff"
+++

::: {#Head frame=Head}
Header text
:::

::: {#Foot frame=Foot}
Footer text
:::

Body text.
`
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Export(b, &out); err != nil {
		t.Fatal(err)
	}
	_, parts := officetest.Parts(t, out.Bytes())
	styles := string(parts["styles.xml"])
	// header: 1cm and the 0.5cm to the text at 2.5cm; footer: 1cm and
	// the 0.3cm from the text's foot at 27.2cm
	for _, want := range []string{`fo:margin-bottom="14.17pt" fo:min-height="42.52pt"`, `fo:margin-top="8.5pt" fo:min-height="36.85pt"`} {
		if !strings.Contains(styles, want) {
			t.Errorf("no %s in\n%.3000s", want, styles)
		}
	}
	if strings.Contains(styles, `<style:header-footer-properties svg:height`) {
		t.Error("a region's height fixed (LibreOffice clips its text)")
	}
	back, err := Read(out.Bytes(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range b.Layout.AnchoredFrames {
		f, ok := back.Layout.Anchored(want.Name)
		if !ok {
			t.Fatalf("no frame %s back:\n%s", want.Name, back.Layout.Encode())
		}
		if f.Grow || layout.Cm(f.Y) != layout.Cm(want.Y) || layout.Cm(f.H) != layout.Cm(want.H) {
			t.Errorf("frame %s back as %+v, want %+v", want.Name, f, want)
		}
	}
}
