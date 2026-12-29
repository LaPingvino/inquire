package render

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/typeset"
	"github.com/LaPingvino/inquire/units"
)

// Running heads and feet, page numbers and parts (docs/SECTIONS.md): what
// laying the text out tells about its pages (running), and the [page]
// header and footer drawn over each page from it once the pages are
// known.

// running is what the pages hold for their running content: the blank
// ones, the opening ones (a level-1 heading or a part first on them),
// the headings begun on each, where parts restart the numbers.
type running struct {
	blank    map[int]bool
	opening  map[int]bool
	heads    []headAt
	restarts []restartAt
	// at is the page each heading with an id starts on (a table of
	// contents' numbers)
	at map[string]int
	// told are the blocks laid out with Tell: what each is
	told map[*typeset.Block]told
}

type headAt struct {
	page, level int
	text        string
}

type restartAt struct {
	page   int
	first  *int
	format string
}

// told is a block the layout tells the page of: a heading (its level
// and text), a part's first block.
type told struct {
	level int
	text  string
	part  *layout.Part
	id    string // a heading's (any level)
}

func newRunning() *running {
	return &running{blank: map[int]bool{}, opening: map[int]bool{}, told: map[*typeset.Block]told{}, at: map[string]int{}}
}

// begun takes what the layout tells: block b starts on page n.
func (rn *running) begun(b *typeset.Block, n int, top bool) {
	t, ok := rn.told[b]
	if !ok {
		return
	}
	if t.id != "" {
		if _, ok := rn.at[t.id]; !ok {
			rn.at[t.id] = n
		}
	}
	if t.level > 0 && t.level <= 2 {
		rn.heads = append(rn.heads, headAt{n, t.level, t.text})
	}
	if top && (t.level == 1 || t.part != nil) {
		rn.opening[n] = true
	}
	if t.part != nil && t.part.Numbering != nil {
		rn.restarts = append(rn.restarts, restartAt{n, t.part.Numbering.Restart, t.part.Numbering.Format})
	}
}

// heading is the text of the heading of a level in force on page n: the
// first begun on it, else the last before it (a higher level's starts
// clear it).
func (rn *running) heading(n, level int) string {
	if rn == nil { // (slides: none)
		return ""
	}
	in := ""
	for _, h := range rn.heads {
		if h.page > n {
			break
		}
		if h.page == n && h.level == level {
			return h.text
		}
		switch {
		case h.level == level:
			in = h.text
		case h.level < level:
			in = ""
		}
	}
	return in
}

// number is page n's number and its form: layout's first number and
// form, from each part's restart on its own.
func (rn *running) number(l *layout.Layout, n int) (int, string) {
	from, num, format := 1, l.FirstNumber(), l.Page.NumberFormat
	if rn == nil { // (slides: no parts)
		return num + n - from, format
	}
	for _, r := range rn.restarts {
		if r.page > n {
			break
		}
		at := num + (r.page - from)
		from, num = r.page, at
		if r.first != nil {
			num = *r.first
		}
		if r.format != "" {
			format = r.format
		}
	}
	return num + n - from, format
}

// label is page n's number as printed.
func (rn *running) label(l *layout.Layout, n int) string {
	num, format := rn.number(l, n)
	return layout.FormatNumber(num, format)
}

// labels are the PDF's page labels: a run from each page whose number
// does not follow the one before's, or whose form changes; a number
// under 1 its own prefix.
func (rn *running) labels(l *layout.Layout, pages int) []typeset.PageLabel {
	var out []typeset.PageLabel
	prevNum, prevFmt := 0, ""
	for n := 1; n <= pages; n++ {
		num, format := rn.number(l, n)
		switch {
		case num < 1:
			out = append(out, typeset.PageLabel{Page: n, Prefix: strconv.Itoa(num)})
		case n == 1 || num != prevNum+1 || format != prevFmt || prevNum < 1:
			out = append(out, typeset.PageLabel{Page: n, Style: labelStyle(format), First: num})
		}
		prevNum, prevFmt = num, format
	}
	return out
}

func labelStyle(format string) string {
	if s := map[string]string{"lower-roman": "r", "upper-roman": "R", "lower-alpha": "a", "upper-alpha": "A"}[format]; s != "" {
		return s
	}
	return "D"
}

// tell marks the first of a block's lowered blocks to be told where it
// starts: a heading (running heads show levels 1 and 2, a table of
// contents any), a part's first block (its start's break, its
// numbering). A div's part is its first block's (told after it: both
// kept).
func (r *renderer) tell(b *model.Block, pbs []*typeset.Block) {
	if len(pbs) == 0 || r.run == nil {
		return
	}
	var t told
	if b.Kind == model.Heading {
		t.level, t.text, t.id = b.Level, model.BlockText(b), b.ID()
	}
	if name := b.Attr.Get("part"); name != "" {
		t.part = r.b.Layout.Parts[name]
		if t.part == nil {
			t.part = &layout.Part{}
		}
		if start := t.part.PartStart(); start != "" && (pbs[0].Look == nil || pbs[0].Look.Break == typeset.BreakNone) {
			lk := typeset.Look{}
			if pbs[0].Look != nil {
				lk = *pbs[0].Look
			}
			br, _ := style.ParseBreak(start)
			lk.Break = breakOf(&br)
			pbs[0].Look = &lk
		}
	}
	if t.level == 0 && t.part == nil {
		return
	}
	if was, ok := r.run.told[pbs[0]]; ok { // a div's part on its first block, a heading (finding 095)
		if t.level == 0 {
			t.level, t.text, t.id = was.level, was.text, was.id
		}
		if t.part == nil {
			t.part = was.part
		}
	}
	pbs[0].Tell = true
	r.run.told[pbs[0]] = t
}

// runningOver are page n's running head and foot ([page] header,
// footer and their sides): none on a blank page, on an opening page what
// [page] openings leaves (the foot by default).
func (r *renderer) runningOver(n, pages int, w, h float64) []typeset.Placed {
	pg := r.b.Layout.Page
	if !pg.Running() || r.run.blank[n] {
		return nil
	}
	recto := (n+r.titleOffset())%2 == 1
	openings := pg.Openings
	if openings == "" {
		openings = layout.OpeningsFooter
	}
	m := pageMargins(r.b, w, n)
	var out []typeset.Placed
	for _, region := range []string{"Header", "Footer"} {
		text, side := pg.Header, pg.HeaderVerso
		if recto {
			side = pg.HeaderRecto
		}
		if region == "Footer" {
			text, side = pg.Footer, pg.FooterVerso
			if recto {
				side = pg.FooterRecto
			}
		}
		st := region
		if side != "" {
			text = side
			st += map[bool]string{true: "Recto", false: "Verso"}[recto]
			if !r.b.Styles.Has(style.Paragraph, st) {
				st = region
			}
		}
		kept := openings == layout.OpeningsBoth || openings == strings.ToLower(region)
		if text == "" || r.run.opening[n] && !kept {
			continue
		}
		y := m[0]/2 - 10
		if region == "Footer" {
			y = h - m[2]/2 - 10
		}
		f := layout.Frame{X: units.Length(m[3]), Y: units.Length(y), W: units.Length(w - m[1] - m[3]), H: 20, Text: text, Style: st}
		out = append(out, r.fixed(f, n, pages))
	}
	return out
}

// titleOffset is 1 with a title page before the text (it is page 1 of
// the PDF: the text's pages' sides count from it).
func (r *renderer) titleOffset() int {
	if r.b.Layout.Page.TitlePage {
		return 1
	}
	return 0
}

// blankFrames are the page frames anchored to pages left blank: said,
// for they are not drawn.
func (r *renderer) blankFrames(warn func(code, msg string)) {
	var pages []int
	for n := range r.run.blank {
		if len(r.pageFloats[n]) > 0 {
			pages = append(pages, n)
		}
	}
	slices.Sort(pages)
	for _, n := range pages {
		warn("frame_on_blank_page", "page "+strconv.Itoa(n)+" is left blank (a break to a recto or verso, or padding): "+
			"the frames anchored to it are not drawn")
	}
}

// singleBrace is a field in single braces, {page}, not {{page}}.
var singleBrace = regexp.MustCompile(`(^|[^{])\{(page|pages|section|subsection|title|author|date)\}`)

// braces says a running head or foot with a field in single braces: it
// prints as written.
func (r *renderer) braces(warn func(code, msg string)) {
	pg := r.b.Layout.Page
	for _, kv := range [][2]string{{"header", pg.Header}, {"footer", pg.Footer}, {"header-recto", pg.HeaderRecto},
		{"header-verso", pg.HeaderVerso}, {"footer-recto", pg.FooterRecto}, {"footer-verso", pg.FooterVerso}} {
		if m := singleBrace.FindStringSubmatch(kv[1]); m != nil {
			warn("field_braces", fmt.Sprintf("[page] %s = %q: {%s} prints as written; the field is {{%s}}", kv[0], kv[1], m[2], m[2]))
		}
	}
}

// fixedShowsPages reports whether a running head or foot, or a
// master's fixed-text frame, shows {{pages}}: what is over a page is
// drawn as the page is finished, so the count must be known by then
// and the document settles first (settled). {{page}}, {{section}} and
// a part's numbering need no settling there: the page's own laying
// out has told them by the time it is left. An anchored page frame's
// fields are noteFields' (frames.go): it is drawn as its page starts.
func fixedShowsPages(l *layout.Layout) bool {
	if l == nil {
		return false
	}
	pg := l.Page
	texts := []string{pg.Header, pg.Footer, pg.HeaderRecto, pg.HeaderVerso, pg.FooterRecto, pg.FooterVerso}
	for name := range l.Masters {
		for _, f := range l.Frames(name) { // a master's own and its based-on's
			texts = append(texts, f.Text)
		}
	}
	for _, text := range texts {
		found := false
		var walk func(ins []model.Inline)
		walk = func(ins []model.Inline) {
			for _, in := range ins {
				if in.Kind == model.Field && in.Text == "pages" {
					found = true
				}
				walk(in.Children)
			}
		}
		walk(djot.ParseInlines(text))
		if found {
			return true
		}
	}
	return false
}
