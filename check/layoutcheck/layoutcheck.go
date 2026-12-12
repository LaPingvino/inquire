// Package layoutcheck is check's report of what laying the document out
// did (docs/CHECKS.md, "Layout"): read from the lines as laid out
// (render.Result.Lines), each finding with its page and box. What
// always says something was lost or does not fit (a cell's content
// wider than its column, a line past its column, a picture set smaller
// than asked) every check gives; how the pages broke (a heading or a
// table's header stranded at a page's foot, a caption apart from its
// table, a widow or orphan that could not be kept off, a sparse page)
// the layout profile does, which print and kdp take in.
package layoutcheck

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LaPingvino/inquire/check"
	"github.com/LaPingvino/inquire/render"
)

// The codes.
const (
	CodeCellOverflow  = "cell_overflow"
	CodeTextOutside   = "text_outside"
	CodePictureShrunk = "picture_shrunk"
	CodeHeadingAtFoot = "heading_at_foot"
	CodeTableApart    = "table_apart"
	CodeHeaderAtFoot  = "header_at_foot"
	CodeWidow         = "widow_line"
	CodeOrphan        = "orphan_line"
	CodeSparsePage    = "sparse_page"
	CodeSVGLabels     = "svg_labels"
	CodeWordBroken    = "word_broken"
)

// past is how far past its column a line may run before it is said (a
// rounding, a glyph's bearing).
const past = 0.5

// defaultFill is how full a page must be not to be sparse.
const defaultFill = 0.3

// Layout reports whether the settings ask for the layout profile's
// checks (layout, and the print profiles, which take it in).
func Layout(s check.Settings) bool {
	return s.Profile == "layout" || check.PrintProfile(s)
}

// Run is the layout report of a document laid out as res.
func Run(res *render.Result, s check.Settings) []check.Problem {
	if res == nil || len(res.Slides) > 0 {
		return nil
	}
	var ps []check.Problem
	add := func(code string, l render.Line, msg string, args ...any) { ps = append(ps, problem(code, l, msg, args...)) }
	cells(res.Lines, add)
	labels(res.Lines, add)
	brokenWords(res.Lines, add)
	for _, l := range res.Lines {
		switch {
		case l.Kind == "overflow":
		case l.Kind == "shrunk":
			add(CodePictureShrunk, l, "a picture (%s) does not fit: %s", nameOf(l), l.Note)
		case l.Past > past && !l.Repeat:
			add(CodeTextOutside, l, "a line of %s runs %.1fpt past its column (%.0fpt wide): its end prints outside the text block",
				nameOf(l), l.Past, l.W)
		}
	}
	if !Layout(s) {
		return ps
	}
	flow := flowing(res.Lines)
	breaks(flow, add)
	keptLines(flow, add)
	ps = append(ps, sparse(res, s)...)
	return ps
}

// cells says the table cells whose content is wider than their column,
// a column of a table at a time: how many, on which pages, what.
func cells(ls []render.Line, say func(string, render.Line, string, ...any)) {
	type key struct{ block, col int }
	var order []key
	byCol := map[key][]render.Line{}
	for _, l := range ls {
		if l.Kind != "overflow" {
			continue
		}
		k := key{l.Block, l.Col}
		if byCol[k] == nil {
			order = append(order, k)
		}
		byCol[k] = append(byCol[k], l)
	}
	for _, k := range order {
		cs := byCol[k]
		first := cs[0]
		switch k.col {
		case -1: // the table's columns, asked too wide together
			say(CodeCellOverflow, first, "a table's %s", first.Note)
			continue
		case -2: // a row taller than a page
			for _, c := range cs {
				say(CodeCellOverflow, c, "a table's %s", c.Note)
			}
			continue
		}
		var words []string
		var pages []int
		for _, c := range cs {
			if !slices.Contains(words, c.Note) && len(words) < 3 {
				words = append(words, c.Note)
			}
			if !slices.Contains(pages, c.Page) {
				pages = append(pages, c.Page)
			}
		}
		where := fmt.Sprintf("row %d", first.Row+1)
		if len(cs) > 1 {
			where = fmt.Sprintf("%d cells (rows %d–%d, pages %s)", len(cs), first.Row+1, cs[len(cs)-1].Row+1, pageList(pages))
		}
		say(CodeCellOverflow, first, "column %d of a table (%.0fpt wide), %s: %s wider than the column, broken to fit; "+
			"a wider column (columns=) or a smaller size", k.col+1, first.W, where, strings.Join(words, "; "))
	}
}

// brokenWords says the words of the text (not a table's: cell_overflow
// says those) too long for a line, broken across lines to fit: once a
// block, with the start of each break.
func brokenWords(ls []render.Line, say func(string, render.Line, string, ...any)) {
	var order []int
	byBlock := map[int][]render.Line{}
	for _, l := range ls {
		if l.Broken == "" || l.Collected || l.What == "table" || l.What == "grid" || breaksAnywhere(l.Broken) {
			continue
		}
		if byBlock[l.Block] == nil {
			order = append(order, l.Block)
		}
		byBlock[l.Block] = append(byBlock[l.Block], l)
	}
	for _, blk := range order {
		bs := byBlock[blk]
		var at []string
		for i, l := range bs {
			if i == 3 {
				at = append(at, "…")
				break
			}
			at = append(at, strconv.Quote(l.Broken+"…"))
		}
		say(CodeWordBroken, bs[0], "%s: a word too long for its line (%.0fpt) is broken across lines to fit (%d break(s): %s); "+
			"a smaller size, a wider column, or a break the text allows (a space, a zero-width space)", nameOf(bs[0]), bs[0].W,
			len(bs), strings.Join(at, ", "))
	}
}

// breaksAnywhere: a run that ends in a script whose lines may break
// between any two characters (Chinese, Japanese, Korean, Thai…), where
// a break inside a "word" is no fault.
func breaksAnywhere(s string) bool {
	r, _ := utf8.DecodeLastRuneInString(s)
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Thai, unicode.Lao,
		unicode.Khmer, unicode.Myanmar) || r >= 0x3000 && r <= 0x303f || r >= 0xff00 && r <= 0xffef
}

// labels says the SVG pictures whose text overlaps or runs past their
// edges, once a picture, with the pages it is on.
func labels(ls []render.Line, say func(string, render.Line, string, ...any)) {
	var order []string
	byNote := map[string][]render.Line{}
	for _, l := range ls {
		if l.Kind != "labels" {
			continue
		}
		if byNote[l.Note] == nil {
			order = append(order, l.Note)
		}
		byNote[l.Note] = append(byNote[l.Note], l)
	}
	for _, n := range order {
		on := byNote[n]
		var pages []int
		for _, l := range on {
			if !slices.Contains(pages, l.Page) {
				pages = append(pages, l.Page)
			}
		}
		where := ""
		if len(pages) > 1 {
			where = " (also on pages " + pageList(pages[1:]) + ")"
		}
		say(CodeSVGLabels, on[0], "%s%s", n, where)
	}
}

// pageList is pages as "3", "3, 4" or "3–7".
func pageList(ps []int) string {
	if len(ps) > 2 && ps[len(ps)-1]-ps[0] == len(ps)-1 {
		return fmt.Sprintf("%d–%d", ps[0], ps[len(ps)-1])
	}
	var s []string
	for _, p := range ps {
		s = append(s, strconv.Itoa(p))
	}
	return strings.Join(s, ", ")
}

// problem is a finding on a line: its page and box.
func problem(code string, l render.Line, msg string, args ...any) check.Problem {
	return check.Problem{Severity: check.Warning, Code: code, Address: l.Address, Page: l.Page,
		Box: &check.Box{X: l.X, Y: l.Y, W: l.W, H: l.H}, Message: fmt.Sprintf("page %d: ", l.Page) + fmt.Sprintf(msg, args...)}
}

// nameOf names a line's block for a message: its first words, or its
// kind.
func nameOf(l render.Line) string {
	if l.Text != "" {
		return fmt.Sprintf("%q", l.Text)
	}
	if l.What != "" {
		return "a " + l.What
	}
	return "the text"
}

// flowing are the lines of the flowing text, in order: not a note's or a
// frame's or a cell's (laid out apart), nor a header row drawn again.
func flowing(ls []render.Line) []render.Line {
	var out []render.Line
	for _, l := range ls {
		if l.Collected || l.Repeat || l.Kind == "overflow" || l.Kind == "shrunk" || l.Kind == "labels" {
			continue
		}
		out = append(out, l)
	}
	return out
}

// moved reports whether b is on a later page, or a later column of the
// same page, than a.
func moved(a, b render.Line) bool {
	// (a later frame lower on the page is the next band beside a float,
	// not a column: the text goes on down)
	return b.Page > a.Page || b.Page == a.Page && b.Frame > a.Frame && b.Y < a.Y-1
}

// foot is where a break after a leaves it: "the foot of page N" or "the
// foot of a column of page N".
func foot(a, b render.Line) string {
	if b.Page > a.Page {
		return fmt.Sprintf("the foot of page %d", a.Page)
	}
	return fmt.Sprintf("the foot of a column of page %d", a.Page)
}

// breaks finds what a page or column break left alone at its foot: a
// heading whose text went on to the next page; a heading or caption
// before a table on another page than the table's first rows, a caption
// after one on another than its last; a table's header row whose first
// row went on.
func breaks(flow []render.Line, say func(string, render.Line, string, ...any)) {
	for i := 0; i+1 < len(flow); i++ {
		a, b := flow[i], flow[i+1]
		if !moved(a, b) || b.Forced { // (a break the document asks: nothing layout could keep)
			continue
		}
		if a.Block == b.Block {
			if a.Kind == "row" && a.Header && !b.Header {
				say(CodeHeaderAtFoot, a, "the header row of a table is alone at %s: its first row is on page %d", foot(a, b), b.Page)
			}
			continue
		}
		toTable := b.Kind == "row" && (b.What == "table" || b.What == "grid")
		fromTable := a.Kind == "row" && (a.What == "table" || a.What == "grid")
		switch {
		case toTable && (a.What == "heading" || a.Caption):
			what := map[bool]string{true: "caption", false: "heading"}[a.Caption]
			say(CodeTableApart, a, "the %s %s is at %s, its table on page %d", what, nameOf(a), foot(a, b), b.Page)
		case fromTable && b.Caption:
			say(CodeTableApart, b, "the caption %s is on page %d, apart from its table, which ends on page %d", nameOf(b), b.Page, a.Page)
		case a.What == "heading" && a.Kind == "line":
			say(CodeHeadingAtFoot, a, "the heading %s is alone at %s: what follows it is on page %d", nameOf(a), foot(a, b), b.Page)
		}
	}
}

// keptLines finds the paragraphs split with fewer lines at a page's
// foot than their orphans, or at its top than their widows, which
// layout could not keep off (a paragraph taller than a page, a keep that
// cannot be held).
func keptLines(flow []render.Line, say func(string, render.Line, string, ...any)) {
	for i := 0; i < len(flow); {
		l := flow[i]
		j := i + 1
		for j < len(flow) && flow[j].Block == l.Block {
			j++
		}
		if l.Kind == "line" && l.Lines > 1 {
			lines := flow[i:j]
			last := lastBreak(lines)
			for k := 1; k < len(lines); k++ {
				if !moved(lines[k-1], lines[k]) {
					continue
				}
				if k == firstBreak(lines) && lines[k].Line < l.Orphans { // its lines before its first break
					say(CodeOrphan, lines[k-1], "%s leaves %d line(s) alone at %s, under its orphans (%d)",
						nameOf(l), lines[k].Line, foot(lines[k-1], lines[k]), l.Orphans)
				}
				if after := l.Lines - lines[k].Line; k == last && after < l.Widows {
					say(CodeWidow, lines[k], "%s leaves %d line(s) alone at the top of page %d, under its widows (%d)",
						nameOf(l), after, lines[k].Page, l.Widows)
				}
			}
		}
		i = j
	}
}

// firstBreak is the index of the first line after a paragraph's first
// break.
func firstBreak(lines []render.Line) int {
	for k := 1; k < len(lines); k++ {
		if moved(lines[k-1], lines[k]) {
			return k
		}
	}
	return 0
}

// lastBreak is the index of the first line after a paragraph's last
// break.
func lastBreak(lines []render.Line) int {
	last := 0
	for k := 1; k < len(lines); k++ {
		if moved(lines[k-1], lines[k]) {
			last = k
		}
	}
	return last
}

// sparse finds the pages whose text, with what their own frames hold,
// fills less than the least fill of their text area, but the last, a blank one, and those [check]
// sparse-pages allows.
func sparse(res *render.Result, s check.Settings) []check.Problem {
	least := s.MinFill
	if least <= 0 {
		least = defaultFill
	}
	var ps []check.Problem
	for i, pg := range res.Pages {
		if i == len(res.Pages)-1 || slices.Contains(res.Blank, pg.N) || slices.Contains(s.SparsePages, pg.N) {
			continue
		}
		used, area := pg.Used, pg.Used+pg.Free
		if pg.Area > 0 { // its own frames' content counts with its text
			used, area = pg.Covered, pg.Area
		}
		if area <= 0 {
			continue
		}
		if fill := used / area; fill < least {
			ps = append(ps, check.Problem{Severity: check.Warning, Code: CodeSparsePage, Page: pg.N,
				Message: fmt.Sprintf("page %d is %.0f%% full (under %.0f%%): %.0fpt free at its foot; "+
					"allow it with [check] sparse-pages = [%d], or min-fill", pg.N, fill*100, least*100, pg.Free, pg.N)})
		}
	}
	return ps
}
