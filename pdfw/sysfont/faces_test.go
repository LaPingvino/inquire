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
