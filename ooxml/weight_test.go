package ooxml

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/style"
)

// A font weight is written as the format can say it and read back.
func TestWeightRoundTrip(t *testing.T) {
	b, err := bundle.Parse("+++\n[styles.paragraph.Light]\nfont = \"Lato\"\nweight = \"light\"\n+++\n{.Light}\nThin text.\n")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Export(b, &out); err != nil {
		t.Fatal(err)
	}
	back, err := Read(out.Bytes(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	p := back.Styles.Resolve(style.Paragraph, "Light")
	checkooxml(t, p)
}

// Word has bold only: the face's name stands for the weight ("Lato
// Light", as Word names it), which prints the same.
func checkooxml(t *testing.T, p style.Props) {
	t.Helper()
	if p.Font == nil || !strings.EqualFold(*p.Font, "Lato Light") {
		t.Errorf("read back as font %v, want Lato Light", p.Font)
	}
}

// The cases Word's bold cannot say on its own: a weight on a style that
// inherits its font names the face; a span's weight with its font names
// it too; 700 with a font is bold; a span's weight with no font is said.
func TestWeightCasesDOCX(t *testing.T) {
	b, err := bundle.Parse("+++\n[styles.paragraph.Base]\nfont = \"Lato\"\n[styles.paragraph.Light]\nbased-on = \"Base\"\n" +
		"weight = 300\n[styles.paragraph.Heavy]\nfont = \"Lato\"\nweight = 700\n+++\n{.Light}\nLight.\n\n{.Heavy}\nHeavy.\n\n" +
		"A [medium]{font=\"Lato\" weight=500} word and a [thin]{weight=100} one.\n")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Export(b, &out); err != nil {
		t.Fatal(err)
	}
	back, err := Read(out.Bytes(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if p := back.Styles.Resolve(style.Paragraph, "Light"); p.Font == nil || *p.Font != "Lato Light" {
		t.Errorf("Light (font inherited) read back as %v", p.Font)
	}
	if p := back.Styles.Resolve(style.Paragraph, "Heavy"); p.Bold == nil || !*p.Bold || p.Font == nil || *p.Font != "Lato" {
		t.Errorf("Heavy (700) read back as font %v bold %v", p.Font, p.Bold)
	}
	if !strings.Contains(back.Content, `Lato Medium`) {
		t.Errorf("the span's face not named:\n%s", back.Content)
	}
	losses := strings.Join(WriteLosses(b), "\n")
	if !strings.Contains(losses, "a span's weight 100") {
		t.Errorf("the span's weight with no font not said:\n%s", losses)
	}
	if b.Styles.Get(style.Paragraph, "Light").Font != nil {
		t.Error("the document's own style was changed")
	}
}
