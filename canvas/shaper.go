package canvas

import (
	"strings"
	"sync"

	gobidi "github.com/go-text/typesetting/bidi"

	"github.com/LaPingvino/inquire/direction"
)

// Shaper prints a font's text shaped, for a program that lays out its
// own text through a Drawer (Accolade's prose PDF) in a font it added
// with AddFont, as Lexington's screenplay PDF prints it, without its
// layout:
//   - Devanagari: Width measures text as Cell prints it, and Cell prints
//     it as CellFormat would, each Devanagari run shaped by the font's
//     own features, its glyphs where the shaper puts them, in a span
//     whose ActualText is the run as written (devanagari.go);
//   - right to left: Compose joins Arabic (its letters' contextual forms,
//     lam-alef) and gives pointed Hebrew letters their presentation forms,
//     in logical order, before the text is measured and wrapped; Levels
//     and VisualRuns give a paragraph's wrapped lines their visual order
//     (UAX #9), and CellRTL prints a right-to-left run of one: turned
//     around, its brackets mirrored, its marks where the font's GPOS puts
//     them (bidi.go). The PDF holds such text in the order it is seen,
//     as browsers print it; a reader (pdftotext) gives it back as written;
//   - Arabic as glyphs: ArabicGlyphs, ArabicWidth and CellArabic print a
//     run in a proportional face (the computer's: Noto Sans Arabic,
//     Naskh, Amiri, DejaVu Sans) as its own shaping gives its glyphs,
//     read back as written (arabic_glyphs.go), for a face whose forms are
//     no characters'. Compose and CellRTL, which Lexington prints
//     Courier Badi's Arabic through, stay as they are.
//
// Other text is printed and measured as gofpdf does, without the
// direction controls (which set the order and print as nothing).
var exportedShapers sync.Map // a font's *coded (its file's identity) to its *Shaper

// ShaperOf is the shaper of a font file, the bytes given to AddFont,
// made once a file (by its contents); nil if it cannot be read.
func ShaperOf(data []byte) *Shaper {
	if len(data) == 0 {
		return nil
	}
	c := glyphCoded(data)
	if s, ok := exportedShapers.Load(c); ok {
		if sh, ok := s.(*Shaper); ok {
			return sh
		}
	}
	out := newShaper(data)
	s, _ := exportedShapers.LoadOrStore(c, out) // one Shaper per font, whoever stored it first
	if sh, ok := s.(*Shaper); ok {
		return sh
	}
	return out
}

// Width is text's width in d's current font (this shaper's) as Cell or
// CellRTL prints it: each Devanagari run as wide as shaped, the rest as
// gofpdf measures it, without the cells of what takes none (marks,
// joiners, direction controls).
func (s *Shaper) Width(d Drawer, text string) float64 {
	if s == nil {
		return d.GetStringWidth(text)
	}
	if !HasDevanagari(text) {
		return CellWidth(d, text, false)
	}
	_, w := shapedParts(d, s, text)
	return w
}

// Cell prints text from d's position, w wide and h high, as
// CellFormat(w, h, text, "", 0, align, false, 0, "") does, its
// Devanagari shaped. family, style and size (in points) are d's current
// font, this shaper's.
func (s *Shaper) Cell(d Drawer, family, style string, size, w, h float64, text, align string) {
	if s != nil {
		text = withoutControls(text)
	}
	ShapedCell(d, s, family, style, size, w, h, text, align)
}

// Compose is text as this font prints it, in logical order: its Arabic
// runs shaped by the font's own features (each letter its contextual
// form, lam-alef its ligature, as presentation forms: arabic.go), and a
// pointed Hebrew letter as its presentation form where the font has one
// (hebrew.go). A program measures, wraps and orders the composed text.
// Its Arabic is shaped in context when it is composed whole: a word
// split (by its emphasis) and composed in parts does not join across.
func (s *Shaper) Compose(text string) string {
	out, _ := s.ComposeMarks(text)
	return out
}

// ComposeMarks is Compose, with where each composed mark goes: one
// MarkPlace for each character of the composed text, nil when none is
// known (no Arabic). A program that cuts the composed text (into lines,
// runs) cuts the places with it, character for character, and prints a
// right-to-left run by CellRTLMarks.
func (s *Shaper) ComposeMarks(text string) (string, []MarkPlace) {
	if s == nil {
		return text, nil
	}
	if s.has != nil {
		text = ComposeHebrew(text, s.has)
	}
	if !HasArabic(text) {
		return text, nil
	}
	out, marks, _ := s.ShapeMarks(text)
	return out, marks
}

// CellRTL prints a run of text read right to left (a stretch of a line
// at an odd level: VisualRuns), given in logical order, from d's
// position, w wide and h high, aligned, as CellFormat prints a cell:
// turned around, its brackets mirrored (rule L4), its marks (Arabic
// vowels, Hebrew points) each where the font's GPOS puts it on its
// letter, a copy of them invisible where they stand unplaced so that the
// text read out of the PDF has them. family, style and size (in points)
// are d's current font, this shaper's; text is composed (Compose), and
// its marks are placed by shaping it again: a vowel on a lam-alef goes
// on the alef's half. CellRTLMarks places them as written.
func (s *Shaper) CellRTL(d Drawer, family, style string, size, w, h float64, text, align string) {
	s.CellRTLMarks(d, family, style, size, w, h, text, nil, align)
}

// CellRTLMarks is CellRTL with the marks' places from ComposeMarks, one
// for each character of text (cut with it): each mark where the text as
// written puts it, the fatha of لَا on the lam. Places not given (nil, or
// not one for each character) are found as CellRTL finds them.
func (s *Shaper) CellRTLMarks(d Drawer, family, style string, size, w, h float64, text string, marks []MarkPlace, align string) {
	p := rtlPiece(s, text, marks)
	x, y := d.GetX(), d.GetY()
	pw := CellWidth(d, p.Text, false)
	cm := d.GetCellMargin()
	at := x + cm
	switch {
	case strings.Contains(align, "R"):
		at = x + w - cm - pw
	case strings.Contains(align, "C"):
		at = x + (w-pw)/2
	}
	d.SetCellMargin(0)
	PrintPiece(d, s, family, style, size, p, at, pw, h)
	DrawMarks(d, family, style, size, h, p, at)
	d.SetCellMargin(cm)
	d.SetXY(x+w, y)
}

// Level is a character's bidi embedding level (UAX #9): even reads left
// to right, odd right to left.
type Level = gobidi.Level

// VisualRun is a stretch of a line, the paragraph's characters from
// Start to End (in logical order), shown in one direction: left to right,
// or right to left (RTL: printed by CellRTL).
type VisualRun struct {
	Start, End int
	RTL        bool
}

// VisualRuns are a line's runs, the paragraph's characters from..to of
// levels (Levels), in the order they are shown, left to right (rule L2).
func VisualRuns(lv []Level, from, to int) []VisualRun {
	var out []VisualRun
	for _, i := range VisualOrder(lv, from, to) {
		rtl := lv[i]%2 == 1
		if n := len(out); n > 0 && out[n-1].RTL == rtl {
			if r := &out[n-1]; !rtl && r.End == i {
				r.End++
				continue
			} else if rtl && r.Start == i+1 {
				r.Start--
				continue
			}
		}
		out = append(out, VisualRun{Start: i, End: i + 1, RTL: rtl})
	}
	return out
}

// rtlPiece is a right-to-left run, given in logical order, as printed:
// turned around without its direction controls, its brackets mirrored,
// each mark held for its letter and placed on it where marks (one for
// each character of text) puts it, else by sh (nil: where it stands).
func rtlPiece(sh *Shaper, text string, marks []MarkPlace) Piece {
	rs := []rune(text)
	if len(marks) != len(rs) {
		marks = nil
	}
	var p Piece
	var b []rune
	var pending []PlacedMark
	for i := len(rs) - 1; i >= 0; i-- {
		r := rs[i]
		if direction.IsControl(r) {
			continue
		}
		if IsMark(r) && i > 0 && !direction.IsControl(rs[i-1]) {
			m := PlacedMark{Mark: string(r)} // before its letter: held for it
			if marks != nil {
				m.Known = marks[i]
			}
			pending = append(pending, m)
			continue
		}
		c := Mirror(r)
		if len(pending) > 0 {
			p.Marks = append(p.Marks, PlaceMarks(sh, string(c), pending, len(b))...)
			pending = pending[:0]
		}
		b = append(b, c)
	}
	p.Text = string(b)
	return p
}

// withoutControls is text without its direction controls.
func withoutControls(text string) string {
	if strings.IndexFunc(text, direction.IsControl) < 0 {
		return text
	}
	return strings.Map(func(r rune) rune {
		if direction.IsControl(r) {
			return -1
		}
		return r
	}, text)
}
