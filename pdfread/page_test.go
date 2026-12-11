package pdfread

import (
	"strings"
	"testing"
)

// word lays out text from x (inches) in 11pt glyphs 0.08in wide each, a
// hole left (no glyph) where text has a '_'.
func word(x float64, text string, font string) []glyph {
	var gs []glyph
	for _, c := range text {
		if c != '_' {
			gs = append(gs, glyph{x: x, y: 1, size: 11, w: 0.08, s: string(c), font: font})
		}
		x += 0.08
	}
	return gs
}

func rowText(gs []glyph) string {
	var b strings.Builder
	for _, g := range gs {
		b.WriteString(g.s)
	}
	return b.String()
}

// A letter a font lacks, drawn in a fallback font after the rest of the
// line into the hole left for it, is read where it stands.
func TestStrays(t *testing.T) {
	mid := append(word(1, "exa_ple text", "Serif"), word(1+3*0.08, "m", "Fallback")...)
	if got := rowText(strays(mid)); got != "example text" {
		t.Errorf("a hole in a word: %q", got)
	}
	start := append(word(1.08, "ext line", "Serif"), word(1, "n", "Fallback")...)
	if got := rowText(strays(start)); got != "next line" {
		t.Errorf("the line's first letter: %q", got)
	}
	// a right-to-left row, drawn back glyph by glyph, stays as drawn
	var rtl []glyph
	for i, c := range []string{"א", "ב", "ג"} {
		rtl = append(rtl, glyph{x: 2 - 0.08*float64(i), y: 1, size: 11, w: 0.08, s: c})
	}
	if got := rowText(strays(rtl)); got != "אבג" {
		t.Errorf("right to left: %q", got)
	}
	// a bold drawn twice, and an accent drawn on its letter, stay as drawn
	twice := append(word(1, "bold", "F"), word(1.005, "bold", "F")...)
	if got := rowText(strays(twice)); got != "boldbold" {
		t.Errorf("drawn twice: %q", got)
	}
	accent := append(word(1, "cafe", "F"), glyph{x: 1.24, y: 1, size: 11, w: 0.04, s: "́"})
	if got := rowText(strays(accent)); got != "café" {
		t.Errorf("an accent on its letter: %q", got)
	}
}

// Letterspaced text (each letter set apart by the same gap, the spaces
// drawn) reads as words, not letters.
func TestLetterspaced(t *testing.T) {
	var gs []glyph
	x := 1.0
	for _, c := range "In the News:" {
		gs = append(gs, glyph{x: x, y: 1, size: 16, w: 0.1, s: string(c), font: "Display"})
		x += 0.1 + 0.07 // a third of an em between letters
	}
	ls := linesOf(1, gs)
	if len(ls) != 1 || ls[0].Text() != "In the News:" {
		t.Fatalf("got %q", ls[0].Text())
	}
	// text set tight, a word's gap a space the PDF left out, keeps it
	gs = append(word(1, "two", "F"), word(1.4, "words", "F")...)
	if ls := linesOf(1, gs); ls[0].Text() != "two words" {
		t.Errorf("got %q", ls[0].Text())
	}
}

// A narrow letter drawn after its line into the hole before the line's
// last letter goes in that hole.
func TestStrayBeforeLast(t *testing.T) {
	row := []glyph{
		{x: 1, y: 1, size: 11, w: 0.08, s: "a"},
		{x: 1.115, y: 1, size: 11, w: 0.08, s: "o"},
		{x: 1.08, y: 1, size: 11, w: 0.035, s: "j"},
	}
	if got := rowText(strays(row)); got != "ajo" {
		t.Errorf("got %q", got)
	}
	// the same narrow glyph two glyphs into a right-to-left row stays
	rtl := []glyph{
		{x: 1.2, y: 1, size: 11, w: 0.08, s: "א"},
		{x: 1.115, y: 1, size: 11, w: 0.08, s: "ב"},
		{x: 1.08, y: 1, size: 11, w: 0.035, s: "ג"},
	}
	if got := rowText(strays(rtl)); got != "אבג" {
		t.Errorf("right to left: %q", got)
	}
}
