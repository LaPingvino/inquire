// Package pdfread reads the text of a PDF as it is printed: each page's
// lines, top to bottom, each a row of runs (text printed in one go) with
// where they stand, their size, weight, slant and ink; a scanned page read
// with OCR (an OCR is given: the built-in tompouce, or any engine
// that writes hOCR); right-to-left pages mirrored so they read as written; small
// capitals read back in their case; a scan's poor text layer told apart
// (TextQuality). On these lines it guesses a document's structure
// (ReadProse; the formats registry's "pdf" reader).
//
// It came from Lexington's PDF import (pdfin), whose screenplay
// classification stays there and builds on this package. The PDF itself
// is parsed by pdfparse.
package pdfread

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/LaPingvino/inquire/pdfparse"
)

// Run is text printed in one go on a line, in inches from the page's
// left edge.
type Run struct {
	X, End float64 // where it starts and (about) ends
	Text   string
	Bold   bool
	Italic bool
	Size   float64 // the font size in points (OCR: the words' height), 0 if not known
	// SmallCaps: letters of it were small capitals (a word processor's
	// small caps: lower-case letters drawn as smaller capitals), read
	// back in lower case
	SmallCaps bool
	// SmallFirst: its first glyph is a letter that was a small capital,
	// read in lower case (a typist's lower case the page shows as a
	// capital: a sentence may start there all the same)
	SmallFirst bool
	// Wide are the stretches of typed spaces in it as wide as a gutter
	// (WideSpaces): a word processor's two columns set with spaces, not
	// placed apart, are one run
	Wide []WideGap
	// Inks are its letters by the colour they are printed in (#rrggbb;
	// "" black, or so dark it reads as black)
	Inks map[string]int
	// Confidence is an OCR engine's mean confidence in its words,
	// 0..1; 0 means no confidence is claimed (a text layer, an engine
	// that reports none), never a measured zero.
	Confidence float64
	// Suspect: a word in it is probably no word at all — a spot or
	// rule the OCR saw as characters (low confidence, no letter or
	// digit shape to it). It is marked, not dropped: what to do with
	// a suspect run is the reader's call.
	Suspect bool
	// Spans are its pieces in one font, size, ink and marked content, in
	// the order drawn; their texts together are its Text before spaces
	// were tidied (a span's text may start or end with spaces, or be
	// only a space).
	Spans []Span
}

// Span is a piece of a run in one font, size and ink: where it starts
// and ends (inches from the page's left edge), its font (the PDF's
// name, without a subset's prefix) and size in points, weight and
// slant, ink (#rrggbb, "" black), and the marked content it is drawn in
// (a tagged PDF's: Marked and its MCID; Artifact: no part of the text).
type Span struct {
	X, End       float64
	Text         string
	Font         string
	Size         float64
	Bold, Italic bool
	Ink          string
	// Rise is how far it is raised over its line's baseline, in inches
	// (a superscript; negative, lowered: a subscript)
	Rise             float64
	MCID             int
	Marked, Artifact bool
	// Confidence and Alternatives are an OCR engine's evidence for
	// this piece (a word): its confidence 0..1 (0: none claimed) and
	// the other readings it considered, best first. Suspect is
	// Run.Suspect's mark on the word itself.
	Confidence   float64
	Alternatives []string
	Suspect      bool
	// Weight and Shear are a structured OCR engine's primary style
	// evidence: stroke width relative to the page's typical word
	// (1 = typical; a page set entirely in bold reads ~1 throughout,
	// so it is page-relative, never absolute) and italic shear
	// (~0 upright, ~0.2 typical italic). 0 = unmeasured. Run.Bold
	// and Run.Italic are InQuire's thresholds on them (structured.go),
	// not the engine's named Style call.
	Weight, Shear float64
}

// WideGap is a stretch of spaces in a run: after its first Words words
// (of strings.Fields), from where the text before it ends to where the
// text after it starts.
type WideGap struct {
	Words      int
	End, Start float64
	Small      bool // the text after it starts as SmallFirst says
}

// WideSpaces: spaces typed over as much as this (inches, four of them
// at least) set two pieces of a line apart as a gap between runs would.
const WideSpaces = 0.5

// Line is a printed line: its runs from left to right.
type Line struct {
	Page int     // from 1
	Y    float64 // its baseline, in inches from the page's top
	Runs []Run
	// PageH is the height of its page's paper in inches (0: Letter's)
	PageH float64
	// OCR: read by OCR, with its misreadings; Scanned: a scanned page's
	// own text layer (an OCR's, made with the scan)
	OCR, Scanned bool
	// Elem is the structure element whose content the line's text is
	// (a tagged PDF's, read by ReadLayout: the block it is in, never an
	// inline element); Artifact: the line is an artifact's (a page
	// number, a running header or footer)
	Elem     *Elem
	Artifact bool
	// Region is an OCR engine's grouping of the line ("text",
	// "header", "footer", "caption", "table", …; "" not known): the
	// engine's evidence, not a structure verdict. A header/footer
	// region's lines are also Artifact, so the furniture machinery
	// promotes them to running heads without waiting for repetition
	// to prove it. Confidence is the line's mean word confidence
	// (Run.Confidence's scale; 0: none claimed).
	Region     string
	Confidence float64
	// Role is a structured OCR engine's measured shape for the line's
	// block ("body", "heading", "dialogue", "header", "footer",
	// "caption", "table", "figure", "music"; "" not known), and
	// RoleConfidence its score for that call (0: none claimed). The
	// score is an uncalibrated heuristic, not a probability: compare
	// within a page, threshold loosely, never average it as truth.
	// "dialogue" is a narrow indented measure only — a block quote
	// or verse shares the shape. Evidence, not a verdict: the
	// guesser weighs it with size, weight and place, and a
	// low-score role alone decides nothing (the thresholds are in
	// structured.go and prose.go).
	Role           string
	RoleConfidence float64
	// Block is the engine structure block the line stands in, by its
	// suggested reading-order place on the page, from 1 (0: not
	// known): lines of one block are one paragraph, heading, dialogue
	// measure or table as the engine grouped them. Column is the
	// text column it stands in, from 1, left to right (0: spanning
	// or not known). CellRow and CellColumn are a table line's cell,
	// from 1 (0: not a table cell the engine placed).
	Block, Column       int
	CellRow, CellColumn int
	// CellWidth is a monospace line's character-cell width in inches
	// (0: proportional or not measured): a typewriter/screenplay
	// grid, a table's columns. XHeight and CapHeight are the line's
	// measured x-height and cap height in points (0: none to
	// measure); a run's Size is derived from them under typical
	// Latin proportions, so they are the evidence to recalibrate by
	// where those proportions do not hold.
	CellWidth          float64
	XHeight, CapHeight float64
}

// X is where the line starts, End where it ends.
func (l Line) X() float64   { return l.Runs[0].X }
func (l Line) End() float64 { return l.Runs[len(l.Runs)-1].End }

// Text is the line's text, its runs joined by spaces.
func (l Line) Text() string { return JoinRuns(l.Runs) }

// Height is the height of the line's paper, in inches.
func (l Line) Height() float64 {
	if l.PageH <= 0 {
		return 11
	}
	return l.PageH
}

// Inks are the line's letters by their colour (Run.Inks).
func (l Line) Inks() map[string]int {
	var m map[string]int
	for _, r := range l.Runs {
		m = AddInks(m, r.Inks)
	}
	return m
}

// AddInks is the letters of a and b by colour, in a new map (a itself
// when b has none).
func AddInks(a, b map[string]int) map[string]int {
	if len(b) == 0 {
		return a
	}
	m := make(map[string]int, len(a)+len(b))
	for k, v := range a {
		m[k] += v
	}
	for k, v := range b {
		m[k] += v
	}
	return m
}

// inkOf is the colour a piece of text is printed in, as #rrggbb; ""
// for black, colours so dark they read as black, and grays (a
// printer's black in a lighter shade, an OCR layer's).
func inkOf(t pdfparse.Text) string {
	if !t.Colored {
		return ""
	}
	c := [3]uint8{uint8(math.Round(t.Color[0] * 255)), uint8(math.Round(t.Color[1] * 255)), uint8(math.Round(t.Color[2] * 255))}
	if Dark(c) || Gray(c) {
		return ""
	}
	return fmt.Sprintf("#%02x%02x%02x", c[0], c[1], c[2])
}

// Dark tells whether rgb is black or near it (a dark gray, a very dark
// colour), which reads as no colour at all.
func Dark(rgb [3]uint8) bool {
	lab := labOf(rgb)
	return lab[0] < 20 || lab[0] < 30 && math.Hypot(lab[1], lab[2]) < 10
}

// Gray tells whether rgb is a gray: a colour without hue, the ink's
// default shade (a gray printer's black), not a colour of the writer's.
func Gray(rgb [3]uint8) bool {
	lab := labOf(rgb)
	return math.Hypot(lab[1], lab[2]) < 8
}

// labOf is an sRGB colour in CIELAB (D65).
func labOf(rgb [3]uint8) [3]float64 {
	lin := func(c uint8) float64 {
		v := float64(c) / 255
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	r, g, b := lin(rgb[0]), lin(rgb[1]), lin(rgb[2])
	x := (0.4124*r + 0.3576*g + 0.1805*b) / 0.95047
	y := 0.2126*r + 0.7152*g + 0.0722*b
	z := (0.0193*r + 0.1192*g + 0.9505*b) / 1.08883
	f := func(t float64) float64 {
		if t > 216.0/24389 {
			return math.Cbrt(t)
		}
		return (24389.0/27*t + 16) / 116
	}
	fx, fy, fz := f(x), f(y), f(z)
	return [3]float64{116*fy - 16, 500 * (fx - fy), 200 * (fy - fz)}
}

// JoinRuns is the runs' text joined by spaces.
func JoinRuns(rs []Run) string {
	var p []string
	for _, r := range rs {
		p = append(p, r.Text)
	}
	return strings.Join(p, " ")
}

// MergeRuns are runs from left to right, those that overlap or nearly
// touch made one (words of an OCR text layer, each placed on its own,
// estimated too wide).
func MergeRuns(runs []Run) []Run { return mergeRuns(runs, false) }

// mergeRuns are MergeRuns's, runs that touch (tight: within a hundredth
// of an inch) joined without a space.
func mergeRuns(runs []Run, tight bool) []Run {
	sort.SliceStable(runs, func(a, b int) bool { return runs[a].X < runs[b].X })
	var joined []Run
	for _, r := range runs {
		if n := len(joined); n > 0 && r.X < joined[n-1].End+0.15 {
			j := &joined[n-1]
			j.SmallCaps = j.SmallCaps || r.SmallCaps
			j.Inks = AddInks(j.Inks, r.Inks)
			for _, w := range r.Wide {
				w.Words += len(strings.Fields(j.Text))
				j.Wide = append(j.Wide, w)
			}
			sep := " "
			if tight && math.Abs(r.X-j.End) < 0.01 && !strings.HasSuffix(j.Text, " ") && !strings.HasPrefix(r.Text, " ") {
				sep = ""
			}
			j.Text = strings.TrimRight(j.Text, " ") + sep + strings.TrimLeft(r.Text, " ")
			if n := len(j.Spans); n > 0 && len(r.Spans) > 0 {
				j.Spans[n-1].Text += sep
			}
			j.Spans = append(j.Spans, r.Spans...)
			j.End = math.Max(j.End, r.End)
			continue
		}
		joined = append(joined, r)
	}
	return joined
}
