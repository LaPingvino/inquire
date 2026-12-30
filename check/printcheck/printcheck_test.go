package printcheck

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/check"
	"github.com/LaPingvino/inquire/houses"
	"github.com/LaPingvino/inquire/render"
)

// run lays src out and runs the profile on it: the problems as
// "code: message" lines.
func run(t *testing.T, src string, files map[string][]byte, s check.Settings) string {
	t.Helper()
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range files {
		b.Files[k] = v
	}
	var buf bytes.Buffer
	res, err := render.PDF(b, &buf, render.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, p := range Run(b, res, s) {
		out = append(out, p.Code+": "+p.Message)
	}
	return strings.Join(out, "\n")
}

func lowPNG() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 100, 100))
	for i := range img.Pix {
		img.Pix[i] = 0x80
	}
	img.Set(0, 0, color.Black)
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

const printSrc = `+++
[layout.page]
paper = "432pt×648pt"
margins = "10pt 30pt 60pt 60pt"
page-numbers = false
[[layout.frames]]
name = "BG"
anchor = "page"
page = 1
x = "0pt"
y = "0pt"
w = "432pt"
h = "100pt"
background = "#336699"
wrap = "through"
[[layout.frames]]
name = "Pic"
anchor = "page"
page = 1
x = "100pt"
y = "300pt"
w = "200pt"
h = "200pt"
[[layout.frames]]
name = "Wide"
anchor = "page"
page = 1
x = "300pt"
y = "550pt"
w = "200pt"
h = "50pt"
border = "1pt solid #000000"
+++
::: {#BG frame=BG}
:::

::: {#Pic frame=Pic}
![](low.png)
:::

::: {#Wide frame=Wide}
Wide frame text.
:::

Text at the top margin.
`

// Muĉjo's cover, findings 091: what a printer turns down, measured on
// the page as laid out.
func TestPrintProfile(t *testing.T) {
	got := run(t, printSrc, map[string][]byte{"low.png": lowPNG()}, check.Settings{Profile: "print"})
	for _, want := range []string{
		"low_resolution: picture low.png prints at 36 dpi on page 1, under 300",
		"in_bleed: art runs to the page's edge at the top on page 1 with no bleed",
		"outside_safe_margin: ink crosses the safe margin (0.125in (9pt) inside the trim) at the right on page 1",
		"past_trim: #Wide runs 68.0pt past the page's edge on page 1",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	// the text 10pt from the top edge is inside the 9pt safe margin: not said
	if strings.Contains(got, "at the top on page 1, by") {
		t.Errorf("the top said:\n%s", got)
	}
	if got := run(t, printSrc, map[string][]byte{"low.png": lowPNG()}, check.Settings{}); got != "" {
		t.Errorf("no profile, said:\n%s", got)
	}
}

// Ink is measured as drawn, glyph by glyph: a safe line 5pt inside the
// text's margin is crossed, one 5pt outside it is not.
func TestInkPastSafe(t *testing.T) {
	src := "+++\n[layout.page]\npaper = \"432pt×648pt\"\nmargins = \"20pt 60pt 60pt 60pt\"\npage-numbers = false\n+++\nTitle text.\n"
	got := run(t, src, nil, check.Settings{Profile: "print", Safe: 25})
	if !strings.Contains(got, "outside_safe_margin: ink crosses the safe margin") || !strings.Contains(got, "at the top on page 1") {
		t.Errorf("ink over the safe line not said:\n%s", got)
	}
	got = run(t, src, nil, check.Settings{Profile: "print", Safe: 15})
	if got != "" {
		t.Errorf("ink inside the safe line said:\n%s", got)
	}
}

// KDP's gutter: the least inside margin by page count, from the
// houses registry the profile derives from.
func TestKDPGutter(t *testing.T) {
	for n, want := range map[int]float64{24: 27, 150: 27, 151: 36, 300: 36, 301: 45, 501: 54, 701: 63} {
		got, ok := houses.KDP.GutterFor(n)
		if !ok || got*72 != want {
			t.Errorf("kdp gutter(%d) = %vpt, want %v", n, got*72, want)
		}
	}
	src := "+++\n[styles.paragraph.Break]\npage-break-before = true\n[layout.page]\npaper = \"432pt×648pt\"\nmargins = \"36pt 36pt 36pt 18pt\"\n+++\nOne.\n\n{.Break}\nTwo.\n"
	got := run(t, src, nil, check.Settings{Profile: "kdp"})
	if !strings.Contains(got, "gutter_too_small: the inside margin is 0.25in (18pt)") || !strings.Contains(got, "least gutter of 0.375in (27pt) for 2 pages") {
		t.Errorf("gutter not said:\n%s", got)
	}
	mirrored := strings.Replace(src, "margins = \"36pt 36pt 36pt 18pt\"", "margins = \"36pt 36pt 36pt 18pt\"\nmirror-margins = true\ngutter = \"18pt\"", 1)
	if got := run(t, mirrored, nil, check.Settings{Profile: "kdp"}); strings.Contains(got, "gutter_too_small") {
		t.Errorf("an inside margin of 18pt and an 18pt gutter said too small:\n%s", got)
	}
}

// A frame's border is ink where it is drawn: a frame 1pt outside the
// safe line is said, by how far its stroke goes (findings 091: borders
// ran ~1pt past the nominal margins).
func TestBorderStrokePastSafe(t *testing.T) {
	src := `+++
[layout.page]
paper = "432pt×648pt"
page-numbers = false
[[layout.frames]]
name = "Box"
anchor = "page"
page = 1
x = "36pt"
y = "200pt"
w = "100pt"
h = "50pt"
border = "2pt solid #000000"
+++
::: {#Box frame=Box}
:::

Text.
`
	got := run(t, src, nil, check.Settings{Profile: "print", Safe: 37})
	if !strings.Contains(got, "at the left on page 1, by up to 1.") {
		t.Errorf("the stroke past the safe line not said:\n%s", got)
	}
}

// KDP measures the gutter on the page: margins at exactly KDP's least
// pass on paper, a frame's border a point into the gutter does not
// (the binding's side: a recto's left; on a verso the left is the
// outside).
func TestKDPGutterInk(t *testing.T) {
	src := `+++
[styles.paragraph.Break]
page-break-before = true
[layout.page]
paper = "432pt×648pt"
margins = "36pt 27pt 36pt 27pt"
page-numbers = false
[[layout.frames]]
name = "Box"
anchor = "page"
page = 1
pages = "all"
x = "26pt"
y = "200pt"
w = "100pt"
h = "50pt"
border = "1pt solid #000000"
+++
::: {#Box frame=Box}
:::

One.

{.Break}
Two.
`
	got := run(t, src, nil, check.Settings{Profile: "kdp"})
	if !strings.Contains(got, "gutter_too_small: ink comes within KDP's least gutter (0.375in (27pt) from the binding's edge for 2 pages) on page 1,") {
		t.Errorf("ink in the gutter not said, or said of the verso:\n%s", got)
	}
	if strings.Contains(got, "gutter_too_small: the inside margin") {
		t.Errorf("margins at KDP's least said too small:\n%s", got)
	}
}

// Under the print profile, a PDF painting RGB is said, with the colours
// the document gives in RGB and its RGB pictures; color-space = "cmyk"
// leaves only the pictures; KDP (which converts RGB itself) says none.
func TestRGBColor(t *testing.T) {
	files := map[string][]byte{"low.png": lowPNG()}
	got := run(t, printSrc, files, check.Settings{Profile: "print"})
	for _, want := range []string{"rgb_color: the PDF paints colours in RGB", "frame BG background #336699",
		"rgb_color: picture low.png (page 1) is RGB"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	press := strings.Replace(printSrc, "page-numbers = false\n", "page-numbers = false\ncolor-space = \"cmyk\"\n", 1)
	got = run(t, press, files, check.Settings{Profile: "print"})
	if strings.Contains(got, "paints colours in RGB") || !strings.Contains(got, "picture low.png (page 1) is RGB") {
		t.Errorf("color-space = cmyk:\n%s", got)
	}
	if got := run(t, printSrc, files, check.Settings{Profile: "kdp"}); strings.Contains(got, "rgb_color") {
		t.Errorf("kdp said RGB:\n%s", got)
	}
}

// A map's generic sans-serif prints in an embedded face (handover 103:
// Helvetica, unembedded, in a KDP interior); a standard font in the PDF
// is an error under the print profiles.
func TestFontsEmbedded(t *testing.T) {
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="200" height="100">` +
		`<text x="10" y="20" font-family="sans-serif" stroke="white" paint-order="stroke">Lisboa</text>` +
		`<text x="10" y="40" font-family="Jost, sans-serif" font-weight="600">Porto</text>` +
		`<text x="10" y="60" font-family="serif">Faro</text><text x="10" y="80" font-family="monospace">P1</text></svg>`)
	src := "# Map\n\n![The map](map.svg)\n"
	for _, profile := range []string{"print", "kdp"} {
		if got := run(t, src, map[string][]byte{"map.svg": svg}, check.Settings{Profile: profile}); strings.Contains(got, check.CodeFontNotEmbedded) {
			t.Errorf("%s:\n%s", profile, got)
		}
	}
	ps := unembedded(canvas.Drawing{Unembedded: []string{"Helvetica", "Times-Bold"}})
	if len(ps) != 1 || ps[0].Severity != check.Error || ps[0].Code != check.CodeFontNotEmbedded ||
		!strings.Contains(ps[0].Message, "Helvetica, Times-Bold") {
		t.Errorf("unembedded: %+v", ps)
	}
}
