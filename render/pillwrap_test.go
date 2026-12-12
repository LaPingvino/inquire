package render

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
)

const pillWrapDoc = `+++
[layout.page]
paper = "300pt×300pt"
margins = "30pt"
page-numbers = false
[styles.character.Pill]
background = "#C61D23"
color = "#FFFFFF"
padding = "2pt 8pt"
radius = "6pt"
+++
`

// pillLines lays a paragraph out and gives each line's pill box and the
// texts drawn on it.
func pillLines(t *testing.T, para string) (boxes []canvas.Box, ts []canvas.Text) {
	t.Helper()
	b, err := bundle.Parse(pillWrapDoc + para)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	pg := res.Drawing.Pages[0]
	for _, m := range pg.Marks {
		if bx, ok := m.(canvas.Box); ok && bx.Fill && bx.FillColor.R == 0xC6 && bx.FillColor.G == 0x1D {
			boxes = append(boxes, bx)
		}
	}
	for _, x := range texts(pg) {
		if x.Color.R == 255 && x.Color.G == 255 && strings.TrimSpace(x.Text) != "" {
			ts = append(ts, x)
		}
	}
	return boxes, ts
}

// A pill broken over lines closes on each with its padding and its
// rounded ends (box-decoration-break: clone): no line's text touches its
// box's edge where the line breaks, and no box runs past the measure.
func TestPillWrapsCloned(t *testing.T) {
	for _, para := range []string{
		"Some text before the pill starts [and this pill runs on long enough to wrap over the end of the line onto the next one and even a third line of the paragraph]{.Pill} and after it.\n",
		"{align=justify}\nSome text before the pill starts [and this pill runs on long enough to wrap over the end of the line onto the next one and even a third line of the paragraph]{.Pill} and after it.\n",
		"{lang=he}\nטקסט לפני [וזה טקסט ארוך מספיק כדי לעבור לשורה הבאה ואפילו לשורה שלישית של הפסקה הזאת כאן]{.Pill} ואחריו.\n",
	} {
		boxes, ts := pillLines(t, para)
		if len(boxes) < 3 {
			t.Fatalf("%.20q: %d pill boxes, want one a line (3 or more)", para, len(boxes))
		}
		for _, bx := range boxes {
			if bx.X < 30-0.01 || bx.X+bx.W > 270+0.01 {
				t.Errorf("%.20q: a box %.1f–%.1f runs past the measure (30–270)", para, bx.X, bx.X+bx.W)
			}
			if bx.Radius <= 0 {
				t.Errorf("%.20q: a box without rounded ends", para)
			}
			for _, x := range ts {
				if x.Y < bx.Y || x.Y > bx.Y+bx.H {
					continue // another line's
				}
				if x.X < bx.X+8-0.05 || x.X+x.Width > bx.X+bx.W-8+0.05 {
					t.Errorf("%.20q: %q (%.1f–%.1f) within 8pt of its box's edge (%.1f–%.1f)", para, x.Text, x.X, x.X+x.Width, bx.X, bx.X+bx.W)
				}
			}
		}
	}
}
