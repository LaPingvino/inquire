// SPDX-License-Identifier: MIT

package metafile

import (
	"bytes"
	"os"
	"testing"

	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/LaPingvino/inquire/canvas"
)

// An SVG's generic families, a family nobody has and a standard font's
// name all print in embedded faces: the PDF has no standard font, which
// a press turns down (handover 103: Helvetica in a KDP interior).
func TestSVGTextEmbedded(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="200" height="100">` +
		`<text x="1" y="10" font-family="sans-serif">Sans</text>` +
		`<text x="1" y="20" font-family="serif" font-weight="bold">Serif</text>` +
		`<text x="1" y="30" font-family="monospace" font-style="italic">Mono</text>` +
		`<text x="1" y="40" font-family="Nobody Has This">Gone</text>` +
		`<text x="1" y="50" font-family="Helvetica">Std</text>` +
		`<text x="1" y="60">None given ✓ ★</text></svg>`
	for _, fonts := range []Fonts{nil, SystemFonts, testFonts(t)} {
		p, err := DecodeSVGFonts([]byte(svg), fonts)
		if err != nil {
			t.Fatal(err)
		}
		r := canvas.NewRecorder(canvas.NewDoc("P", "pt", "A5"))
		r.AddPage()
		p.Draw(r, 10, 10, 200, 100)
		var b bytes.Buffer
		if err := r.Output(&b); err != nil {
			t.Fatal(err)
		}
		if u := r.Drawing().Unembedded; len(u) != 0 {
			t.Errorf("fonts not embedded: %v", u)
		}
		if bytes.Contains(b.Bytes(), []byte("/Subtype /Type1")) {
			t.Error("the PDF has a Type 1 standard font")
		}
		if png, err := p.PNG(72); err != nil || len(png) == 0 {
			t.Errorf("PNG: %v", err)
		}
	}
}

// A metafile's face by its name (EMF, WMF, SVM) with no face found for it
// prints in one of its kind, embedded.
func TestNamedFaceEmbedded(t *testing.T) {
	for _, f := range []fontSpec{{Family: "Arial", Weight: 400}, {Family: "Courier New", Weight: 700},
		{Family: "Times New Roman", Italic: true}, {Family: "No Such Face"}, {}} {
		if f.face() == nil {
			t.Errorf("%+v: no face", f)
		}
	}
}

// The kind of a face, by its letters' shapes: Noto Sans gives its I feet
// but not its l; the Go font gives its I feet and its l a tail, and reads
// as a serif.
func TestFaceKind(t *testing.T) {
	noto, err := os.ReadFile("../typeset/notosans/NotoSans-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		data []byte
		want string
	}{{noto, kindSans}, {goregular.TTF, kindSerif}, {gomono.TTF, kindMono}, {[]byte("not a font"), ""}} {
		if got := FaceKind(c.data, 0); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
	if kindFace(kindSerif, 400, false).File == nil || kindFace(kindMono, 700, true).File == nil {
		t.Error("a kind with no face")
	}
	if f := goFace(kindMono, true, true); f.File == nil || f.Family != "Go Mono" {
		t.Errorf("Go Mono: %+v", f)
	}
}
