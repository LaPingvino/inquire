// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package typeset

import "unicode"

// A drop cap (Look.DropCap, style drop-cap): a paragraph's initial
// letter set large at its left, spanning that many lines, the first
// lines wrapping round it and the rest full width. Its baseline is
// the last spanned line's, its cap height reaching the first line's
// cap height, so the letter stands in the paragraph's own grid. A
// paragraph too short for it, a column too narrow, or a first piece
// that is no plain letter (a picture, a note, a tab) sets it as
// ordinary text instead: the degrade is the paragraph unadorned, its
// text whole. Right-to-left paragraphs are left so too, for now.

// dropCap is an initial taken out of a paragraph's pieces: the piece
// to draw, how many lines it spans, and the room it takes off those
// lines' width (its own width and the gap after it).
type dropCap struct {
	pc    piece
	lines int
	w     float64
}

// takeDropCap takes the initial out of ps when base asks for one
// (base.dropCap lines, lh high, in a column avail wide), giving the
// pieces left and the cap (nil: none, ps as it was).
func (p *pdfWriter) takeDropCap(ps []piece, base style, lh, avail float64) ([]piece, *dropCap) {
	n := base.dropCap
	if n < 2 {
		return ps, nil
	}
	i := 0
	for i < len(ps) && ps[i].space {
		i++
	}
	if i >= len(ps) {
		return ps, nil
	}
	pc := ps[i]
	if pc.text == "" || pc.pic != nil || pc.note != nil || pc.box != nil || pc.tab || pc.brk ||
		pc.anchored != nil || pc.pad || pc.figure != "" || pc.rtl || pc.glyphs || len(pc.marks) > 0 {
		return ps, nil
	}
	runes := []rune(pc.text)
	k := 0
	for k < len(runes) && isOpening(runes[k]) { // a quote or bracket goes with its letter
		k++
	}
	if k >= len(runes) || !unicode.IsLetter(runes[k]) && !unicode.IsDigit(runes[k]) {
		return ps, nil
	}
	k++
	for k < len(runes) && unicode.Is(unicode.Mn, runes[k]) { // its combining marks with it
		k++
	}
	capPc := pc
	capPc.text = string(runes[:k])
	if pc.actual != "" {
		if a := []rune(pc.actual); k <= len(a) {
			capPc.actual = string(a[:k])
		}
	}
	capPc.st.size = base.size + float64(n-1)*lh/0.7 // cap height: the first line's to the nth baseline
	capPc.st.rise, capPc.st.underline, capPc.st.strike = 0, false, false
	capPc.st.hl = highlight{}
	capPc.w = p.width(capPc)
	gap := 0.35 * base.size
	if capPc.w+gap > avail*0.6 { // too narrow a column: the text would be a sliver
		return ps, nil
	}
	rest := pc
	rest.text = string(runes[k:])
	rest.off += k
	if pc.actual != "" {
		if a := []rune(pc.actual); k <= len(a) {
			rest.actual = string(a[k:])
		}
	}
	out := make([]piece, 0, len(ps))
	out = append(out, ps[i+1:]...)
	if rest.text != "" {
		rest.w = p.width(rest)
		out = append([]piece{rest}, out...)
	}
	return out, &dropCap{pc: capPc, lines: n, w: capPc.w + gap}
}

// isOpening reports whether r is opening punctuation an initial
// carries with it (a quote, a bracket).
func isOpening(r rune) bool {
	switch r {
	case '«', '“', '‘', '"', '\'', '(', '[', '{', '‹', '‚', '„':
		return true
	}
	return false
}
