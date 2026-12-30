package houses

import (
	"math"
	"testing"
)

func TestRegistryWellFormed(t *testing.T) {
	for _, name := range Names() {
		h := All[name]
		if h.Label == "" || h.Source == "" || h.Checked == "" {
			t.Errorf("%s: label/source/checked missing (%+v)", name, h)
		}
		if len(h.Trims) == 0 || h.Bleed <= 0 || h.SafeMargin <= 0 {
			t.Errorf("%s: trims/bleed/safe missing", name)
		}
		if h.Colour != "rgb" && h.Colour != "cmyk" && h.Colour != "srgb" {
			t.Errorf("%s: colour %q", name, h.Colour)
		}
		prev := 0
		for _, b := range h.Gutter {
			if b.Inside <= 0 || b.MaxPages != 0 && b.MaxPages <= prev {
				t.Errorf("%s: gutter band %+v out of order", name, b)
			}
			prev = b.MaxPages
		}
	}
	for _, want := range []string{"kdp", "ingram", "lulu", "pt-academic", "pt-editora"} {
		if _, ok := Of(want); !ok {
			t.Errorf("no house %s", want)
		}
	}
}

// KDP's maths, pinned: the gutter table and the spine/cover of the
// KDP guide's worked example (284 pages, 6×9in).
func TestKDPMaths(t *testing.T) {
	for pages, want := range map[int]float64{100: 0.375, 284: 0.5, 400: 0.625, 600: 0.75, 800: 0.875} {
		if got, ok := KDP.GutterFor(pages); !ok || got != want {
			t.Errorf("kdp gutter %d pages = %v,%v want %v", pages, got, ok, want)
		}
	}
	if spine, ok := KDP.SpineFor("white", 284); !ok || math.Abs(spine-0.640) > 0.001 {
		t.Errorf("kdp white spine 284pp = %.3f, want 0.640", spine)
	}
	if spine, ok := KDP.SpineFor("cream", 284); !ok || math.Abs(spine-0.710) > 0.001 {
		t.Errorf("kdp cream spine 284pp = %.3f, want 0.710", spine)
	}
	w, h, ok := KDP.CoverSize(Trim{W: 6, H: 9}, "white", 284)
	if !ok || math.Abs(w-12.890) > 0.001 || math.Abs(h-9.25) > 0.001 {
		t.Errorf("kdp cover = %.3f×%.3f, want 12.890×9.25", w, h)
	}
	// Lulu's spine formula and gutter recommendations
	if spine, ok := Lulu.SpineFor("", 444); !ok || math.Abs(spine-1.06) > 0.001 {
		t.Errorf("lulu spine 444pp = %.3f, want 1.06", spine)
	}
	if got, _ := Lulu.GutterFor(300); got != 1.0 {
		t.Errorf("lulu gutter 300pp = %v, want 1", got)
	}
	// Ingram's spine is its template's: no factor, said so
	if _, ok := Ingram.SpineFor("white", 300); ok {
		t.Error("ingram spine factor invented")
	}
	if len(Ingram.Unverified) == 0 {
		t.Error("ingram unverified fields not flagged")
	}
}
