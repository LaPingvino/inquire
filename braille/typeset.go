package braille

import (
	"fmt"
	"io"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

// Options are how a book is typeset in braille.
type Options struct {
	Lang  string // "" = the document's language, else "en"
	Grade int    // 0/1 uncontracted (de: 0 letters, 1 Vollschrift digraphs)
	Cells int    // cells per line, default 40
	Lines int    // lines per page incl. page-number line, default 25

	// ShowChanges keeps tracked deletions (else changes are accepted).
	ShowChanges bool
	// NoChapterBreak: level-1 headings do not start a new page.
	NoChapterBreak bool
	// ParagraphIndent in cells, default 2; -1 = blank line between.
	ParagraphIndent int
	// NoPageNumbers turns the running page numbers off.
	NoPageNumbers bool
	// Warn hears what braille loses or cannot say; nil: not said.
	Warn func(string)
}

func (o *Options) defaults(b *bundle.Bundle) {
	if o.Lang == "" && b != nil {
		o.Lang = b.Meta.Lang
	}
	// A document language may carry a region (pt-BR, nl-NL): the
	// table is the language's.
	if i := strings.IndexAny(o.Lang, "-_"); i > 0 && !strings.HasPrefix(strings.ToLower(o.Lang), "ja") {
		o.Lang = o.Lang[:i]
	}
	if o.Lang == "" {
		o.Lang = "en"
	}
	if o.Cells <= 0 {
		o.Cells = 40
	}
	if o.Lines <= 0 {
		o.Lines = 25
	}
	if o.ParagraphIndent == 0 {
		o.ParagraphIndent = 2
	}
}

// line is one typeset line of cells. heading, when set, is the
// heading block this line starts, for TOC page lookup.
type line struct {
	cells     Cells
	heading   *model.Block
	pageBreak bool // start a new page before this line
}

type typesetter struct {
	opt       Options
	b         *bundle.Bundle
	tr        *Translator
	spanTr    map[string]*Translator // per-language translators (lang= spans)
	headPage  map[*model.Block]int
	notes     map[string]*model.Block
	noteQueue []*model.Block
	noteNum   map[string]int
	warnings  []string
	warned    map[string]bool
}

func (ts *typesetter) warn(s string) {
	if !ts.warned[s] {
		ts.warned[s] = true
		ts.warnings = append(ts.warnings, s)
	}
}

// translator is the translator for a language (the document's when
// lang is "" or has no table: then a warning, and the document's).
func (ts *typesetter) translator(lang string) *Translator {
	if lang == "" {
		return ts.tr
	}
	if i := strings.IndexAny(lang, "-_"); i > 0 && !strings.HasPrefix(strings.ToLower(lang), "ja") {
		lang = lang[:i]
	}
	if tr, ok := ts.spanTr[lang]; ok {
		return tr
	}
	table, err := Lookup(lang, ts.opt.Grade)
	if err != nil {
		ts.warn(fmt.Sprintf("no braille table for language %q; set in %s", lang, ts.opt.Lang))
		ts.spanTr[lang] = ts.tr
		return ts.tr
	}
	tr := NewTranslator(table)
	ts.spanTr[lang] = tr
	return tr
}

// Write typesets the bundle as BRF: Braille ASCII, CRLF line endings,
// form feed between pages. Preliminary pages (title, TOC) carry roman
// page numbers; the body restarts at arabic 1, and TOC entries name
// body pages.
func Write(b *bundle.Bundle, w io.Writer, opt Options) error {
	opt.defaults(b)
	table, err := Lookup(opt.Lang, opt.Grade)
	if err != nil {
		return err
	}
	ts := &typesetter{opt: opt, b: b, tr: NewTranslator(table),
		spanTr: map[string]*Translator{}, headPage: map[*model.Block]int{},
		notes: map[string]*model.Block{}, noteNum: map[string]int{},
		warned: map[string]bool{}}
	var blocks []*model.Block
	if b != nil && b.Doc != nil {
		blocks = b.Doc.Blocks
	}
	model.Walk(blocks, func(bl, _ *model.Block) bool {
		if bl.Kind == model.Footnote {
			ts.notes[bl.Label] = bl
		}
		return true
	})

	// Body layout does not depend on TOC size except for where the
	// body starts; body pages are counted from the body start, so a
	// single body pagination gives heading pages directly. The TOC
	// is then typeset with those numbers.
	body := ts.layout(blocks, 0)
	bodyPages := ts.paginate(body, false) // also records heading pages

	var prelim [][]Cells
	if b != nil && b.Layout != nil && b.Layout.Page.TitlePage && !b.Meta.Slides() {
		if lines := b.TitleLines(); len(lines) > 0 && strings.TrimSpace(strings.Join(lines, "")) != "" {
			prelim = append(prelim, ts.titlePage(lines))
		}
	}
	if toc := ts.tocLines(blocks); toc != nil {
		prelim = append(prelim, ts.paginate(toc, true)...)
	}

	var out strings.Builder
	pageNo := 0
	writePage := func(lines []Cells, label Cells) {
		if pageNo > 0 {
			out.WriteString("\f")
		}
		pageNo++
		if !opt.NoPageNumbers && label != nil {
			out.WriteString(padRight(label, opt.Cells).ASCII() + "\r\n")
		}
		for _, l := range lines {
			out.WriteString(l.ASCII() + "\r\n")
		}
	}
	for i, p := range prelim {
		var label Cells
		if i > 0 { // title page unnumbered, TOC roman from ii
			label = ts.tr.Roman(i + 1)
		}
		writePage(p, label)
	}
	for i, p := range bodyPages {
		writePage(p, ts.tr.Number(i+1))
	}
	if opt.Warn != nil {
		for _, s := range ts.warnings {
			opt.Warn(s)
		}
		for _, s := range ts.tr.Warnings {
			opt.Warn(s)
		}
		for _, tr := range ts.spanTr {
			if tr != ts.tr {
				for _, s := range tr.Warnings {
					opt.Warn(s)
				}
			}
		}
	}
	_, err = io.WriteString(w, out.String())
	return err
}

// paginate splits lines into pages of opt.Lines (minus the page
// number line). It records each heading's body page as a side effect
// when prelim is false.
func (ts *typesetter) paginate(lines []line, prelim bool) [][]Cells {
	per := ts.opt.Lines
	if !ts.opt.NoPageNumbers {
		per--
	}
	if per < 1 {
		per = 1
	}
	var pages [][]Cells
	var cur []Cells
	flush := func() {
		for len(cur) > 0 && len(cur[len(cur)-1]) == 0 {
			cur = cur[:len(cur)-1]
		}
		pages = append(pages, cur)
		cur = nil
	}
	for _, l := range lines {
		if l.pageBreak && len(cur) > 0 {
			flush()
		}
		if len(cur) >= per {
			flush()
		}
		if !prelim && l.heading != nil {
			ts.headPage[l.heading] = len(pages) + 1
		}
		if len(cur) == 0 && len(l.cells) == 0 {
			continue // no blank lines at the top of a page
		}
		cur = append(cur, l.cells)
	}
	if len(cur) > 0 || len(pages) == 0 {
		flush()
	}
	return pages
}

func padRight(cells Cells, width int) Cells {
	if len(cells) >= width {
		return cells
	}
	out := make(Cells, width)
	copy(out[width-len(cells):], cells)
	return out
}

func center(cells Cells, width int) Cells {
	if len(cells) >= width {
		return cells
	}
	left := (width - len(cells)) / 2
	out := make(Cells, left+len(cells))
	copy(out[left:], cells)
	return out
}

func (ts *typesetter) titlePage(lines []string) []Cells {
	var out []Cells
	for i := 0; i < ts.opt.Lines/3; i++ {
		out = append(out, nil)
	}
	for i, text := range lines {
		if i > 0 {
			out = append(out, nil, nil)
		}
		for _, l := range wrap(ts.tr.Translate(text), ts.opt.Cells, 0, 0) {
			out = append(out, center(l, ts.opt.Cells))
		}
	}
	return out
}

var tocTitles = map[string]string{
	"en": "Contents", "nl": "Inhoud", "cs": "Obsah", "eo": "Enhavo",
	"de": "Inhalt", "fr": "Sommaire", "es": "Índice", "pt": "Índice",
	"ja-tenji": "もくじ",
}

// tocLines typesets the TOC if the document has a toc div, reusing
// model's selection (levels, toc=false, frames/notes skipped);
// entries are heading text, dot leaders, body page number in braille
// numerals.
func (ts *typesetter) tocLines(bs []*model.Block) []line {
	var tocBlock *model.Block
	model.Walk(bs, func(bl, _ *model.Block) bool {
		if model.IsTOC(bl) && tocBlock == nil {
			tocBlock = bl
		}
		return tocBlock == nil
	})
	if tocBlock == nil {
		return nil
	}
	toc := model.TOCOf(tocBlock)
	headings := model.TOCHeadings(bs, toc)
	if len(headings) == 0 {
		return nil
	}
	title := toc.Title
	if title == "" {
		title = tocTitles[ts.opt.Lang]
	}
	if title == "" {
		title = "Contents"
	}
	var out []line
	out = append(out, line{cells: center(ts.tr.Translate(title), ts.opt.Cells)})
	out = append(out, line{})
	leader := ts.tr.Translate(".")
	if len(leader) == 0 {
		leader = Cells{ParseDots("256")}
	}
	for _, h := range headings {
		indent := (h.Level - toc.From) * 2
		if indent < 0 {
			indent = 0
		}
		page := ts.tr.Number(ts.headPage[h])
		entry := append(Cells{}, make(Cells, indent)...)
		entry = append(entry, ts.inlines(h.Inlines, ts.tr)...)
		lines := wrap(entry, ts.opt.Cells, 0, indent+2)
		last := lines[len(lines)-1]
		room := ts.opt.Cells - len(last) - len(page) - 1
		if room < 2 {
			lines = append(lines, make(Cells, indent+2))
			last = lines[len(lines)-1]
			room = ts.opt.Cells - len(last) - len(page) - 1
		}
		for i := 0; i < room; i++ {
			last = append(last, leader[0])
		}
		last = append(last, 0)
		last = append(last, page...)
		lines[len(lines)-1] = last
		for _, l := range lines {
			out = append(out, line{cells: l})
		}
	}
	return out
}

// layout turns blocks into lines. indent is the current left indent.
//
//nolint:gocyclo,funlen // one case a kind of block, as plaintext's walk
func (ts *typesetter) layout(bs []*model.Block, indent int) []line {
	var out []line
	add := func(cells Cells) { out = append(out, line{cells: cells}) }
	blank := func() {
		if len(out) > 0 && len(out[len(out)-1].cells) != 0 {
			add(nil)
		}
	}
	for _, b := range bs {
		if b.Attr.HasClass(model.PageBreakClass) || b.Attr.Get("page-break-before") == "true" {
			if len(out) > 0 {
				out = append(out, line{pageBreak: true})
			}
		}
		switch b.Kind {
		case model.Para:
			cells := ts.inlines(b.Inlines, ts.translator(b.Attr.Get("lang")))
			if len(cells) == 0 {
				continue
			}
			if ts.opt.ParagraphIndent < 0 {
				blank()
				for _, l := range wrap(cells, ts.opt.Cells, indent, indent) {
					add(l)
				}
			} else {
				for _, l := range wrap(cells, ts.opt.Cells, indent+ts.opt.ParagraphIndent, indent) {
					add(l)
				}
			}
		case model.Heading:
			cells := ts.inlines(b.Inlines, ts.translator(b.Attr.Get("lang")))
			if b.Level == 1 && !ts.opt.NoChapterBreak && len(out) > 0 {
				out = append(out, line{pageBreak: true})
			} else {
				blank()
			}
			for i, l := range wrap(cells, ts.opt.Cells, indent, indent) {
				if b.Level <= 2 {
					l = center(l, ts.opt.Cells)
				}
				ln := line{cells: l}
				if i == 0 {
					ln.heading = b
				}
				out = append(out, ln)
			}
			add(nil)
		case model.List:
			for i, item := range b.Children {
				mark := "- "
				if b.Ordered {
					n := b.Start
					if n == 0 && b.Number == model.Decimal {
						n = 1
					}
					mark = model.ListMark(b, n+i) + " "
				} else if c := b.Attr.Get("bullet"); c != "" && b.Attr.Get("bullet-font") == "" {
					mark = c + " "
				}
				markCells := ts.tr.Translate(mark)
				sub := ts.layout(item.Children, indent+len(markCells))
				if len(sub) == 0 {
					continue
				}
				// First line carries the mark instead of its indent.
				first := sub[0].cells
				trim := len(markCells)
				if ts.opt.ParagraphIndent > 0 {
					trim += ts.opt.ParagraphIndent
				}
				if len(first) > trim {
					first = first[trim:]
				}
				sub[0].cells = append(append(Cells{}, make(Cells, indent)...),
					append(markCells, first...)...)
				out = append(out, sub...)
			}
			blank()
		case model.Quote:
			blank()
			out = append(out, ts.layout(b.Children, indent+2)...)
			blank()
		case model.Code:
			if strings.HasPrefix(b.Lang, "=") {
				ts.warn("raw content for another format left out of the braille")
				continue
			}
			blank()
			for _, l := range strings.Split(strings.TrimRight(b.Text, "\n"), "\n") {
				for _, wl := range wrapHard(ts.tr.Translate(l), ts.opt.Cells, indent) {
					add(wl)
				}
			}
			blank()
		case model.Table:
			blank()
			ts.warn("table set as rows of cells separated by | (braille table layout is not built yet)")
			for _, row := range b.Rows {
				var cells Cells
				for i, c := range row {
					if i > 0 {
						cells = append(cells, ts.tr.Translate(" | ")...)
					}
					cells = append(cells, ts.inlines(c, ts.tr)...)
				}
				for _, l := range wrap(cells, ts.opt.Cells, indent, indent+2) {
					add(l)
				}
			}
			blank()
		case model.Break:
			blank()
			add(center(ts.tr.Translate("* * *"), ts.opt.Cells))
			blank()
		case model.Div:
			if model.IsTOC(b) || b.Attr.Style() == "notes" {
				continue // TOC is preliminary; speaker notes are not printed
			}
			out = append(out, ts.layout(b.Children, indent)...)
		case model.Raw:
			ts.warn("raw content for another format left out of the braille")
		case model.Diagram:
			ts.warn("diagram set as its caption only (no braille diagram layout yet)")
			if c := b.Attr.Get("caption"); c != "" {
				blank()
				for _, l := range wrap(ts.tr.Translate("["+c+"]"), ts.opt.Cells, indent, indent) {
					add(l)
				}
				blank()
			}
		case model.Footnote, model.Pause, model.Item:
			// Footnotes are gathered as endnotes below; a pause is
			// a slide's, an item its list's.
		}
	}
	// Endnotes, once, at the end of the top-level flow.
	if indent == 0 && len(ts.noteQueue) > 0 {
		out = append(out, line{pageBreak: !ts.opt.NoChapterBreak})
		title := map[string]string{"en": "Notes", "nl": "Noten", "cs": "Poznámky",
			"eo": "Notoj", "de": "Anmerkungen", "fr": "Notes", "es": "Notas", "pt": "Notas"}[ts.opt.Lang]
		if title == "" {
			title = "Notes"
		}
		add(center(ts.tr.Translate(title), ts.opt.Cells))
		add(nil)
		for i := 0; i < len(ts.noteQueue); i++ {
			mark := ts.tr.Translate(fmt.Sprintf("(%d) ", i+1))
			sub := ts.layout(ts.noteQueue[i].Children, len(mark))
			if len(sub) == 0 {
				continue
			}
			first := sub[0].cells
			trim := len(mark)
			if ts.opt.ParagraphIndent > 0 {
				trim += ts.opt.ParagraphIndent
			}
			if len(first) > trim {
				first = first[trim:]
			}
			sub[0].cells = append(append(Cells{}, mark...), first...)
			out = append(out, sub...)
		}
	}
	return out
}

// inlines translates inline runs in tr's language, with emphasis
// indicators and footnote markers. Emphasis is signed once per run
// (word-level simplification; full typeform passage rules are
// table-engine work, docs/BRAILLE.md).
//
//nolint:gocyclo // one case a kind of inline
func (ts *typesetter) inlines(ins []model.Inline, tr *Translator) Cells {
	var out Cells
	for _, in := range ins {
		switch in.Kind {
		case model.Text, model.CodeSpan:
			out = append(out, tr.Translate(in.Text)...)
		case model.Emph, model.Strong:
			if tr.Table.Emph != "" {
				out = append(out, dotsCells(tr.Table.Emph)...)
			}
			out = append(out, ts.inlines(in.Children, tr)...)
			if tr.Table.EmphEnd != "" {
				out = append(out, dotsCells(tr.Table.EmphEnd)...)
			}
		case model.Span, model.Mark, model.Insert, model.Strike:
			out = append(out, ts.inlines(in.Children, ts.translator(in.Attr.Get("lang")))...)
		case model.Delete:
			if ts.opt.ShowChanges {
				out = append(out, ts.inlines(in.Children, tr)...)
			}
		case model.Sub:
			out = append(out, tr.Translate("_")...)
			out = append(out, ts.inlines(in.Children, tr)...)
		case model.Sup:
			out = append(out, tr.Translate("^")...)
			out = append(out, ts.inlines(in.Children, tr)...)
		case model.Link:
			out = append(out, ts.inlines(in.Children, tr)...)
			if in.URL != "" && in.URL != strings.TrimSpace(model.PlainText(in.Children)) {
				out = append(out, tr.Translate(" ("+in.URL+")")...)
			}
		case model.Image:
			if in.Text != "" {
				out = append(out, tr.Translate("["+in.Text+"]")...)
			}
		case model.Field:
			if ts.b != nil {
				if v, ok := ts.b.Field(in.Text); ok {
					out = append(out, tr.Translate(v)...)
					continue
				}
			}
			out = append(out, tr.Translate("{{"+in.Text+"}}")...)
		case model.NoteRef:
			n, ok := ts.noteNum[in.Text]
			if !ok {
				note := ts.notes[in.Text]
				if note == nil {
					out = append(out, tr.Translate("[^"+in.Text+"]")...)
					continue
				}
				ts.noteQueue = append(ts.noteQueue, note)
				n = len(ts.noteQueue)
				ts.noteNum[in.Text] = n
			}
			out = append(out, tr.Translate(fmt.Sprintf("(%d)", n))...)
		case model.SoftBreak, model.HardBreak:
			out = append(out, 0)
		case model.Comment, model.RawInline:
			// not printed
		default:
			out = append(out, ts.inlines(in.Children, tr)...)
		}
	}
	// Collapse runs of blanks, trim ends.
	var clean Cells
	for _, c := range out {
		if c == 0 && (len(clean) == 0 || clean[len(clean)-1] == 0) {
			continue
		}
		clean = append(clean, c)
	}
	for len(clean) > 0 && clean[len(clean)-1] == 0 {
		clean = clean[:len(clean)-1]
	}
	return clean
}

// wrap breaks cells into lines of at most width, first line indented
// firstIndent, the rest restIndent. Breaks at blank cells; a word
// longer than a line is split (braille books hyphenate by syllable
// where tables allow — not yet, docs/BRAILLE.md).
func wrap(cells Cells, width, firstIndent, restIndent int) []Cells {
	if width < 8 {
		width = 8
	}
	var lines []Cells
	indent := firstIndent
	rest := cells
	for len(rest) > 0 {
		room := width - indent
		if room < 1 {
			room = 1
		}
		if len(rest) <= room {
			lines = append(lines, append(make(Cells, indent), rest...))
			break
		}
		cut := -1
		for i := room; i > 0; i-- {
			if rest[i] == 0 {
				cut = i
				break
			}
		}
		if cut < 0 {
			cut = room // split a long word
			lines = append(lines, append(make(Cells, indent), rest[:cut]...))
			rest = rest[cut:]
		} else {
			lines = append(lines, append(make(Cells, indent), rest[:cut]...))
			rest = rest[cut+1:]
		}
		indent = restIndent
	}
	if len(lines) == 0 {
		lines = append(lines, nil)
	}
	return lines
}

func wrapHard(cells Cells, width, indent int) []Cells {
	var lines []Cells
	room := width - indent
	if room < 1 {
		room = 1
	}
	for len(cells) > room {
		lines = append(lines, append(make(Cells, indent), cells[:room]...))
		cells = cells[room:]
	}
	lines = append(lines, append(make(Cells, indent), cells...))
	return lines
}
