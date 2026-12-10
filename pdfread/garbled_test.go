package pdfread

import (
	"testing"
)

// Words of a printed script look like words; a scan's stray marks, glued
// punctuation, mixed case and spread letters do not.
func TestTextQualityWords(t *testing.T) {
	for _, c := range []struct {
		text string
		odd  int
	}{
		{"INT. HOUSE - DAY", 0},
		{"He's well-known in the U.S.A. -- since 1,000 B.C. at 3:15, the 21st.", 0},
		{"McDONALD (O.S.) and/or MacLeod... scene 12A, 4-A, 80s", 0},
		{"Tink ! « Oui ! » Je te tiens ? ... Bram", 0},
		{"Love you ♪ & 20% off — fine {{12}}", 0},
		{"שלום, עולם! צה״ל", 0},
		{"Привет, мир. Ἐν ἀρχῇ ἦν ὁ λόγος", 0},
		{"你好，世界。「こんにちは」", 0},
		{"_ Marta (softly) |", 2},
		{"door. }", 1},
		{"Ivo_(pointing l0ve tHe", 3},
		{"THE OLD“MILL”", 1},
		{"T H R E E", 5}, // every letter of the spread word
		{"Рrivet", 1},    // a Cyrillic Р before Latin letters
	} {
		var q TextQuality
		q.add(c.text)
		if q.Odd != c.odd {
			t.Errorf("%q: %d odd, want %d", c.text, q.Odd, c.odd)
		}
	}
}

// A line whose words sit at two heights (a skewed scan's layer) counts
// as split.
func TestSplitLines(t *testing.T) {
	var ls []Line
	for i, text := range []string{"one line here", "the next one", "and its", "rest a little lower", "another line", "the last"} {
		y := 1 + float64(i)/6
		if i == 3 {
			y = ls[2].Y + 0.04
		}
		if i > 3 {
			y = 1 + float64(i-1)/6
		}
		ls = append(ls, ln(1, y, at(1.5, text)))
	}
	if q := qualityOf(ls); q.Split != 1 || q.Odd != 0 {
		t.Errorf("%+v", q)
	}
}
