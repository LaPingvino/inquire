package odf

import (
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/units"
)

// liftable reports whether the body's first block, a frame, is written
// as a character in a paragraph of its own (office.Liftable).
func (w *writer) liftable(b *model.Block) bool {
	return office.Liftable(w.b, w.sheet, w.frameOf(b))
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
