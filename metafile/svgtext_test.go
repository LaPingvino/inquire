// SPDX-License-Identifier: MIT

package metafile

import (
	"math"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/LaPingvino/inquire/pdfw"
)

// testFonts has "Jost" at 400 and 700, upright and italic (the Go
// fonts), and nothing else.
func testFonts(t *testing.T) Fonts {
	t.Helper()
	load := func(b []byte) *pdfw.FontFile {
		ff, err := pdfw.CachedFont(b, 0)
		if err != nil {
			t.Fatal(err)
		}
		return ff
	}
	reg, bold, it := load(goregular.TTF), load(gobold.TTF), load(goitalic.TTF)
	return func(name string, weight int, italic bool) (Face, bool) {
		if name != "Jost" {
			return Face{}, false
		}
		switch {
		case italic:
			return Face{File: it, Family: "Jost", Sub: "Italic", Weight: 400, Italic: true}, true
		case weight >= 600:
			return Face{File: bold, Family: "Jost", Sub: "Bold", Weight: 700}, true
		}
		return Face{File: reg, Family: "Jost", Sub: "Regular", Weight: 400}, true
	}
}

func textOps(p *Picture) []*textRun {
	var out []*textRun
	for _, o := range p.ops {
		if o.Kind == opText {
			out = append(out, o.Text)
		}
	}
	return out
}

// tspans keep their place among the text's words and their own style;
// an absolute x starts a chunk anchored by itself; dy and letter
// spacing move what follows; white space collapses as a browser's.
func TestSVGTspans(t *testing.T) {
	fonts := testFonts(t)
	p, err := DecodeSVGFonts([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="200" height="100">`+
		`<text x="100" y="20" font-family="Jost, sans-serif" font-size="10" text-anchor="middle">
		  Big   <tspan font-weight="bold" fill="red">Bold</tspan> end
		  <tspan x="100" dy="12" letter-spacing="2" font-style="italic">Next</tspan>
		</text></svg>`), fonts)
	if err != nil {
		t.Fatal(err)
	}
	ts := textOps(p)
	var got []string
	for _, r := range ts {
		got = append(got, r.Text)
	}
	if strings.Join(got, "|") != "Big |Bold| end|Next" {
		t.Fatalf("runs %q, want Big |Bold| end|Next", got)
	}
	reg, _ := fonts("Jost", 400, false)
	bold, _ := fonts("Jost", 700, false)
	it, _ := fonts("Jost", 400, true)
	if ts[0].Font.File != reg.File || ts[1].Font.File != bold.File || ts[3].Font.File != it.File {
		t.Error("the runs are not in their own faces")
	}
	if ts[1].Color.R != 255 || ts[1].Color.G != 0 {
		t.Errorf("the bold tspan's fill is %v, want red", ts[1].Color)
	}
	// the first chunk centred on x 100 (75pt): its runs abut
	w := ts[0].Width + ts[1].Width + ts[2].Width
	if d := math.Abs(ts[0].Origin.X + w/2 - 75); d > 0.01 {
		t.Errorf("the first chunk's centre is %.2fpt off 75pt", d)
	}
	if d := math.Abs(ts[0].Origin.X + ts[0].Width - ts[1].Origin.X); d > 0.01 {
		t.Errorf("the bold tspan starts %.2fpt off the end of the run before it", d)
	}
	// the second: its own chunk, one line down, letter-spaced
	if d := math.Abs(ts[3].Origin.X + ts[3].Width/2 - 75); d > 0.01 {
		t.Errorf("the second chunk's centre is %.2fpt off 75pt", d)
	}
	if d := math.Abs(ts[3].Origin.Y - 32*0.75); d > 0.01 {
		t.Errorf("the second line's baseline is %.2fpt off", d)
	}
	plain := textWidth(ts[3].Font, "Next", ts[3].Size)
	if d := math.Abs(ts[3].Width - plain - 4*2*0.75); d > 0.01 || ts[3].Spacing != 1.5 {
		t.Errorf("letter spacing: width %.2f over %.2f, spacing %v", ts[3].Width, plain, ts[3].Spacing)
	}
	if len(p.Notes) != 0 || len(p.Unsupported) != 0 {
		t.Errorf("notes %v, unsupported %v", p.Notes, p.Unsupported)
	}
}

// An end-anchored label ends at its x by the found face's widths; its
// halo (paint-order stroke) is an outline drawn before every fill.
func TestSVGHaloAndAnchor(t *testing.T) {
	p, err := DecodeSVGFonts([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="200" height="100">`+
		`<text x="100" y="20" font-family="Jost" font-size="9" text-anchor="end" stroke="white" stroke-width="2.5" `+
		`stroke-linejoin="round" paint-order="stroke">Market Square</text>`+
		`<text x="10" y="40" font-family="Jost" font-size="9" stroke="blue">Over</text></svg>`), testFonts(t))
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, o := range p.ops {
		kinds = append(kinds, map[int]string{opText: "text", opStroke: "stroke"}[o.Kind])
	}
	if strings.Join(kinds, " ") != "stroke text text stroke" {
		t.Fatalf("ops %v, want the halo under its text, the plain stroke over its own", kinds)
	}
	if p.ops[0].Pen.Join != 1 || math.Abs(p.ops[0].Pen.Width-2.5*0.75) > 0.01 {
		t.Errorf("halo pen %+v", p.ops[0].Pen)
	}
	tr := p.ops[1].Text
	want := textWidth(tr.Font, "Market Square", tr.Size)
	if tr.Font.File == nil || math.Abs(tr.Width-want) > 0.01 || math.Abs(tr.Origin.X+tr.Width-75) > 0.01 {
		t.Errorf("label from %.2f, %.2f wide (want %.2f), should end at 75pt", tr.Origin.X, tr.Width, want)
	}
}

// Only what falls back is said: a list none of whose families is
// found, once, naming the embedded face of its kind it prints in; a face
// of another weight or slant; a generic family and a found one say
// nothing. Every text has a face to embed.
func TestSVGFontNotes(t *testing.T) {
	p, err := DecodeSVGFonts([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="200" height="100">`+
		`<text x="1" y="10" font-family="Jost">a</text><text x="1" y="20" font-family="monospace">b</text>`+
		`<text x="1" y="30" font-family="Missing, Jost">c</text>`+
		`<text x="1" y="40" font-family="Gone" font-weight="bold">d</text><text x="1" y="50" font-family="Gone">e</text>`+
		`<text x="1" y="60" style="font: italic 600 12px Jost, serif">f</text></svg>`), testFonts(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Notes) != 2 || p.Notes[0].Code != "font_substituted" ||
		!strings.HasPrefix(p.Notes[0].Message, `font "Gone" is not on this computer: its text prints in `) ||
		strings.Contains(p.Notes[0].Message, "Helvetica") ||
		p.Notes[1].Message != "Jost at weight 600 italic is not on this computer: its text prints in Jost Italic (weight 400 italic)" {
		t.Errorf("notes %+v", p.Notes)
	}
	ts := textOps(p)
	for _, r := range ts {
		if r.Font.File == nil {
			t.Errorf("%q in %q has no face to embed", r.Text, r.Font.Family)
		}
	}
	if f := ts[len(ts)-1]; f.Font.File == nil || !f.Font.Italic || f.Font.Weight != 600 || math.Abs(f.Size-9) > 0.01 {
		t.Errorf("the font shorthand gave %+v at %v", f.Font, f.Size)
	}
}

// Text in mixed content reads in the file's order.
func TestSVGTextOrder(t *testing.T) {
	p, err := DecodeSVGFonts([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="200" height="100">`+
		`<text x="1" y="10">A<tspan>B</tspan>C</text></svg>`), nil)
	if err != nil {
		t.Fatal(err)
	}
	var got string
	for _, r := range textOps(p) {
		got += r.Text
	}
	if got != "ABC" {
		t.Errorf("read %q, want ABC", got)
	}
}

// The PNG paints a label in its found face with its halo around it: a
// writer's stand-in of an SVG (DrawableSVG) has its text, which the
// raster path (oksvg) leaves out.
func TestSVGTextPNG(t *testing.T) {
	data := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="80" height="30">` +
		`<text x="40" y="20" font-family="Jost" font-size="14" text-anchor="middle" stroke="white" stroke-width="4" ` +
		`paint-order="stroke" fill="black">Quay</text></svg>`)
	p, err := DecodeSVGFonts(data, testFonts(t))
	if err != nil {
		t.Fatal(err)
	}
	img, err := p.Image(144)
	if err != nil {
		t.Fatal(err)
	}
	black, white := 0, 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.RGBAAt(x, y)
			switch {
			case c.A == 255 && c.R < 40:
				black++
			case c.A == 255 && c.R > 215:
				white++
			}
		}
	}
	if black < 50 || white < 50 {
		t.Errorf("%d black and %d white pixels: the label or its halo is missing", black, white)
	}
	if DrawableSVG(data) == nil {
		t.Error("an SVG of text alone is not drawable for a writer's stand-in")
	}
}
