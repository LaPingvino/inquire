package pdfread

import (
	"math"
	"sort"
)

// Columns. A page set in columns prints the lines of both columns on
// the same baselines, and Read gives each such baseline as one line
// with a run in each column. readingOrder takes the page apart where a
// gutter runs down it: a band no run crosses, with text on both sides,
// over enough of the page's lines. The lines across it (a title over
// both columns, a footer) stay whole and cut the page into stretches;
// in each stretch the left column is read before the right (a gutter
// inside a column again: three columns). A page of one column, or a
// table's columns over a few lines, stays as it is.

// minColumnRows is how many lines a stretch needs on both sides of a
// gutter for it to be one between columns, not between a table's cells.
const minColumnRows = 6

// readingOrder is a page's lines in reading order.
func readingOrder(ls []Line) []Line {
	return splitColumns(ls, 0)
}

func splitColumns(ls []Line, depth int) []Line {
	if len(ls) < 2*minColumnRows || depth > 3 {
		return ls
	}
	gutter, ok := findGutter(ls)
	if !ok {
		return ls
	}
	var out, left, right []Line
	flush := func() {
		if len(left) >= minColumnRows/2 && len(right) >= minColumnRows/2 {
			out = append(out, splitColumns(left, depth+1)...)
			out = append(out, splitColumns(right, depth+1)...)
		} else { // too little on one side: as it stands, top to bottom
			out = append(out, merge(left, right)...)
		}
		left, right = nil, nil
	}
	for _, l := range ls {
		var a, b []Run
		across := false
		for _, r := range l.Runs {
			switch {
			case r.End <= gutter:
				a = append(a, r)
			case r.X >= gutter:
				b = append(b, r)
			default:
				across = true
			}
		}
		if across {
			flush()
			out = append(out, l)
			continue
		}
		if len(a) > 0 {
			la := l
			la.Runs = a
			left = append(left, la)
		}
		if len(b) > 0 {
			lb := l
			lb.Runs = b
			right = append(right, lb)
		}
	}
	flush()
	return out
}

// merge is two columns' lines (each top to bottom) put back on their
// baselines, as one column.
func merge(a, b []Line) []Line {
	all := append(append([]Line(nil), a...), b...)
	sort.SliceStable(all, func(i, j int) bool { return all[i].Y < all[j].Y })
	var out []Line
	for _, l := range all {
		if n := len(out); n > 0 && math.Abs(out[n-1].Y-l.Y) < 0.03 {
			out[n-1].Runs = append(append([]Run(nil), out[n-1].Runs...), l.Runs...)
			sort.SliceStable(out[n-1].Runs, func(i, j int) bool { return out[n-1].Runs[i].X < out[n-1].Runs[j].X })
			continue
		}
		out = append(out, l)
	}
	return out
}

// findGutter is the middle of the widest band, between a fifth and four
// fifths of the text's width, that no run crosses, with at least
// minColumnRows lines' text on each side of it.
//
//nolint:gocyclo // one measure of each band, then the checks on it
func findGutter(ls []Line) (float64, bool) {
	left, right := math.Inf(1), math.Inf(-1)
	for _, l := range ls {
		left, right = math.Min(left, l.X()), math.Max(right, l.End())
	}
	const step = 0.05
	n := int((right-left)/step) + 1
	if n < 20 {
		return 0, false
	}
	crossed := make([]int, n)
	for _, l := range ls {
		for _, r := range l.Runs {
			for k := int((r.X - left) / step); k <= int((r.End-left)/step) && k < n; k++ {
				if k >= 0 {
					crossed[k]++
				}
			}
		}
	}
	// the widest band in the middle that few lines cross (a title, a
	// footer over both columns)
	few := max(1, len(ls)/8)
	best, bestW := -1, 0
	for k := n / 5; k < n*4/5; {
		if crossed[k] > few {
			k++
			continue
		}
		j := k
		for j < n && crossed[j] <= few {
			j++
		}
		if j-k > bestW {
			best, bestW = k, j-k
		}
		k = j
	}
	if best < 0 || float64(bestW)*step < 0.12 {
		return 0, false
	}
	g := left + (float64(best)+float64(bestW)/2)*step
	// each side's runs, as wide as text set in a column is: most of the
	// side (a table's cells are narrower)
	var wa, wb []float64
	for _, l := range ls {
		for _, r := range l.Runs {
			if r.End <= g {
				wa = append(wa, r.End-r.X)
			} else if r.X >= g {
				wb = append(wb, r.End-r.X)
			}
		}
	}
	if len(wa) < minColumnRows || len(wb) < minColumnRows {
		return 0, false
	}
	return g, median(wa) >= 0.6*(g-left) && median(wb) >= 0.6*(right-g)
}

func median(xs []float64) float64 {
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	return s[len(s)/2]
}
