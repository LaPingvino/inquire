package metafile

import (
	"bytes"
	"image/png"
	"testing"

	"github.com/LaPingvino/inquire/metafile/metafiletest"
)

// Drawable takes metafiles that draw something; StandIn draws one at
// StandInDPI for the width it is shown at, its longer side capped.
func TestStandIn(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("VCLMTF\x01\x00"), []byte("not a picture")} {
		if Drawable(data) != nil {
			t.Errorf("%q drawable", data)
		}
	}
	p := Drawable(metafiletest.SVM()) // 20 by 10 mm
	if p == nil {
		t.Fatal("the SVM is not drawable")
	}
	size := func(w float64) (int, int) {
		data, err := p.StandIn(w)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		return cfg.Width, cfg.Height
	}
	if w, h := size(0); w < 155 || w > 160 || h < 77 || h > 80 { // 20 mm at 200 dpi: 157 pixels
		t.Errorf("own size: %dx%d", w, h)
	}
	if w, _ := size(2 * p.W); w < 312 || w > 318 {
		t.Errorf("shown twice as wide: %d pixels", w)
	}
	if w, h := size(1000 * p.W); w != MaxStandInSide || h > MaxStandInSide/2+1 {
		t.Errorf("shown very large: %dx%d", w, h)
	}
}
