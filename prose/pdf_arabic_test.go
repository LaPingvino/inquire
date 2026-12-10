package prose

import (
	"image"
	"math"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/canvas"
)

// inkBox is the box of img's dark pixels between x0 and x1, and whether
// there are any.
func inkBox(img *image.RGBA, x0, x1 int) (image.Rectangle, bool) {
	var box image.Rectangle
	found := false
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := max(x0, b.Min.X); x < min(x1, b.Max.X); x++ {
			if c := img.RGBAAt(x, y); int(c.R)+int(c.G)+int(c.B) < 3*128 {
				if p := image.Rect(x, y, x+1, y+1); found {
					box = box.Union(p)
				} else {
					box, found = p, true
				}
			}
		}
	}
	return box, found
}

// Arabic beside Latin is as large as it and on its baseline: in the
// computer's proportional Arabic face, not Courier Badi's, whose Arabic
// is drawn for a monospaced cell (its lam-alef 0.53 em high where the
// text's H is 0.7, its foot 0.11 em above the baseline). The letters are
// seen and lam-alef (سلا), which have no descender: their ink's foot is
// the baseline.
func TestPDFArabicBesideLatin(t *testing.T) {
	regular, _ := systemArabic("")
	if regular == nil {
		t.Skip("no proportional Arabic face on this computer: Arabic is in Courier Badi")
	}
	if _, unshaped := canvas.ShaperOf(regular).Shape("بنت سلا"); unshaped > 0 {
		t.Skip("the computer's Arabic face composes no presentation forms (composeArabic): Arabic is in Courier Badi")
	}
	_, drawing := written(t, FromMarkdown("Hxx سلا Hxx"))
	const scale = 8
	img := drawing.Image(0, scale)
	var latin *canvas.Text
	ax0, ax1 := math.Inf(1), math.Inf(-1)
	for _, m := range drawing.Pages[0].Marks {
		tx, ok := m.(canvas.Text)
		if !ok {
			continue
		}
		switch {
		case latin == nil && strings.HasPrefix(tx.Text, "H"):
			latin = &tx
		case strings.IndexFunc(tx.Text, rtlLetter) >= 0:
			ax0, ax1 = math.Min(ax0, tx.X), math.Max(ax1, tx.X+tx.Width)
			if tx.Font != faceArabic {
				t.Errorf("%q is in %q, not the computer's Arabic face", tx.Text, tx.Font)
			}
		}
	}
	if latin == nil || ax1 < ax0 {
		t.Fatal("no Latin or no Arabic drawn")
	}
	hBox, ok := inkBox(img, int(latin.X*scale), int(math.Ceil((latin.X+latin.Width)*scale)))
	aBox, ok2 := inkBox(img, int(ax0*scale), int(math.Ceil(ax1*scale)))
	if !ok || !ok2 {
		t.Fatal("no ink for the Latin or the Arabic")
	}
	em := latin.Size * scale
	base := float64(hBox.Max.Y) // the Latin's foot: its baseline
	capH, arH := base-float64(hBox.Min.Y), base-float64(aBox.Min.Y)
	if arH < 0.85*capH || arH > 1.35*capH {
		t.Errorf("the Arabic is %.2f em high beside an H of %.2f em", arH/em, capH/em)
	}
	if d := float64(aBox.Max.Y) - base; math.Abs(d) > 0.08*em {
		t.Errorf("the Arabic's foot is %.2f em from the Latin's baseline (down: positive)", d/em)
	}
}
