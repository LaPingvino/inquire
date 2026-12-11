package render

import (
	"bytes"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
)

// letter-spacing widens a line by the room after each character, in
// the PDF (Tc) and as the page is measured: a style's, and a span's.
func TestLetterSpacing(t *testing.T) {
	b, err := bundle.Parse(`+++
[styles.paragraph.T]
letter-spacing = "3pt"
+++
{.T}
ABCDEFGHIJ

ABCDEFGHIJ

[ABCDEFGHIJ]{letter-spacing=2pt}
`)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var widths []float64
	for _, m := range res.Drawing.Pages[0].Marks {
		if tx, ok := m.(canvas.Text); ok && tx.Text == "ABCDEFGHIJ" {
			widths = append(widths, tx.Width)
		}
	}
	if len(widths) != 3 {
		t.Fatalf("texts %v", widths)
	}
	if d := widths[0] - widths[1]; d < 29.9 || d > 30.1 {
		t.Errorf("tracked by 3pt: %.2f wider than plain, want 30", d)
	}
	if d := widths[2] - widths[1]; d < 19.9 || d > 20.1 {
		t.Errorf("span tracked by 2pt: %.2f wider than plain, want 20", d)
	}
}
