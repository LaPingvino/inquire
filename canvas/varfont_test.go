package canvas

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"

	"github.com/LaPingvino/inquire/pdfw"
	"github.com/LaPingvino/inquire/pdfw/sysfont"
)

// fixture is a font of the repository's testdata/fonts.
func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "testdata", "fonts", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// glyphOf is r's advance and bounds in a font file, in font units.
func glyphOf(t *testing.T, data []byte, r rune) (adv float64, bounds fixed.Rectangle26_6) {
	t.Helper()
	f, err := sfnt.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	var buf sfnt.Buffer
	g, err := f.GlyphIndex(&buf, r)
	if err != nil || g == 0 {
		t.Fatalf("%q: no glyph (%v)", r, err)
	}
	ppem := fixed.Int26_6(f.UnitsPerEm()) * 64
	a, err := f.GlyphAdvance(&buf, g, ppem, 0)
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := f.GlyphBounds(&buf, g, ppem, 0)
	if err != nil {
		t.Fatal(err)
	}
	return float64(a) / 64, b
}

// A variable font (CFF2: Cantarell; TrueType with gvar: Adwaita Sans)
// instanced at wght 700 is a static TrueType font the PDF writer reads,
// its glyphs heavier than at 400: wider, their advances as fontTools'
// instancer has them.
func TestInstanceFont(t *testing.T) {
	for _, c := range []struct {
		file string
		adv  [2]float64 // H's advance at 400 and 700 (fontTools.varLib.instancer)
	}{
		{"Cantarell-VF-subset.otf", [2]float64{721, 742}},
		{"AdwaitaSans-VF-subset.ttf", [2]float64{1522, 1530}},
	} {
		data := fixture(t, c.file)
		var advs [2]float64
		var widths [2]fixed.Int26_6
		for i, w := range []float64{400, 700} {
			inst, err := InstanceFont(data, map[string]float64{"wght": w})
			if err != nil {
				t.Fatalf("%s at %v: %v", c.file, w, err)
			}
			if _, err := pdfw.ParseFont(inst, 0); err != nil {
				t.Fatalf("%s at %v: the PDF writer cannot read it: %v", c.file, w, err)
			}
			if ShaperOf(inst) == nil {
				t.Fatalf("%s at %v: no shaper", c.file, w)
			}
			adv, b := glyphOf(t, inst, 'H')
			advs[i], widths[i] = adv, b.Max.X-b.Min.X
		}
		if advs != c.adv {
			t.Errorf("%s: H's advance %v at 400 and 700, want %v", c.file, advs, c.adv)
		}
		if widths[1] <= widths[0] {
			t.Errorf("%s: H at 700 (%v, ink %v) not wider than at 400 (%v, ink %v)", c.file, advs[1], widths[1], advs[0], widths[0])
		}
	}
}

// A face sysfont found is read as the PDF prints it: a variable font's
// at its coordinates, a Type 1 font converted; one that cannot be says
// why (sysfont.Found.Problem, from SystemFace).
func TestFaceData(t *testing.T) {
	dir := filepath.Join("..", "testdata", "fonts")
	bold, err := faceData(sysfont.Found{Face: filepath.Join(dir, "Cantarell-VF-subset.otf") + "#0", Axes: map[string]float64{"wght": 700}})
	if err != nil {
		t.Fatal(err)
	}
	if adv, _ := glyphOf(t, bold, 'H'); adv != 742 {
		t.Errorf("Cantarell at 700: H %v wide, want 742 (its Bold's)", adv)
	}
	if _, err := faceData(sysfont.Found{Face: filepath.Join(dir, "bchb8a.pfb") + "#0"}); err != nil {
		t.Errorf("Charter Bold: %v", err)
	}
	broken := filepath.Join(t.TempDir(), "broken.pfb")
	if err := os.WriteFile(broken, []byte("%!PS-AdobeFont-1.0: Broken\n/FamilyName (Broken) def\ncurrentfile eexec\n00"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := faceData(sysfont.Found{Face: broken + "#0"}); err == nil || !strings.Contains(err.Error(), "broken.pfb cannot be read") {
		t.Errorf("a broken Type 1 font: %v", err)
	}
	if _, err := faceData(sysfont.Found{Face: filepath.Join(dir, "bchr8a.pfb") + "#0", Axes: map[string]float64{"wght": 700}}); err != nil {
		t.Errorf("a static font with axes asked: %v", err) // (a Type 1 font has none: read as it is)
	}
}
