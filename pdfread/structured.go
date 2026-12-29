package pdfread

import (
	"image"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/LaPingvino/tompouce"
)

// StructuredLines are an OCR page's lines from the structured evidence
// (tompouce's Page: regions in reading order, words with confidence,
// alternatives, style, ink and rise, and since v0.13.0 the structure
// stage's blocks, columns, roles and spot-classified ink), as if
// printed — the same Lines HOCRLines makes from hOCR, with what hOCR
// drops kept: a word's confidence and alternatives on its span,
// bold/italic/small-caps and ink on its run, rise, the region, role,
// block, column and table cell a line stands in, and a suspect mark
// on a word that is probably a spot seen as characters.
//
// Roles are evidence, not commands: their score is an
// uncalibrated heuristic (0.8 is not 80% right), the suggested
// order is a suggestion, and "dialogue" is a narrow indented
// measure a block quote shares. The thresholds that act on them
// are here and in prose.go, stated once: a header/footer block
// scored 0.5 or more (tompouce calls one at 0.65) is Artifact, so
// the furniture machinery promotes it to a running head on the
// engine's evidence, not only on repetition across pages; below
// that the role is carried on the line and repetition may still
// prove it. A heading block strengthens heading detection in
// proseOf only at 0.8 or more — the size-called ones (0.85); a
// weight-only call (0.6) measured on screenplays is mostly
// character names in capitals, so it decides nothing alone, and
// heading-by-weight goes through the words' Weight evidence
// instead. Table (0.8) and caption (0.6) blocks are taken at 0.5
// or more. A word mostly covered by spot-classified ink scored
// 0.7 or more is Suspect whatever its shape; the older shape
// heuristic stays for pages with no structure evidence, and
// punctuation inside a line band (text-classified ink) is never
// made suspect by ink alone.
//
// Style is thresholded here from the primary evidence, not taken
// from the engine's named call: a word is bold at Weight 1.45 or
// more (page-relative stroke width; capitals run heavy, so the
// bar sits above tompouce's convenience 1.35) and italic where
// Shear stands 0.55 or more over the page's median shear, on a
// word of three letters or more, at least half of them lower case
// (capitals move the ink centroid by shape alone). Shear on real
// scans is noisy —
// word shape moves it as much as slant does (measured median
// -0.11, 90th percentile +0.25..0.38 on upright typewriter
// pages) — so the bar is deliberately high: italic-by-shear is
// unproven on scans, the evidence rides on the span for a
// consumer to recalibrate, and a missed italic costs less than
// emphasis scattered through upright text. Small-caps has
// no primary field and is taken from the named call where it was
// measured (Style.Confidence > 0; 0 is unmeasured, flags and all).
// A line's Size is the engine's x-height-derived em (Latin
// proportions assumed; XHeight/CapHeight ride along to
// recalibrate), its Y the measured baseline, its CellWidth the
// monospace grid where advances are uniform.
//
// Reading order: the regions' found order, unless the structure
// stage found two or more text columns of six lines or more each —
// then the blocks' suggested column-major order (header first,
// footer last), which is the order a column page reads in and the
// gutter heuristic in columns.go can only rebuild by splitting
// merged baselines apart again. A narrower or shorter second
// cluster (dialogue under action, a margin of scene numbers) is
// not a column page and keeps found order.
//
// Evidence the engine did not compute stays at its zero value, which
// means unknown (tompouce's contract): as fields go from zero to
// measured — style, ink, rise — the guesses improve with no shape
// change here.
func StructuredLines(page int, p *tompouce.Page) []Line {
	if p == nil {
		return nil
	}
	spots := spotInk(p)
	shear0 := medianShear(p)
	regions := append([]tompouce.Region(nil), p.Regions...)
	sort.SliceStable(regions, func(i, j int) bool { return regions[i].Order < regions[j].Order })
	var out []Line
	for _, r := range regions {
		type placed struct {
			line     tompouce.Line
			row, col int // a table cell's, from 1; 0 not a placed cell
		}
		var lines []placed
		if len(r.Cells) > 0 { // a table region: its cells, row by row
			cells := append([]tompouce.Cell(nil), r.Cells...)
			sort.SliceStable(cells, func(i, j int) bool {
				if cells[i].Row != cells[j].Row {
					return cells[i].Row < cells[j].Row
				}
				return cells[i].Column < cells[j].Column
			})
			seen := map[[4]int]bool{} // a cell reported twice (two table blocks, one region) once
			for _, c := range cells {
				key := [4]int{c.Row, c.Column, c.Box.Min.X, c.Box.Min.Y}
				if seen[key] {
					continue
				}
				seen[key] = true
				for _, l := range c.Lines {
					lines = append(lines, placed{l, c.Row + 1, c.Column + 1})
				}
			}
		} else {
			for _, l := range r.Lines {
				lines = append(lines, placed{line: l})
			}
		}
		for _, pl := range lines {
			if line, ok := structuredLine(page, p, r, pl.line, pl.row, pl.col, spots, shear0); ok {
				out = append(out, line)
			}
		}
	}
	if columnMajor(p) {
		// the structure blocks' suggested order; a line in no block
		// (Block 0) keeps its place among its neighbours
		sort.SliceStable(out, func(i, j int) bool {
			a, b := out[i].Block, out[j].Block
			if a == 0 || b == 0 {
				return false
			}
			return a < b
		})
	}
	// What stands apart on one baseline (a scene number in the
	// margin, dual dialogue's columns) is one line with runs apart,
	// as HOCRLines makes of Tesseract's lines; columns.go takes a
	// gutter apart again where there is one. Lines the structure
	// stage placed in different columns or different table cells
	// are not one line, however their baselines fall.
	var merged []Line
	for _, l := range out {
		if n := len(merged); n > 0 && sameBaseline(merged[n-1], l) {
			m := &merged[n-1]
			m.Runs = append(m.Runs, l.Runs...)
			sort.SliceStable(m.Runs, func(i, j int) bool { return m.Runs[i].X < m.Runs[j].X })
			if l.Y > m.Y {
				m.Y = l.Y
			}
			if m.Role == "body" && l.Role != "" && l.Role != "body" {
				m.Role, m.RoleConfidence = l.Role, l.RoleConfidence
			}
			continue
		}
		merged = append(merged, l)
	}
	return merged
}

// sameBaseline: b stands on a's baseline as its other half (a scene
// number beside a heading), not as another column's or cell's line.
func sameBaseline(a, b Line) bool {
	if a.Region != b.Region || a.Artifact != b.Artifact {
		return false
	}
	if b.Y-a.Y >= 0.1 || b.Y < a.Y-0.1 {
		return false
	}
	if a.Column > 0 && b.Column > 0 && a.Column != b.Column {
		return false
	}
	if a.CellRow > 0 || b.CellRow > 0 {
		return false // a table cell's line is its own
	}
	// a caption, table or figure line beside body text is not its
	// other half; a heading beside a body-role margin number is
	for _, role := range []string{a.Role, b.Role} {
		if role == "caption" || role == "table" || role == "figure" || role == "music" {
			return false
		}
	}
	return true
}

// columnMajor: the structure stage found a page of columns worth
// reading column by column — two or more, six lines or more in
// each (columns.go's minColumnRows, the same bar the gutter
// heuristic must clear).
func columnMajor(p *tompouce.Page) bool {
	if p.Structure == nil || len(p.Structure.Columns) < 2 {
		return false
	}
	for _, c := range p.Structure.Columns {
		if len(c.LineIndexes) < minColumnRows {
			return false
		}
	}
	return true
}

// spotInk is the page's spot-classified ink the engine is sure of
// (0.7 or more: a removed dirty-paper spot is 0.9, a layout-rejected
// piece 0.85, a small component outside every line 0.7): garbage
// predicted not to be characters, for the suspect mark.
func spotInk(p *tompouce.Page) []image.Rectangle {
	if p.Structure == nil {
		return nil
	}
	var out []image.Rectangle
	for _, ci := range p.Structure.Ink {
		if ci.Class == tompouce.InkSpot && ci.Confidence >= 0.7 {
			out = append(out, ci.Box)
		}
	}
	return out
}

// overSpot: spot ink covers a quarter or more of the word's box —
// the word is mostly that garbage seen as characters. A speck
// between a real word's letters covers far less of its box and
// does not condemn it (measured: centre-in-box alone marked a
// dirty scan's ordinary words suspect wholesale).
func overSpot(w tompouce.Word, spots []image.Rectangle) bool {
	area := w.Box.Dx() * w.Box.Dy()
	if area <= 0 {
		return false
	}
	for _, s := range spots {
		if inter := s.Intersect(w.Box); inter.Dx()*inter.Dy()*4 >= area {
			return true
		}
	}
	return false
}

// roleOf is a line's role evidence: the line's own measured shape
// where it has one, else its region's block role, else the region
// kind an older engine asserted without a confidence. "" is not
// known; "body" is a measured ordinary block.
func roleOf(r tompouce.Region, l tompouce.Line) (string, float64) {
	if l.Role != tompouce.LineBody {
		role := l.Role.String()
		if role == "table-cell" {
			role = "table"
		}
		return role, r.Confidence
	}
	if r.Confidence > 0 {
		return r.Role.String(), r.Confidence
	}
	switch r.Kind {
	case tompouce.RegionText:
		return "", 0
	default:
		return r.Kind.String(), 0
	}
}

// structuredLine is one tompouce line as a Line; ok is false for a
// line with no words (layout only: no text is claimed for it).
// row and col are its table cell's, from 1 (0: not a placed cell).
func structuredLine(page int, p *tompouce.Page, r tompouce.Region, l tompouce.Line, row, col int, spots []image.Rectangle, shear0 float64) (Line, bool) {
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
		suspect := suspectWord(w) || overSpot(w, spots)
		span := Span{X: x, End: end, Text: w.Text, Size: size,
			Confidence: w.Confidence, Suspect: suspect, Rise: p.Inches(w.Rise),
			Weight: w.Weight, Shear: w.Shear}
		if w.Style.Confidence > 0 { // measured: threshold the evidence ourselves
			span.Bold = w.Weight >= 1.45
			span.Italic = w.Shear-shear0 >= 0.55 && mostlyLower(w.Text)
		}
		ink := w.Ink
		if ink == "" {
			ink = l.Ink // the line's mean ink, where the word has none of its own
		}
		if ink != "" && !darkInk(ink) {
			span.Ink = ink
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
			Confidence: w.Confidence, Suspect: suspect, Bold: span.Bold, Italic: span.Italic}
		if w.Style.Confidence > 0 {
			run.SmallCaps = w.Style.SmallCaps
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
	role, roleConf := roleOf(r, l)
	line := Line{Page: page, Y: y, Runs: runs, OCR: true, Region: r.Kind.String(),
		Role: role, RoleConfidence: roleConf, CellRow: row, CellColumn: col,
		CellWidth: p.Inches(l.CellWidth), XHeight: p.Points(l.XHeight),
		CapHeight: p.Points(l.CapHeight)}
	if p.Structure != nil {
		if l.Block >= 0 && l.Block < len(p.Structure.Blocks) {
			line.Block = p.Structure.Blocks[l.Block].Order + 1
		}
		if l.Column >= 0 && l.Column < len(p.Structure.Columns) {
			line.Column = l.Column + 1
		}
	}
	if confN > 0 {
		line.Confidence = confSum / float64(confN)
	}
	// furniture on the engine's evidence, at the stated threshold;
	// a kind asserted with no confidence (an older engine) is taken
	// as asserted, as before
	if (role == "header" || role == "footer") && (roleConf == 0 || roleConf >= 0.5) {
		line.Artifact = true
	}
	return line, true
}

// medianShear is the page's median measured word shear: the
// upright baseline italic is measured over, since word shape and
// scan slant shift every word together.
func medianShear(p *tompouce.Page) float64 {
	var xs []float64
	for _, r := range p.Regions {
		for _, l := range r.Lines {
			for _, w := range l.Words {
				if w.Style.Confidence > 0 {
					xs = append(xs, w.Shear)
				}
			}
		}
		for _, c := range r.Cells {
			for _, l := range c.Lines {
				for _, w := range l.Words {
					if w.Style.Confidence > 0 {
						xs = append(xs, w.Shear)
					}
				}
			}
		}
	}
	if len(xs) == 0 {
		return 0
	}
	sort.Float64s(xs)
	return xs[len(xs)/2]
}

// mostlyLower: three letters or more, at least half lower case.
func mostlyLower(s string) bool {
	letters, lower := 0, 0
	for _, r := range s {
		if unicode.IsLetter(r) {
			letters++
			if unicode.IsLower(r) {
				lower++
			}
		}
	}
	return letters >= 3 && lower*2 >= letters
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
// seen as characters, and it never drops the word. Where the
// structure stage classified the ink itself, overSpot is the
// stronger evidence and needs no shape guess.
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
