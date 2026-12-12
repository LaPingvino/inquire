package formats

import (
	"bytes"
	"encoding/hex"
	"image/png"
	"regexp"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

const labelSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="120" height="30">` +
	`<text x="60" y="20" font-family="'No Such Face', sans-serif" font-size="16" text-anchor="middle">Quay</text></svg>`

// An SVG RTF draws as a PNG has its text (oksvg drew none), and the
// font it lacks is said in convert's report.
func TestSVGTextInRTFStandIn(t *testing.T) {
	b, err := bundle.Parse("![map](map.svg)\n")
	if err != nil {
		t.Fatal(err)
	}
	b.Files = map[string][]byte{"map.svg": []byte(labelSVG)}
	f, _ := Lookup("rtf")
	var losses []string
	var out bytes.Buffer
	if err := f.Write(b, &out, Options{Warn: func(l string) { losses = append(losses, l) }}); err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`\\pngblip[^\n]*\n((?:[0-9a-f]+\n?)+)\}`).FindStringSubmatch(out.String())
	if m == nil {
		t.Fatal("no PNG for the SVG")
	}
	data, err := hex.DecodeString(strings.ReplaceAll(m[1], "\n", ""))
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	dark := 0
	b0 := img.Bounds()
	for y := b0.Min.Y; y < b0.Max.Y; y++ {
		for x := b0.Min.X; x < b0.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a > 0xC000 {
				dark++
			}
		}
	}
	if dark < 50 {
		t.Errorf("the PNG has %d inked pixels: its text is not drawn", dark)
	}
	want := `map.svg (drawn as a PNG for RTF): font "No Such Face" is not on this computer: its text prints in `
	if all := strings.Join(losses, "\n"); !strings.Contains(all, want) || strings.Contains(all, "Helvetica") {
		t.Errorf("no %q in\n%s", want, strings.Join(losses, "\n"))
	}
}
