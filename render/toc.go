package render

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"slices"
	"sync"
	"io"
	"maps"
	"math"
	"sort"
	"strconv"
	"strings"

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
// linked to it, a right tab at the column's edge with the leader asked,
// and the page's number as printed (a part's number form, roman in the
// front matter).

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
	for _, h := range model.TOCHeadings(r.b.Doc.Blocks, t) {
		lv := min(max(h.Level, 1), 6)
		look := r.look(&model.Block{}, "TOC"+strconv.Itoa(lv))
		look.Tabs = append(look.Tabs, typeset.TabStop{Pos: max(width-look.IndentLeft, 0), Align: "right", Leader: t.Leader})
		look.IndentRight = 0 // (the number at the column's edge)
		id := h.ID()
		spans := r.spans(entryText(r.labelled(h)))
		for i := range spans {
			spans[i].Link = "#" + id
		}
		label, ok := r.o.toc[id]
		if !ok {
			label = placeholder
		}
		spans = append(spans, typeset.Span{Text: "\t"}, typeset.Span{Text: label, Link: "#" + id})
		out = append(out, &typeset.Block{Kind: typeset.Para, Spans: spans, Look: look})
		if sub := h.Attr.Get("toc-subtitle"); sub != "" {
			sl := r.look(&model.Block{}, "TOCSubtitle")
			sl.IndentLeft += look.IndentLeft
			out = append(out, &typeset.Block{Kind: typeset.Para, Spans: r.spans(entryText(djot.ParseInlines(sub))), Look: sl})
		}
	}
	r.hasTOC = true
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
// from the text's edge, as Word does); a subtitle (toc-subtitle=) under
// its entry in TOCSubtitle.
func TOCEntries(b *bundle.Bundle, toc *model.Block, pages map[string]string, fromIndent bool) []*model.Block {
	t := model.TOCOf(toc)
	width := TextWidth(b)
	nums := b.Numbers()
	var out []*model.Block
	for _, h := range model.TOCHeadings(b.Doc.Blocks, t) {
		st := "TOC" + strconv.Itoa(min(max(h.Level, 1), 6))
		indent := 0.0
		if l := b.Styles.Resolve(style.Paragraph, st).IndentLeft; l != nil {
			indent = l.Pt()
		}
		text := entryText(h.Inlines)
		if l := nums.Labels[h]; l != "" {
			text = append([]model.Inline{model.T(l + " ")}, text...)
		}
		if pages == nil { // (a format without pages: the headings' text alone)
			out = append(out, &model.Block{Kind: model.Para, Attr: model.Attr{Classes: []string{st}},
				Inlines: []model.Inline{{Kind: model.Link, URL: "#" + h.ID(), Children: text}}})
			out = append(out, subtitle(h, indent)...)
			continue
		}
		ins := []model.Inline{{Kind: model.Link, URL: "#" + h.ID(), Children: append(text, model.T("\t"+pages[h.ID()]))}}
		pos := width
		if fromIndent {
			pos = max(width-indent, 0)
		}
		tabs := strconv.FormatFloat(math.Round(pos*100)/100, 'f', -1, 64) + "pt right"
		if t.Leader != "" {
			tabs += " " + t.Leader
		}
		out = append(out, &model.Block{Kind: model.Para, Attr: model.Attr{Classes: []string{st}, KV: []model.KV{{Key: "tabs", Value: tabs}}},
			Inlines: ins})
		out = append(out, subtitle(h, indent)...)
	}
	return out
}

// subtitle is a heading's toc-subtitle as a paragraph at its entry's
// indent (none when it has none).
func subtitle(h *model.Block, indent float64) []*model.Block {
	sub := h.Attr.Get("toc-subtitle")
	if sub == "" {
		return nil
	}
	return []*model.Block{{Kind: model.Para, Attr: model.Attr{Classes: []string{"TOCSubtitle"},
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

// pass is one laying out of a document with what earlier ones found: its
// result and its PDF.
type pass func(o Options) (*Result, []byte, error)

// settle lays a document out until what its page frames and table of
// contents show stays the same: the number of pages ({{pages}}), the
// headings' pages. The last pass is the one used; settled false when
// maxPasses were not enough (the entries that kept changing in moved).
func settle(o Options, toc bool, lay pass) (res *Result, pdf []byte, settled bool, moved []string, err error) {
	o.pages = -1 // (a first laying out: no numbers known)
	for i := 0; i < maxPasses; i++ {
		res, pdf, err = lay(o)
		if err != nil {
			return nil, nil, false, nil, err
		}
		pages := max(len(res.Pages), 1)
		labels := res.toc
		if i > 0 && pages == o.pages && (!toc || maps.Equal(labels, o.toc)) {
			return res, pdf, true, nil, nil
		}
		moved = changed(o.toc, labels)
		o.pages, o.prev, o.toc = pages, res.run, labels
	}
	return res, pdf, false, moved, nil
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

// settled lays out a document whose page frames or table of contents
// need the pages first, and writes the last pass.
func settled(b *bundle.Bundle, w io.Writer, o Options, toc bool) (*Result, error) {
	res, pdf, ok, moved, err := settle(o, toc, func(o Options) (*Result, []byte, error) {
		var buf bytes.Buffer
		res, err := once(b, &buf, o)
		if err != nil {
			return nil, nil, err
		}
		return res, buf.Bytes(), nil
	})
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
	if _, err := w.Write(pdf); err != nil {
		return nil, err
	}
	return res, nil
}
