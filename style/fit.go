package style

import (
	"strconv"
	"strings"
)

// A picture's fit (Props.Fit, a picture's or frame's fit=): how it
// fills its slot.
const (
	FitCover   = "cover"   // scaled to cover the slot, cropped at its edges
	FitContain = "contain" // scaled to fit inside it, letterboxed
)

// FitOf is a fit value read ("" for none or one not known: check says
// it, picture_fit).
func FitOf(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case FitCover:
		return FitCover
	case FitContain:
		return FitContain
	}
	return ""
}

// ParseFocal reads a focal point ("30% 70%", "left top", "80%": one
// value across, the height centred) as the shares of the slot's width
// and height it sits at, 0–1 each (CSS object-position's meaning: that
// point of the picture is put at that point of the slot). ok false: a
// value it cannot read (check says it, picture_fit).
func ParseFocal(s string) (x, y float64, ok bool) {
	f := strings.Fields(strings.ToLower(strings.TrimSpace(s)))
	if len(f) == 0 || len(f) > 2 {
		return 0.5, 0.5, false
	}
	share := func(v string, words map[string]float64) (float64, bool) {
		if w, is := words[v]; is {
			return w, true
		}
		if pc, is := strings.CutSuffix(v, "%"); is {
			n, err := strconv.ParseFloat(pc, 64)
			return n / 100, err == nil && n >= 0 && n <= 100
		}
		return 0, false
	}
	across := map[string]float64{"left": 0, "center": 0.5, "centre": 0.5, "right": 1}
	down := map[string]float64{"top": 0, "center": 0.5, "centre": 0.5, "bottom": 1}
	// "top left" and "bottom right" name the height first, as CSS does
	if len(f) == 2 {
		if _, is := down[f[0]]; is && f[0] != "center" && f[0] != "centre" {
			if _, is := across[f[1]]; is {
				f[0], f[1] = f[1], f[0]
			}
		}
	}
	x, ok = share(f[0], across)
	if !ok {
		return 0.5, 0.5, false
	}
	y = 0.5
	if len(f) == 2 {
		if y, ok = share(f[1], down); !ok {
			return 0.5, 0.5, false
		}
	}
	return x, y, true
}
