package units

import "testing"

func TestReadable(t *testing.T) {
	for pt, want := range map[float64]string{
		28.35: "1cm", 56.7: "2cm", 6: "6pt", 13.5: "13.5pt", 11: "11pt", 72: "1in", 36: "0.5in", 14.15: "5mm",
		0: "0pt", 18: "18pt", 10.05: "10.05pt", -18: "-18pt", 28.346456: "1cm", 2.83: "1mm", 1.42: "0.5mm",
	} {
		if got := Readable(pt); got != want {
			t.Errorf("Readable(%g) = %q, want %q", pt, got, want)
		}
		if back, err := ParseLength(Readable(pt)); err != nil || back-pt > 0.03 || pt-back > 0.03 {
			t.Errorf("Readable(%g) = %q reads back as %g", pt, Readable(pt), back)
		}
	}
}
