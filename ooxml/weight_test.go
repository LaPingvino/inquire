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
