package press

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"math"
	"testing"
)

func TestK100Preserved(t *testing.T) {
	for _, p := range []Profile{FOGRA39, FOGRA47} {
		for _, intent := range []Intent{Perceptual, Relative, Saturation, Absolute} {
			if c := p.Convert(0, 0, 0, intent); c != (CMYK{K: 1}) {
				t.Errorf("%s %s: black = %+v, want K100 alone", p.Name, intent, c)
			}
			if c := p.Convert(0.2, 0.2, 0.2, intent); c.C != 0 || c.M != 0 || c.Y != 0 || math.Abs(c.K-0.8) > 1e-9 {
				t.Errorf("%s %s: grey = %+v, want K alone", p.Name, intent, c)
			}
			if c := p.Convert(1, 1, 1, intent); c.Total() > 0.05 {
				t.Errorf("%s %s: white = %+v, want (near) no ink", p.Name, intent, c)
			}
		}
	}
}

func TestInkLimit(t *testing.T) {
	// saturated dark colours are where total ink runs away
	for _, rgb := range [][3]float64{{0, 0, 0.4}, {0.2, 0, 0.3}, {0.05, 0.1, 0.5}, {0.3, 0.05, 0.05}} {
		for _, p := range []Profile{FOGRA39, FOGRA47} {
			c := p.Convert(rgb[0], rgb[1], rgb[2], Relative)
			if c.Total() > p.InkLimit+1e-9 {
				t.Errorf("%s %v: total %.2f over limit %.2f (%+v)", p.Name, rgb, c.Total(), p.InkLimit, c)
			}
		}
	}
	if FOGRA47.InkLimit >= FOGRA39.InkLimit {
		t.Errorf("uncoated limit %.2f not under coated %.2f", FOGRA47.InkLimit, FOGRA39.InkLimit)
	}
}

func TestIntentsDiffer(t *testing.T) {
	// a saturated blue: perceptual compresses, saturation boosts,
	// relative clips — three different separations
	perc := FOGRA39.Convert(0, 0.2, 1, Perceptual)
	rel := FOGRA39.Convert(0, 0.2, 1, Relative)
	sat := FOGRA39.Convert(0, 0.2, 1, Saturation)
	if perc == rel || sat == rel || perc == sat {
		t.Errorf("intents agree: perceptual %+v relative %+v saturation %+v", perc, rel, sat)
	}
	// absolute tints the white with the paper
	if c := FOGRA47.Convert(0.98, 0.97, 0.96, Absolute); c.Y <= 0 {
		t.Errorf("absolute near-white = %+v, want paper tint", c)
	}
}

func TestGamutEstimate(t *testing.T) {
	if !FOGRA39.OutOfGamut(0, 0, 1) {
		t.Error("pure blue in gamut on coated?")
	}
	if FOGRA39.OutOfGamut(0.85, 0.65, 0.55) { // a skin tone
		t.Error("skin tone out of gamut on coated?")
	}
	if FOGRA47.OutOfGamut(0.5, 0.5, 0.5) {
		t.Error("grey out of gamut?")
	}
	// uncoated gamut is smaller: a colour coated holds, uncoated may not
	found := false
	for r := 0.0; r <= 1; r += 0.1 {
		for g := 0.0; g <= 1; g += 0.1 {
			if !FOGRA39.OutOfGamut(r, g, 0.2) && FOGRA47.OutOfGamut(r, g, 0.2) {
				found = true
			}
		}
	}
	if !found {
		t.Error("no colour coated holds and uncoated does not")
	}
}

func painting() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			switch {
			case x < 32 && y < 32:
				img.Set(x, y, color.RGBA{0, 0, 255, 255}) // out of gamut blue
			case x >= 32 && y < 32:
				img.Set(x, y, color.RGBA{70, 15, 15, 255}) // dark red-brown: ink
			default:
				img.Set(x, y, color.RGBA{220, 200, 180, 255}) // pale ground
			}
		}
	}
	return img
}

func TestConvertImageProof(t *testing.T) {
	out, st, converted := FOGRA39.ConvertImage(painting(), Perceptual)
	if !converted || out == nil {
		t.Fatal("painting not converted")
	}
	if st.OutOfGamut < 0.2 || st.OutOfGamut > 0.3 {
		t.Errorf("out of gamut %.2f, want about a quarter (the blue)", st.OutOfGamut)
	}
	if st.MaxInk > FOGRA39.InkLimit+1e-9 {
		t.Errorf("max ink %.2f over limit", st.MaxInk)
	}
	if st.MeanInk <= 0 || st.Pixels != 64*64 {
		t.Errorf("stats %+v", st)
	}
	// already CMYK: not re-separated
	if _, _, again := FOGRA39.ConvertImage(out, Perceptual); again {
		t.Error("CMYK picture re-separated")
	}
	// proof without converting agrees in shape
	proof := FOGRA39.ProofOf(painting(), Perceptual)
	if math.Abs(proof.OutOfGamut-st.OutOfGamut) > 0.01 || proof.MaxInk > FOGRA39.InkLimit+1e-9 {
		t.Errorf("proof %+v vs converted %+v", proof, st)
	}
}

func TestICCProfile(t *testing.T) {
	for _, p := range []Profile{FOGRA39, FOGRA47} {
		icc := p.ICCProfile()
		if len(icc) < 128+4 {
			t.Fatalf("%s: profile %d bytes", p.Name, len(icc))
		}
		if got := binary.BigEndian.Uint32(icc); int(got) != len(icc) {
			t.Errorf("%s: header size %d, actual %d", p.Name, got, len(icc))
		}
		if string(icc[12:16]) != "prtr" || string(icc[16:20]) != "CMYK" || string(icc[20:24]) != "Lab " {
			t.Errorf("%s: header class/space %q %q %q", p.Name, icc[12:16], icc[16:20], icc[20:24])
		}
		if string(icc[36:40]) != "acsp" {
			t.Errorf("%s: no acsp signature", p.Name)
		}
		n := int(binary.BigEndian.Uint32(icc[128:]))
		sigs := map[string]bool{}
		for i := 0; i < n; i++ {
			e := icc[132+12*i:]
			sigs[string(e[:4])] = true
			off, size := int(binary.BigEndian.Uint32(e[4:])), int(binary.BigEndian.Uint32(e[8:]))
			if off+size > len(icc) {
				t.Errorf("%s: tag %s past end", p.Name, e[:4])
			}
		}
		for _, want := range []string{"desc", "wtpt", "A2B0", "B2A0"} {
			if !sigs[want] {
				t.Errorf("%s: no %s tag", p.Name, want)
			}
		}
		if !bytes.Contains(icc, []byte("parametric")) {
			t.Errorf("%s: profile does not say it is parametric", p.Name)
		}
		if again := p.ICCProfile(); !bytes.Equal(icc, again) {
			t.Errorf("%s: profile not deterministic", p.Name)
		}
	}
}
