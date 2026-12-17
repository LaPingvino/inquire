package spec

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/render"
	"github.com/LaPingvino/inquire/units"
)

// The assertions of a test file beyond pages, text and margins:
// counts and words (of the document, or of a section), where a block
// is, what stands with it, the page's fill and smallest type, the
// trim size, the table of contents, and the house rules of
// docs/CHECKS.md ("inquire test"). Blocks are named in the selector
// language of select.go.

// Count counts the blocks a selector matches (in a section, with in).
type Count struct {
	Match string `toml:"match"`
	Count string `toml:"count"` // a range, as pages: "2", "1-3", "2-"
	In    string `toml:"in,omitempty"`
}

// Place asks where a block is laid out.
type Place struct {
	Match string `toml:"match"`
	// Page is a page or range, as a text's (3, "last", "3-5")
	Page any `toml:"page,omitempty"`
	// StartsPage: the block is the first thing on its page
	StartsPage bool `toml:"starts-page,omitempty"`
	// Side: "recto" or "verso", the block's first page
	Side string `toml:"side,omitempty"`
}

// Together asks that two blocks are on one page, or near.
type Together struct {
	A string `toml:"a"`
	B string `toml:"b"`
	// Within is how many pages apart they may be (0, or unset: the
	// same page)
	Within *int `toml:"within,omitempty"`
}

// Anchor is a rule about one block, named by a selector.
type Anchor struct {
	Match string `toml:"match"`
	// Before, After are selectors this block stands before or after
	// in the document's order
	Before string `toml:"before,omitempty"`
	After  string `toml:"after,omitempty"`
	// Near is a selector this block is near, Words how many words
	// may stand between them
	Near  string `toml:"near,omitempty"`
	Words *int   `toml:"words,omitempty"`
	// SectionWords is the word range of the section this heading
	// opens ("800-1200")
	SectionWords string `toml:"section-words,omitempty"`
	// Position is "first" or "last": the block is the first or last
	// thing on its page
	Position string `toml:"position,omitempty"`
	// Occurs is how many blocks share this block's id or text
	Occurs *int `toml:"occurs,omitempty"`
	// InTOC: this heading is (true) or is not (false) in the table
	// of contents
	InTOC *bool `toml:"in-toc,omitempty"`
	// With is a selector that must match in this block's section
	// (WithIn "section", the default for a heading) or on its page
	// ("page")
	With   string `toml:"with,omitempty"`
	WithIn string `toml:"with-in,omitempty"`
	// Referenced: a link or cross-reference points at this block's id
	Referenced *bool `toml:"referenced,omitempty"`
	// Style is the style the block must carry
	Style string `toml:"style,omitempty"`
	// Text is the block's exact text (the golden clause)
	Text string `toml:"text,omitempty"`
}

// ClassRule is a house rule over a class: every block carrying Has
// also carries the class Also, or the style Style, or never Never.
type ClassRule struct {
	Has   string `toml:"has"`
	Also  string `toml:"also,omitempty"`
	Style string `toml:"style,omitempty"`
	Never string `toml:"never,omitempty"`
}

// scopeOf resolves an in selector to the section it names: the one
// heading it matches, and that heading's section.
func scopeOf(ix *index, in string) ([]*entry, *model.Block, error) {
	sel, err := parseSelector(in)
	if err != nil {
		return nil, nil, err
	}
	e, err := ix.resolveOne(sel)
	if err != nil {
		return nil, nil, err
	}
	if e.b.Kind != model.Heading {
		return nil, nil, fmt.Errorf("in %q: %s is no heading (a scope is a heading's section)", in, describe(e.b))
	}
	return ix.sectionOf(e.b), e.b, nil
}

func describe(b *model.Block) string {
	if id := b.ID(); id != "" {
		return "#" + id
	}
	t := squeeze(model.PlainText(b.Inlines))
	if len([]rune(t)) > 30 {
		t = string([]rune(t)[:30]) + "…"
	}
	if t != "" {
		return fmt.Sprintf("%s %q", b.Kind, t)
	}
	return b.Kind.String()
}

// scoped returns the entries of a scope (all, when in is "").
func scoped(ix *index, in string) ([]*entry, error) {
	if in == "" {
		return ix.entriesPtr(), nil
	}
	es, _, err := scopeOf(ix, in)
	return es, err
}

func (ix *index) entriesPtr() []*entry {
	out := make([]*entry, len(ix.entries))
	for i := range ix.entries {
		out[i] = &ix.entries[i]
	}
	return out
}

func wordsOutcome(d Doc, ix *index, s Spec) Outcome {
	name := "words " + s.Words
	lo, hi, _ := rangeOf(s.Words)
	if s.In == "" {
		n := d.Res.Words
		return Outcome{Name: name, OK: n >= lo && n <= hi, Detail: fmt.Sprintf("%d words", n)}
	}
	es, head, err := scopeOf(ix, s.In)
	if err != nil {
		return Outcome{Name: name, OK: false, Detail: err.Error()}
	}
	n := 0
	for _, e := range es {
		n += ix.words[e.b]
	}
	return Outcome{Name: fmt.Sprintf("%s in %s", name, describe(head)), OK: n >= lo && n <= hi,
		Detail: fmt.Sprintf("%d words", n)}
}

func countOutcome(ix *index, c Count) Outcome {
	name := fmt.Sprintf("count %s %s", c.Match, c.Count)
	sel, err := parseSelector(c.Match)
	if err != nil {
		return Outcome{Name: name, OK: false, Detail: err.Error()}
	}
	es, err := scoped(ix, c.In)
	if err != nil {
		return Outcome{Name: name, OK: false, Detail: err.Error()}
	}
	inScope := map[*entry]bool{}
	for _, e := range es {
		inScope[e] = true
	}
	n := 0
	for _, e := range ix.selectAll(sel) {
		if inScope[e] {
			n++
		}
	}
	lo, hi, _ := rangeOf(c.Count)
	return Outcome{Name: name, OK: n >= lo && n <= hi, Detail: fmt.Sprintf("%d blocks", n)}
}

// pageSet is the pages a block is drawn on.
func (ix *index) pageSet(b *model.Block) []int { return ix.pages[b] }

func placeOutcome(d Doc, ix *index, p Place) Outcome {
	name := "place " + p.Match
	sel, err := parseSelector(p.Match)
	if err != nil {
		return Outcome{Name: name, OK: false, Detail: err.Error()}
	}
	e, err := ix.resolveOne(sel)
	if err != nil {
		return Outcome{Name: name, OK: false, Detail: err.Error()}
	}
	page := ix.first[e.b]
	if page == 0 {
		return Outcome{Name: name, OK: false, Detail: describe(e.b) + " is not laid out"}
	}
	o := Outcome{Name: name, OK: true, Page: page, Detail: "on page " + strconv.Itoa(page)}
	if p.Page != nil {
		lo, hi, err := pagesOf(p.Page, pageCount(d.Res))
		if err != nil {
			o.OK, o.Detail = false, err.Error()
			return o
		}
		if page < lo || page > hi {
			o.OK, o.Detail = false, fmt.Sprintf("on page %d, asked %v", page, p.Page)
			return o
		}
	}
	if p.StartsPage && !ix.isFirstOnPage(e.b, page) {
		o.OK, o.Detail = false, "not the first thing on page "+strconv.Itoa(page)
		return o
	}
	if p.Side != "" {
		side := "recto"
		if ix.isVerso(d.Res, page) {
			side = "verso"
		}
		if side != p.Side {
			o.OK, o.Detail = false, fmt.Sprintf("page %d is a %s, asked a %s", page, side, p.Side)
			return o
		}
		o.Detail += ", a " + side
	}
	return o
}

// isVerso reports whether a text page is a verso: its physical page
// (a title page before the text counts) is even.
func (ix *index) isVerso(res *render.Result, page int) bool {
	first := len(res.Drawing.Pages) - pageCount(res)
	return (first+page)%2 == 0
}

// isFirstOnPage reports whether nothing of the text stands above the
// block on its page.
func (ix *index) isFirstOnPage(b *model.Block, page int) bool {
	return ix.extremeOnPage(b, page, true)
}

// isLastOnPage reports whether nothing of the text stands below the
// block on its page.
func (ix *index) isLastOnPage(b *model.Block, page int) bool {
	return ix.extremeOnPage(b, page, false)
}

// extremeOnPage compares the block's lines' reach with every other
// block's on the page (notes left out: they stand at the foot by
// their nature).
func (ix *index) extremeOnPage(b *model.Block, page int, top bool) bool {
	res := ix.res
	if res == nil {
		return false
	}
	id := b.ID()
	mine, found := 0.0, false
	for _, l := range res.Lines {
		if l.Page != page || l.Collected || l.Kind == "overflow" || l.Kind == "labels" {
			continue
		}
		if id != "" && (l.ID == id || l.Address == "#"+id) {
			if !found {
				mine, found = l.Y, true
			}
			if top {
				mine = min(mine, l.Y)
			} else {
				mine = max(mine, l.Y+l.H)
			}
		}
	}
	if !found {
		return false
	}
	for _, l := range res.Lines {
		if l.Page != page || l.Collected || l.Kind == "overflow" || l.Kind == "labels" {
			continue
		}
		if id != "" && (l.ID == id || l.Address == "#"+id) {
			continue
		}
		if top && l.Y < mine-0.5 || !top && l.Y+l.H > mine+0.5 {
			return false
		}
	}
	return true
}

func togetherOutcome(ix *index, t Together) Outcome {
	within := 0
	if t.Within != nil {
		within = *t.Within
	}
	name := fmt.Sprintf("together %s + %s", t.A, t.B)
	if within > 0 {
		name = fmt.Sprintf("%s + %s within %d pages", t.A, t.B, within)
	}
	selA, err := parseSelector(t.A)
	if err != nil {
		return Outcome{Name: name, OK: false, Detail: err.Error()}
	}
	selB, err := parseSelector(t.B)
	if err != nil {
		return Outcome{Name: name, OK: false, Detail: err.Error()}
	}
	a, err := ix.resolveOne(selA)
	if err != nil {
		return Outcome{Name: name, OK: false, Detail: err.Error()}
	}
	b, err := ix.resolveOne(selB)
	if err != nil {
		return Outcome{Name: name, OK: false, Detail: err.Error()}
	}
	pa, pb := ix.pageSet(a.b), ix.pageSet(b.b)
	if len(pa) == 0 || len(pb) == 0 {
		return Outcome{Name: name, OK: false, Detail: "one of them is not laid out"}
	}
	best := 1 << 30
	for _, x := range pa {
		for _, y := range pb {
			best = min(best, max(x, y)-min(x, y))
		}
	}
	o := Outcome{Name: name, OK: best <= within, Page: pa[0],
		Detail: fmt.Sprintf("pages %d and %d", pa[0], pb[0])}
	if best > within {
		o.Detail = fmt.Sprintf("pages %d and %d: %d pages apart", pa[0], pb[0], best)
	}
	return o
}

// fillOf is a page's fill: of its text area, how much its text uses.
func fillOf(pg render.Page) float64 {
	if pg.Covered > 0 && pg.Area > 0 {
		return pg.Covered / pg.Area
	}
	if pg.Used+pg.Free > 0 {
		return pg.Used / (pg.Used + pg.Free)
	}
	return 0
}

func fillOutcomes(d Doc, ix *index, s Spec) []Outcome {
	var out []Outcome
	blank := map[int]bool{}
	for _, p := range d.Res.Blank {
		blank[p] = true
	}
	pages := map[int]render.Page{}
	for _, pg := range d.Res.Pages {
		pages[pg.N] = pg
	}
	scopePages := map[int]bool{}
	if s.In != "" && (s.MinFill > 0 || s.LastPageFill > 0) {
		es, _, err := scopeOf(ix, s.In)
		if err != nil {
			return []Outcome{{Name: "in " + s.In, OK: false, Detail: err.Error()}}
		}
		for _, e := range es {
			for _, p := range ix.pages[e.b] {
				scopePages[p] = true
			}
		}
	}
	if s.MinFill > 0 {
		name := fmt.Sprintf("every page filled %.0f%%", s.MinFill*100)
		if s.In != "" {
			name += " in " + s.In
		}
		o := Outcome{Name: name, OK: true}
		for _, pg := range d.Res.Pages {
			if blank[pg.N] || s.In != "" && !scopePages[pg.N] {
				continue
			}
			if f := fillOf(pg); f < s.MinFill {
				o.OK, o.Page = false, pg.N
				o.Detail = fmt.Sprintf("page %d is %.0f%% filled", pg.N, f*100)
				break
			}
		}
		out = append(out, o)
	}
	if s.LastPageFill > 0 {
		o := Outcome{Name: fmt.Sprintf("last page filled %.0f%%", s.LastPageFill*100), OK: true}
		if n := len(d.Res.Pages); n > 0 {
			last := d.Res.Pages[n-1]
			if blank[last.N] {
				o.Detail = "the last page is blank on purpose"
			} else if f := fillOf(last); f < s.LastPageFill {
				o.OK, o.Page = false, last.N
				o.Detail = fmt.Sprintf("the last page is %.0f%% filled", f*100)
			}
		}
		out = append(out, o)
	}
	return out
}

func minTypeOutcome(d Doc, s Spec) Outcome {
	name := fmt.Sprintf("no type under %gpt", s.MinType)
	min := 0.0
	for _, pg := range d.Res.Drawing.Pages {
		for _, m := range canvas.Unturned(pg.Marks) {
			if t, ok := m.(canvas.Text); ok && t.Size > 0 {
				if min == 0 || t.Size < min {
					min = t.Size
				}
			}
		}
	}
	if min == 0 {
		return Outcome{Name: name, OK: false, Detail: "the document has no text"}
	}
	return Outcome{Name: name, OK: min >= s.MinType, Detail: fmt.Sprintf("smallest type %.1fpt", min)}
}

func pageSizeOutcome(d Doc, s Spec) Outcome {
	name := "page size " + s.PageSize
	w, h, err := units.Paper(s.PageSize)
	if err != nil {
		return Outcome{Name: name, OK: false, Detail: err.Error()}
	}
	if len(d.Res.Drawing.Pages) == 0 {
		return Outcome{Name: name, OK: false, Detail: "nothing laid out"}
	}
	pg := d.Res.Drawing.Pages[0]
	ok := abs(pg.Width-w) <= 1.5 && abs(pg.Height-h) <= 1.5
	return Outcome{Name: name, OK: ok,
		Detail: fmt.Sprintf("the pages are %.0f×%.0fpt, asked %.0f×%.0fpt", pg.Width, pg.Height, w, h)}
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}

func tocOutcome(d Doc, ix *index) Outcome {
	o := Outcome{Name: "table of contents", OK: true}
	if len(d.TOC) == 0 {
		o.Detail = "the document has no table of contents"
		return o
	}
	var wrong []string
	checked := 0
	for id, printed := range d.TOC {
		b := ix.byID(id)
		if b == nil {
			continue
		}
		actual := ix.first[b]
		n, err := strconv.Atoi(strings.TrimSpace(printed))
		if err != nil || actual == 0 {
			continue // a label that is no number (a roman front-matter page): not this test's
		}
		checked++
		if n != actual {
			wrong = append(wrong, fmt.Sprintf("%s prints %d, is on %d", describe(b), n, actual))
		}
	}
	if len(wrong) > 0 {
		o.OK = false
		o.Detail = strings.Join(wrong, "; ")
	} else {
		o.Detail = fmt.Sprintf("%d entries checked", checked)
	}
	return o
}

func pageNumbersOutcome(d Doc) Outcome {
	o := Outcome{Name: "page numbers filled", OK: true}
	texts := pageTexts(d.Res)
	for p := 1; p < len(texts); p++ {
		if strings.Contains(texts[p], "{{") {
			o.OK, o.Page = false, p
			o.Detail = fmt.Sprintf("page %d holds an unfilled field (%s)", p, firstField(texts[p]))
			return o
		}
	}
	return o
}

func firstField(s string) string {
	i := strings.Index(s, "{{")
	j := strings.Index(s[i:], "}}")
	if j < 0 {
		return "{{…"
	}
	return s[i : i+j+2]
}

func headingsOutcome(ix *index) Outcome {
	o := Outcome{Name: "heading structure", OK: true}
	prev := 0
	for _, e := range ix.entries {
		if e.b.Kind != model.Heading {
			continue
		}
		if prev > 0 && e.b.Level > prev+1 {
			o.OK = false
			o.Detail = fmt.Sprintf("%s is a level %d after a level %d", describe(e.b), e.b.Level, prev)
			return o
		}
		prev = e.b.Level
		if squeeze(model.PlainText(e.b.Inlines)) == "" {
			o.OK = false
			o.Detail = describe(e.b) + " is empty"
			return o
		}
	}
	return o
}

var xxxRE = regexp.MustCompile(`\bXXX\b`)

func leftoversOutcome(d Doc) Outcome {
	o := Outcome{Name: "no leftovers", OK: true}
	texts := pageTexts(d.Res)
	for p := 1; p < len(texts); p++ {
		t := texts[p]
		for _, pat := range []struct {
			name string
			hit  func(string) bool
		}{
			{"TODO", func(s string) bool { return strings.Contains(s, "TODO") }},
			{"Lorem ipsum", func(s string) bool { return strings.Contains(strings.ToLower(s), "lorem ipsum") }},
			{"XXX", func(s string) bool { return xxxRE.MatchString(s) }},
			{"{{…}}", func(s string) bool { return strings.Contains(s, "{{") }},
		} {
			if pat.hit(t) {
				o.OK, o.Page = false, p
				o.Detail = fmt.Sprintf("page %d holds %s", p, pat.name)
				return o
			}
		}
	}
	return o
}

func duplicatesOutcome(ix *index) Outcome {
	o := Outcome{Name: "no duplicate paragraphs", OK: true}
	seen := map[string]*model.Block{}
	for _, e := range ix.entries {
		if e.b.Kind != model.Para {
			continue
		}
		t := squeeze(model.PlainText(e.b.Inlines))
		if len([]rune(t)) < 40 {
			continue
		}
		if first, dup := seen[t]; dup {
			o.OK = false
			o.Detail = fmt.Sprintf("%s repeats %s (%q…)", describe(e.b), describe(first), string([]rune(t)[:30]))
			return o
		}
		seen[t] = e.b
	}
	return o
}

// widowsOutcome is the stranded-lines test: of the paragraphs split
// over a page break, none ends a page with fewer than Orphans lines
// or starts one with fewer than Widows.
func strandedOutcome(res *render.Result, widows, orphans *int) Outcome {
	name := "no stranded lines"
	if widows != nil && orphans != nil {
		name = fmt.Sprintf("no fewer than %d lines over a break, %d under", *orphans, *widows)
	}
	o := Outcome{Name: name, OK: true}
	byBlock := map[int][]render.Line{}
	for _, l := range res.Lines {
		if l.Kind == "line" && !l.Collected {
			byBlock[l.Block] = append(byBlock[l.Block], l)
		}
	}
	for _, ls := range byBlock {
		for i := 1; i < len(ls); i++ {
			if ls[i].Page == ls[i-1].Page {
				continue
			}
			// a break between ls[i-1] and ls[i]: the lines of this
			// block on each side of it
			under, over := 0, 0
			for _, l := range ls {
				if l.Page == ls[i-1].Page && l.Line <= ls[i-1].Line {
					under++
				}
				if l.Page == ls[i].Page && l.Line >= ls[i].Line {
					over++
				}
			}
			if orphans != nil && under < *orphans {
				o.OK, o.Page = false, ls[i-1].Page
				o.Detail = fmt.Sprintf("page %d ends a paragraph with %d line(s) (%q)", ls[i-1].Page, under, ls[i-1].Text)
				return o
			}
			if widows != nil && over < *widows {
				o.OK, o.Page = false, ls[i].Page
				o.Detail = fmt.Sprintf("page %d starts a paragraph with %d line(s) (%q)", ls[i].Page, over, ls[i].Text)
				return o
			}
		}
	}
	return o
}

func tableHeadersOutcome(res *render.Result) Outcome {
	o := Outcome{Name: "table headers repeat", OK: true}
	rows := map[int][]render.Line{}
	for _, l := range res.Lines {
		if l.Kind == "row" {
			rows[l.Block] = append(rows[l.Block], l)
		}
	}
	for _, ls := range rows {
		pages := map[int]bool{}
		header, repeat := false, map[int]bool{}
		for _, l := range ls {
			pages[l.Page] = true
			header = header || l.Header
			if l.Repeat {
				repeat[l.Page] = true
			}
		}
		if !header || len(pages) < 2 {
			continue
		}
		first := 0
		for p := range pages {
			if first == 0 || p < first {
				first = p
			}
		}
		for p := range pages {
			if p != first && !repeat[p] {
				o.OK, o.Page = false, p
				o.Detail = fmt.Sprintf("a table's header row does not repeat on page %d", p)
				return o
			}
		}
	}
	return o
}

func minDPIOutcome(d Doc, s Spec) Outcome {
	o := Outcome{Name: fmt.Sprintf("pictures at %.0f dpi or more", s.MinDPI), OK: true}
	if len(d.PicDPI) == 0 {
		o.Detail = "no pictures"
		return o
	}
	var bad []string
	for id, dpi := range d.PicDPI {
		if dpi < s.MinDPI {
			bad = append(bad, fmt.Sprintf("#%s at %.0f dpi", id, dpi))
		}
	}
	if len(bad) > 0 {
		slices.Sort(bad)
		o.OK, o.Detail = false, strings.Join(bad, "; ")
	}
	return o
}

// crossrefsOutcome: every page reference printed the page its block
// is on (render recorded both, the printed number as the settling
// layings out left it, the block's page from its box).
func crossrefsOutcome(d Doc) Outcome {
	o := Outcome{Name: "cross-references", OK: true}
	if len(d.Res.Refs) == 0 {
		o.Detail = "no page references printed"
		return o
	}
	for _, ref := range d.Res.Refs {
		want, ok := d.Res.RefPages[ref.Target]
		if !ok {
			o.OK, o.Detail = false, fmt.Sprintf("a page reference to #%s printed %s: no block with that id is laid out", ref.Target, ref.Printed)
			return o
		}
		if ref.Printed != want {
			o.OK, o.Detail = false, fmt.Sprintf("a page reference to #%s printed %s, but the block is on page %s", ref.Target, ref.Printed, want)
			return o
		}
	}
	o.Detail = fmt.Sprintf("%d page reference(s), each printing its block's page", len(d.Res.Refs))
	return o
}

// footnotesOutcome: every note at a page's foot is set on its call's
// page. A document whose notes print at a chapter's or the document's
// end is exempt by design: the outcome says so rather than failing.
func footnotesOutcome(d Doc) Outcome {
	o := Outcome{Name: "footnotes on their call's page", OK: true}
	if !d.Res.NotesPlaced {
		o.Detail = "the document's notes print at a chapter's or the document's end: their place is not tested"
		return o
	}
	for _, n := range d.Res.Notes {
		if n.Page != n.Call {
			o.OK, o.Detail = false, fmt.Sprintf("note %s is called on page %d but set on page %d", n.Label, n.Call, n.Page)
			return o
		}
	}
	o.Detail = fmt.Sprintf("%d note(s), each set on its call's page", len(d.Res.Notes))
	return o
}

// hyphensOutcome: no paragraph has more than max hyphenated lines in
// a row (the typesetter marked each line it hyphenated).
func hyphensOutcome(d Doc, max int) Outcome {
	o := Outcome{Name: fmt.Sprintf("at most %d hyphenated lines in a row", max), OK: true}
	run, block := 0, -1
	for _, l := range d.Res.Lines {
		if l.Kind != "line" || l.Collected {
			continue
		}
		if l.Block != block {
			block, run = l.Block, 0
		}
		if l.Hyphen {
			run++
		} else {
			run = 0
		}
		if run > max {
			o.OK, o.Detail = false, fmt.Sprintf("%d hyphenated lines in a row on page %d, at %q (at most %d asked)", run, l.Page, l.Text, max)
			return o
		}
	}
	o.Detail = "no paragraph runs longer"
	return o
}

// fontsOutcome: no font was substituted (check's font_substituted,
// said by the layout), and every font the pages' text is set in is
// embedded in the PDF (the drawing's fonts hold a file for it; the
// PDF's base-14 fonts hold none, and fail here like any other).
func fontsOutcome(d Doc) Outcome {
	o := Outcome{Name: "fonts embedded, none substituted", OK: true}
	for _, w := range d.Res.Warnings {
		if w.Code == "font_substituted" {
			o.OK, o.Detail = false, "a font was substituted: "+w.Message
			return o
		}
	}
	used := map[string]bool{}
	for _, pg := range d.Res.Drawing.Pages {
		for _, m := range pg.Marks {
			if tx, ok := m.(canvas.Text); ok {
				used[tx.Font] = true
			}
		}
	}
	var bare []string
	for f := range used {
		if d.Res.Drawing.Fonts[f] == nil {
			bare = append(bare, f)
		}
	}
	if len(bare) > 0 {
		slices.Sort(bare)
		o.OK, o.Detail = false, "fonts used but not embedded: "+strings.Join(bare, ", ")
		return o
	}
	o.Detail = fmt.Sprintf("%d font(s) used, each embedded", len(used))
	return o
}

// wordStarts is each entry's place in the document's word stream:
// the words before it, and its own count.
func (ix *index) wordStarts() ([]int, []int) {
	starts := make([]int, len(ix.entries))
	for i := range ix.entries {
		if i > 0 {
			starts[i] = starts[i-1] + ix.words[ix.entries[i-1].b]
		}
	}
	counts := make([]int, len(ix.entries))
	for i, e := range ix.entries {
		counts[i] = ix.words[e.b]
	}
	return starts, counts
}

func (ix *index) posOf(e *entry) int {
	for i := range ix.entries {
		if &ix.entries[i] == e {
			return i
		}
	}
	return -1
}

func anchorOutcomes(d Doc, ix *index, a Anchor) []Outcome {
	name := "anchor " + a.Match
	sel, err := parseSelector(a.Match)
	if err != nil {
		return []Outcome{{Name: name, OK: false, Detail: err.Error()}}
	}
	var out []Outcome
	fail := func(what, detail string) {
		out = append(out, Outcome{Name: name + " " + what, OK: false, Detail: detail})
	}
	pass := func(what, detail string) {
		out = append(out, Outcome{Name: name + " " + what, OK: true, Detail: detail})
	}
	if a.Occurs != nil {
		got := ix.selectAll(sel)
		var anchor *entry
		if len(got) > 0 {
			anchor = got[0]
		}
		n := 0
		if anchor != nil {
			id, text := anchor.b.ID(), squeeze(model.PlainText(anchor.b.Inlines))
			for _, e := range ix.entries {
				if id != "" && e.b.ID() == id || text != "" && squeeze(model.PlainText(e.b.Inlines)) == text {
					n++
				}
			}
		}
		if n == *a.Occurs {
			pass("occurs", fmt.Sprintf("%d times", n))
		} else {
			fail("occurs", fmt.Sprintf("%d times, asked %d", n, *a.Occurs))
		}
		return out
	}
	e, err := ix.resolveOne(sel)
	if err != nil {
		return []Outcome{{Name: name, OK: false, Detail: err.Error()}}
	}
	if a.Before != "" || a.After != "" {
		other := a.Before
		want := -1 // the anchor before the other
		if other == "" {
			other, want = a.After, 1
		}
		osel, err := parseSelector(other)
		if err != nil {
			fail("order", err.Error())
		} else if oe, err := ix.resolveOne(osel); err != nil {
			fail("order", err.Error())
		} else if (ix.posOf(e) < ix.posOf(oe)) == (want < 0) {
			pass("order", "before "+describe(oe.b))
		} else {
			fail("order", "stands after "+describe(oe.b))
		}
	}
	if a.Near != "" && a.Words != nil {
		osel, err := parseSelector(a.Near)
		if err != nil {
			fail("near", err.Error())
		} else if oe, err := ix.resolveOne(osel); err != nil {
			fail("near", err.Error())
		} else {
			starts, counts := ix.wordStarts()
			i, j := ix.posOf(e), ix.posOf(oe)
			between := 0
			if i < j {
				between = starts[j] - (starts[i] + counts[i])
			} else {
				between = starts[i] - (starts[j] + counts[j])
			}
			if between <= *a.Words {
				pass("near", fmt.Sprintf("%d words between", between))
			} else {
				fail("near", fmt.Sprintf("%d words between, asked at most %d", between, *a.Words))
			}
		}
	}
	if a.SectionWords != "" {
		lo, hi, _ := rangeOf(a.SectionWords)
		if e.b.Kind != model.Heading {
			fail("section-words", describe(e.b)+" is no heading")
		} else {
			n := 0
			for _, se := range ix.sectionOf(e.b) {
				n += ix.words[se.b]
			}
			if n >= lo && n <= hi {
				pass("section-words", fmt.Sprintf("%d words", n))
			} else {
				fail("section-words", fmt.Sprintf("%d words, asked %s", n, a.SectionWords))
			}
		}
	}
	if a.Position != "" {
		page := ix.first[e.b]
		switch {
		case page == 0:
			fail("position", "not laid out")
		case a.Position == "first" && ix.isFirstOnPage(e.b, page):
			pass("position", "first on page "+strconv.Itoa(page))
		case a.Position == "last" && ix.isLastOnPage(e.b, page):
			pass("position", "last on page "+strconv.Itoa(page))
		default:
			fail("position", fmt.Sprintf("not %s on page %d", a.Position, page))
		}
	}
	if a.InTOC != nil {
		id := e.b.ID()
		_, in := d.TOC[id]
		switch {
		case len(d.TOC) == 0:
			fail("in-toc", "the document has no table of contents")
		case in == *a.InTOC:
			pass("in-toc", map[bool]string{true: "in the table of contents", false: "not in the table of contents"}[in])
		default:
			fail("in-toc", map[bool]string{true: "in the table of contents", false: "not in the table of contents"}[in])
		}
	}
	if a.With != "" {
		osel, err := parseSelector(a.With)
		if err != nil {
			fail("with", err.Error())
		} else {
			var pool []*entry
			if a.WithIn == "page" || a.WithIn == "" && e.b.Kind != model.Heading {
				page := ix.first[e.b]
				for i := range ix.entries {
					if slices.Contains(ix.pages[ix.entries[i].b], page) && page > 0 {
						pool = append(pool, &ix.entries[i])
					}
				}
			} else {
				pool = ix.sectionOf(e.b)
			}
			found := false
			for _, pe := range pool {
				if ix.matches(pe, osel) {
					found = true
				}
			}
			if found {
				pass("with", a.With+" is there")
			} else {
				fail("with", "no "+a.With+" with it")
			}
		}
	}
	if a.Referenced != nil {
		id := e.b.ID()
		if id == "" {
			fail("referenced", "the block has no id to point at")
		} else {
			ref := false
			var scan func(ins []model.Inline)
			scan = func(ins []model.Inline) {
				for _, in := range ins {
					if in.Kind == model.Link && in.URL == "#"+id {
						ref = true
					}
					scan(in.Children)
				}
			}
			for _, oe := range ix.entries {
				scan(oe.b.Inlines)
				for _, row := range oe.b.Rows {
					for _, cell := range row {
						scan(cell)
					}
				}
			}
			if ref == *a.Referenced {
				pass("referenced", map[bool]string{true: "pointed at", false: "not pointed at"}[ref])
			} else {
				fail("referenced", map[bool]string{true: "pointed at", false: "not pointed at"}[ref])
			}
		}
	}
	if a.Style != "" {
		if e.b.Attr.Style() == a.Style {
			pass("style", "carries "+a.Style)
		} else {
			fail("style", fmt.Sprintf("carries %q, asked %q", e.b.Attr.Style(), a.Style))
		}
	}
	if a.Text != "" {
		got := squeeze(model.PlainText(e.b.Inlines))
		if got == squeeze(a.Text) {
			pass("text", "as asked")
		} else {
			fail("text", fmt.Sprintf("its text is %q", got))
		}
	}
	if len(out) == 0 {
		out = append(out, Outcome{Name: name, OK: false, Detail: "the anchor asks nothing"})
	}
	return out
}

func classOutcomes(ix *index, r ClassRule) Outcome {
	name := fmt.Sprintf("class .%s", r.Has)
	want := ""
	switch {
	case r.Also != "":
		want = "also carries ." + r.Also
	case r.Style != "":
		want = "carries style " + r.Style
	case r.Never != "":
		want = "never carries style " + r.Never
	}
	o := Outcome{Name: name + ": " + want, OK: true}
	n := 0
	for _, e := range ix.entries {
		if !e.b.Attr.HasClass(r.Has) {
			continue
		}
		n++
		bad := r.Also != "" && !e.b.Attr.HasClass(r.Also) ||
			r.Style != "" && e.b.Attr.Style() != r.Style ||
			r.Never != "" && e.b.Attr.Style() == r.Never
		if bad {
			o.OK = false
			o.Detail = fmt.Sprintf("%s does not (%d blocks carry .%s)", describe(e.b), n, r.Has)
			return o
		}
	}
	o.Detail = fmt.Sprintf("%d blocks", n)
	return o
}
