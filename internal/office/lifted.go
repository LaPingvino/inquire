package office

import (
	"strconv"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/style"
)

// A frame anchored to the body's first paragraph under a page frame that
// keeps the text off the top of page 1 (a masthead reserve: wrap =
// "none") is drawn by LibreOffice at the column's top, over the reserve:
// the paragraph's area starts there, only its lines are pushed below.
// A fresh ODT or DOCX writes such a frame as a character in a paragraph
// of its own (whose line LibreOffice does push below), aligned as the
// frame is; a custom property names it, and reading back makes it the
// paragraph frame it was, the paragraph dropped (docs/DESIGN.md §5.2).

// LiftedProp is the custom property naming a frame written so.
func LiftedProp(name string) string { return PropPrefix + "lifted:" + name }

// LiftedProps are the custom properties of the frames written so.
func LiftedProps(names []string) []Prop {
	var out []Prop
	for _, n := range names {
		out = append(out, Prop{Name: LiftedProp(n), Value: "paragraph"})
	}
	return out
}

// LiftedZProp is the custom property keeping the z of a frame written
// so where its form has none (a DOCX inline drawing).
func LiftedZProp(name string) string { return PropPrefix + "lifted-z:" + name }

// LiftedZ is the z the custom properties keep for the frame name (0:
// none).
func LiftedZ(props map[string]string, name string) int {
	z, _ := strconv.Atoi(props[LiftedZProp(name)])
	return z
}

// Lifted reports whether props mark the frame name as written so.
func Lifted(props map[string]string, name string) bool { return props[LiftedProp(name)] == "paragraph" }

// Liftable reports whether f, the frame of the body's first block, is
// written so: anchored to its paragraph, keeping text above and below
// it, aligned (or at the column's edge), in a flow that starts under a
// reserve on page 1.
func Liftable(b *bundle.Bundle, s *style.Sheet, f layout.Frame) bool {
	if f.Anchor != layout.AnchorParagraph || f.Wrap != layout.WrapNone || f.X != 0 || f.HRel != "" || f.VRel != "" ||
		f.VPos != "" || f.Y != 0 || f.Radius > 0 || HasMainFlow(b.Layout) || b.Layout == nil {
		return false
	}
	return reservedTop(b, s)
}

// reservedTop reports whether a page frame on page 1 keeps the text off
// the top of its body (wrap = "none" over the top margin's line).
func reservedTop(b *bundle.Bundle, s *style.Sheet) bool {
	pw, _, m := Page(b, s)
	for _, r := range b.Layout.AnchoredFrames {
		if r.Anchor != layout.AnchorPage || r.Region != "" || r.Wrap != layout.WrapNone || r.Page > 1 && r.Pages != "all" {
			continue
		}
		top, bottom := r.Y.Pt(), r.Y.Pt()+r.H.Pt()
		if top <= m[0]+1 && bottom > m[0] && r.X.Pt() < pw-m[1] && r.X.Pt()+r.W.Pt() > m[3] {
			return true
		}
	}
	return false
}
