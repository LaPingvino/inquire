// SPDX-License-Identifier: MIT

package pdfw

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// tjAdjustments are the numbers in a content stream's TJ arrays, in order.
func tjAdjustments(t *testing.T, c string) []float64 {
	t.Helper()
	var out []float64
	for {
		i := strings.Index(c, "] TJ")
		if i < 0 {
			return out
		}
		arr := c[strings.LastIndex(c[:i], "[")+1 : i]
		arr = regexp.MustCompile(`<[^>]*>|\([^)]*\)`).ReplaceAllString(arr, " ")
		for _, f := range strings.Fields(arr) {
			if v, err := strconv.ParseFloat(f, 64); err == nil {
				out = append(out, v)
			}
		}
		c = c[i+4:]
	}
}

// Consecutive ShowGlyphs on a baseline in one font merge into one text
// object, the gaps TJ adjustments that place each word where its own
// Td would have.
func TestShowGlyphsMergesWords(t *testing.T) {
	ff := systemFont(t, "../hostfonts/NotoSans-Regular.ttf")
	d := New()
	p := d.AddPage(595, 842)
	f := d.AddFont(ff)
	xs := []float64{72, 140.37, 210.5}
	var pens []float64
	for _, x := range xs {
		gs := f.Glyphs("word")
		p.ShowGlyphs(f, 11, x, 100, gs, TextOptions{})
		pen := x
		for _, g := range gs {
			pen += g.Advance * 11 / 1000
		}
		pens = append(pens, pen)
	}
	c := string(p.Content())
	if n := strings.Count(c, "BT "); n != 1 {
		t.Errorf("%d text objects, want 1:\n%s", n, c)
	}
	if n := strings.Count(c, "] TJ"); n != 1 {
		t.Errorf("%d TJ, want 1:\n%s", n, c)
	}
	adjs := tjAdjustments(t, c)
	if len(adjs) != 2 {
		t.Fatalf("adjustments %v, want the two gaps:\n%s", adjs, c)
	}
	for i, adj := range adjs {
		placed := pens[i] - adj*11/1000
		if math.Abs(placed-xs[i+1]) > 0.01 {
			t.Errorf("word %d placed at %v, want %v", i+2, placed, xs[i+1])
		}
	}
}

// What does not merge: another size, an operator between (a rect,
// marked content). Another baseline merges, a Td inside the text
// object (a paragraph's lines are one text object).
func TestShowGlyphsDoesNotMerge(t *testing.T) {
	ff := systemFont(t, "../hostfonts/NotoSans-Regular.ttf")
	d := New()
	p := d.AddPage(595, 842)
	f := d.AddFont(ff)
	show := func(size, x, y float64) {
		p.ShowGlyphs(f, size, x, y, f.Glyphs("word"), TextOptions{})
	}
	show(11, 72, 100)
	show(11, 140, 120) // another baseline: merges, Td inside
	show(12, 72, 120)  // another size
	p.Rect(72, 130, 50, 2, Fill)
	show(12, 140, 120) // a rect between
	p.BeginArtifact("", "")
	show(12, 200, 120) // marked content between
	p.EndMarked()
	show(12, 260, 120)
	c := string(p.Content())
	if n := strings.Count(c, "BT "); n != 5 {
		t.Errorf("%d text objects, want 5:\n%s", n, c)
	}
}

// A glyph's YOff rise is reset for the next word merged after it, in
// the same text object.
func TestShowGlyphsMergeRise(t *testing.T) {
	ff := systemFont(t, "../hostfonts/NotoSans-Regular.ttf")
	d := New()
	p := d.AddPage(595, 842)
	f := d.AddFont(ff)
	gs := f.Glyphs("a")
	gs[0].YOff = 300
	p.ShowGlyphs(f, 11, 72, 100, gs, TextOptions{})
	p.ShowGlyphs(f, 11, 90, 100, f.Glyphs("b"), TextOptions{})
	c := string(p.Content())
	if n := strings.Count(c, "BT "); n != 1 {
		t.Errorf("%d text objects, want 1:\n%s", n, c)
	}
	if !strings.Contains(c, "3.3 Ts") || !strings.Contains(c, "\n0 Ts\n") {
		t.Errorf("rise not raised and reset:\n%s", c)
	}
}

// ShowStd merges too, its gap adjustment allowing for the char and
// word spacing already in the pen.
func TestShowStdMergesWords(t *testing.T) {
	d := New()
	p := d.AddPage(595, 842)
	f := d.StdFont("Helvetica")
	o := TextOptions{CharSpacing: 0.5, WordSpacing: 2}
	p.ShowStd(f, 11, 72, 100, "hello ", o)
	p.ShowStd(f, 11, 140.25, 100, "world", o)
	c := string(p.Content())
	if n := strings.Count(c, "BT "); n != 1 {
		t.Errorf("%d text objects, want 1:\n%s", n, c)
	}
	if !strings.Contains(c, "(hello )") || !strings.Contains(c, "(world)] TJ") {
		t.Errorf("words not in one TJ:\n%s", c)
	}
	pen := 72.0
	for _, b := range []byte("hello ") {
		pen += (float64(f.widths[b])*11/1000 + o.CharSpacing)
		if b == ' ' {
			pen += o.WordSpacing
		}
	}
	adjs := tjAdjustments(t, c)
	adj := adjs[len(adjs)-1]
	if placed := pen - adj*11/1000; math.Abs(placed-140.25) > 0.01 {
		t.Errorf("second word placed at %v, want 140.25 (adjustment %v):\n%s", placed, adj, c)
	}
}

// Adjacent ShowStd calls with no gap to adjust (a word processor's
// small caps, a letter at a time) merge into a valid operator: one
// string with Tj, or an array with TJ — never several strings
// before one Tj, which no reader can parse.
func TestShowStdAdjacentLetters(t *testing.T) {
	d := New()
	p := d.AddPage(595, 842)
	f := d.StdFont("Courier")
	x := 72.0
	for _, s := range []string{"I", "Z", "I", "M", "A"} {
		p.ShowStd(f, 12, x, 100, s, TextOptions{})
		x += 7.2 // Courier's advance at 12pt
	}
	c := string(p.Content())
	if strings.Contains(c, ")(") && strings.Contains(c, ") Tj") {
		t.Errorf("several strings before one Tj:\n%s", c)
	}
	if !strings.Contains(c, "(IZIMA) Tj") && !strings.Contains(c, "[(I)(Z)(I)(M)(A)] TJ") {
		t.Errorf("adjacent letters not shown whole:\n%s", c)
	}
}
