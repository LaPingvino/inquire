package pdfread

import (
	"math"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LaPingvino/inquire/pdfparse"
)

// MediaBox is the page's paper in inches: where it starts and its width
// and height. Its own box or, as many writers give all pages one, the
// one it inherits from its page tree; ok is false when it has none.
func MediaBox(p pdfparse.Page) (x0, y0, width, height float64, ok bool) {
	box := p.MediaBox()
	if box.Len() != 4 {
		return 0, 0, 0, 0, false
	}
	a, b, c, d := box.Index(0).Float64(), box.Index(1).Float64(), box.Index(2).Float64(), box.Index(3).Float64()
	if c-a <= 0 || d-b <= 0 {
		return 0, 0, 0, 0, false
	}
	return a / 72, b / 72, (c - a) / 72, (d - b) / 72, true
}

// PageLines are a page's text lines, top to bottom; page is its number.
func PageLines(page int, p pdfparse.Page) []Line {
	return linesOf(page, pageGlyphs(p, p.Content()))
}

// glyph is a piece of text drawn on a page (a character, or a few: a
// ligature's), in inches from the page's top left.
type glyph struct {
	x, y, size, w float64 // w: the glyph's width, 0 if the PDF does not say
	s             string
	bold, italic  bool
	font          string
	sc            bool   // a small capital, read in lower case
	ink           string // its colour (#rrggbb), "" black
	// the marked content it is drawn in (pdfparse.Text)
	mcid             int
	marked, artifact bool
	// rise: how far it is raised over the line's baseline, in inches
	// (a superscript; lowered, negative: a subscript), set by onBaseline
	rise float64
}

// pageGlyphs are the glyphs of a page's content c, small capitals read
// in their case.
func pageGlyphs(p pdfparse.Page, c pdfparse.Content) []glyph {
	x0, y0, width, height := 0.0, 0.0, 8.5, 11.0
	if bx, by, w, h, ok := MediaBox(p); ok {
		x0, y0, width, height = bx, by, w, h
	}
	// a page shown upside down (/Rotate 180, as some scans are, their OCR
	// text upside down with them): read as it is shown, its glyphs turned
	// the right way up, else every line's words came out back to front
	turned := p.Rotate() == 180
	var gs []glyph
	for _, t := range c.Text {
		if t.S == "" || t.S == "\n" || t.S == "\r" || t.S == "\uFFFD" { // no Unicode for it: lost
			continue
		}
		font := strings.ToLower(t.Font)
		x, y, size, w := t.X/72-x0, height-(t.Y/72-y0), t.FontSize, t.W/72
		if turned {
			x, y, size, w = width-x, height-y, math.Abs(size), math.Abs(w)
		}
		gs = append(gs, glyph{x, y, size, w, t.S,
			strings.Contains(font, "bold") || strings.HasSuffix(t.Font, "B"),
			strings.Contains(font, "italic") || strings.Contains(font, "oblique"), t.Font, false, inkOf(t),
			t.MCID, t.Marked, t.Artifact, 0})
	}
	smallCapitals(len(gs), func(i int) (x, y, size float64, s, font string) {
		g := gs[i]
		return g.x, g.y, g.size, g.s, g.font
	}, func(i int, full float64) {
		gs[i].size, gs[i].sc = full, true
		gs[i].s = strings.ToLower(gs[i].s)
	})
	return gs
}

// linesOf are the lines glyphs make, top to bottom.
func linesOf(page int, gs []glyph) []Line { return linesWith(page, gs, false) }

// linesWith are linesOf's, runs that touch joined without a space when
// tight (a PDF whose widths are known: InQuire's, a tagged one, whose
// right-to-left text and links are drawn piece by piece).
//
//nolint:gocyclo,funlen // long-standing (Lexington's pdfin): glyphs into rows, rows into runs
func linesWith(page int, gs []glyph, tight bool) []Line {
	// rows: glyphs on (nearly) the same baseline, in the order printed
	sort.SliceStable(gs, func(i, j int) bool { return gs[i].y < gs[j].y-0.02 })
	var out []Line
	for i := 0; i < len(gs); {
		j := i
		for j < len(gs) && math.Abs(gs[j].y-gs[i].y) < 0.03 {
			j++
		}
		row := strays(gs[i:j])
		track := tracking(row)
		// runs in the order the PDF draws them: a glyph goes on the run if
		// it is where the run's text ends, or where the glyph before it was
		// (a run drawn from one position, glyphs without widths); then the
		// runs from left to right
		var runs []Run
		est, last := -1.0, -1.0 // where the run's text should end; the glyph before
		// the typed spaces since the run's last other glyph: how many, and
		// where that glyph ended (wideGap)
		spaces, textEnd := 0, 0.0
		for _, g := range row {
			em := g.size / 72 // the font size, in inches
			if em == 0 {
				em = 1.0 / 6
			}
			cw := 0.6 * em // Courier's width, where the PDF gives none
			// a letterspaced font's gap between letters is no space
			tr := track[trackKey{g.font, g.size}]
			onRun := math.Abs(g.x-last) < 0.02 || (g.x >= est-0.5*em && g.x <= est+tr+0.9*em)
			if len(runs) == 0 || !onRun {
				if len(runs) > 0 && strings.TrimSpace(runs[len(runs)-1].Text) == "" {
					runs = runs[:len(runs)-1]
				}
				runs = append(runs, Run{X: g.x, Bold: g.bold, Italic: g.italic, Size: g.size})
				est, spaces = g.x, 0
			}
			r := &runs[len(runs)-1]
			r.SmallCaps = r.SmallCaps || g.sc
			if strings.IndexFunc(g.s, unicode.IsLetter) >= 0 {
				if r.Inks == nil {
					r.Inks = map[string]int{}
				}
				r.Inks[g.ink]++
			}
			// a run starts at its first glyph that is not a space: a line
			// indented with spaces (Ghostscript's "(    NAME)Tj") stands
			// where its text does, not where its spaces began (in a font
			// whose widths are unknown, its glyphs all drawn from one
			// position: where the estimate has got to)
			if strings.TrimSpace(r.Text) == "" && strings.TrimSpace(g.s) != "" {
				r.X, r.Text, r.Spans = g.x, "", nil
				if math.Abs(g.x-last) < 0.02 {
					r.X = math.Max(est, g.x)
				}
				first, _ := utf8.DecodeRuneInString(g.s)
				r.SmallFirst = g.sc && unicode.IsLower(first)
			}
			if g.s == " " {
				spaces++
			} else {
				if spaces >= 4 && strings.TrimSpace(r.Text) != "" && g.x-textEnd >= WideSpaces {
					first, _ := utf8.DecodeRuneInString(g.s)
					r.Wide = append(r.Wide, WideGap{len(strings.Fields(r.Text)), textEnd, g.x, g.sc && unicode.IsLower(first)})
				}
				spaces = 0
			}
			// a glyph after the run's estimated end with a gap is a space
			// the PDF left out
			if g.x > est+tr+0.15*em && !strings.HasSuffix(r.Text, " ") && g.s != " " {
				r.Text += " "
				if n := len(r.Spans); n > 0 {
					r.Spans[n-1].Text += " "
				}
			}
			r.Text += g.s
			addSpan(r, g)
			adv := g.w
			if adv <= 0 { // one of the standard fonts, which need not say
				adv = standardWidth(g.font, g.s, g.size)
			}
			if adv <= 0 { // Courier's width a character; a combining mark, a ZWNJ has none
				for _, c := range g.s {
					if !unicode.In(c, unicode.Mn, unicode.Cf) {
						adv += cw
					}
				}
			}
			// from the glyph's own position: the PDF's widths can be wider
			// than its spacing (tight tracking), and adding them up drifted
			// past the text until a word was split in two; glyphs drawn
			// from one position add up
			if math.Abs(g.x-last) < 0.02 {
				est = math.Max(est, g.x) + adv
			} else {
				est = g.x + adv
			}
			last = g.x
			r.End = est
			r.Spans[len(r.Spans)-1].End = est
			if g.s != " " {
				textEnd = est
			}
		}
		runs = mergeRuns(runs, tight)
		var clean []Run
		for _, r := range runs {
			r.Text = strings.Join(strings.Fields(r.Text), " ")
			if r.Text != "" {
				clean = append(clean, r)
			}
		}
		if len(clean) > 0 {
			out = append(out, Line{Page: page, Y: row[0].y, Runs: clean})
		}
		i = j
	}
	return out
}

// strays is a row's glyphs in the order drawn, a glyph drawn out of
// turn put back where it stands: a word processor draws a letter its
// font lacks in a fallback font after the rest of the line (LibreOffice:
// a letter its text font lacks, drawn after the line it is in), into the
// hole the line left for it. Such a glyph is drawn back (left of the
// glyph before it), into a place no glyph covers, and ends where the
// glyph after the hole starts (or nearly: the line's first letter); if
// that is the glyph drawn just before it, the glyph drawn before that
// ends where the hole starts (a right-to-left row is drawn back glyph by
// glyph, none on the left of the one before). A glyph over another (an accent drawn on
// its letter, a bold drawn twice) stays as drawn.
//
//nolint:gocyclo // one test a condition
func strays(row []glyph) []glyph {
	out := make([]glyph, 0, len(row))
	for _, g := range row {
		n := len(out)
		em := g.size / 72
		if em <= 0 || g.w <= 0 || n < 2 || strings.TrimSpace(g.s) == "" || g.x >= out[n-1].x-0.05*em {
			out = append(out, g)
			continue
		}
		tol := 0.05 * em
		end := g.x + g.w
		at := -1 // the glyph g goes before: the first that starts at its end
		for k, o := range out {
			if strings.TrimSpace(o.s) == "" {
				continue
			}
			if o.x < end-tol && o.x+o.w > g.x+tol { // it covers g's place
				at = -1
				break
			}
			if o.x >= end-tol && o.x-end < 0.5*em && (at < 0 || o.x < out[at].x) {
				at = k
			}
		}
		// the hole before the glyph drawn last: a hole only between two
		// glyphs from left to right, the first ending where g starts (a
		// right-to-left row's glyph before has none on its left)
		if at == n-1 && !(out[n-2].x < out[n-1].x && out[n-2].x+out[n-2].w <= g.x+tol) {
			at = -1
		}
		if at < 0 {
			out = append(out, g)
			continue
		}
		out = append(out[:at], append([]glyph{g}, out[at:]...)...)
	}
	return out
}

// trackKey is a font in a size.
type trackKey struct {
	font string
	size float64
}

// tracking is how far a row's letters in each font and size are set
// apart beyond their widths, where they are letterspaced (a banner
// heading "T h e  N e w s"): the gap between letters, the same between
// nearly all of them, a tenth of an em or more. Text not letterspaced has
// none (0): its gaps are its kerning's.
func tracking(row []glyph) map[trackKey]float64 {
	gaps := map[trackKey][]float64{}
	for i := 1; i < len(row); i++ {
		a, b := row[i-1], row[i]
		if a.font != b.font || a.size != b.size || a.w <= 0 || strings.TrimSpace(a.s) == "" || strings.TrimSpace(b.s) == "" {
			continue
		}
		k := trackKey{a.font, a.size}
		gaps[k] = append(gaps[k], b.x-(a.x+a.w))
	}
	var out map[trackKey]float64
	for k, gs := range gaps {
		em := k.size / 72
		if len(gs) < 4 || em <= 0 {
			continue
		}
		m := median(gs)
		if m < 0.1*em {
			continue
		}
		even := 0
		for _, g := range gs {
			if g > 0.6*m && g < 1.4*m {
				even++
			}
		}
		if even*5 >= len(gs)*4 {
			if out == nil {
				out = map[trackKey]float64{}
			}
			out[k] = m
		}
	}
	return out
}

// addSpan puts g's text on r's last span, or a new one where g's font,
// size, ink or marked content differ.
func addSpan(r *Run, g glyph) {
	if n := len(r.Spans); n > 0 {
		sp := &r.Spans[n-1]
		if sp.Font == g.font && sp.Size == g.size && sp.Ink == g.ink && sp.MCID == g.mcid && sp.Marked == g.marked &&
			sp.Artifact == g.artifact && sp.Rise == g.rise || g.s == " " {
			sp.Text += g.s
			return
		}
	}
	r.Spans = append(r.Spans, Span{X: g.x, Text: g.s, Font: g.font, Size: g.size, Bold: g.bold, Italic: g.italic,
		Ink: g.ink, MCID: g.mcid, Marked: g.marked, Artifact: g.artifact, Rise: g.rise})
}

// onBaseline puts glyphs set smaller and raised or lowered next to text
// (a superscript, a subscript, a note's number), in the order drawn, on
// that text's baseline, their rise kept: they belong to its line.
func onBaseline(gs []glyph) {
	near := func(g, o glyph) bool {
		em := o.size / 72
		return strings.TrimSpace(o.s) != "" && o.rise == 0 && g.size > 0 && g.size < 0.9*o.size &&
			math.Abs(g.y-o.y) > 0.005 && math.Abs(g.y-o.y) < 0.6*em && math.Abs(g.x-o.x) < 30*em
	}
	was := make([]float64, len(gs))
	for i := range gs {
		was[i] = gs[i].y
		if strings.TrimSpace(gs[i].s) == "" {
			continue
		}
		for _, k := range []int{i - 1, i + 1, i - 2, i + 2} {
			if k >= 0 && k < len(gs) && near(gs[i], gs[k]) {
				gs[i].rise, gs[i].y = gs[k].y-gs[i].y, gs[k].y
				break
			}
		}
	}
	withRaised(gs, was)
}

// withRaised puts the rest of a raised word with the glyphs of it that
// found their line (onBaseline): those beside them, drawn (was) as high
// and as large.
func withRaised(gs []glyph, was []float64) {
	for changed := true; changed; {
		changed = false
		for i := range gs {
			for _, k := range []int{i - 1, i + 1} {
				if k >= 0 && k < len(gs) && gs[i].rise == 0 && gs[k].rise != 0 && gs[i].size == gs[k].size &&
					math.Abs(was[i]-was[k]) < 0.01 {
					gs[i].rise, gs[i].y, changed = gs[k].rise, gs[k].y, true
				}
			}
		}
	}
}
