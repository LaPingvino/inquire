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
//
//nolint:gocyclo,funlen // long-standing (Lexington's pdfin): glyphs into rows, rows into runs
func PageLines(page int, p pdfparse.Page) []Line {
	x0, y0, width, height := 0.0, 0.0, 8.5, 11.0
	if bx, by, w, h, ok := MediaBox(p); ok {
		x0, y0, width, height = bx, by, w, h
	}
	// a page shown upside down (/Rotate 180, as some scans are, their OCR
	// text upside down with them): read as it is shown, its glyphs turned
	// the right way up, else every line's words came out back to front
	turned := p.Rotate() == 180
	type glyph struct {
		x, y, size, w float64 // w: the glyph's width, 0 if the PDF does not say
		s             string
		bold, italic  bool
		font          string
		sc            bool   // a small capital, read in lower case
		ink           string // its colour (#rrggbb), "" black
	}
	var gs []glyph
	for _, t := range p.Content().Text {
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
			strings.Contains(font, "italic") || strings.Contains(font, "oblique"), t.Font, false, inkOf(t)})
	}
	smallCapitals(len(gs), func(i int) (x, y, size float64, s, font string) {
		g := gs[i]
		return g.x, g.y, g.size, g.s, g.font
	}, func(i int, full float64) {
		gs[i].size, gs[i].sc = full, true
		gs[i].s = strings.ToLower(gs[i].s)
	})
	// rows: glyphs on (nearly) the same baseline, in the order printed
	sort.SliceStable(gs, func(i, j int) bool { return gs[i].y < gs[j].y-0.02 })
	var out []Line
	for i := 0; i < len(gs); {
		j := i
		for j < len(gs) && math.Abs(gs[j].y-gs[i].y) < 0.03 {
			j++
		}
		row := gs[i:j]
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
			onRun := math.Abs(g.x-last) < 0.02 || (g.x >= est-0.5*em && g.x <= est+0.9*em)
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
				r.X, r.Text = g.x, ""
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
			if g.x > est+0.15*em && !strings.HasSuffix(r.Text, " ") && g.s != " " {
				r.Text += " "
			}
			r.Text += g.s
			adv := g.w
			if adv <= 0 { // one of the standard fonts, which need not say
				adv = standardWidth(g.font, g.s, g.size)
			}
			if adv <= 0 { // Courier's width a character; a combining mark has none
				for _, c := range g.s {
					if !unicode.Is(unicode.Mn, c) {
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
			if g.s != " " {
				textEnd = est
			}
		}
		runs = MergeRuns(runs)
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
