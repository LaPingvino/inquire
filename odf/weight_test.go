package odf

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
	checkodf(t, p)
}

// ODF says weights natively: fo:font-weight="300".
func checkodf(t *testing.T, p style.Props) {
	t.Helper()
	if p.Weight == nil || *p.Weight != 300 || p.Font == nil || *p.Font != "Lato" {
		t.Errorf("read back as font %v weight %v, want Lato 300", p.Font, p.Weight)
	}
	_ = strings.TrimSpace
}
