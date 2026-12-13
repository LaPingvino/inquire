// Package mdtext reads and writes InQuire's content layer spelled as
// Markdown: the twin of package djot (docs/DESIGN.md §3.7). Everything
// a .dj says, a .md says too, with pandoc's extensions (attributes,
// fenced divs, footnotes, pipe tables, ~sub~ and ^sup^, raw blocks,
// $math$) and InQuire's own (CriticMarkup, {{fields}}, attribute lines
// over a block). The reader is goldmark (CommonMark), so a Markdown file
// written elsewhere reads as it should; Parse keeps each top-level
// block's byte range, so an edit replaces those bytes only.
package mdtext

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"

	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/model"
)

// Options are how Markdown is read.
type Options struct {
	// Slides makes an HTML comment a speaker note (::: notes), as
	// pandoc and Marp do; a Marp directive comment stays raw HTML.
	Slides bool
}

// Parse reads Markdown content text (front matter cut off) into blocks;
// top-level blocks keep their byte ranges in src, as djot.Parse's do.
func Parse(src string, opt Options) *model.Doc {
	p := prepass(src)
	d := &model.Doc{Blocks: p.convert(src, opt.Slides)}
	djot.AssignAutoIDs(d)
	return d
}

// UsesSlides reports whether Markdown uses slide conventions (pauses,
// ::: notes, ::: incremental, ::: columns, {.incremental}): pandoc reads
// such a file as a deck.
func UsesSlides(src string) bool {
	p := prepass(src)
	if p.slides {
		return true
	}
	for _, l := range strings.Split(src, "\n") {
		if t := strings.TrimSpace(l); strings.HasPrefix(t, "{") && strings.Contains(t, ".incremental") {
			if a, format, n, ok := djot.ParseAttr(t); ok && format == "" && n == len(t) && a.HasClass("incremental") {
				return true
			}
		}
	}
	return false
}

// A marker is a line the prepass took out of the Markdown (a fenced
// div's fence, a pause) and replaced by a placeholder paragraph.
type marker struct {
	kind       string // "open", "close", "pause"
	attr       model.Attr
	start, end int // the line in the source, without its newline
}

// piece says that text[out:out+n] is src[src:src+n].
type piece struct{ out, src, n int }

type prepared struct {
	text    string
	markers []marker
	pieces  []piece
	slides  bool // slide conventions seen
}

var (
	divLine   = regexp.MustCompile(`^ {0,3}(:{3,})[ \t]*(?:([\p{L}\p{N}_-]+)[ \t]*)?(\{.*\})?[ \t]*$`)
	pauseLine = regexp.MustCompile(`^ {0,3}\. \. \.[ \t]*$`)
	fenceLine = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")
	markRE    = regexp.MustCompile(`^QUIREMARK(\d+)Q$`)
)

var slideDivs = map[string]bool{"notes": true, "incremental": true, "nonincremental": true, "columns": true, "column": true}

// prepass replaces the lines goldmark does not know (fenced divs'
// fences, pauses) by placeholder paragraphs, outside code, and keeps a
// map from the text it makes back to the source.
func prepass(src string) *prepared {
	p := &prepared{}
	var out strings.Builder
	fence := ""
	depth := 0
	off := 0
	var notes []string
	mark := func(m marker) {
		p.pieces = append(p.pieces, piece{out.Len(), m.start, 0})
		fmt.Fprintf(&out, "\nQUIREMARK%dQ\n\n", len(p.markers))
		p.markers = append(p.markers, m)
	}
	keep := func(l string) {
		p.pieces = append(p.pieces, piece{out.Len(), off, len(l)})
		out.WriteString(l)
	}
	for _, l := range strings.SplitAfter(src, "\n") {
		t := strings.TrimRight(l, "\r\n")
		at := off
		switch m := divLine.FindStringSubmatch(t); {
		case fence != "":
			if strings.HasPrefix(strings.TrimSpace(t), fence) && strings.Trim(strings.TrimSpace(t), fence[:1]) == "" {
				fence = ""
			}
			keep(l)
		case fenceLine.MatchString(t):
			fence = fenceLine.FindStringSubmatch(t)[1]
			keep(l)
		case m != nil && m[2] == "" && m[3] == "" && depth > 0:
			depth--
			mark(marker{kind: "close", start: at, end: at + len(t)})
		case m != nil && (m[2] != "" || m[3] != ""):
			if a, ok := divAttr(m[2], m[3]); ok {
				depth++
				p.slides = p.slides || slideDivs[a.Style()]
				mark(marker{kind: "open", attr: a, start: at, end: at + len(t)})
			} else {
				keep(l)
			}
		case pauseLine.MatchString(t):
			p.slides = true
			mark(marker{kind: "pause", start: at, end: at + len(t)})
		default:
			if m := noteDefRE.FindStringSubmatch(t); m != nil {
				notes = append(notes, m[1])
			}
			keep(l)
		}
		off += len(l)
	}
	for ; depth > 0; depth-- {
		mark(marker{kind: "close", start: len(src), end: len(src)})
	}
	if len(notes) > 0 { // goldmark drops a note nothing refers to; Djot keeps it
		out.WriteString("\n\n" + noteRefsLine)
		for _, l := range notes {
			out.WriteString("[^" + l + "]")
		}
		out.WriteString("\n")
	}
	p.text = out.String()
	return p
}

// noteRefsLine starts the paragraph the prepass adds after the text: a
// reference to every note, so that goldmark keeps them all.
const noteRefsLine = "QUIRENOTEREFS "

var noteDefRE = regexp.MustCompile(`^ {0,3}\[\^([^\]\s]+)\]:`)

// srcAt is the source offset of the prepared text's offset off.
func (p *prepared) srcAt(off int) int {
	i := sort.Search(len(p.pieces), func(i int) bool { return p.pieces[i].out > off }) - 1
	if i < 0 {
		return 0
	}
	pc := p.pieces[i]
	if off < pc.out+pc.n {
		return pc.src + off - pc.out
	}
	return pc.src + pc.n
}

// divAttr is a fenced div's opening: `::: name {attrs}` or `::: {attrs}`.
func divAttr(name, attrs string) (model.Attr, bool) {
	var a model.Attr
	if attrs != "" {
		x, format, n, ok := djot.ParseAttr(attrs)
		if !ok || format != "" || n != len(attrs) {
			return a, false
		}
		a = x
	}
	if name != "" {
		a.Classes = append([]string{name}, a.Classes...)
	}
	return a, true
}

func newParser() goldmark.Markdown {
	return goldmark.New(
		goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.Footnote),
		goldmark.WithParserOptions(parser.WithInlineParsers(
			util.Prioritized(braceParser{}, 90),
			util.Prioritized(spanOpenParser{}, 150),
			util.Prioritized(mathParser{}, 95),
			util.Prioritized(subSupParser{}, 450))),
	)
}

// pendingAttr is the kind of a paragraph that is only an attribute
// line: its attributes go to the block after it.
const pendingAttr model.Kind = -1

// top is a top-level block being built, with where it starts in the
// source (and ends, when known).
type top struct {
	b          *model.Block
	start, end int
}

// convert parses the prepared text and builds the blocks, nesting divs
// at the markers; top-level blocks get their source ranges.
//
//nolint:gocyclo,funlen // the markers and the positions
func (p *prepared) convert(src string, slides bool) []*model.Block {
	prep := []byte(p.text)
	pc := parser.NewContext()
	gm := newParser()
	doc := gm.Parser().Parse(text.NewReader(prep), parser.WithContext(pc))
	c := &conv{src: prep, slides: slides, notes: map[int]string{}, md: gm, pc: pc}
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if fn, ok := n.(*east.Footnote); ok && entering {
			c.notes[fn.Index] = string(fn.Ref)
		}
		return ast.WalkContinue, nil
	})
	type frame struct {
		div   *model.Block
		start int
		out   []*model.Block
	}
	var tops []top
	var bounds []int // where each top-level thing starts in src
	stack := []*frame{{}}
	var pending *model.Attr
	pendingStart := -1
	add := func(start int, bs ...*model.Block) {
		f := stack[len(stack)-1]
		for _, b := range bs {
			if b.Kind == pendingAttr {
				a := b.Attr
				if pending != nil {
					a = mergeAttr(*pending, a)
				} else if len(stack) == 1 {
					pendingStart = start
				}
				pending = &a
				continue
			}
			if pending != nil {
				b.Attr = mergeAttr(*pending, b.Attr)
				pending = nil
				if len(stack) == 1 && pendingStart >= 0 {
					start = pendingStart
				}
			}
			pendingStart = -1
			if b.Kind == model.Code || b.Kind == model.Diagram {
				model.LiftDiagram(b)
			}
			if b.Kind == model.List && b.Ordered {
				listLook(b)
			}
			if len(stack) == 1 {
				tops = append(tops, top{b, start, -1})
			} else {
				f.out = append(f.out, b)
			}
		}
	}
	closeDiv := func(end int) {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		f.div.Children = f.out
		model.LiftDiagram(f.div) // ::: {.diagram spec="…"}
		if len(stack) == 1 {
			tops = append(tops, top{f.div, f.start, end})
		} else {
			stack[len(stack)-1].out = append(stack[len(stack)-1].out, f.div)
		}
	}
	lineStart := func(off int) int {
		for off > 0 && src[off-1] != '\n' {
			off--
		}
		return off
	}
	var prev ast.Node
	visit := func(n ast.Node) {
		if m, ok := p.markerOf(n, prep); ok {
			bounds = append(bounds, m.start)
			switch m.kind {
			case "open":
				d := &model.Block{Kind: model.Div, Attr: m.attr}
				start := m.start
				if pending != nil {
					d.Attr = mergeAttr(*pending, d.Attr)
					pending = nil
					if len(stack) == 1 && pendingStart >= 0 {
						start = pendingStart
					}
				}
				pendingStart = -1
				stack = append(stack, &frame{div: d, start: start})
			case "close":
				if len(stack) > 1 {
					closeDiv(m.end)
				}
			case "pause":
				add(m.start, &model.Block{Kind: model.Pause})
				if len(stack) == 1 {
					tops[len(tops)-1].end = m.end
				}
			}
			return
		}
		start := lineStart(p.srcAt(max(firstPos(n), 0)))
		if _, ok := n.(*east.Table); ok && prev != nil && prev.Kind() == ast.KindParagraph && firstPos(prev) == firstPos(n) {
			// a table under a paragraph's lines: it starts after them
			ls := prev.Lines()
			start = lineStart(p.srcAt(ls.At(ls.Len()-1).Stop - 1))
			if i := strings.IndexByte(src[start:], '\n'); i >= 0 {
				start += i + 1
			}
		}
		prev = n
		bs := c.block(n)
		if len(bs) == 0 {
			bounds = append(bounds, start) // nothing came of it: it ends the block before
		}
		add(start, bs...)
	}
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		if para, ok := n.(*ast.Paragraph); ok && para.Lines().Len() == 1 {
			if seg := para.Lines().At(0); strings.HasPrefix(string(seg.Value(prep)), noteRefsLine) {
				continue
			}
		}
		if fl, ok := n.(*east.FootnoteList); ok {
			for f := fl.FirstChild(); f != nil; f = f.NextSibling() {
				visit(f)
			}
			continue
		}
		visit(n)
	}
	for len(stack) > 1 {
		closeDiv(len(src))
	}
	sort.SliceStable(tops, func(i, j int) bool { return tops[i].start < tops[j].start })
	for _, t := range tops {
		bounds = append(bounds, t.start)
	}
	sort.Ints(bounds)
	out := make([]*model.Block, len(tops))
	for i, t := range tops {
		end := t.end
		if end < 0 {
			next := len(src)
			if k := sort.SearchInts(bounds, t.start+1); k < len(bounds) {
				next = bounds[k]
			}
			end = blockEnd(src, t.start, next)
		}
		t.b.Src = model.Range{Start: t.start, End: max(end, t.start)}
		out[i] = t.b
	}
	model.Walk(out, func(b, _ *model.Block) bool { // the tables' dashes' widths, where no attribute gives others
		if w, ok := c.dashCols[b]; ok && !b.Attr.Has("columns") {
			b.Attr.Set("columns", w)
		}
		return true
	})
	finish(out)
	return out
}

var refDefRE = regexp.MustCompile(`^ {0,3}\[[^\]]+\]:`)

// blockEnd is where a block starting at start ends, given where the
// next one starts: before the blank lines, and before link reference
// definitions after a blank line (they leave no block).
func blockEnd(src string, start, next int) int {
	s := strings.TrimRight(src[start:next], " \t\r\n")
	lines := strings.Split(s, "\n")
	i := len(lines)
	for i > 0 && strings.TrimSpace(lines[i-1]) != "" {
		i--
	}
	if i > 0 { // the last chunk after a blank line: only definitions?
		defs := true
		for _, l := range lines[i:] {
			defs = defs && refDefRE.MatchString(l)
		}
		if defs {
			s = strings.TrimRight(strings.Join(lines[:i], "\n"), " \t\r\n")
		}
	}
	return start + len(s)
}

// firstPos is where a node starts in the text parsed (-1: unknown).
func firstPos(n ast.Node) int {
	p := n.Pos()
	if n.Type() == ast.TypeBlock && n.Lines().Len() > 0 { // a setext heading's Pos is its underline
		if l := n.Lines().At(0).Start; p < 0 || l < p {
			p = l
		}
	}
	if p >= 0 {
		return p
	}
	if t, ok := n.(*ast.Text); ok {
		return t.Segment.Start
	}
	for k := n.FirstChild(); k != nil; k = k.NextSibling() {
		if p := firstPos(k); p >= 0 {
			return p
		}
	}
	return -1
}

func (p *prepared) markerOf(n ast.Node, src []byte) (marker, bool) {
	para, ok := n.(*ast.Paragraph)
	if !ok || para.Lines().Len() != 1 {
		return marker{}, false
	}
	seg := para.Lines().At(0)
	m := markRE.FindStringSubmatch(strings.TrimSpace(string(seg.Value(src))))
	if m == nil {
		return marker{}, false
	}
	i, _ := strconv.Atoi(m[1])
	if i >= len(p.markers) {
		return marker{}, false
	}
	return p.markers[i], true
}

// mergeAttr adds b's attributes to a's (b's id and values win).
func mergeAttr(a, b model.Attr) model.Attr {
	out := model.Attr{Classes: append(append([]string{}, a.Classes...), b.Classes...), ID: a.ID, KV: append([]model.KV{}, a.KV...)}
	if b.ID != "" {
		out.ID = b.ID
	}
	for _, kv := range b.KV {
		out.Set(kv.Key, kv.Value)
	}
	return out
}
