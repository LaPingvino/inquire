package render

import (
	"crypto/sha256"
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/typeset"
)

// A table of contents (model.TOC) is filled from the headings once the
// pages are known: the document is laid out with its entries' page
// numbers as the last laying out found them, until they no longer change
// (settle). Its entries are paragraphs in TOC1–TOC6, the heading's text
// (without its character styling: headingEntryText) linked to it, a
// right tab at the column's edge with the leader asked,
// and the page's number as printed (a part's number form, roman in the
// front matter); the leader and the number in the character styles
// TOCLeader and TOCPage (by level: TOCPage1…) when the sheet has them,
// ornaments (separator=) between the groups, under the title, at the end.

// maxPasses is how often a document with a table of contents is laid
// out at most to settle its page numbers.
const maxPasses = 6

// placeholder is an entry's page number before a laying out has found it.
const placeholder = "0"

// toc lowers a table of contents: its own blocks (before the entries),
// its title, an entry (and a subtitle) for each heading it lists.
func (r *renderer) toc(b *model.Block, def string) []*typeset.Block {
	t := model.TOCOf(b)
	out := r.blocks(b.Children, def)
	if t.Title != "" {
		out = append(out, &typeset.Block{Kind: typeset.Para, Spans: []typeset.Span{{Text: t.Title}},
			Look: r.look(&model.Block{}, "TOCHeading")})
	}
	width := r.columnWidth()
	heads := model.TOCHeadings(r.b.Doc.Blocks, t)
	seps := tocSeparators(t, heads)
	at := func(i int) {
		for _, s := range seps {
			if s.before == i {
				out = append(out, r.block(s.block, "")...)
			}
		}
	}
	at(-1)
	for i, h := range heads {
		at(i)
		para, subStyle, page, leader := model.TOCLook(h.Level, r.b.Styles.Has)
		look := r.look(&model.Block{}, para)
		look.Tabs = append(look.Tabs, typeset.TabStop{Pos: max(width-look.IndentLeft, 0), Align: "right", Leader: t.LeaderAt(h.Level)})
		look.IndentRight = 0 // (the number at the column's edge)
		id := h.ID()
		label, ok := r.o.toc[id]
		if !ok {
			label = placeholder
		}
		ins := append(headingEntryText(r.labelled(h)), styledText("\t", leader), styledText(label, page))
		spans := r.spans(ins)
		for i := range spans {
			spans[i].Link, spans[i].PlainLink = "#"+id, true // (as a word processor shows its entries)
		}
		out = append(out, &typeset.Block{Kind: typeset.Para, Spans: spans, Look: look})
		if sub := h.Attr.Get("toc-subtitle"); sub != "" {
			sl := r.look(&model.Block{}, subStyle)
			sl.IndentLeft += look.IndentLeft
			out = append(out, &typeset.Block{Kind: typeset.Para, Spans: r.spans(entryText(djot.ParseInlines(sub))), Look: sl})
		}
	}
	at(len(heads))
	r.hasTOC = true
	return out
}

// styledText is text in a character style ("": as it is).
func styledText(text, st string) model.Inline {
	if st == "" {
		return model.T(text)
	}
	return model.Inline{Kind: model.Span, Attr: model.Attr{Classes: []string{st}}, Children: []model.Inline{model.T(text)}}
}

// tocSeparator is a table of contents' ornament and where it goes:
// before its entry before (from 0; -1: under its title, before all of
// them; len(heads): after the last).
type tocSeparator struct {
	before int
	block  *model.Block
}

// tocSeparators are a table of contents' ornaments (separator=) where
// separator-at puts them: under the title, before each entry of the
// highest level it lists but the first (between its groups), after the
// end. An ornament is a paragraph of its text in TOCSeparator, or a
// rule (a thematic break) for separator="rule".
func tocSeparators(t model.TOC, heads []*model.Block) []tocSeparator {
	if t.Separator == "" {
		return nil
	}
	one := func() *model.Block {
		if t.Separator == model.SeparatorRule {
			return &model.Block{Kind: model.Break}
		}
		return &model.Block{Kind: model.Para, Attr: model.Attr{Classes: []string{model.TOCSeparatorStyle}},
			Inlines: entryText(djot.ParseInlines(t.Separator))}
	}
	var out []tocSeparator
	if t.SeparatorAt["title"] {
		out = append(out, tocSeparator{-1, one()})
	}
	if t.SeparatorAt["groups"] {
		top := 7
		for _, h := range heads {
			top = min(top, h.Level)
		}
		for i, h := range heads {
			if i > 0 && h.Level == top {
				out = append(out, tocSeparator{i, one()})
			}
		}
	}
	if t.SeparatorAt["end"] && len(heads) > 0 {
		out = append(out, tocSeparator{len(heads), one()})
	}
	return out
}

// entryText is a heading's text as an entry shows it: without its notes'
// marks, its line breaks as spaces.
func entryText(ins []model.Inline) []model.Inline {
	var out []model.Inline
	for _, in := range ins {
		switch in.Kind {
		case model.NoteRef, model.Comment:
			continue
		case model.HardBreak, model.SoftBreak:
			out = append(out, model.T(" "))
			continue
		}
		in.Children = entryText(in.Children)
		out = append(out, in)
	}
	return out
}

// headingEntryText is a heading's text as its entry shows it
// (entryText), without the heading's character styling: a span's style
// (a pill heading's size, background and padding) is the heading's
// dress, not the entry's — the entry prints in its TOC paragraph
// style. Semantic marks (emphasis, strong, code…) stay; a link's text
// stays, the entry itself being the link.
func headingEntryText(ins []model.Inline) []model.Inline {
	var out []model.Inline
	for _, in := range entryText(ins) {
		switch in.Kind {
		case model.Span, model.Link:
			out = append(out, headingEntryText(in.Children)...)
		default:
			in.Attr = model.Attr{}
			in.Children = headingEntryText(in.Children)
			out = append(out, in)
		}
	}
	return out
}

// columnWidth is the width of the text's first column, in points.
func (r *renderer) columnWidth() float64 { return TextWidth(r.b) }

// TextWidth is the width of the text's first column on its first page,
// in points: a master's main frame's, else the page's within its
// margins, cut into its columns.
func TextWidth(b *bundle.Bundle) float64 {
	if len(b.Layout.Masters) > 0 {
		if fs := b.Layout.FlowFrames(b.Layout.MasterOf(1), "main"); len(fs) > 0 {
			return fs[0].W.Pt()
		}
	}
	w, h := PageSize(b)
	m := pageMargins(b, w, 1)
	cols := columns(b.Layout.Page.Columns, b.Layout.Page.ColumnGap.Pt(), typeset.Frame{W: w - m[1] - m[3], H: h})
	return cols[0].W
}

// TOCPages are the pages the headings start on as the PDF prints them
// (a part's number form), by id: a table of contents' numbers as a word
// processor's file keeps them until it is updated (nil when the
// document cannot be laid out).
func TOCPages(b *bundle.Bundle) map[string]string {
	key := tocKey(b)
	tocMemo.Lock()
	got, ok := tocMemo.pages[key]
	tocMemo.Unlock()
	if ok {
		return got
	}
	res, err := PDF(b, io.Discard, Options{})
	if err != nil {
		return nil
	}
	tocMemo.Lock()
	defer tocMemo.Unlock()
	if len(tocMemo.pages) >= 16 { // (a few documents' worth: a converter writes one document to several formats)
		clear(tocMemo.pages)
	}
	tocMemo.pages[key] = res.toc
	return res.toc
}

// tocMemo keeps the headings' pages of the documents laid out last, by
// what they hold (tocKey): writing one document to several formats lays
// it out once.
var tocMemo = struct {
	sync.Mutex
	pages map[[32]byte]map[string]string
}{pages: map[[32]byte]map[string]string{}}

// tocKey is what a document's pages depend on: its text, styles, layout
// and meta, and its files.
func tocKey(b *bundle.Bundle) [32]byte {
	h := sha256.New()
	styles, _ := b.Styles.Encode()
	_, _ = io.WriteString(h, djot.Write(b.Doc.Blocks)+"\x00"+styles+"\x00"+b.Layout.Encode()+"\x00"+fmt.Sprintf("%+v", b.Meta))
	names := slices.Sorted(maps.Keys(b.Files))
	for _, n := range names {
		fmt.Fprintf(h, "\x00%s:%d", n, len(b.Files[n]))
	}
	var k [32]byte
	copy(k[:], h.Sum(nil))
	return k
}

// TOCEntries are a table of contents' entries as paragraphs, for a word
// processor's file: in TOC1–TOC6, the heading's text (with its number)
// linked to it, a tab and its page (pages: TOCPages; "" when not known),
// a right tab stop at the column's edge with the leader (from the
// paragraph's indent, as InQuire and ODF measure it; fromIndent false:
// from the text's edge, as Word does), its level's leader; the leader
// and page in their character styles when the sheet has them
// (model.TOCLook); a subtitle (toc-subtitle=) under its entry in its
// level's TOCSubtitle; the ornaments between the groups and after the
// end (separator=; the one under the title: TOCTitleSeparator).
func TOCEntries(b *bundle.Bundle, toc *model.Block, pages map[string]string, fromIndent bool) []*model.Block {
	t := model.TOCOf(toc)
	width := TextWidth(b)
	nums := b.Numbers()
	var out []*model.Block
	heads := model.TOCHeadings(b.Doc.Blocks, t)
	seps := tocSeparators(t, heads)
	at := func(i int) {
		for _, s := range seps {
			if s.before == i {
				out = append(out, s.block)
			}
		}
	}
	for i, h := range heads {
		at(i)
		st, subStyle, page, leader := model.TOCLook(h.Level, b.Styles.Has)
		indent := 0.0
		if l := b.Styles.Resolve(style.Paragraph, st).IndentLeft; l != nil {
			indent = l.Pt()
		}
		text := headingEntryText(h.Inlines)
		if l := nums.Labels[h]; l != "" {
			text = append([]model.Inline{model.T(l + " ")}, text...)
		}
		if pages == nil { // (a format without pages: the headings' text alone)
			out = append(out, &model.Block{Kind: model.Para, Attr: model.Attr{Classes: []string{st}},
				Inlines: []model.Inline{{Kind: model.Link, URL: "#" + h.ID(), Children: text}}})
			out = append(out, subtitle(h, subStyle, indent)...)
			continue
		}
		ins := []model.Inline{{Kind: model.Link, URL: "#" + h.ID(),
			Children: append(text, styledText("\t", leader), styledText(pages[h.ID()], page))}}
		pos := width
		if fromIndent {
			pos = max(width-indent, 0)
		}
		tabs := strconv.FormatFloat(math.Round(pos*100)/100, 'f', -1, 64) + "pt right"
		if l := t.LeaderAt(h.Level); l != "" {
			tabs += " " + l
		}
		out = append(out, &model.Block{Kind: model.Para, Attr: model.Attr{Classes: []string{st}, KV: []model.KV{{Key: "tabs", Value: tabs}}},
			Inlines: ins})
		out = append(out, subtitle(h, subStyle, indent)...)
	}
	at(len(heads))
	return out
}

// TOCTitleSeparator is a table of contents' ornament under its title,
// for a word processor's file, which writes it with the title (nil:
// none). TOCEntries leaves it out.
func TOCTitleSeparator(toc *model.Block) *model.Block {
	for _, s := range tocSeparators(model.TOCOf(toc), nil) {
		if s.before < 0 {
			return s.block
		}
	}
	return nil
}

// subtitle is a heading's toc-subtitle as a paragraph at its entry's
// indent in its style (none when it has none).
func subtitle(h *model.Block, st string, indent float64) []*model.Block {
	sub := h.Attr.Get("toc-subtitle")
	if sub == "" {
		return nil
	}
	return []*model.Block{{Kind: model.Para, Attr: model.Attr{Classes: []string{st},
		KV: []model.KV{{Key: "indent-left", Value: strconv.FormatFloat(indent, 'f', -1, 64) + "pt"}}},
		Inlines: entryText(djot.ParseInlines(sub))}}
}

// TOCExpanded is a document with each table of contents written out as
// blocks, for a format with no table of contents of its own: its own
// blocks, its title (TOCHeading) and its entries (TOCEntries; pages nil:
// without page numbers) in a div; the document as it is when it has
// none. (A copy: b is not changed.)
func TOCExpanded(b *bundle.Bundle, pages map[string]string) *bundle.Bundle {
	if !model.HasTOC(b.Doc.Blocks) {
		return b
	}
	var expand func(bs []*model.Block) []*model.Block
	expand = func(bs []*model.Block) []*model.Block {
		out := make([]*model.Block, 0, len(bs))
		for _, bl := range bs {
			if !model.IsTOC(bl) {
				if len(bl.Children) > 0 {
					c := *bl
					c.Children = expand(bl.Children)
					bl = &c
				}
				out = append(out, bl)
				continue
			}
			d := &model.Block{Kind: model.Div, Attr: model.Attr{ID: bl.Attr.ID}, Src: bl.Src}
			d.Children = append(d.Children, bl.Children...)
			if t := model.TOCOf(bl).Title; t != "" {
				d.Children = append(d.Children, &model.Block{Kind: model.Para, Attr: model.Attr{Classes: []string{"TOCHeading"}},
					Inlines: []model.Inline{model.T(t)}})
			}
			if s := TOCTitleSeparator(bl); s != nil {
				d.Children = append(d.Children, s)
			}
			d.Children = append(d.Children, TOCEntries(b, bl, pages, true)...)
			out = append(out, d)
		}
		return out
	}
	nb := *b
	nb.Doc = &model.Doc{Blocks: expand(b.Doc.Blocks)}
	return &nb
}

// tocLabels are the pages the headings with an id start on, as printed.
func (rn *running) tocLabels(l *layout.Layout) map[string]string {
	out := map[string]string{}
	for id, n := range rn.at {
		out[id] = rn.label(l, n)
	}
	return out
}

// settled lays out a document whose page frames or table of contents
// need the pages first, and writes it once they are known: measure
// passes (streamed to nowhere, nothing kept but the numbers: the
// pages, the headings' pages) until what they show stays the same —
// the number of pages ({{pages}}), the headings' pages — then the
// writing pass with those numbers, resident or streaming as chosen.
// The writing pass is one laying out more than the old settling took
// (its last pass was the confirming one, kept whole in memory): what
// it buys is that no pass holds the document, so a settled book
// streams in the same bound as an unsettled one.
// settleMeasure lays a document out in measure passes until the
// numbers they show stay the same, and is the options the writing
// pass is laid out with (the confirming pass's own, when settled):
// settled false when maxPasses were not enough, the entries that kept
// changing in moved.
func settleMeasure(o Options, toc bool, lay func(o Options) (*Result, error)) (Options, bool, []string, error) {
	o.pages = -1 // (a first laying out: no numbers known)
	var moved []string
	for i := 0; i < maxPasses; i++ {
		res, err := lay(o)
		if err != nil {
			return o, false, nil, err
		}
		pages := max(len(res.Pages), 1)
		labels := res.toc
		refs := res.RefPages
		if i > 0 && pages == o.pages && (!toc || maps.Equal(labels, o.toc)) &&
			(len(res.Refs) == 0 || maps.Equal(refs, o.refPages)) &&
			(len(o.anchorPages) == 0 || maps.Equal(res.anchorAt, o.anchorPages)) {
			return o, true, nil, nil
		}
		moved = changed(o.toc, labels)
		o.pages, o.prev, o.toc, o.refPages, o.anchorPages = pages, res.run, labels, refs, res.anchorAt
	}
	return o, false, moved, nil
}

func settled(b *bundle.Bundle, w io.Writer, o Options, toc bool) (*Result, error) {
	o, ok, moved, err := settleMeasure(o, toc, func(o Options) (*Result, error) {
		o.measure = true
		return once(b, io.Discard, o)
	})
	if err != nil {
		return nil, err
	}
	res, err := once(b, w, o)
	if err != nil {
		return nil, err
	}
	if !ok {
		msg := "the page numbers did not settle in " + strconv.Itoa(maxPasses) + " layings out"
		if toc && len(moved) > 0 {
			if len(moved) > 5 {
				moved = append(moved[:5], "…")
			}
			msg = "the table of contents' page numbers did not settle in " + strconv.Itoa(maxPasses) +
				" layings out (an entry's page moving the pages after it): still changing " + strings.Join(moved, ", ") +
				"; the last laying out is printed"
		}
		res.Warnings = append(res.Warnings, Warning{Code: "toc_unsettled", Message: msg})
	}
	return res, nil
}

// changed are the ids whose labels differ between a and b, sorted.
func changed(a, b map[string]string) []string {
	var out []string
	for k, v := range b {
		if a[k] != v {
			out = append(out, k)
		}
	}
	for k := range a {
		if _, ok := b[k]; !ok {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}
