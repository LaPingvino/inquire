package pdfread

import (
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/LaPingvino/tompouce"
)

// StructuredLines are an OCR page's lines from the structured evidence
// (tompouce's Page: regions in reading order, words with confidence,
// alternatives, style, ink and rise), as if printed — the same Lines
// HOCRLines makes from hOCR, with what hOCR drops kept: a word's
// confidence and alternatives on its span, bold/italic/small-caps on
// its run, ink, rise, the region a line stands in, and a suspect mark
// on a word that is probably a spot seen as characters. A header or
// footer region's lines are Artifact, so the furniture machinery
// promotes them to running heads on the engine's evidence, not only
// on repetition across pages.
//
// Evidence the engine did not compute stays at its zero value, which
// means unknown (tompouce's contract): as fields go from zero to
// measured — style, ink, rise, region kinds — the guesses improve
// with no shape change here.
func StructuredLines(page int, p *tompouce.Page) []Line {
	if p == nil {
		return nil
	}
	regions := append([]tompouce.Region(nil), p.Regions...)
	sort.SliceStable(regions, func(i, j int) bool { return regions[i].Order < regions[j].Order })
	var out []Line
	for _, r := range regions {
		lines := r.Lines
		if len(r.Cells) > 0 { // a table region: its cells, row by row
			cells := append([]tompouce.Cell(nil), r.Cells...)
			sort.SliceStable(cells, func(i, j int) bool {
				if cells[i].Row != cells[j].Row {
					return cells[i].Row < cells[j].Row
				}
				return cells[i].Column < cells[j].Column
			})
			lines = nil
			for _, c := range cells {
				lines = append(lines, c.Lines...)
			}
		}
		for _, l := range lines {
			if line, ok := structuredLine(page, p, r.Kind, l); ok {
				out = append(out, line)
			}
		}
	}
	// What stands apart on one baseline (a scene number in the
	// margin, dual dialogue's columns) is one line with runs apart,
	// as HOCRLines makes of Tesseract's lines; columns.go takes a
	// gutter apart again where there is one.
	var merged []Line
	for _, l := range out {
		if n := len(merged); n > 0 && merged[n-1].Region == l.Region &&
			merged[n-1].Artifact == l.Artifact && l.Y-merged[n-1].Y < 0.1 && l.Y >= merged[n-1].Y-0.1 {
			m := &merged[n-1]
			m.Runs = append(m.Runs, l.Runs...)
			sort.SliceStable(m.Runs, func(i, j int) bool { return m.Runs[i].X < m.Runs[j].X })
			if l.Y > m.Y {
				m.Y = l.Y
			}
			continue
		}
		merged = append(merged, l)
	}
	return merged
}

// structuredLine is one tompouce line as a Line; ok is false for a
// line with no words (layout only: no text is claimed for it).
func structuredLine(page int, p *tompouce.Page, kind tompouce.RegionKind, l tompouce.Line) (Line, bool) {
	var words []tompouce.Word
	for _, w := range l.Words {
		if strings.TrimSpace(w.Text) != "" {
			words = append(words, w)
		}
	}
	if len(words) == 0 {
		return Line{}, false
	}
	size := p.Points(l.Size)
	if size <= 0 { // the line box's height, as hOCR's x_size falls back to
		size = p.Points(float64(l.Box.Dy()))
	}
	// a character's width, from the words: a gap of several is another
	// run (a scene number, the second column), as in HOCRLines
	chars, width := 0, 0.0
	for _, w := range words {
		chars += len([]rune(w.Text))
		width += p.Inches(float64(w.Box.Dx()))
	}
	cw := width / float64(max(chars, 1))

	var runs []Run
	confSum, confN := 0.0, 0
	noSpace := false // the word before said no space follows it
	for _, w := range words {
		x := p.Inches(float64(w.Box.Min.X - p.Bounds.Min.X))
		end := p.Inches(float64(w.Box.Max.X - p.Bounds.Min.X))
		suspect := suspectWord(w)
		span := Span{X: x, End: end, Text: w.Text, Size: size,
			Confidence: w.Confidence, Suspect: suspect, Rise: p.Inches(w.Rise)}
		if w.Style.Confidence > 0 { // measured, not the zero value
			span.Bold, span.Italic = w.Style.Bold, w.Style.Italic
		}
		if w.Ink != "" && !darkInk(w.Ink) {
			span.Ink = w.Ink
		}
		for _, a := range w.Alternatives {
			if a.Text != "" && a.Text != w.Text {
				span.Alternatives = append(span.Alternatives, a.Text)
			}
		}
		if w.Confidence > 0 {
			confSum += w.Confidence
			confN++
		}
		// words close together in one run, unless their look changes
		// (bold, italic, ink, suspect) — a heading's bold word is not
		// merged into the plain run beside it
		if n := len(runs); n > 0 && x-runs[n-1].End < 3*cw && sameLook(runs[n-1], span, w) {
			r := &runs[n-1]
			sep := " "
			if noSpace {
				sep = ""
			}
			r.Text += sep + w.Text
			r.End = end
			r.Spans = append(r.Spans, span)
			r.Suspect = r.Suspect || suspect
			if w.Confidence > 0 {
				r.Confidence = meanConf(r.Spans)
			}
			noSpace = w.NoSpaceAfter
			continue
		}
		run := Run{X: x, End: end, Text: w.Text, Size: size, Spans: []Span{span},
			Confidence: w.Confidence, Suspect: suspect}
		if w.Style.Confidence > 0 {
			run.Bold, run.Italic, run.SmallCaps = w.Style.Bold, w.Style.Italic, w.Style.SmallCaps
		}
		if span.Ink != "" {
			run.Inks = map[string]int{span.Ink: len([]rune(w.Text))}
		}
		runs = append(runs, run)
		noSpace = w.NoSpaceAfter
	}
	y := p.Inches(l.Baseline - float64(p.Bounds.Min.Y))
	if l.Baseline <= 0 { // unknown: the words' bottom, as HOCRLines
		y = p.Inches(float64(l.Box.Max.Y - p.Bounds.Min.Y))
	}
	line := Line{Page: page, Y: y, Runs: runs, OCR: true, Region: kind.String()}
	if confN > 0 {
		line.Confidence = confSum / float64(confN)
	}
	if kind == tompouce.RegionHeader || kind == tompouce.RegionFooter {
		line.Artifact = true
	}
	return line, true
}

// sameLook: span (word w) is set as run r is, so they are one run.
func sameLook(r Run, span Span, w tompouce.Word) bool {
	if len(r.Spans) == 0 {
		return false
	}
	prev := r.Spans[len(r.Spans)-1]
	return prev.Bold == span.Bold && prev.Italic == span.Italic &&
		prev.Ink == span.Ink && prev.Suspect == span.Suspect &&
		(w.Style.Confidence <= 0 || r.SmallCaps == w.Style.SmallCaps)
}

func meanConf(spans []Span) float64 {
	sum, n := 0.0, 0
	for _, s := range spans {
		if s.Confidence > 0 {
			sum += s.Confidence
			n++
		}
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

// suspectWord: a word that is probably a spot, a rule or a speck the
// OCR saw as characters — the engine is unsure of it and it has no
// word shape: no letter or digit at all, or a single character the
// engine barely believes. A confident punctuation mark and a
// low-confidence real word are not suspect; the mark is for garbage
// seen as characters, and it never drops the word.
func suspectWord(w tompouce.Word) bool {
	if w.Confidence <= 0 {
		return false // no confidence claimed: nothing to judge by
	}
	letters := 0
	for _, r := range w.Text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			letters++
		}
	}
	switch {
	case letters == 0:
		return w.Confidence < 0.6
	case letters == 1 && len([]rune(w.Text)) == 1:
		return w.Confidence < 0.35
	}
	return false
}

// darkInk: a #rrggbb ink that reads as black (inkOf's rule for a text
// layer), so it is no colour evidence.
func darkInk(ink string) bool {
	if len(ink) != 7 || ink[0] != '#' {
		return true
	}
	v, err := strconv.ParseUint(ink[1:], 16, 24)
	if err != nil {
		return true
	}
	return Dark([3]uint8{uint8(v >> 16), uint8(v >> 8), uint8(v)}) ||
		Gray([3]uint8{uint8(v >> 16), uint8(v >> 8), uint8(v)})
}

// suspectWords counts a layout's suspect OCR words (Span.Suspect).
func suspectWords(lay *Layout) int {
	n := 0
	for _, p := range lay.Pages {
		for _, l := range p.Lines {
			for _, r := range l.Runs {
				for _, s := range r.Spans {
					if s.Suspect {
						n++
					}
				}
			}
		}
	}
	return n
}
