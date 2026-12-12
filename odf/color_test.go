package odf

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

// CMYK colours go out as their RGB stand-ins, gradients as ODF's
// draw:gradient; a style's, a frame's and the page's come back as given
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
	styles := part(t, out.Bytes(), "styles.xml")
	for _, want := range []string{`fo:color="#ff0000"`, `draw:style="linear"`, `draw:angle="0deg"`, `draw:angle="90deg"`,
		`loext:gradient-stop svg:offset="0.6"`} {
		if !strings.Contains(styles, want) {
			t.Errorf("styles.xml has no %s", want)
		}
	}
	if !strings.Contains(part(t, out.Bytes(), "content.xml"), `draw:fill="gradient"`) {
		t.Errorf("the frame's gradient is not a draw:fill")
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
	if l := strings.Join(WriteLosses(b), "\n"); !strings.Contains(l, `color=cmyk(0, 0, 100%, 0)`) {
		t.Errorf("the span's CMYK colour is not said lost: %q", l)
	}
}

// A header's gradient (written by the master pages' own writer) is
// defined in styles.xml as the one it names.
func TestHeaderGradient(t *testing.T) {
	src := "+++\n[[layout.frames]]\nname = \"Head\"\nregion = \"header\"\nanchor = \"page\"\nx = \"2cm\"\ny = \"1cm\"\n" +
		"w = \"10cm\"\nh = \"1.5cm\"\nbackground = \"linear-gradient(to right, #ff0000, #0000ff)\"\n+++\n" +
		"::: {#Head frame=Head}\nHeader\n:::\n\nBody.\n"
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Export(b, &out); err != nil {
		t.Fatal(err)
	}
	styles := part(t, out.Bytes(), "styles.xml")
	i := strings.Index(styles, `draw:fill-gradient-name="`)
	if i < 0 {
		t.Fatalf("the header has no gradient fill")
	}
	name := styles[i+len(`draw:fill-gradient-name="`):]
	name = name[:strings.Index(name, `"`)]
	if !strings.Contains(styles, `<draw:gradient draw:name="`+name+`"`) {
		t.Errorf("gradient %s named but not defined", name)
	}
}

// A patched file given a new frame with a gradient defines it in its
// styles.xml, by a name of its own, beside the gradients it had.
func TestPatchGradient(t *testing.T) {
	b, err := bundle.Parse(colorSrc)
	if err != nil {
		t.Fatal(err)
	}
	var first bytes.Buffer
	if err := Export(b, &first); err != nil {
		t.Fatal(err)
	}
	p, err := Read(first.Bytes(), Options{Passthrough: true})
	if err != nil {
		t.Fatal(err)
	}
	box, _ := p.Layout.Anchored("Box")
	box.Name, box.Background = "New", "linear-gradient(45deg, #00ff00, #000000)"
	p.Layout.AnchoredFrames = append(p.Layout.AnchoredFrames, box)
	p.LayoutTOML = p.Layout.Encode()
	p.Content += "\n::: {#New frame=New}\nA new box.\n:::\n"
	p.Reparse()
	var out bytes.Buffer
	if err := Export(p, &out); err != nil {
		t.Fatal(err)
	}
	content, styles := part(t, out.Bytes(), "content.xml"), part(t, out.Bytes(), "styles.xml")
	for _, x := range []string{content, styles} {
		for i := strings.Index(x, `draw:fill-gradient-name="`); i >= 0; {
			name := x[i+len(`draw:fill-gradient-name="`):]
			name = name[:strings.Index(name, `"`)]
			if !strings.Contains(styles, `<draw:gradient draw:name="`+name+`"`) {
				t.Errorf("gradient %s named but not defined", name)
			}
			j := strings.Index(x[i+1:], `draw:fill-gradient-name="`)
			if j < 0 {
				break
			}
			i += 1 + j
		}
	}
	if !strings.Contains(styles, `draw:start-color="#00ff00"`) {
		t.Errorf("the new gradient is not in styles.xml")
	}
}
