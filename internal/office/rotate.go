package office

import (
	"math"

	"github.com/LaPingvino/inquire/units"
)

// Turned frames (layout's rotate): the frame's X, Y, W, H are the box it
// covers on the page; office formats place the unturned box and turn it.
// A quarter turn sets the text across (W and H swapped).

// Inner is a turned frame's unturned size: W and H swapped at a quarter
// turn.
func Inner(w, h units.Length, deg float64) (units.Length, units.Length) {
	if math.Mod(math.Abs(deg), 180) == 90 {
		return h, w
	}
	return w, h
}

// Outer is the box a box of the unturned size iw × ih covers turned (a
// quarter turn: swapped; other angles as Inner takes them back: the same).
func Outer(iw, ih units.Length, deg float64) (units.Length, units.Length) { return Inner(iw, ih, deg) }

// TurnOrigin is where the unturned box's top left corner lands when a
// box of the turned frame's (x, y, w, h on the page) is turned deg
// degrees counter-clockwise about its centre: ODF's draw:transform's
// translate after its rotate.
func TurnOrigin(x, y, w, h units.Length, deg float64) (units.Length, units.Length) {
	iw, ih := Inner(w, h, deg)
	s, c := sinCos(deg)
	cx, cy := x.Pt()+w.Pt()/2, y.Pt()+h.Pt()/2
	hx, hy := iw.Pt()/2, ih.Pt()/2
	// (counter-clockwise as seen, y down: x' = x cos + y sin, y' = -x sin + y cos)
	return units.Length(cx - (hx*c + hy*s)), units.Length(cy - (-hx*s + hy*c))
}

// TurnedBox is the frame's box from the unturned box's top left corner
// (TurnOrigin's), its unturned size and the angle.
func TurnedBox(ox, oy, iw, ih units.Length, deg float64) (x, y, w, h units.Length) {
	s, c := sinCos(deg)
	hx, hy := iw.Pt()/2, ih.Pt()/2
	cx, cy := ox.Pt()+hx*c+hy*s, oy.Pt()-hx*s+hy*c
	w, h = Outer(iw, ih, deg)
	return units.Length(cx - w.Pt()/2), units.Length(cy - h.Pt()/2), w, h
}

// sinCos is an angle's sine and cosine, exact at quarter turns.
func sinCos(deg float64) (s, c float64) {
	switch math.Mod(math.Mod(deg, 360)+360, 360) {
	case 0:
		return 0, 1
	case 90:
		return 1, 0
	case 180:
		return 0, -1
	case 270:
		return -1, 0
	}
	return math.Sincos(deg * math.Pi / 180)
}
