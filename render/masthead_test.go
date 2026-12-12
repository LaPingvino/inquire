package render

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/typeset"
)

// masthead is a newsletter's head as a word processor lays it out: a
// header whose first line sets two text frames as characters, the
// second pushed to the right margin by a right tab stop, a title frame
// as wide as its text, and a line spread across by a centre and a right
// stop; the body under it keeps its first paragraph's space before.
const masthead = `+++
[layout.page]
page-numbers = false
space-at-top = true

[[layout.frames]]
name = "Head"
anchor = "page"
page = 1
region = "header"
x = "2cm"
y = "2cm"
w = "17cm"
grow = true
wrap = "none"

[[layout.frames]]
name = "Crest"
anchor = "char"
w = "3cm"
h = "2cm"
grow = true

[[layout.frames]]
name = "Logo"
anchor = "char"
y = "-2.5cm"
w = "5cm"
h = "2cm"
grow = true

[[layout.frames]]
name = "Title"
anchor = "paragraph"
x = "9cm"
y = "0.5cm"
w = "1cm"
h = "0.5cm"
grow = true
fit-width = true
wrap = "around"

[styles.paragraph.Normal]
font = "Arial"
size = 12
line-height = "100%"
space-before = 0
space-after = 0
+++
::: {#Head frame=Head}
::: {#Title frame=Title}
{size=24pt bold=true}
Gazette
:::

::: {#Crest frame=Crest}
Crest
:::

::: {#Logo frame=Logo}
{align=right}
Logotext
:::

{#h1 tabs="8.5cm center; 17cm right"}
[]{frame=Crest}		[]{frame=Logo}

{#h2 size=10pt color="#ffffff" tabs="8.5cm center; 17cm right"}
Volume	Issue	Month
:::

{space-before=6pt}
Body text starts here.
`

func mastheadTexts(t *testing.T, src string) []canvas.Text {
	t.Helper()
	was := Family
	Family = func(string, bool, bool) []byte { return nil } // the PDF's own face: the same on every computer
	face := Face
	defer func() { Face = face }()
	Face = func(string, int, bool) (typeset.FaceFound, bool) { return typeset.FaceFound{}, true }
	defer func() { Family = was }()
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Drawing.Pages) != 1 {
		t.Fatalf("%d pages", len(res.Drawing.Pages))
	}
	return texts(res.Drawing.Pages[0])
}

func TestMasthead(t *testing.T) {
	ts := mastheadTexts(t, masthead)
	cm := 72 / 2.54
	near := func(what string, got, want float64) {
		t.Helper()
		if math.Abs(got-want) > 0.05*cm {
			t.Errorf("%s at %.2fcm, want %.2fcm", what, got/cm, want/cm)
		}
	}
	get := func(s string) canvas.Text {
		t.Helper()
		x := find(ts, s)
		if x == nil {
			t.Fatalf("no %q in %+v", s, ts)
		}
		return *x
	}
	vol, issue, month := get("Volume"), get("Issue"), get("Month")
	near("Volume's left", vol.X, 2*cm)
	near("Issue's centre (centre tab)", issue.X+issue.Width/2, 2*cm+8.5*cm)
	near("Month's right (right tab)", month.X+month.Width, 2*cm+17*cm)
	if vol.Color.R != 255 || vol.Color.G != 255 {
		t.Errorf("the line's own colour is lost: %+v", vol.Color)
	}
	logo := get("Logotext")
	near("the logo frame's right (pushed by the right tab)", logo.X+logo.Width, 19*cm)
	crest := get("Crest")
	near("the crest frame's left", crest.X, 2*cm)
	title := get("Gazette")
	near("the title frame's left", title.X, 11*cm)
	if title.Text != "Gazette" {
		t.Errorf("the title frame wraps its text: %q", title.Text)
	}
	if vol.Y <= crest.Y {
		t.Errorf("the second line (%.2f) is not under the first (%.2f)", vol.Y, crest.Y)
	}
	// the body's first paragraph keeps its space before it at the top
	// (space-at-top; without it too: set on the paragraph itself, at the
	// document's start)
	body := get("Body")
	for _, edit := range [][2]string{{"space-at-top = true\n", ""}, {"", ""}} {
		kept := mastheadTexts(t, strings.Replace(masthead, edit[0], edit[1], 1))
		none := mastheadTexts(t, strings.Replace(strings.Replace(masthead, edit[0], edit[1], 1), "{space-before=6pt}\n", "", 1))
		if d := find(kept, "Body").Y - find(none, "Body").Y; math.Abs(d-6) > 0.1 || find(kept, "Body").Y != body.Y {
			t.Errorf("%q: the space before at the top is %.2fpt, want 6pt", edit[0], d)
		}
	}
}
