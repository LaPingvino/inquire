package units

import "testing"

// CMYK reads percentages, shares and bare numbers over 1 as percentages;
// Color gives its RGB stand-in, Hex writes any colour as #rrggbb.
func TestCMYK(t *testing.T) {
	for _, tc := range []struct {
		in         string
		c, m, y, k float64
		ok         bool
	}{
		{"cmyk(0, 60%, 100%, 0)", 0, 0.6, 1, 0, true},
		{"cmyk(0, 60, 100, 0)", 0, 0.6, 1, 0, true},
		{"cmyk(0, .6, 1, 0)", 0, 0.6, 1, 0, true},
		{"device-cmyk(0 0 0 1)", 0, 0, 0, 1, true},
		{"CMYK(100%,0%,0%,0%)", 1, 0, 0, 0, true},
		{"cmyk(0, 0, 0)", 0, 0, 0, 0, false},
		{"cmyk(0, 0, 0, 120%)", 0, 0, 0, 0, false},
		{"#ff0000", 0, 0, 0, 0, false},
	} {
		c, m, y, k, ok := CMYK(tc.in)
		if ok != tc.ok || ok && (c != tc.c || m != tc.m || y != tc.y || k != tc.k) {
			t.Errorf("CMYK(%q) = %v %v %v %v %v, want %v %v %v %v %v", tc.in, c, m, y, k, ok, tc.c, tc.m, tc.y, tc.k, tc.ok)
		}
	}
	if r, g, b, ok := Color("cmyk(0, 100%, 100%, 0)"); !ok || r != 255 || g != 0 || b != 0 {
		t.Errorf("Color(cmyk red) = %d %d %d %v", r, g, b, ok)
	}
	if h := Hex("cmyk(0, 0, 0, 1)"); h != "#000000" {
		t.Errorf("Hex(cmyk black) = %q", h)
	}
	if h := Hex("#abc"); h != "#aabbcc" {
		t.Errorf("Hex(#abc) = %q", h)
	}
}

// Fields keeps a parenthesised group one word.
func TestFieldsParens(t *testing.T) {
	f := Fields("1pt solid cmyk(0, 0, 0, 1)")
	if len(f) != 3 || f[2] != "cmyk(0, 0, 0, 1)" {
		t.Errorf("Fields = %q", f)
	}
}
