package spec

import (
	"fmt"
	"slices"
	"strings"

	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/render"
)

// Fill styles: a page's least fill is not one number for a whole
// document. A magazine holds its body pages to 95% and lets its
// cover, its openers and the page a section ends on be as sparse as
// they are; a book holds its chapters tighter than its front matter.
// So beside the document-wide min-fill, a spec may carry [[fill]]
// rules, each naming the pages it governs and what it asks of them:
//
//	[[fill]]
//	master = "Cover"        # pages on this master
//	exempt = true
//
//	[[fill]]
//	master = "Opener"
//	min-fill = 0.8
//
//	[[fill]]
//	in = "#warnings"        # the pages a section occupies
//	min-fill = 0.5
//
//	[[fill]]
//	match = ".plate"        # the pages a matching block stands on
//	exempt = true
//
//	[[fill]]
//	page = "section-last"   # or 3, "3-5", "last", -1, "section-first"
//	exempt = true
//
// A rule gives exactly one of master, in, match, page, and exactly
// one of min-fill, exempt. Where the fill is measured is its own
// dimension, orthogonal to both: scope = "page" (the text area, the
// default), "frames" (the page's flow frames together: their
// content's height over theirs — an opener whose head frame stands
// half empty over full columns is not 95% full in its frames), or
// "frame:top" (that named frame alone). The spec's min-fill-scope
// sets the scope for the document's min-fill and last-page-fill and
// for rules without their own. The rules cascade, least specific first:
// the document's min-fill, then master rules, then in/match rules,
// then page rules; within a tier the later rule wins, as in CSS. A
// page no rule reaches and no min-fill governs is not held. A page
// left blank on purpose is exempt whatever the rules say. A rule
// that reaches no page — an unknown master, a selector matching
// nothing laid out — fails: a fill style that silently governs
// nothing is a typo, not a pass.

// FillRule is one [[fill]] table: the pages it governs (one of
// Master, In, Match, Page) and what it asks (MinFill, or Exempt).
type FillRule struct {
	// Master is a master page's name: the pages set on it
	Master string `toml:"master,omitempty"`
	// In is a section selector, as the spec's own in: the pages
	// that heading's section occupies
	In string `toml:"in,omitempty"`
	// Match is a selector: the pages a block it matches stands on
	Match string `toml:"match,omitempty"`
	// Page is a page or range, as a text's (3, "last", -1, "3-5"),
	// or "first", "section-first", "section-last": the first or
	// last page of each top-level section, when no other section
	// shares it
	Page any `toml:"page,omitempty"`
	// MinFill is the least of its text area such a page may use
	MinFill *float64 `toml:"min-fill,omitempty"`
	// Exempt lets such a page be as sparse as it is
	Exempt bool `toml:"exempt,omitempty"`
	// Scope is where MinFill is measured: "page", "frames" or
	// "frame:NAME" ("" the spec's min-fill-scope, else "page")
	Scope string `toml:"scope,omitempty"`
}

// checkFillScope validates a fill scope.
func checkFillScope(scope string) error {
	switch {
	case scope == "" || scope == "page" || scope == "frames":
		return nil
	case strings.HasPrefix(scope, "frame:") && strings.TrimSpace(scope[len("frame:"):]) != "":
		return nil
	default:
		return fmt.Errorf("%q is no fill scope (page, frames, frame:NAME)", scope)
	}
}

// fillInScope is a page's fill measured in a scope; ok false: the
// page has no such frame to measure.
func fillInScope(pg render.Page, scope string) (float64, bool) {
	switch {
	case scope == "" || scope == "page":
		return fillOf(pg), true
	case scope == "frames":
		covered, area := 0.0, 0.0
		for _, f := range pg.Frames {
			covered += f.Covered
			area += f.Area
		}
		if area <= 0 {
			return fillOf(pg), true // no frames recorded: the text area is the frame
		}
		return covered / area, true
	default: // frame:NAME
		name := strings.TrimSpace(scope[len("frame:"):])
		for _, f := range pg.Frames {
			if f.Name == name {
				if f.Area <= 0 {
					return 0, true
				}
				return f.Covered / f.Area, true
			}
		}
		return 0, false
	}
}

// scopeWords says where a fill was measured, for outcomes ("" the
// page: the unmarked case).
func scopeWords(scope string) string {
	switch {
	case scope == "" || scope == "page":
		return ""
	case scope == "frames":
		return " in its frames"
	default:
		return " in frame " + strings.TrimSpace(scope[len("frame:"):])
	}
}

// governs names what a rule governs, for outcomes.
func (r FillRule) governs() string {
	switch {
	case r.Master != "":
		return "master " + r.Master
	case r.In != "":
		return "in " + r.In
	case r.Match != "":
		return "match " + r.Match
	default:
		return fmt.Sprintf("page %v", r.Page)
	}
}

// tier is a rule's place in the cascade: master under section/match
// under page.
func (r FillRule) tier() int {
	switch {
	case r.Master != "":
		return 1
	case r.In != "" || r.Match != "":
		return 2
	default:
		return 3
	}
}

// checkFillRule validates one rule at parse time.
func checkFillRule(i int, r FillRule) error {
	n := 0
	for _, v := range []bool{r.Master != "", r.In != "", r.Match != "", r.Page != nil} {
		if v {
			n++
		}
	}
	if n != 1 {
		return fmt.Errorf("fill %d: give one of master, in, match, page", i+1)
	}
	if (r.MinFill != nil) == r.Exempt {
		return fmt.Errorf("fill %d: give one of min-fill, exempt", i+1)
	}
	if err := checkFillScope(r.Scope); err != nil {
		return fmt.Errorf("fill %d scope: %w", i+1, err)
	}
	if r.Exempt && r.Scope != "" {
		return fmt.Errorf("fill %d: an exempt page has no fill to scope", i+1)
	}
	if r.MinFill != nil && (*r.MinFill < 0 || *r.MinFill > 1) {
		return fmt.Errorf("fill %d: min-fill %v is no fraction (0-1)", i+1, *r.MinFill)
	}
	for _, f := range []struct{ name, v string }{{"in", r.In}, {"match", r.Match}} {
		if f.v != "" {
			if _, err := parseSelector(f.v); err != nil {
				return fmt.Errorf("fill %d %s: %w", i+1, f.name, err)
			}
		}
	}
	if r.Page != nil {
		if s, ok := r.Page.(string); ok {
			switch strings.TrimSpace(s) {
			case "first", "section-first", "section-last":
				return nil
			}
		}
		if _, _, err := pagesOf(r.Page, 1); err != nil {
			return fmt.Errorf("fill %d page: %w", i+1, err)
		}
	}
	return nil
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

// fillAsk is what governs one page: its least fill, and which rule
// (or the document's min-fill) set it. held false: nothing governs
// the page.
type fillAsk struct {
	least float64
	by    string
	scope string
	held  bool
}

func fillOutcomes(d Doc, ix *index, s Spec) []Outcome {
	var out []Outcome
	blank := map[int]bool{}
	for _, p := range d.Res.Blank {
		blank[p] = true
	}
	// the document's min-fill, scoped by in as before
	scopePages := map[int]bool{}
	scoped := s.In != "" && s.MinFill > 0
	if scoped {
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
	if s.MinFill > 0 || len(s.Fill) > 0 {
		out = append(out, styledFill(d, ix, s, blank, scoped, scopePages))
	}
	if s.LastPageFill > 0 {
		o := Outcome{Name: fmt.Sprintf("last page filled %.0f%%", s.LastPageFill*100), OK: true}
		if n := len(d.Res.Pages); n > 0 {
			last := d.Res.Pages[n-1]
			if blank[last.N] {
				o.Detail = "the last page is blank on purpose"
			} else if f, ok := fillInScope(last, s.MinFillScope); !ok {
				o.OK, o.Page = false, last.N
				o.Detail = fmt.Sprintf("the last page has no frame %s to measure", strings.TrimSpace(s.MinFillScope[len("frame:"):]))
			} else if f < s.LastPageFill {
				o.OK, o.Page = false, last.N
				o.Detail = fmt.Sprintf("the last page is %.0f%% filled%s", f*100, scopeWords(s.MinFillScope))
			}
		}
		out = append(out, o)
	}
	return out
}

// styledFill holds every page to the fill its style asks: the
// document's min-fill under the [[fill]] rules' cascade.
func styledFill(d Doc, ix *index, s Spec, blank map[int]bool, scoped bool, scopePages map[int]bool) Outcome {
	name := "every page filled as its style asks"
	if len(s.Fill) == 0 {
		name = fmt.Sprintf("every page filled %.0f%%", s.MinFill*100)
		if s.In != "" {
			name += " in " + s.In
		}
	}
	asks := map[int]fillAsk{}
	if s.MinFill > 0 {
		by := fmt.Sprintf("min-fill %.0f%%", s.MinFill*100)
		if scoped {
			by += " in " + s.In
		}
		for _, pg := range d.Res.Pages {
			if scoped && !scopePages[pg.N] {
				continue
			}
			asks[pg.N] = fillAsk{least: s.MinFill, by: by, scope: s.MinFillScope, held: true}
		}
	}
	// the rules, tier by tier, later winning within a tier
	rules := slices.Clone(s.Fill)
	slices.SortStableFunc(rules, func(a, b FillRule) int { return a.tier() - b.tier() })
	for _, r := range rules {
		pages, err := rulePages(d, ix, r)
		if err != nil {
			return Outcome{Name: name, OK: false, Detail: err.Error()}
		}
		if len(pages) == 0 {
			return Outcome{Name: name, OK: false,
				Detail: fmt.Sprintf("fill rule %s reaches no page", r.governs())}
		}
		by := r.governs()
		scope := r.Scope
		if scope == "" {
			scope = s.MinFillScope
		}
		if r.Exempt {
			by += " exempt"
		} else {
			by += fmt.Sprintf(" min-fill %.0f%%%s", *r.MinFill*100, scopeWords(scope))
		}
		for _, p := range pages {
			if r.Exempt {
				asks[p] = fillAsk{by: by}
			} else {
				asks[p] = fillAsk{least: *r.MinFill, by: by, scope: scope, held: true}
			}
		}
	}
	o := Outcome{Name: name, OK: true}
	held, exempt := 0, 0
	var bad []string
	for _, pg := range d.Res.Pages {
		ask, ok := asks[pg.N]
		if !ok {
			continue
		}
		if blank[pg.N] || !ask.held {
			exempt++
			continue
		}
		held++
		f, ok := fillInScope(pg, ask.scope)
		if !ok {
			if o.Page == 0 {
				o.Page = pg.N
			}
			bad = append(bad, fmt.Sprintf("page %d has no frame %s to measure (%s)",
				pg.N, strings.TrimSpace(ask.scope[len("frame:"):]), ask.by))
		} else if f < ask.least {
			if o.Page == 0 {
				o.Page = pg.N
			}
			bad = append(bad, fmt.Sprintf("page %d is %.0f%% filled%s, under %.0f%% (%s)",
				pg.N, f*100, scopeWords(ask.scope), ask.least*100, ask.by))
		}
	}
	if len(bad) > 0 {
		o.OK = false
		if len(bad) > 3 {
			bad = append(bad[:3], fmt.Sprintf("and %d more pages under", len(bad)-3))
		}
		o.Detail = strings.Join(bad, "; ")
	} else {
		o.Detail = fmt.Sprintf("%d pages held, %d exempt", held, exempt)
	}
	return o
}

// rulePages is the pages a fill rule governs.
func rulePages(d Doc, ix *index, r FillRule) ([]int, error) {
	switch {
	case r.Master != "":
		var out []int
		for _, pg := range d.Res.Pages {
			if pg.Master == r.Master {
				out = append(out, pg.N)
			}
		}
		return out, nil
	case r.In != "":
		es, _, err := scopeOf(ix, r.In)
		if err != nil {
			return nil, fmt.Errorf("fill rule in %s: %w", r.In, err)
		}
		return entryPages(ix, es), nil
	case r.Match != "":
		sel, err := parseSelector(r.Match)
		if err != nil {
			return nil, err
		}
		return entryPages(ix, ix.selectAll(sel)), nil
	default:
		if str, ok := r.Page.(string); ok {
			switch strings.TrimSpace(str) {
			case "first":
				if len(d.Res.Pages) > 0 {
					return []int{d.Res.Pages[0].N}, nil
				}
				return nil, nil
			case "section-first":
				return sectionEdgePages(ix, true), nil
			case "section-last":
				return sectionEdgePages(ix, false), nil
			}
		}
		lo, hi, err := pagesOf(r.Page, pageCount(d.Res))
		if err != nil {
			return nil, fmt.Errorf("fill rule page %v: %w", r.Page, err)
		}
		var out []int
		for _, pg := range d.Res.Pages {
			if pg.N >= lo && pg.N <= hi {
				out = append(out, pg.N)
			}
		}
		return out, nil
	}
}

func entryPages(ix *index, es []*entry) []int {
	seen := map[int]bool{}
	var out []int
	for _, e := range es {
		for _, p := range ix.pages[e.b] {
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	slices.Sort(out)
	return out
}

// sectionEdgePages is the first (or last) page of each top-level
// section — the sections the document's highest-level headings
// open — where no other section shares the page: a section ending
// mid-page with the next starting under it has not left a sparse
// page behind, and is not exempted as one.
func sectionEdgePages(ix *index, first bool) []int {
	level := 0
	for _, e := range ix.entries {
		if len(e.parents) == 0 && e.b.Kind == model.Heading {
			if level == 0 || e.b.Level < level {
				level = e.b.Level
			}
		}
	}
	if level == 0 {
		return nil
	}
	type span struct{ lo, hi int }
	var spans []span
	for _, e := range ix.entries {
		if len(e.parents) > 0 || e.b.Kind != model.Heading || e.b.Level != level {
			continue
		}
		pages := entryPages(ix, ix.sectionOf(e.b))
		if len(pages) > 0 {
			spans = append(spans, span{pages[0], pages[len(pages)-1]})
		}
	}
	// a page shared by two sections' spans is neither's edge alone;
	// front matter before the first section likewise unshares only
	// when it stands on no section page (it is in no span)
	var out []int
	for i, sp := range spans {
		p := sp.hi
		if first {
			p = sp.lo
		}
		shared := false
		for j, other := range spans {
			if i != j && p >= other.lo && p <= other.hi {
				shared = true
			}
		}
		if !shared && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}
