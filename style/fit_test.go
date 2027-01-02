package style

import "testing"

func TestParseFocal(t *testing.T) {
	for _, c := range []struct {
		in   string
		x, y float64
		ok   bool
	}{
		{"30% 70%", 0.3, 0.7, true},
		{"left top", 0, 0, true},
		{"top left", 0, 0, true},
		{"bottom right", 1, 1, true},
		{"center", 0.5, 0.5, true},
		{"80%", 0.8, 0.5, true},
		{"right", 1, 0.5, true},
		{"0% 100%", 0, 1, true},
		{"", 0.5, 0.5, false},
		{"over there", 0.5, 0.5, false},
		{"120% 50%", 0.5, 0.5, false},
		{"30% 70% 10%", 0.5, 0.5, false},
	} {
		x, y, ok := ParseFocal(c.in)
		if ok != c.ok || ok && (x != c.x || y != c.y) {
			t.Errorf("ParseFocal(%q) = %v, %v, %v; want %v, %v, %v", c.in, x, y, ok, c.x, c.y, c.ok)
		}
	}
	if FitOf("Cover") != FitCover || FitOf(" contain ") != FitContain || FitOf("fill") != "" {
		t.Error("FitOf does not read cover/contain and refuse the rest")
	}
}
