package canvas

import (
	"strings"
	"unicode"

	gobidi "github.com/go-text/typesetting/bidi"
	"golang.org/x/text/unicode/bidi"

	"github.com/LaPingvino/inquire/direction"
)

// Right to left. A line that reads right to left (direction.LineRTL) is
// printed in visual order: its levels resolved over the whole paragraph
// by the Unicode bidi algorithm (Levels), its wrapped lines reordered
// each (rule L2: VisualOrder, VisualRuns), the brackets in its
// right-to-left runs mirrored (Mirror). A left-to-right line with
// right-to-left words in it is reordered the same way.
//
// Combining marks (Arabic vowels, Hebrew points) in right-to-left text
// are printed apart, each where the font's GPOS anchors put it on its
// letter (mark to base, mark to mark: Shaper.markOffsets); Courier
// Badi's marks have no advance, so the letters print as without them.

// NeedsBidi tells whether a line has to be printed piece by piece
// (bidiPrint): reordered, as it reads right to left, or has right-to-left
// letters or direction controls in it; or shaped, as it has Devanagari
// (devanagari.go).
func NeedsBidi(text string, rtl bool) bool {
	if rtl || HasDevanagari(text) {
		return true
	}
	for _, r := range text {
		if direction.IsControl(r) {
			return true
		}
		if p, _ := bidi.LookupRune(r); p.Class() == bidi.R || p.Class() == bidi.AL {
			return true
		}
	}
	return false
}

// Levels are the bidi embedding Levels of a paragraph's runes, in the
// direction given.
func Levels(runes []rune, rtl bool) []gobidi.Level {
	out := make([]gobidi.Level, len(runes))
	if len(runes) == 0 {
		return out
	}
	dir := gobidi.LeftToRight
	if rtl {
		dir = gobidi.RightToLeft
	}
	var p gobidi.Paragraph
	runs := p.Segment(runes, dir)
	for i := 0; i < runs.NumRuns(); i++ {
		r := runs.Run(i)
		for k := r.Start; k < r.End; k++ {
			out[k] = r.Level
		}
	}
	return out
}

// VisualOrder is the order a line's runes (from..to of the paragraph)
// are shown in, left to right (rule L2): from the highest level down to
// the lowest odd one, every run at that level or higher reversed.
func VisualOrder(lv []gobidi.Level, from, to int) []int {
	order := make([]int, 0, to-from)
	high, lowOdd := gobidi.Level(0), gobidi.Level(127)
	for i := from; i < to; i++ {
		order = append(order, i)
		high = max(high, lv[i])
		if lv[i]%2 == 1 {
			lowOdd = min(lowOdd, lv[i])
		}
	}
	for l := high; l >= lowOdd && l > 0; l-- {
		for i := 0; i < len(order); {
			if lv[order[i]] < l {
				i++
				continue
			}
			j := i
			for j < len(order) && lv[order[j]] >= l {
				j++
			}
			for a, b := i, j-1; a < b; a, b = a+1, b-1 {
				order[a], order[b] = order[b], order[a]
			}
			i = j
		}
	}
	return order
}

// mirrors are the characters other than brackets that a right-to-left
// run shows mirrored.
var mirrors = map[rune]rune{'<': '>', '>': '<', '«': '»', '»': '«', '‹': '›', '›': '‹', '≤': '≥', '≥': '≤'}

// Mirror is how a character shows in a right-to-left run (rule L4).
func Mirror(r rune) rune {
	if m, ok := mirrors[r]; ok {
		return m
	}
	if p, _ := bidi.LookupRune(r); p.IsBracket() {
		return []rune(bidi.ReverseString(string(r)))[0]
	}
	return r
}

// Piece is a run of a line in visual order printed in one style.
type Piece struct {
	Text  string
	Marks []PlacedMark // the marks on its right-to-left letters, printed apart
}

// PlacedMark is a mark on the character at (a rune index into its piece's
// text), offset from that character's origin by dx, dy (in ems, y up).
type PlacedMark struct {
	At     int
	Mark   string
	DX, DY float64
	Known  MarkPlace // its place from the shaping of the text as written (fonts.marks), if known
}

// IsMark tells whether a character is a combining mark that the font's
// GPOS places on its letter.
func IsMark(r rune) bool { return unicode.Is(unicode.Mn, r) }

// PrintPiece prints a piece from x, w wide. Its placed marks go where
// they stood unplaced (before their letter, in visual order) but
// invisible, so that the text copied out of the PDF reads as written;
// printMarks draws them where they show.
//
// Its Devanagari is shaped by sh, the font's (fontName in style, size
// points) shaper: shapedCell.
func PrintPiece(pdf Drawer, sh *Shaper, fontName, style string, size float64, p Piece, x, w, lineHeight float64) {
	if len(p.Marks) == 0 {
		pdf.SetX(x)
		ShapedCell(pdf, sh, fontName, style, size, w, lineHeight, p.Text, "L")
		return
	}
	rs := []rune(p.Text)
	from := 0
	seg := func(text string) {
		sw := CellWidth(pdf, text, sh == nil)
		pdf.SetX(x)
		ShapedCell(pdf, sh, fontName, style, size, max(sw, MarkWidth), lineHeight, text, "L")
		x += sw
	}
	for k := 0; k < len(p.Marks); {
		at := min(p.Marks[k].At, len(rs))
		if at > from {
			seg(string(rs[from:at]))
			from = at
		}
		j := k
		var marks []string // the letter's marks, as they stood: in visual order
		for j < len(p.Marks) && p.Marks[j].At == p.Marks[k].At {
			marks = append([]string{p.Marks[j].Mark}, marks...)
			j++
		}
		pdf.SetTextRenderingMode(3)
		seg(strings.Join(marks, ""))
		pdf.SetTextRenderingMode(0)
		k = j
	}
	if from < len(rs) {
		seg(string(rs[from:]))
	}
}

// PlaceMarks are the marks held for a letter (pending, in visual order:
// the last is the first written) placed on it, the letter at rune index
// at of its piece, printed as base: in logical order, each where sh (the
// font's shaper; nil: none) puts it by the font's GPOS, else where it
// stands unplaced.
func PlaceMarks(sh *Shaper, base string, pending []PlacedMark, at int) []PlacedMark {
	cluster := []rune{[]rune(base)[0]}
	for k := len(pending) - 1; k >= 0; k-- {
		cluster = append(cluster, []rune(pending[k].Mark)[0])
	}
	var dx, dy []float64
	ok := true
	for k := range pending { // placed by the shaping of the text as written
		m := pending[len(pending)-1-k]
		ok = ok && m.Known.ok
		dx, dy = append(dx, m.Known.dx), append(dy, m.Known.dy)
	}
	if !ok && sh != nil {
		dx, dy, ok = sh.markOffsets(cluster)
	}
	out := make([]PlacedMark, 0, len(pending))
	for k := range pending {
		m := pending[len(pending)-1-k] // in logical order
		m.At = at
		if ok {
			m.DX, m.DY = dx[k], dy[k]
		}
		out = append(out, m)
	}
	return out
}

// DrawMarks draws a piece's placed marks, the piece printed from start
// in fontName, style, size points, in cells h high: each offset from its
// letter's origin as the font places it, the position kept, with no
// page break (a mark below the last line of a page stays on it). They
// are shown, not text: the copy printPiece prints invisible where they
// stood is what is read out.
func DrawMarks(pdf Drawer, fontName, style string, size, h float64, p Piece, start float64) {
	if len(p.Marks) == 0 {
		return
	}
	x0, y := pdf.GetX(), pdf.GetY()
	auto, margin := pdf.GetAutoPageBreak()
	pdf.SetAutoPageBreak(false, margin)
	pdf.SetFont(fontName, style, size)
	_, em := pdf.GetFontSize()
	rs := []rune(p.Text)
	for _, m := range p.Marks {
		at := start + CellWidth(pdf, string(rs[:min(m.At, len(rs))]), false)
		pdf.SetXY(at+m.DX*em, y-m.DY*em)
		pdf.RawWriteStr("/Span <</ActualText ()>> BDC")
		pdf.CellFormat(MarkWidth, h, m.Mark, "", 0, "L", false, 0, "")
		pdf.RawWriteStr("EMC")
	}
	pdf.SetAutoPageBreak(auto, margin)
	pdf.SetXY(x0, y)
}

// MarkWidth is the width of a mark's cell (it has no advance of its own).
const MarkWidth = 0.001
