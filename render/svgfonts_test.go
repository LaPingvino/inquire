package render

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/pdfparse"
	"github.com/LaPingvino/inquire/typeset"
)

// jostFace is a computer with "Jost" at 400 and 700 (the Go fonts
// standing for it), no italic, and nothing else.
func jostFace(name string, weight int, _ bool) (typeset.FaceFound, bool) {
	if strings.EqualFold(name, "Noto Sans") { // the document's own
		return typeset.FaceFound{}, true
	}
	if !strings.EqualFold(name, "Jost") {
		return typeset.FaceFound{}, false
	}
	if weight >= 600 {
		return typeset.FaceFound{Data: gobold.TTF, Family: "Jost", Sub: "Bold", Weight: 700}, true
	}
	return typeset.FaceFound{Data: goregular.TTF, Family: "Jost", Sub: "Regular", Weight: 400}, true
}

// renderSVG renders a document showing one SVG; the PDF, its first
// page's text and the warnings.
func renderSVG(t *testing.T, svg []byte) (pdf, text string, warns []string) {
	t.Helper()
	b, err := bundle.Parse("Body text.\n\n![](map.svg)\n")
	if err != nil {
		t.Fatal(err)
	}
	b.Files = map[string][]byte{"map.svg": svg}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range res.Warnings {
		warns = append(warns, w.Code+": "+w.Message)
	}
	r, err := pdfparse.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	text, err = r.Page(1).GetPlainText(nil)
	if err != nil {
		t.Fatal(err)
	}
	return string(inflatedPDF(t, buf.Bytes())), text, warns
}

// handover 098/099 §7: an InqWire map's labels in "Jost, sans-serif"
// print in Jost, found as the document's text finds a family, embedded
// and read back once each (a halo is an outline, not a second copy of
// the text); only what really falls back is said (here the italic Jost
// the computer lacks).
func TestSVGTextInDocumentFonts(t *testing.T) {
	was := Face
	defer func() { Face = was }()
	Face = jostFace
	svg, err := os.ReadFile("testdata/inqwire-harbour.svg")
	if err != nil {
		t.Fatal(err)
	}
	pdf, text, warns := renderSVG(t, svg)
	for _, want := range []string{"+GoRegular", "+Go-Bold"} {
		if !strings.Contains(pdf, want) {
			t.Errorf("the map's Jost (%s) is not embedded", want)
		}
	}
	if strings.Contains(pdf, "/Helvetica") {
		t.Error("the map's text printed in Helvetica")
	}
	for _, label := range []string{"Quay", "Market Square", "Far Shore", "Harbour line", "ferry · line A"} {
		if n := strings.Count("\n"+text+"\n", "\n"+label+"\n"); n != 1 {
			t.Errorf("%q reads %d times in the page's text:\n%s", label, n, text)
		}
	}
	all := strings.Join(warns, "\n")
	if strings.Contains(all, "svg_unsupported") || strings.Contains(all, "font_substituted") {
		t.Errorf("warned for what prints as asked:\n%s", all)
	}
	if !strings.Contains(all, "font_face: map.svg: Jost at weight 400 italic is not on this computer: its text prints in Jost Regular") {
		t.Errorf("the italic Jost the computer lacks is not said:\n%s", all)
	}
}

// A family list none of whose families the computer has prints in an
// embedded face of its kind, and says so naming it; a generic family
// prints in the document's own face of its kind (the body's Noto Sans
// for sans-serif) without a word. Neither is a standard font, which a
// press turns down (handover 103).
func TestSVGTextFallbackSaid(t *testing.T) {
	was := Face
	defer func() { Face = was }()
	Face = jostFace
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="200" height="40">` +
		`<text x="10" y="20" font-family="'Nowhere Sans', Elsewhere, serif">Lost</text>` +
		`<text x="10" y="35" font-family="sans-serif">Generic</text></svg>`
	pdf, _, warns := renderSVG(t, []byte(svg))
	all := strings.Join(warns, "\n")
	want := `font_substituted: map.svg: fonts "Nowhere Sans" and "Elsewhere" are not on this computer: their text prints in `
	if !strings.Contains(all, want) || strings.Contains(all, "Times") {
		t.Errorf("no %q (with an embedded face) in\n%s", want, all)
	}
	if strings.Count(all, "font_substituted") != 1 {
		t.Errorf("the generic family warned:\n%s", all)
	}
	if strings.Contains(pdf, "/Subtype /Type1") || strings.Contains(pdf, "/Times-Roman") {
		t.Error("a standard font in the PDF")
	}
	for _, other := range []string{"LiberationSans", "DejaVuSans+", "DejaVuSans ", "Arimo"} {
		if strings.Contains(pdf, other) {
			t.Errorf("sans-serif printed in %s, not the body's face", other)
		}
	}
}

// A picture's text in the face the body is set in shares its embedded
// font: one subset, not two.
func TestSVGSharesBodyFace(t *testing.T) {
	was := Face
	defer func() { Face = was }()
	Face = jostFace
	b, err := bundle.Parse("+++\n[styles.paragraph.Normal]\nfont = \"Jost\"\n+++\nBody text.\n\n![](map.svg)\n")
	if err != nil {
		t.Fatal(err)
	}
	b.Files = map[string][]byte{"map.svg": []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="200" height="40">` +
		`<text x="10" y="20" font-family="Jost, sans-serif">Label</text></svg>`)}
	var buf bytes.Buffer
	if _, err := PDF(b, &buf, Options{}); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(inflatedPDF(t, buf.Bytes())), "/Type /FontDescriptor /FontName /"); n != 1 {
		t.Errorf("%d fonts embedded, want the body's Jost alone", n)
	}
}
