package sysfont

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSplitStyle(t *testing.T) {
	for in, want := range map[string]struct {
		fam    string
		w      int
		italic bool
	}{
		"Lato":                {"Lato", 0, false},
		"Lato Regular":        {"Lato", 400, false},
		"Lato Light":          {"Lato", 300, false},
		"Lato Light Italic":   {"Lato", 300, true},
		"Inter Semi Bold":     {"Inter", 600, false},
		"Noto Sans ExtraBold": {"Noto Sans", 800, false},
		"Black":               {"Black", 0, false}, // a family's name alone is never a style
		"Arial Black":         {"Arial", 900, false},
	} {
		f, w, it := SplitStyle(in)
		if f != want.fam || w != want.w || it != want.italic {
			t.Errorf("SplitStyle(%q) = %q %d %v, want %+v", in, f, w, it, want)
		}
	}
}

// Lato's faces as its files have them (OS/2 weights): plain Lato is its
// Regular, not the first face found (Black, 0.9.0's pick).
var lato = []FaceDesc{
	{Face: "Lato-Black.ttf", Sub: "Black", Weight: 900}, {Face: "Lato-BlackItalic.ttf", Sub: "Black Italic", Weight: 900, Italic: true},
	{Face: "Lato-Bold.ttf", Sub: "Bold", Weight: 700}, {Face: "Lato-BoldItalic.ttf", Sub: "Bold Italic", Weight: 700, Italic: true},
	{Face: "Lato-Hairline.ttf", Sub: "Hairline", Weight: 250}, {Face: "Lato-HairlineItalic.ttf", Sub: "Hairline Italic", Weight: 250, Italic: true},
	{Face: "Lato-Heavy.ttf", Sub: "Heavy", Weight: 800}, {Face: "Lato-HeavyItalic.ttf", Sub: "Heavy Italic", Weight: 800, Italic: true},
	{Face: "Lato-Italic.ttf", Sub: "Italic", Weight: 400, Italic: true},
	{Face: "Lato-Light.ttf", Sub: "Light", Weight: 300}, {Face: "Lato-LightItalic.ttf", Sub: "Light Italic", Weight: 300, Italic: true},
	{Face: "Lato-Medium.ttf", Sub: "Medium", Weight: 500}, {Face: "Lato-MediumItalic.ttf", Sub: "Medium Italic", Weight: 500, Italic: true},
	{Face: "Lato-Regular.ttf", Sub: "Regular", Weight: 400},
	{Face: "Lato-Semibold.ttf", Sub: "Semibold", Weight: 600}, {Face: "Lato-SemiboldItalic.ttf", Sub: "Semibold Italic", Weight: 600, Italic: true},
	{Face: "Lato-Thin.ttf", Sub: "Thin", Weight: 100}, {Face: "Lato-ThinItalic.ttf", Sub: "Thin Italic", Weight: 100, Italic: true},
}

func TestChoose(t *testing.T) {
	for _, c := range []struct {
		w      int
		italic bool
		want   string
	}{
		{400, false, "Lato-Regular.ttf"},
		{700, false, "Lato-Bold.ttf"},
		{300, false, "Lato-Light.ttf"},
		{500, false, "Lato-Medium.ttf"},
		{900, true, "Lato-BlackItalic.ttf"},
		{350, false, "Lato-Light.ttf"},    // a tie under 500: the lighter
		{550, false, "Lato-Semibold.ttf"}, // a tie from 500: the heavier
		{400, true, "Lato-Italic.ttf"},
	} {
		got, ok := Choose(lato, c.w, c.italic)
		if !ok || got.Face != c.want {
			t.Errorf("Choose(%d, %v) = %s, want %s", c.w, c.italic, got.Face, c.want)
		}
	}
	// a family without italics: the roman nearest
	var roman []FaceDesc
	for _, f := range lato {
		if !f.Italic {
			roman = append(roman, f)
		}
	}
	if got, _ := Choose(roman, 300, true); got.Face != "Lato-Light.ttf" {
		t.Errorf("italic of a roman family: %s", got.Face)
	}
	if _, ok := Choose(nil, 400, false); ok {
		t.Error("a face of none")
	}
}

// The faces of real Lato files (TeX Live's, when there), read by their
// OS/2 tables: weights and slants as the table above has them.
func TestFamilyFacesLato(t *testing.T) {
	dir := "/usr/share/texmf-dist/fonts/truetype/typoland/lato"
	files, _ := filepath.Glob(filepath.Join(dir, "Lato-*.ttf"))
	if len(files) == 0 {
		t.Skip("no Lato here")
	}
	if _, err := os.Stat(files[0]); err != nil {
		t.Skip(err)
	}
	sys.mu.Lock()
	descs := familyFaces(files, "Lato")
	sys.mu.Unlock()
	if len(descs) != len(files) {
		t.Fatalf("%d faces of %d files", len(descs), len(files))
	}
	got, _ := Choose(descs, 400, false)
	if filepath.Base(got.Face) != "Lato-Regular.ttf" || got.Weight != 400 {
		t.Errorf("Lato at 400: %s (%d)", got.Face, got.Weight)
	}
	got, _ = Choose(descs, 300, true)
	if filepath.Base(got.Face) != "Lato-LightItalic.ttf" || !got.Italic {
		t.Errorf("Lato light italic: %s", got.Face)
	}
}

// fixtures are faces of the repository's testdata/fonts.
func fixtures(names ...string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = filepath.Join("..", "..", "testdata", "fonts", n) + "#0"
	}
	return out
}

// A variable font's faces are its named instances, at the weight asked
// where its wght axis reaches: Cantarell (CFF2, which x/image cannot
// open) at 700 is its Bold, at 600 wght 600; Adwaita Sans italic is its
// Italic file's instance. A family with no italic (Cantarell) gives its
// roman, for the caller to say so.
func TestVariableFaces(t *testing.T) {
	faces := fixtures("Cantarell-VF-subset.otf", "AdwaitaSans-VF-subset.ttf", "AdwaitaSans-Italic-VF-subset.ttf")
	for _, c := range []struct {
		name   string
		weight int
		italic bool
		file   string
		sub    string
		wght   float64
	}{
		{"Cantarell", 400, false, "Cantarell-VF-subset.otf", "Regular", 400},
		{"Cantarell", 700, false, "Cantarell-VF-subset.otf", "Bold", 700},
		{"Cantarell", 600, false, "Cantarell-VF-subset.otf", "SemiBold", 600},
		{"Cantarell Light", 0, false, "Cantarell-VF-subset.otf", "Light", 300},
		{"Cantarell", 700, true, "Cantarell-VF-subset.otf", "Bold", 700},
		{"Adwaita Sans", 700, true, "AdwaitaSans-Italic-VF-subset.ttf", "Bold Italic", 700},
		{"Adwaita Sans", 400, false, "AdwaitaSans-VF-subset.ttf", "Regular", 400},
	} {
		sys.mu.Lock()
		f, ok := faceIn(faces, c.name, c.weight, c.italic)
		sys.mu.Unlock()
		path, _ := SplitFace(f.Face)
		if !ok || filepath.Base(path) != c.file || f.Sub != c.sub || f.Axes["wght"] != c.wght || f.Weight != int(c.wght) {
			t.Errorf("%s at %d italic %v: %s %q %v (%v), want %s %q wght %v", c.name, c.weight, c.italic,
				filepath.Base(path), f.Sub, f.Axes, ok, c.file, c.sub, c.wght)
		}
		if c.name == "Cantarell" && f.Italic {
			t.Errorf("Cantarell has no italic, but %+v is", f)
		}
	}
}

// A Type 1 font (.pfb) is found by its family as its header names it,
// and by the name without its foundry's: Charter is Bitstream Charter.
func TestType1Faces(t *testing.T) {
	faces := fixtures("bchr8a.pfb", "bchb8a.pfb")
	for _, c := range []struct {
		name   string
		weight int
		file   string
	}{
		{"Bitstream Charter", 400, "bchr8a.pfb"},
		{"Charter", 700, "bchb8a.pfb"},
		{"Charter Bold", 0, "bchb8a.pfb"},
	} {
		sys.mu.Lock()
		f, ok := faceIn(faces, c.name, c.weight, false)
		sys.mu.Unlock()
		path, _ := SplitFace(f.Face)
		if !ok || filepath.Base(path) != c.file || f.Family != "Bitstream Charter" || f.StandIn {
			t.Errorf("%s at %d: %+v %v, want %s", c.name, c.weight, f, ok, c.file)
		}
	}
}
