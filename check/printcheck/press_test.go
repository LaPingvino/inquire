package printcheck

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/check"
)

func paintingPNG() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			if x < 32 {
				img.Set(x, y, color.RGBA{0, 0, 255, 255})
			} else {
				img.Set(x, y, color.RGBA{220, 200, 180, 255})
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

const pressSrc = `+++
[layout.page]
paper = "288pt×432pt"
page-numbers = false
color-space = "fogra39"
[styles.paragraph.Rich]
color = "cmyk(60%, 40%, 40%, 100%)"
[styles.paragraph.Heavy]
color = "cmyk(100%, 100%, 70%, 0%)"
+++
{.Rich}
Rich black text.

{.Heavy}
Heavy colour text.

![The painting](painting.png)
`

// The fogra39 profile proofs: rich-black text, the painting's
// out-of-gamut blue; the heavy colour (270%) is inside the coated
// limit and outside Ingram's 240%.
func TestPressProofProfiles(t *testing.T) {
	files := map[string][]byte{"painting.png": paintingPNG()}
	got := run(t, pressSrc, files, check.Settings{Profile: "fogra39"})
	for _, want := range []string{"rich_black_text:", "out_of_gamut:", "painting.png"} {
		if !strings.Contains(got, want) {
			t.Errorf("fogra39: no %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "total_ink_exceeded") {
		t.Errorf("fogra39: 270%% said over 300%%:\n%s", got)
	}
	if strings.Contains(got, "rgb_color") {
		t.Errorf("fogra39: separated painting said RGB:\n%s", got)
	}
	got = run(t, pressSrc, files, check.Settings{Profile: "ingram"})
	if !strings.Contains(got, "total_ink_exceeded:") || !strings.Contains(got, "240%") {
		t.Errorf("ingram: 270%% not over its 240%%:\n%s", got)
	}
	// Lulu takes sRGB: no RGB said, its 270% limit holds the heavy
	// colour exactly, rich black still said, no gamut (its converter)
	got = run(t, pressSrc, files, check.Settings{Profile: "lulu"})
	if strings.Contains(got, "rgb_color") || strings.Contains(got, "out_of_gamut") ||
		strings.Contains(got, "total_ink_exceeded") {
		t.Errorf("lulu:\n%s", got)
	}
	if !strings.Contains(got, "rich_black_text:") {
		t.Errorf("lulu: rich black not said:\n%s", got)
	}
	// an RGB document under pt-academic: RGB flagged, and the
	// painting's gamut estimated before any separation
	rgb := strings.Replace(pressSrc, "color-space = \"fogra39\"\n", "", 1)
	got = run(t, rgb, files, check.Settings{Profile: "pt-academic"})
	if !strings.Contains(got, "rgb_color") || !strings.Contains(got, "out_of_gamut:") {
		t.Errorf("pt-academic on RGB:\n%s", got)
	}
}

// A 16×23cm book at KDP is a custom trim: it prints, Amazon only.
func TestKDPCustomTrim(t *testing.T) {
	src := "+++\n[layout.page]\npaper = \"16cm×23cm\"\n+++\nText.\n"
	got := run(t, src, nil, check.Settings{Profile: "kdp"})
	if !strings.Contains(got, "custom_trim:") || !strings.Contains(got, "Expanded Distribution") {
		t.Errorf("16×23 at kdp:\n%s", got)
	}
	src = "+++\n[layout.page]\npaper = \"6in×9in\"\n+++\nText.\n"
	if got := run(t, src, nil, check.Settings{Profile: "kdp"}); strings.Contains(got, "custom_trim") {
		t.Errorf("6×9 at kdp said custom:\n%s", got)
	}
}
