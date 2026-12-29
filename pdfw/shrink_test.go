// SPDX-License-Identifier: MIT

package pdfw

import (
	"regexp"
	"strings"
	"testing"
)

// A word placed where the pen already is (its space glyph in the
// string, the typesetter's rounding the only difference) writes no
// TJ adjustment: the line is one string, shown with Tj. A real gap
// (justification) writes an integer adjustment of thousandths.
func TestShowGlyphsTinyGapDropped(t *testing.T) {
	ff := systemFont(t, "../hostfonts/NotoSans-Regular.ttf")
	d := New()
	p := d.AddPage(595, 842)
	f := d.AddFont(ff)
	x := 72.0
	for _, w := range []string{"one ", "two ", "three"} {
		gs := f.Glyphs(w)
		p.ShowGlyphs(f, 11, x, 100, gs, TextOptions{})
		for _, g := range gs {
			x += g.Advance * 11 / 1000
		}
	}
	c := string(p.Content())
	if strings.Contains(c, " TJ") || !strings.Contains(c, ") Tj") {
		t.Errorf("natural spacing not one Tj string:\n%q", c)
	}
	// a justified gap: an integer adjustment, no decimals
	p2 := d.AddPage(595, 842)
	p2.ShowGlyphs(f, 11, 72, 100, f.Glyphs("one "), TextOptions{})
	p2.ShowGlyphs(f, 11, 200, 100, f.Glyphs("two"), TextOptions{})
	c2 := string(p2.Content())
	if !regexp.MustCompile(`\)-\d+ \(`).MatchString(c2) || regexp.MustCompile(`-?\d+\.\d+ \(`).MatchString(c2) {
		t.Errorf("justified gap not an integer TJ adjustment:\n%q", c2)
	}
}

// A paragraph's lines are one text object moved by T* (TL set in
// it). Tf is set in every text object: Splice can move content
// earlier, before any Tf it might have relied on.
func TestShowGlyphsLinesAndFontPersist(t *testing.T) {
	ff := systemFont(t, "../hostfonts/NotoSans-Regular.ttf")
	d := New()
	p := d.AddPage(595, 842)
	f := d.AddFont(ff)
	for _, y := range []float64{100, 114.3, 128.6} {
		p.ShowGlyphs(f, 11, 72, y, f.Glyphs("line"), TextOptions{})
	}
	p.FlushText()
	p.ShowGlyphs(f, 11, 72, 160, f.Glyphs("next"), TextOptions{})
	c := string(p.Content())
	if n := strings.Count(c, "BT "); n != 2 {
		t.Errorf("%d text objects, want 2:\n%q", n, c)
	}
	if n := strings.Count(c, "T*"); n != 2 {
		t.Errorf("%d T*, want 2:\n%q", n, c)
	}
	if n := strings.Count(c, " TL"); n != 1 {
		t.Errorf("%d TL, want 1:\n%q", n, c)
	}
	if n := strings.Count(c, " Tf"); n != 2 {
		t.Errorf("%d Tf, want 2 (one a text object):\n%q", n, c)
	}
}

// Glyph codes are two raw bytes in a literal string; the bytes a
// literal string cannot hold raw are escaped, a raw CR/LF above all
// (it would read back as LF alone, corrupting the code).
func TestGlyphByteEscapes(t *testing.T) {
	var r pendingText
	for _, c := range []byte{0, 10, 13, 40, 41, 92, 'A'} {
		r.glyphByte(c)
	}
	if got, want := r.body.String(), "\x00\\n\\r\\(\\)\\\\A"; got != want {
		t.Errorf("glyph bytes %q, want %q", got, want)
	}
}
