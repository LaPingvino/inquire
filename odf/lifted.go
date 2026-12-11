package odf

import (
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/units"
)

// A frame anchored to the body's first paragraph under a page frame that
// keeps the text off the top of page 1 (a masthead reserve: wrap =
// "none") is drawn by LibreOffice at the column's top, over the reserve:
// the paragraph's area starts there, only its lines are pushed below.
// Such a frame is written as a character in a paragraph of its own
// (whose line LibreOffice does push below), aligned as the frame is; a
// custom property names it, and reading back makes it the paragraph
// frame it was, the paragraph dropped (docs/DESIGN.md §5).

// liftedProp is the custom property naming a frame written so.
func liftedProp(name string) string { return office.PropPrefix + "lifted:" + name }

// liftedProps are the custom properties of the frames written so.
func liftedProps(names []string) []office.Prop {
	var out []office.Prop
	for _, n := range names {
		out = append(out, office.Prop{Name: liftedProp(n), Value: "paragraph"})
	}
	return out
}

// liftable reports whether the body's first block, a frame, is written
// as a character in a paragraph of its own: anchored to its paragraph,
// keeping text above and below it, aligned (or at the column's edge),
// in a flow that starts under a reserve on page 1.
func (w *writer) liftable(b *model.Block) bool {
	f := w.frameOf(b)
	if f.Anchor != layout.AnchorParagraph || f.Wrap != layout.WrapNone || f.X != 0 || f.HRel != "" || f.VRel != "" ||
		f.VPos != "" || f.Y != 0 || f.Radius > 0 || office.HasMainFlow(w.b.Layout) {
		return false
	}
	return w.reservedTop()
}

// reservedTop reports whether a page frame on page 1 keeps the text off
// the top of its body (wrap = "none" over the top margin's line).
func (w *writer) reservedTop() bool {
	if w.b.Layout == nil {
		return false
	}
	pw, _, m := office.Page(w.b, w.sheet)
	for _, f := range w.b.Layout.AnchoredFrames {
		if f.Anchor != layout.AnchorPage || f.Region != "" || f.Wrap != layout.WrapNone || f.Page > 1 && f.Pages != "all" {
			continue
		}
		top, bottom := f.Y.Pt(), f.Y.Pt()+f.H.Pt()
		if top <= m[0]+1 && bottom > m[0] && f.X.Pt() < pw-m[1] && f.X.Pt()+f.W.Pt() > m[3] {
			return true
		}
	}
	return false
}

// liftedFrame is a frame as a character in a paragraph of its own,
// aligned as the frame (its graphic style the paragraph frame's, so it
// reads back as that).
func (w *writer) liftedFrame(b *model.Block) string {
	f := w.frameOf(b)
	x := w.freshFrame(b)
	x = strings.Replace(x, `text:anchor-type="paragraph"`, `text:anchor-type="as-char"`, 1)
	x = strings.Replace(x, ` svg:y="`+ptLen(new(units.Length))+`"`, "", 1)
	w.lifted = append(w.lifted, f.Name)
	a := model.Attr{}
	if f.HPos == "center" || f.HPos == "right" {
		a.Set("align", f.HPos)
	}
	host := &model.Block{Kind: model.Para, Attr: a}
	w.useStyle("paragraph", "Normal")
	st := w.paraStyleName("Normal", office.LeadingAttr(w.sheet, "Normal", host, true))
	return `<text:p text:style-name="` + office.Attr(st) + `">` + x + `</text:p>`
}
