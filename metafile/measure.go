// SPDX-License-Identifier: MIT

package metafile

import "sync"

// TextMeasurer measures text as an SVG's text prints with a set of
// fonts (DecodeSVGFonts with the same Fonts): the face a font-family
// list finds, and the faces of the computer for what it lacks, measured
// as the reader measures a text chunk to anchor it. A drawing laid out
// with it (an InqWire diagram) is measured with the widths it prints
// at. It is safe for use by several goroutines.
type TextMeasurer struct {
	mu sync.Mutex
	s  *svgPlayer
}

// NewTextMeasurer is a measurer over fonts (nil: the generic families'
// faces only, as DecodeSVG).
func NewTextMeasurer(fonts Fonts) *TextMeasurer {
	return &TextMeasurer{s: &svgPlayer{pic: &Picture{Kind: SVG}, said: map[string]bool{}, fonts: fonts,
		faces: map[faceKey]fontSpec{}}}
}

// Measure is text's width at size in the face families (a font-family
// list), weight (100–900) and slant print it in, and that face's ascent
// and descent (both positive), in points.
func (m *TextMeasurer) Measure(families string, weight int, italic bool, text string, size float64) (w, ascent, descent float64) {
	m.mu.Lock()
	f := m.s.face(families, weight, italic)
	m.mu.Unlock()
	w = textWidth(f, text, size)
	if file := f.face(); file != nil {
		ascent, descent = file.Ascent/1000*size, -file.Descent/1000*size
	}
	if ascent <= 0 {
		ascent = 0.77 * size
	}
	if descent <= 0 {
		descent = 0.23 * size
	}
	return w, ascent, descent
}

// Notes are what the faces found print otherwise than asked
// (font_substituted, font_stand_in, font_face), as DecodeSVGFonts says
// them for a picture.
func (m *TextMeasurer) Notes() []Note {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Note(nil), m.s.pic.Notes...)
}
