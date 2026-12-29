package pdfread

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/units"
)

// A page's furniture is what a PDF prints on its pages that is no part
// of the text: a running head with its page number, a footer, a first
// page's masthead (a tagged PDF's artifacts; an untagged one's lines at
// a page's edge that come back on many pages). It is kept as a word
// processor keeps it, header and footer frames (layout.RegionHeader,
// RegionFooter): one for the text at the same place on every page (or
// every page after the first), its page number a page field, and one
// for the first page's own. What fits neither is said to be lost
// (docs/DESIGN.md, principle 7), never left out silently.

// furniture are the frames the furniture lines make (lay's pages
// numbered from 1, n of them), their blocks (a div each, frame= its
// name) and what of the lines they leave out, said. A line a
// structured OCR engine placed in a header/footer block groups by
// role and place, not by its exact text — OCR reads a running head
// a little differently on every page, and grouping by text left
// those lines said-lost however sure the engine was — and such a
// group on half the pages or more is the running furniture, its
// frame text the reading most pages agree on.
//
//nolint:gocyclo,funlen // one pass: the running lines, the first page's, the rest said
func furniture(lines []Line, n int, lay *layout.Layout) (blocks []*model.Block, lost []string) {
	if len(lines) == 0 {
		return nil, nil
	}
	// the lines by what they say (numbers aside) and where
	byKey := map[string][]Line{}
	var keys []string
	for _, l := range lines {
		k := furnitureKey(l)
		if _, ok := byKey[k]; !ok {
			keys = append(keys, k)
		}
		byKey[k] = append(byKey[k], l)
	}
	running := map[string]bool{} // on two pages or more: the same on every page they share
	var first, rest []Line       // the lines of page 1 alone; the others
	runFrom := 0                 // the running lines' first page (1, or 2: every page after the first)
	var run []Line               // a running line as on its first page, one a key
	var runKeys []string
	for _, k := range keys {
		ls := byKey[k]
		pages := map[int]bool{}
		for _, l := range ls {
			pages[l.Page] = true
		}
		roleKey := strings.HasPrefix(k, "role:")
		switch {
		case len(pages) >= 2 && (len(pages) == n || len(pages) == n-1 && !pages[1] ||
			roleKey && len(pages)*2 >= n):
			from := 1
			if !pages[1] {
				from = 2
			}
			if runFrom == 0 || runFrom == from {
				runFrom = from
				running[k] = true
				rep := representative(ls)
				byKey[k] = append([]Line{rep}, ls...)
				run = append(run, rep)
				runKeys = append(runKeys, k)
				continue
			}
			rest = append(rest, ls...)
		case len(pages) == 1 && pages[1]:
			first = append(first, ls...)
		default:
			rest = append(rest, ls...)
		}
	}
	add := func(name, region string, page int, pages string, ls []Line, texts [][]model.Inline) {
		box := ls[0].Box()
		for _, l := range ls[1:] {
			b := l.Box()
			box = Box{Left: math.Min(box.Left, b.Left), Top: math.Min(box.Top, b.Top),
				Right: math.Max(box.Right, b.Right), Bottom: math.Max(box.Bottom, b.Bottom)}
		}
		pt := func(in float64) units.Length { return units.Length(math.Round(in*72*100) / 100) }
		f := layout.Frame{Name: name, Anchor: layout.AnchorPage, Page: page, Pages: pages, Region: region,
			X: pt(box.Left), Y: pt(box.Top), W: pt(box.Right - box.Left), H: pt(box.Bottom - box.Top),
			Grow: true, Wrap: layout.WrapNone}
		lay.AnchoredFrames = append(lay.AnchoredFrames, f)
		div := &model.Block{Kind: model.Div}
		div.Attr.ID = name
		div.Attr.Set("frame", name)
		for _, t := range texts {
			div.Children = append(div.Children, &model.Block{Kind: model.Para, Inlines: t})
		}
		blocks = append(blocks, div)
	}
	region := func(ls []Line) string {
		if ls[0].Y > ls[0].Height()/2 {
			return layout.RegionFooter
		}
		return layout.RegionHeader
	}
	sort.SliceStable(first, func(a, b int) bool { return first[a].Y < first[b].Y })
	for _, reg := range []string{layout.RegionHeader, layout.RegionFooter} { // page 1's header, its footer
		var ls []Line
		var texts [][]model.Inline
		for _, l := range first {
			if region([]Line{l}) == reg {
				ls = append(ls, l)
				texts = append(texts, []model.Inline{model.T(l.Text())})
			}
		}
		switch {
		case len(ls) == 0:
		case runFrom == 1: // a page 1 that has the running lines too: its own are not its header
			lost = append(lost, fmt.Sprintf("page 1's furniture beside the running lines: %s", quoted(ls)))
		default:
			add("First_"+reg, reg, 1, "", ls, texts)
		}
	}
	numbered := false // a frame has the page number: no other at the foot
	if len(run) > 0 {
		// a header and a footer: the running lines above the page's
		// middle and below it, each its frame
		for _, reg := range []string{layout.RegionHeader, layout.RegionFooter} {
			var ls []Line
			var texts [][]model.Inline
			for i, l := range run {
				if region([]Line{l}) != reg {
					continue
				}
				ins := pageField(byKey[runKeys[i]], n)
				if pageNumber(ins) { // a page number alone: InQuire's own (and DOCX's, ODT's) at the foot
					continue
				}
				for _, in := range ins {
					numbered = numbered || in.Kind == model.Field && in.Text == "page"
				}
				ls = append(ls, l)
				texts = append(texts, ins)
			}
			if len(ls) == 0 {
				continue
			}
			sort.SliceStable(ls, func(a, b int) bool { return ls[a].Y < ls[b].Y })
			pages := "all"
			if runFrom == 2 {
				pages = "after"
			}
			add(strings.ToUpper(reg[:1])+reg[1:], reg, 1, pages, ls, texts)
		}
	}
	if numbered {
		no := false
		lay.Page.PageNumbers = &no
	}
	if len(rest) > 0 {
		lost = append(lost, fmt.Sprintf("page furniture (no part of the text) not kept: %s", quoted(rest)))
	}
	return blocks, lost
}

// furnitureKey is a line's text without its numbers, and about where it
// is on the page. A header/footer-role line (a structured engine's
// evidence, already Artifact) keys by role and place instead: its
// text is what OCR made of the running head that page, and varies.
func furnitureKey(l Line) string {
	if l.Artifact && (l.Role == "header" || l.Role == "footer") {
		return fmt.Sprintf("role:%s@%d,%d", l.Role,
			int(math.Round(l.Y*2)), int(math.Round(l.X()*2)))
	}
	return fmt.Sprintf("%s@%d", digits.ReplaceAllString(l.Text(), "#"), int(math.Round(l.Y*4)))
}

// representative is the line whose text most of ls agree on (the
// first, where none repeats): a running frame's text, read the way
// most pages read it.
func representative(ls []Line) Line {
	counts := map[string]int{}
	for _, l := range ls {
		counts[digits.ReplaceAllString(l.Text(), "#")]++
	}
	best, n := ls[0], 0
	for _, l := range ls {
		if c := counts[digits.ReplaceAllString(l.Text(), "#")]; c > n {
			best, n = l, c
		}
	}
	return best
}

var digits = regexp.MustCompile(`[0-9]+`)

// pageField is a running line's text (ls: as it is on each page, of
// n), its numbers fields where they are each page's own number (page)
// or, the same on every page, the number of pages (pages).
func pageField(ls []Line, n int) []model.Inline {
	text := ls[0].Text()
	runs := digits.FindAllStringIndex(text, -1)
	nums := make([][]string, len(ls)) // each page's numbers, in order
	for i, l := range ls {
		nums[i] = digits.FindAllString(l.Text(), -1)
	}
	field := func(j int) string {
		page, pages := len(ls) >= 2, len(ls) >= 2
		for i, l := range ls {
			if len(nums[i]) != len(runs) {
				return ""
			}
			page = page && nums[i][j] == strconv.Itoa(l.Page)
			pages = pages && nums[i][j] == strconv.Itoa(n)
		}
		switch {
		case page:
			return "page"
		case pages:
			return "pages"
		}
		return ""
	}
	var out []model.Inline
	at := 0
	for j, r := range runs {
		f := field(j)
		if f == "" {
			continue
		}
		if r[0] > at {
			out = append(out, model.T(text[at:r[0]]))
		}
		out = append(out, model.Inline{Kind: model.Field, Text: f})
		at = r[1]
	}
	if at < len(text) {
		out = append(out, model.T(text[at:]))
	}
	return out
}

// pageNumber: inlines are a page number alone (a page field, and no
// letter beside it: "3", "- 3 -", "3/12").
func pageNumber(ins []model.Inline) bool {
	page := false
	for _, in := range ins {
		switch {
		case in.Kind == model.Field && in.Text == "page":
			page = true
		case in.Kind == model.Text && strings.IndexFunc(in.Text, unicode.IsLetter) >= 0:
			return false
		}
	}
	return page
}

// quoted is lines' text, quoted, by page, cut short past a few.
func quoted(ls []Line) string {
	var parts []string
	for i, l := range ls {
		if i == 5 {
			parts = append(parts, fmt.Sprintf("and %d more", len(ls)-i))
			break
		}
		parts = append(parts, fmt.Sprintf("p.%d %q", l.Page, l.Text()))
	}
	return strings.Join(parts, ", ")
}
