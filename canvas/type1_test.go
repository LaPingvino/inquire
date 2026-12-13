package canvas

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"math"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/pdfw"
)

// Bitstream Charter (Type 1, its .pfb) converted to TrueType: the PDF
// writer reads it, its characters mapped by their glyphs' names, each
// as wide as its charstring's hsbw says and drawn where its .afm's
// bounding box is: é and Å are accented letters seac composes, the
// accent above its base.
func TestType1Font(t *testing.T) {
	data := fixture(t, "bchr8a.pfb")
	if !IsType1(data) {
		t.Fatal("not taken for a Type 1 font")
	}
	out, err := Type1Font(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pdfw.ParseFont(out, 0); err != nil {
		t.Fatalf("the PDF writer cannot read it: %v", err)
	}
	if ShaperOf(out) == nil {
		t.Fatal("no shaper")
	}
	// bchr8a.afm: WX and B
	for r, want := range map[rune][5]float64{
		',': {278, 39, -169, 208, 107},
		'H': {738, 32, 0, 706, 672},
		'o': {539, 37, -10, 503, 491},
		'é': {491, 37, -10, 449, 737},
		'Å': {639, -8, 0, 651, 963},
	} {
		adv, b := glyphOf(t, out, r)
		got := [5]float64{adv, float64(b.Min.X) / 64, -float64(b.Max.Y) / 64, float64(b.Max.X) / 64, -float64(b.Min.Y) / 64}
		for i := range got {
			if math.Abs(got[i]-want[i]) > 1 {
				t.Errorf("%q: advance and box %v, want %v", r, got, want)
				break
			}
		}
	}
}

// The same font as text (.pfa: its encrypted part in hexadecimal after
// eexec) is the same TrueType font.
func TestType1FontPFA(t *testing.T) {
	pfb := fixture(t, "bchr8a.pfb")
	var pfa []byte
	for b := pfb; len(b) >= 6 && b[0] == 0x80 && b[1] != 3; {
		n := int(binary.LittleEndian.Uint32(b[2:]))
		seg := b[6 : 6+n]
		if b[1] == 1 {
			pfa = append(pfa, seg...)
		} else {
			for len(seg) > 0 {
				k := min(32, len(seg))
				pfa = append(append(pfa, hex.EncodeToString(seg[:k])...), '\n')
				seg = seg[k:]
			}
		}
		b = b[6+n:]
	}
	pfa = append(pfa, strings.Repeat("0", 512)+"\ncleartomark\n"...)
	if !IsType1(pfa) {
		t.Fatal("a .pfa not taken for a Type 1 font")
	}
	a, err := Type1Font(pfa)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Type1Font(pfb)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Error("the .pfa's font is not the .pfb's")
	}
}
