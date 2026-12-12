package office

import (
	"fmt"
	"math"
	"slices"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"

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

// TurnLosses are the turns an office document does not keep: a picture
// frame's (written unturned) and a master's frames' (its page furniture
// is not turned there).
func TurnLosses(b *bundle.Bundle) []string {
	lay := b.Layout
	if lay == nil {
		return nil
	}
	var out []string
	pics := map[string]bool{}
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
		if layout.FramePicture(bl) != nil {
			pics[layout.FrameOf(bl)] = true
		}
		return true
	})
	for _, f := range lay.AnchoredFrames {
		if f.Rotate != 0 && (pics[f.Name] || f.Image != "") {
			out = append(out, fmt.Sprintf("frame %s: a picture is written unturned (rotate = %v: InQuire's PDF only)",
				f.Name, float64(f.Rotate)))
		}
	}
	for name, m := range lay.Masters {
		for _, f := range m.Frames {
			if f.Rotate != 0 {
				out = append(out, fmt.Sprintf("master %s's frame %s: written unturned (rotate = %v)", name, f.Name, float64(f.Rotate)))
			}
		}
	}
	slices.Sort(out)
	return out
}

// BookLosses are what a format with no pages of its own (RTF, .doc,
// HTML, EPUB) does not write of the running content, parts, sides and
// turned frames.
func BookLosses(b *bundle.Bundle, format string) []string {
	lay := b.Layout
	if lay == nil {
		return nil
	}
	var out []string
	if lay.Page.Running() {
		out = append(out, "[page] header and footer: "+format+" has no running heads or feet from them")
	}
	if len(lay.Parts) > 0 || lay.Page.NumberFormat != "" || lay.Page.PadPages > 1 {
		out = append(out, "parts, number-format and pad-pages: not in "+format+" (its pages numbered as it numbers them)")
	}
	side := false
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
		br, ok := style.ParseBreak(bl.Attr.Get("page-break-before"))
		side = side || ok && br.Side() != ""
		return true
	})
	for _, n := range b.Styles.Names(style.Paragraph) {
		side = side || b.Styles.Get(style.Paragraph, n).PageBreakBefore.Side() != ""
	}
	if side {
		out = append(out, "page-break-before = recto/verso: "+format+" writes a plain page break")
	}
	for _, f := range lay.AnchoredFrames {
		if f.Rotate != 0 {
			out = append(out, "turned frames (rotate): written unturned in "+format)
			break
		}
	}
	return out
}
