// Package spec is `inquire test`: golden assertions on a document as
// laid out, from a small TOML file (docs/CHECKS.md, "inquire test"): how many pages,
// what text is on which, no empty pages, no check problems of a
// severity, the text inside the margins. Each assertion passes or
// fails with what was found; the same document gives the same answer
// every time.
package spec

import (
	"fmt"

	"github.com/LaPingvino/inquire/model"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/BurntSushi/toml"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/check"
	"github.com/LaPingvino/inquire/houses"
	"github.com/LaPingvino/inquire/render"
	"github.com/LaPingvino/inquire/units"
)

// Spec is a test file.
type Spec struct {
	// Pages is the page count asked: "48", "40-52", "40-" (at least),
	// "-52" (at most); "" any
	Pages string `toml:"pages,omitempty"`
	// EmptyPages lets pages with nothing on them pass (false: a page
	// with no text or picture fails, but one left blank on purpose: to
	// start a chapter on a recto, padding)
	EmptyPages bool `toml:"empty-pages,omitempty"`
	// Margins: the text (its lines, rows, pictures) inside the page's
	// margins (default true); Slack how far past them it may go (0.5pt)
	Margins *bool        `toml:"margins,omitempty"`
	Slack   units.Length `toml:"slack,omitempty"`
	// Text are strings asked present or absent, on given pages
	Text []Text `toml:"text,omitempty"`
	// Check is which of check's problems fail the test
	Check Check `toml:"check,omitempty"`
	// Diagram tests diagram blocks as laid out (diagram.go)
	Diagram []Diagram `toml:"diagram,omitempty"`
	// Words is the document's word count as a range ("900-1100",
	// "1000-", "-5000"); In scopes it (and the page fills) to one
	// heading's section, named by a selector ("#body", `"Body"`)
	Words string `toml:"words,omitempty"`
	In    string `toml:"in,omitempty"`
	// Count counts the blocks a selector matches
	Count []Count `toml:"count,omitempty"`
	// Place asks where a block is laid out
	Place []Place `toml:"place,omitempty"`
	// Together asks that two blocks are on one page, or near
	Together []Together `toml:"together,omitempty"`
	// Anchor is a rule about one block
	Anchor []Anchor `toml:"anchor,omitempty"`
	// Class is a house rule over a class
	Class []ClassRule `toml:"class,omitempty"`
	// MinFill is the least of its text area a page may use (0-1);
	// LastPageFill the same of the last page only; a page left blank
	// on purpose is exempt from both
	MinFill      float64 `toml:"min-fill,omitempty"`
	LastPageFill float64 `toml:"last-page-fill,omitempty"`
	// Fill are [[fill]] rules: a page's least fill by its master,
	// section, a block standing on it, or its place (fill.go)
	Fill []FillRule `toml:"fill,omitempty"`
	// MinFillScope is where the fills are measured: "page" (the
	// text area, the default), "frames" (the flow frames together),
	// "frame:NAME" (that frame); a [[fill]] rule's own scope wins
	MinFillScope string `toml:"min-fill-scope,omitempty"`
	// MinType is the smallest printed type size in the document (pt)
	MinType float64 `toml:"min-type,omitempty"`
	// PageSize pins the trim size ("a5", "148x210mm")
	PageSize string `toml:"page-size,omitempty"`
	// TOC: every entry's printed page is its heading's
	TOC bool `toml:"toc,omitempty"`
	// PageNumbers: no page-number field is left unfilled ({{page}})
	PageNumbers bool `toml:"page-numbers,omitempty"`
	// Headings: no skipped levels, no empty headings
	Headings bool `toml:"headings,omitempty"`
	// Leftovers: no TODO, Lorem ipsum, XXX or unfilled {{…}} anywhere
	Leftovers bool `toml:"leftovers,omitempty"`
	// Duplicates: no two identical body paragraphs
	Duplicates bool `toml:"duplicates,omitempty"`
	// TableHeaders: a split table's header row repeats
	TableHeaders bool `toml:"table-headers,omitempty"`
	// Widows, Orphans: the least lines of a paragraph that may stand
	// alone over a page break (at its end, at its start)
	Widows  *int `toml:"widows,omitempty"`
	Orphans *int `toml:"orphans,omitempty"`
	// MinDPI is the least effective resolution of a picture (dpi)
	MinDPI float64 `toml:"min-dpi,omitempty"`
	// Crossrefs: every page reference ({{pageref:id}}) printed the
	// page its block is on
	Crossrefs bool `toml:"crossrefs,omitempty"`
	// Footnotes: every note at a page's foot is set on its call's page
	// (a document whose notes print at a chapter's or the document's
	// end is exempt: the outcome says so)
	Footnotes bool `toml:"footnotes,omitempty"`
	// Hyphens: the most hyphenated lines in a row in any paragraph
	Hyphens *int `toml:"hyphens,omitempty"`
	// Fonts: no font was substituted, and every font the pages use is
	// embedded in the PDF
	Fonts bool `toml:"fonts,omitempty"`
	// ColorSpace is the output colour space asked: "cmyk" (no RGB ink,
	// no RGB picture), "fogra39"/"fogra47" (painted for that press
	// condition), "rgb" (not separated for a press)
	ColorSpace string `toml:"color-space,omitempty"`
	// MaxInk is the most total ink a page may lay down, in percent
	// (300: a coated press's limit); scoped by In
	MaxInk *float64 `toml:"max-ink,omitempty"`
	// BlackText: no text in a rich black; black text is K100 alone
	BlackText bool `toml:"black-text,omitempty"`
	// OutputIntent: true, an output intent is embedded; a condition
	// name ("fogra39"), that condition's
	OutputIntent any `toml:"output-intent,omitempty"`
	// ImagesCMYK: every picture drawn is CMYK or grey; scoped by In
	ImagesCMYK bool `toml:"images-cmyk,omitempty"`
	// MaxGamut is the most of a picture's colours, in percent, that
	// may fall outside the press gamut; scoped by In
	MaxGamut *float64 `toml:"max-gamut,omitempty"`
	// House is an editing house's preset (package houses: "kdp",
	// "ingram", "lulu", "pt-academic", "pt-editora"): the colour
	// assertions its requirements imply, each overridable by giving
	// the key itself
	House string `toml:"house,omitempty"`
}

// Text asks for strings on a page (or a range of them, on one of them),
// or anywhere.
type Text struct {
	// Page is a page (from 1, the text's: a title page not counted, as
	// check and render --report count), "last", or a range "3-5"; none
	// (0 or ""): any page
	Page any `toml:"page,omitempty"`
	// Contains must be there, Lacks must not; matched with spaces and
	// line breaks taken as one, so a phrase may wrap
	Contains []string `toml:"contains,omitempty"`
	Lacks    []string `toml:"lacks,omitempty"`
}

// Check is which of check's problems fail the test.
type Check struct {
	// Profile checks under a profile (layout, print, kdp; "" the
	// document's [check] profile)
	Profile string `toml:"profile,omitempty"`
	// FailOn is the least severity that fails: "error" (the default),
	// "warning", "info", or "none"
	FailOn string `toml:"fail-on,omitempty"`
	// Deny are codes that fail whatever their severity; Allow codes that
	// never do
	Deny  []string `toml:"deny,omitempty"`
	Allow []string `toml:"allow,omitempty"`
}

// Parse reads a test file.
func Parse(src string) (Spec, error) {
	var s Spec
	md, err := toml.Decode(src, &s)
	if err != nil {
		return s, err
	}
	if un := md.Undecoded(); len(un) > 0 {
		return s, fmt.Errorf("unknown key %s", un[0])
	}
	if s.Pages != "" {
		if _, _, err := rangeOf(s.Pages); err != nil {
			return s, fmt.Errorf("pages: %w", err)
		}
	}
	switch s.Check.FailOn {
	case "", check.Error, check.Warning, check.Info, "none":
	default:
		return s, fmt.Errorf("check.fail-on: %q is none of error, warning, info, none", s.Check.FailOn)
	}
	for i, t := range s.Text {
		if _, _, err := pagesOf(t.Page, 1); err != nil {
			return s, fmt.Errorf("text %d: page: %w", i+1, err)
		}
	}
	for i, d := range s.Diagram {
		if err := checkDiagram(d); err != nil {
			return s, fmt.Errorf("diagram %d: %w", i+1, err)
		}
	}
	if s.Words != "" {
		if _, _, err := rangeOf(s.Words); err != nil {
			return s, fmt.Errorf("words: %w", err)
		}
	}
	if s.In != "" {
		if _, err := parseSelector(s.In); err != nil {
			return s, fmt.Errorf("in: %w", err)
		}
	}
	if s.Hyphens != nil && *s.Hyphens < 0 {
		return s, fmt.Errorf("hyphens: %d is not a count", *s.Hyphens)
	}
	if s.House != "" {
		if _, ok := houses.Of(s.House); !ok {
			return s, fmt.Errorf("house: %q is no house in the registry (%s)", s.House, strings.Join(houses.Names(), ", "))
		}
	}
	switch s.ColorSpace {
	case "", "rgb", "cmyk", "fogra39", "fogra47":
	default:
		return s, fmt.Errorf("color-space: %q is none of rgb, cmyk, fogra39, fogra47", s.ColorSpace)
	}
	if s.MaxInk != nil && (*s.MaxInk <= 0 || *s.MaxInk > 400) {
		return s, fmt.Errorf("max-ink: %v is no percentage of total ink (0-400)", *s.MaxInk)
	}
	if s.MaxGamut != nil && (*s.MaxGamut < 0 || *s.MaxGamut > 100) {
		return s, fmt.Errorf("max-gamut: %v is no percentage (0-100)", *s.MaxGamut)
	}
	switch v := s.OutputIntent.(type) {
	case nil, bool:
	case string:
		if v != "fogra39" && v != "fogra47" {
			return s, fmt.Errorf("output-intent: %q is neither true nor a press condition (fogra39, fogra47)", v)
		}
	default:
		return s, fmt.Errorf("output-intent: %v is neither true nor a press condition (fogra39, fogra47)", v)
	}
	if b, ok := s.OutputIntent.(bool); ok && !b {
		s.OutputIntent = nil
	}
	for _, f := range []struct {
		name string
		v    float64
	}{{"min-fill", s.MinFill}, {"last-page-fill", s.LastPageFill}} {
		if f.v < 0 || f.v > 1 {
			return s, fmt.Errorf("%s: %v is no fraction (0-1)", f.name, f.v)
		}
	}
	if err := checkFillScope(s.MinFillScope); err != nil {
		return s, fmt.Errorf("min-fill-scope: %w", err)
	}
	for i, r := range s.Fill {
		if err := checkFillRule(i, r); err != nil {
			return s, err
		}
	}
	if s.PageSize != "" {
		if _, _, err := units.Paper(s.PageSize); err != nil {
			return s, fmt.Errorf("page-size: %w", err)
		}
	}
	sel := func(what, v string) error {
		if v == "" {
			return nil
		}
		if _, err := parseSelector(v); err != nil {
			return fmt.Errorf("%s: %w", what, err)
		}
		return nil
	}
	for i, c := range s.Count {
		if err := sel(fmt.Sprintf("count %d match", i+1), c.Match); err != nil {
			return s, err
		}
		if err := sel(fmt.Sprintf("count %d in", i+1), c.In); err != nil {
			return s, err
		}
		if _, _, err := rangeOf(c.Count); err != nil {
			return s, fmt.Errorf("count %d count: %w", i+1, err)
		}
	}
	for i, p := range s.Place {
		if err := sel(fmt.Sprintf("place %d match", i+1), p.Match); err != nil {
			return s, err
		}
		if p.Page != nil {
			if _, _, err := pagesOf(p.Page, 1); err != nil {
				return s, fmt.Errorf("place %d page: %w", i+1, err)
			}
		}
		switch p.Side {
		case "", "recto", "verso":
		default:
			return s, fmt.Errorf("place %d side: %q is neither recto nor verso", i+1, p.Side)
		}
	}
	for i, t := range s.Together {
		if err := sel(fmt.Sprintf("together %d a", i+1), t.A); err != nil {
			return s, err
		}
		if err := sel(fmt.Sprintf("together %d b", i+1), t.B); err != nil {
			return s, err
		}
		if t.Within != nil && *t.Within < 0 {
			return s, fmt.Errorf("together %d within: %d is negative", i+1, *t.Within)
		}
	}
	for i, a := range s.Anchor {
		for _, f := range []struct{ name, v string }{
			{"match", a.Match}, {"before", a.Before}, {"after", a.After},
			{"near", a.Near}, {"with", a.With},
		} {
			if err := sel(fmt.Sprintf("anchor %d %s", i+1, f.name), f.v); err != nil {
				return s, err
			}
		}
		if a.Match == "" {
			return s, fmt.Errorf("anchor %d: no match", i+1)
		}
		if a.Near != "" && a.Words == nil {
			return s, fmt.Errorf("anchor %d: near without words (how near?)", i+1)
		}
		if a.SectionWords != "" {
			if _, _, err := rangeOf(a.SectionWords); err != nil {
				return s, fmt.Errorf("anchor %d section-words: %w", i+1, err)
			}
		}
		switch a.Position {
		case "", "first", "last":
		default:
			return s, fmt.Errorf("anchor %d position: %q is neither first nor last", i+1, a.Position)
		}
		switch a.WithIn {
		case "", "section", "page":
		default:
			return s, fmt.Errorf("anchor %d with-in: %q is neither section nor page", i+1, a.WithIn)
		}
	}
	for i, r := range s.Class {
		if r.Has == "" {
			return s, fmt.Errorf("class %d: no has", i+1)
		}
		n := 0
		for _, v := range []string{r.Also, r.Style, r.Never} {
			if v != "" {
				n++
			}
		}
		if n != 1 {
			return s, fmt.Errorf("class %d: give one of also, style, never", i+1)
		}
	}
	return s, nil
}

// Outcome is an assertion's result: what it asked, whether it holds,
// what was found.
type Outcome struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
	// Page is where it failed (0: the document)
	Page int `json:"page,omitempty"`
}

// Doc is a document as laid out, for a test: the result, its margins
// (in points: top, right, bottom, left; mirrored: swapped on a verso,
// gutter added inside) and what check found (under the spec's profile).
type Doc struct {
	Res      *render.Result
	Margins  units.Box
	Mirrored bool
	Gutter   float64
	Problems []check.Problem
	// Blocks are the document's blocks (the selector assertions'
	// document; the CLI fills it, a spec without it tests layout only)
	Blocks []*model.Block
	// TOC is the printed page label of each heading, by id
	// (render.TOCPages)
	TOC map[string]string
	// PicDPI is each picture's effective resolution, by block id
	PicDPI map[string]float64
}

// Run tests a document against a spec.
func Run(d Doc, s Spec) []Outcome {
	var out []Outcome
	n := pageCount(d.Res)
	if s.Pages != "" {
		lo, hi, _ := rangeOf(s.Pages)
		out = append(out, Outcome{Name: "pages " + s.Pages, OK: n >= lo && n <= hi, Detail: fmt.Sprintf("%d pages", n)})
	}
	texts := pageTexts(d.Res)
	if !s.EmptyPages {
		out = append(out, emptyPages(d.Res, texts))
	}
	for _, t := range s.Text {
		out = append(out, textOutcomes(t, texts)...)
	}
	if s.Margins == nil || *s.Margins {
		out = append(out, margins(d, s.Slack.Pt()))
	}
	out = append(out, problems(d.Problems, s.Check))
	for _, q := range s.Diagram {
		out = append(out, diagramOutcomes(d.Res, q)...)
	}
	ix := buildIndex(d.Blocks, d.Res)
	if s.Words != "" {
		out = append(out, wordsOutcome(d, ix, s))
	}
	for _, c := range s.Count {
		out = append(out, countOutcome(ix, c))
	}
	for _, p := range s.Place {
		out = append(out, placeOutcome(d, ix, p))
	}
	for _, t := range s.Together {
		out = append(out, togetherOutcome(ix, t))
	}
	for _, a := range s.Anchor {
		out = append(out, anchorOutcomes(d, ix, a)...)
	}
	for _, r := range s.Class {
		out = append(out, classOutcomes(ix, r))
	}
	out = append(out, fillOutcomes(d, ix, s)...)
	if s.MinType > 0 {
		out = append(out, minTypeOutcome(d, s))
	}
	if s.PageSize != "" {
		out = append(out, pageSizeOutcome(d, s))
	}
	if s.TOC {
		out = append(out, tocOutcome(d, ix))
	}
	if s.PageNumbers {
		out = append(out, pageNumbersOutcome(d))
	}
	if s.Headings {
		out = append(out, headingsOutcome(ix))
	}
	if s.Leftovers {
		out = append(out, leftoversOutcome(d))
	}
	if s.Duplicates {
		out = append(out, duplicatesOutcome(ix))
	}
	if s.Widows != nil || s.Orphans != nil {
		out = append(out, strandedOutcome(d.Res, s.Widows, s.Orphans))
	}
	if s.TableHeaders {
		out = append(out, tableHeadersOutcome(d.Res))
	}
	if s.MinDPI > 0 {
		out = append(out, minDPIOutcome(d, s))
	}
	if s.Crossrefs {
		out = append(out, crossrefsOutcome(d))
	}
	if s.Footnotes {
		out = append(out, footnotesOutcome(d))
	}
	if s.Hyphens != nil {
		out = append(out, hyphensOutcome(d, *s.Hyphens))
	}
	if s.Fonts {
		out = append(out, fontsOutcome(d))
	}
	out = append(out, pressOutcomes(d, ix, s)...)
	return out
}

// Failed reports whether any outcome failed.
func Failed(os []Outcome) bool {
	return slices.ContainsFunc(os, func(o Outcome) bool { return !o.OK })
}

// rangeOf is a page range: "48", "40-52", "40-", "-52".
func rangeOf(s string) (lo, hi int, err error) {
	s = strings.TrimSpace(s)
	a, b, isRange := strings.Cut(s, "-")
	if !isRange {
		b = a
	}
	lo, hi = 0, int(^uint(0)>>1)
	if a = strings.TrimSpace(a); a != "" {
		if lo, err = strconv.Atoi(a); err != nil {
			return 0, 0, fmt.Errorf("%q is no page count or range (48, 40-52, 40-, -52)", s)
		}
	}
	if b = strings.TrimSpace(b); b != "" {
		if hi, err = strconv.Atoi(b); err != nil {
			return 0, 0, fmt.Errorf("%q is no page count or range (48, 40-52, 40-, -52)", s)
		}
	}
	if lo > hi {
		return 0, 0, fmt.Errorf("%q: its first is past its last", s)
	}
	return lo, hi, nil
}

// pagesOf is the pages a Text's page names, of n: 0, 0 any.
func pagesOf(v any, n int) (lo, hi int, err error) {
	switch v := v.(type) {
	case nil:
		return 0, 0, nil
	case int64:
		if v == 0 {
			return 0, 0, nil
		}
		if v < 0 { // from the end: -1 the last
			return n + 1 + int(v), n + 1 + int(v), nil
		}
		return int(v), int(v), nil
	case string:
		switch strings.TrimSpace(v) {
		case "":
			return 0, 0, nil
		case "last":
			return n, n, nil
		}
		lo, hi, err := rangeOf(v)
		if err != nil {
			return 0, 0, fmt.Errorf("%q is no page (3, \"last\", -1, \"3-5\")", v)
		}
		return lo, min(hi, n), nil
	}
	return 0, 0, fmt.Errorf("%v is no page (3, \"last\", -1, \"3-5\")", v)
}

// pageTexts are the text drawn on each page of the text (from 1: [0]
// is empty), its runs joined by spaces.
func pageTexts(res *render.Result) []string {
	n := pageCount(res)
	first := len(res.Drawing.Pages) - n // a title page before the text's
	out := make([]string, n+1)
	for i := range n {
		k := first + i
		if k < 0 || k >= len(res.Drawing.Pages) {
			continue
		}
		var b strings.Builder
		for _, m := range canvas.Unturned(res.Drawing.Pages[k].Marks) {
			if t, ok := m.(canvas.Text); ok {
				b.WriteString(t.Text + " ")
			}
		}
		out[i+1] = b.String()
	}
	return out
}

// pageCount is the pages of the text (a document's, a title page not
// counted), or a presentation's.
func pageCount(res *render.Result) int {
	if len(res.Pages) == 0 {
		return len(res.Drawing.Pages)
	}
	return len(res.Pages)
}

// squeeze is a text with its runs of spaces one space; tight, with
// none (a word drawn in pieces: a fallback font's letter, a hyphen).
func squeeze(s string) string { return strings.Join(strings.Fields(s), " ") }
func tight(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || r == '­' {
			return -1
		}
		return r
	}, s)
}

// holds reports whether a page's text holds s.
func holds(text, s string) bool {
	return strings.Contains(squeeze(text), squeeze(s)) || strings.Contains(tight(text), tight(s))
}

// emptyPages fails on a page with nothing in its text: no line, row or
// picture, nor any text drawn but its running heads (a page left blank
// on purpose passes).
func emptyPages(res *render.Result, texts []string) Outcome {
	has := map[int]bool{}
	for _, l := range res.Lines {
		has[l.Page] = true
	}
	for _, b := range res.Boxes {
		has[b.Page] = true
	}
	var empty []int
	for _, pg := range res.Pages {
		if pg.Used <= 0 && !has[pg.N] && !slices.Contains(res.Blank, pg.N) {
			empty = append(empty, pg.N)
		}
	}
	o := Outcome{Name: "no empty pages", OK: len(empty) == 0}
	if len(empty) > 0 {
		o.Page = empty[0]
		o.Detail = "empty: page " + pageList(empty)
	}
	return o
}

func textOutcomes(t Text, texts []string) []Outcome {
	n := len(texts) - 1
	lo, hi, _ := pagesOf(t.Page, n)
	where := "anywhere"
	switch lo {
	case 0:
		lo, hi = 1, n
	case hi:
		where = "on page " + strconv.Itoa(lo)
	default:
		where = fmt.Sprintf("on pages %d–%d", lo, hi)
	}
	on := func(s string) []int {
		var ps []int
		for p := max(lo, 1); p <= min(hi, n); p++ {
			if holds(texts[p], s) {
				ps = append(ps, p)
			}
		}
		return ps
	}
	var out []Outcome
	for _, s := range t.Contains {
		o := Outcome{Name: fmt.Sprintf("%q %s", s, where), OK: len(on(s)) > 0}
		if !o.OK {
			o.Page = lo
			if elsewhere := everywhere(texts, s); len(elsewhere) > 0 {
				o.Detail = "it is on page " + pageList(elsewhere)
			} else {
				o.Detail = "not in the document"
			}
		}
		out = append(out, o)
	}
	for _, s := range t.Lacks {
		ps := on(s)
		o := Outcome{Name: fmt.Sprintf("no %q %s", s, where), OK: len(ps) == 0}
		if !o.OK {
			o.Page, o.Detail = ps[0], "on page "+pageList(ps)
		}
		out = append(out, o)
	}
	return out
}

func everywhere(texts []string, s string) []int {
	var ps []int
	for p := 1; p < len(texts); p++ {
		if holds(texts[p], s) {
			ps = append(ps, p)
		}
	}
	return ps
}

// margins fails on a line, row or picture of the text (not a note's,
// a frame's or a running head's) outside the page's margins.
func margins(d Doc, slack float64) Outcome {
	if slack <= 0 {
		slack = 0.5
	}
	o := Outcome{Name: "text inside the margins", OK: true}
	first := max(0, len(d.Res.Drawing.Pages)-pageCount(d.Res))
	var bad []int
	worst := ""
	for _, l := range d.Res.Lines {
		if l.Collected || l.Page < 1 || first+l.Page-1 >= len(d.Res.Drawing.Pages) ||
			l.Kind == "labels" || l.Kind == "overflow" || l.Kind == "shrunk" {
			continue
		}
		pg := d.Res.Drawing.Pages[first+l.Page-1]
		m := d.Margins
		left, right := m[3]+d.Gutter, m[1]
		if d.Mirrored && (first+l.Page)%2 == 0 { // a verso: its inside is its right
			left, right = m[1], m[3]+d.Gutter
		}
		x0, y0, x1, y1 := left, m[0], pg.Width-right, pg.Height-m[2]
		if a := l.Area; a[2] > 0 { // the text area it was laid out in (a master's frames)
			x0, y0, x1, y1 = a[0], a[1], a[0]+a[2], a[1]+a[3]
		}
		past := outside(l, x0, y0, x1, y1, slack)
		if len(past) == 0 {
			continue
		}
		if !slices.Contains(bad, l.Page) {
			bad = append(bad, l.Page)
		}
		if worst == "" {
			what := map[string]string{"line": "a line", "row": "a table's row", "picture": "a picture", "caption": "a caption"}[l.Kind]
			if what == "" {
				what = "text"
			}
			if l.Text != "" {
				what += " of " + strconv.Quote(l.Text)
			}
			worst = fmt.Sprintf("page %d: %s, %s margin", l.Page, what, strings.Join(past, ", "))
		}
	}
	if len(bad) > 0 {
		o.OK, o.Page = false, bad[0]
		o.Detail = worst
		if len(bad) > 1 {
			o.Detail += "; also page " + pageList(bad[1:])
		}
	}
	return o
}

// outside says how far a line's box runs past the rectangle x0, y0,
// x1, y1 on each side it does.
func outside(l render.Line, x0, y0, x1, y1, slack float64) []string {
	var past []string
	if l.X < x0-slack {
		past = append(past, fmt.Sprintf("%.1fpt past the left", x0-l.X))
	}
	if l.X+l.W+l.Past > x1+slack {
		past = append(past, fmt.Sprintf("%.1fpt past the right", l.X+l.W+l.Past-x1))
	}
	if l.Y < y0-slack {
		past = append(past, fmt.Sprintf("%.1fpt past the top", y0-l.Y))
	}
	if l.Y+l.H > y1+slack {
		past = append(past, fmt.Sprintf("%.1fpt past the foot", l.Y+l.H-y1))
	}
	return past
}

// problems fails on check's problems of the least severity asked or
// worse, and on any of the codes denied.
func problems(ps []check.Problem, c Check) Outcome {
	least := map[string]int{"": 0, check.Error: 0, check.Warning: 1, check.Info: 2, "none": -1}[c.FailOn]
	rank := map[string]int{check.Error: 0, check.Warning: 1, check.Info: 2}
	name := "no check errors"
	switch c.FailOn {
	case check.Warning:
		name = "no check warnings or errors"
	case check.Info:
		name = "no check problems"
	case "none":
		name = "check"
	}
	if len(c.Deny) > 0 {
		name += ", none of " + strings.Join(c.Deny, ", ")
	}
	var bad []check.Problem
	for _, p := range ps {
		if slices.Contains(c.Allow, p.Code) {
			continue
		}
		if slices.Contains(c.Deny, p.Code) || least >= 0 && rank[p.Severity] <= least {
			bad = append(bad, p)
		}
	}
	o := Outcome{Name: name, OK: len(bad) == 0}
	if len(bad) > 0 {
		o.Page = bad[0].Page
		var lines []string
		for i, p := range bad {
			if i == 3 {
				lines = append(lines, fmt.Sprintf("and %d more (inquire check)", len(bad)-3))
				break
			}
			lines = append(lines, p.String())
		}
		o.Detail = strings.Join(lines, "; ")
	}
	return o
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
