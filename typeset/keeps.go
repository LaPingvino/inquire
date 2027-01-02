// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package typeset

import (
	"fmt"
	"slices"
	"strings"
)

// Keeping text together (docs/DESIGN.md §4.1): a paragraph leaves no
// fewer than its orphans' lines at a page's foot and its widows' at the
// next page's top; a block kept with the next one goes to the page of
// that block's first lines (a heading, by default); a block kept
// together goes on one page whole when it fits on one, else it is split
// and the Doc's Warn is told (keep_too_tall).

// defaultLines is the fewest lines left alone when a look does not say.
const defaultLines = 2

// widowsOf and orphansOf are a look's least lines at a page's top and
// foot (0: the default, 2; 1: no control).
func widowsOf(l *Look) int {
	if l == nil || l.Widows <= 0 {
		return defaultLines
	}
	return l.Widows
}

func orphansOf(l *Look) int {
	if l == nil || l.Orphans <= 0 {
		return defaultLines
	}
	return l.Orphans
}

// keptWithNext reports whether a block goes to the page of what follows
// it: its look says so; a heading without a look does.
func keptWithNext(b *Block) bool {
	if b.Look == nil {
		return b.Kind == Heading
	}
	return b.Look.KeepWithNext
}

// following are up to n blocks after the one being laid out, at its
// level and then at its containers' (afterStack).
func (p *pdfWriter) following(n int) []*Block {
	var out []*Block
	for i := len(p.afterStack) - 1; i >= 0 && len(out) < n; i-- {
		for _, b := range p.afterStack[i] {
			if len(out) == n {
				break
			}
			out = append(out, b)
		}
	}
	return out
}

// eachBlock lays out a row of blocks, each knowing the ones after it.
func (p *pdfWriter) eachBlock(bs []*Block, lay func(i int, b *Block)) {
	p.afterStack = append(p.afterStack, nil)
	top := len(p.afterStack) - 1
	defer func() { p.afterStack = p.afterStack[:top] }()
	for i, b := range bs {
		p.afterStack[top] = bs[i+1:]
		lay(i, b)
	}
}

// measured is blocks laid out without drawing: their lines, and the
// number of lines up to the end of each block.
type measured struct {
	lines []footLine
	ends  []int
}

// height is the height of lines [from, to): their gaps between them,
// with the notes the lines bring to the page's foot.
func (p *pdfWriter) height(lines []footLine, from, to int) float64 {
	h := 0.0
	var refs []*note
	for i := from; i < to && i < len(lines); i++ {
		if i > from {
			h += lines[i].gap
		}
		h += max(lines[i].h, lines[i].reach)
		refs = append(refs, lines[i].refs...)
	}
	if news := p.newNotes(refs, nil); len(news) > 0 {
		h += p.notesRoom(news)
	}
	return h
}

// measure lays blocks out as the text would have them where it has got
// to, collecting their lines (as a note's are) instead of drawing them:
// nothing is drawn, tagged, numbered or told.
func (p *pdfWriter) measure(bs []*Block, indent float64, quoted bool) measured {
	var lines []footLine
	var refs []*note
	saved := struct {
		collect   *[]footLine
		collected *[]*note
		gap       float64
		decor     []func(float64, bool)
		tail      float64
		measuring bool
		mark      string
		stack     [][]*Block
		lang      string
		boxes     []string
	}{p.collect, p.collected, p.gapNext, p.decor, p.tailKeep, p.measuring, p.mark, p.afterStack, p.lang, p.boxes}
	p.collect, p.collected, p.gapNext, p.decor, p.tailKeep, p.measuring, p.mark = &lines, &refs, 0, nil, 0, true, ""
	p.afterStack = nil
	was := p.tag.SetStruct(nil)
	art := p.tag.Artifacts(true)
	var m measured
	for i, b := range bs {
		p.block(b, indent, quoted, i == 0)
		m.ends = append(m.ends, len(lines))
	}
	p.tag.Artifacts(art)
	p.tag.SetStruct(was)
	p.collect, p.collected, p.gapNext, p.decor, p.tailKeep, p.measuring, p.mark = saved.collect, saved.collected, saved.gap,
		saved.decor, saved.tail, saved.measuring, saved.mark
	p.afterStack, p.lang, p.boxes = saved.stack, saved.lang, saved.boxes
	m.lines = lines
	return m
}

// textLines counts non-padding lines in ls: box border/padding strips
// are emitted as lines for height but are not lines of text.
func textLines(ls []footLine) int {
	n := 0
	for _, l := range ls {
		if !l.pad {
			n++
		}
	}
	return n
}

// headLines is how many of a block's measured lines ls must go with what
// is kept with it: all of a block kept together or too short to break
// (fewer text lines than its orphans and widows), else through its
// orphans' text lines (not counting box padding strips as text lines).
func headLines(b *Block, ls []footLine) int {
	switch b.Kind {
	case Para, Heading, Group:
		if b.Look != nil && b.Look.KeepTogether || b.Kind != Group && textLines(ls) < orphansOf(b.Look)+widowsOf(b.Look) {
			return len(ls)
		}
	}
	want := orphansOf(b.Look) // a list's, a table's, a div's first lines
	if b.Kind == Group && len(b.Children) > 0 && b.Children[0].Kind == Para {
		want = max(want, orphansOf(b.Children[0].Look))
	}
	got := 0
	for i, l := range ls {
		if !l.pad {
			got++
			if got == want {
				return i + 1
			}
		}
	}
	return len(ls)
}

// frameRoom is the most a frame of the page holds: what a block must fit
// in to be kept on one page.
func (p *pdfWriter) frameRoom() float64 { return p.columnOf().H }

// keptLines is where the lines that go with row[0] end: along the row
// while a block does not break and is kept with the next, the last
// one's first lines; more: the row ran out before that was known.
func keptLines(row []*Block, m measured, absorb bool) (end int, more bool) {
	end = m.ends[0]
	for i := 1; i < len(row) && keptWithNext(row[i-1]); i++ {
		if row[i].Look != nil && (row[i].Look.Break != BreakNone || row[i].Look.Master != "") {
			if !absorb { // a break between: nothing to keep with
				return end, false
			}
			absorb = false // the break was taken before the row (pullBreak)
		}
		from, to := m.ends[i-1], m.ends[i]
		ls := m.lines[from:to]
		if !unbreakable(row[i], ls) || !keptWithNext(row[i]) {
			return from + headLines(row[i], ls), false
		}
		end = to
		if i == len(row)-1 {
			return end, true
		}
	}
	return end, false
}

// unbreakable reports whether a block of measured lines ls goes on one
// page whole: kept together, a paragraph or heading with fewer text
// lines than its orphans and widows.
func unbreakable(b *Block, ls []footLine) bool {
	if b.Look != nil && b.Look.KeepTogether {
		return true
	}
	return (b.Kind == Para || b.Kind == Heading) && textLines(ls) < orphansOf(b.Look)+widowsOf(b.Look)
}

// keepAhead, at the start of block b (after its gap), makes the room it
// needs on this page. Kept with the next block, b goes with that block's
// first lines (its orphans; all of a block that does not break, and so
// on along a row of blocks kept with the next): b whole when b does not
// break itself, else its last lines (tailKeep: flowHanging keeps its
// widows with them), as word processors keep with next. Kept together,
// b goes whole on the page when it fits on one; taller than a page, it
// is split, and said.
func (p *pdfWriter) keepAhead(b *Block, indent float64, quoted bool) {
	if p.collect != nil || p.fixed {
		return
	}
	together := b.Look != nil && b.Look.KeepTogether
	if !together && !keptWithNext(b) {
		return
	}
	var m measured
	var row []*Block
	whole, end, room := false, 0, p.frameRoom()
	for n := 1; ; n *= 2 { // b and the blocks after it, as many as it goes with
		row = []*Block{b}
		if keptWithNext(b) {
			row = append(row, p.following(n)...)
		}
		m = p.measure(row, indent, quoted)
		var more bool
		end, more = keptLines(row, m, p.absorbBreak && len(p.afterStack) <= p.absorbAt)
		if !more || n >= 8 || len(row) < n+1 {
			break
		}
	}
	whole = unbreakable(b, m.lines[:m.ends[0]])
	if together {
		if h := p.height(m.lines, 0, m.ends[0]); h > room+0.01 && b.Look.KeepSoft {
			whole = false
		} else if h > room+0.01 {
			p.doc.warn("keep_too_tall", fmt.Sprintf(
				"page %d: %q is kept together but is taller than a page (%.0fpt; a page holds %.0fpt): it is split",
				p.textPage(), firstWords(b), h, room))
			whole = false
		}
	}
	if whole {
		if h := p.height(m.lines, 0, end); h <= room+0.01 {
			p.keep(h)
			return
		}
		p.keep(p.height(m.lines, 0, m.ends[0])) // b alone, at least
	}
	if (b.Kind == Para || b.Kind == Heading) && end > m.ends[0] { // b's last lines with what follows
		p.tailKeep = m.lines[m.ends[0]].gap + p.height(m.lines, m.ends[0], end)
	}
}

// firstWords are the first words of a block's text, for a message.
func firstWords(b *Block) string {
	var s strings.Builder
	var walk func(b *Block)
	walk = func(b *Block) {
		for _, sp := range b.Spans {
			s.WriteString(sp.Text)
		}
		for _, c := range b.Children {
			if s.Len() > 40 {
				return
			}
			walk(c)
			s.WriteString(" ")
		}
	}
	walk(b)
	w := strings.Fields(s.String())
	if len(w) > 6 {
		w = append(w[:6], "…")
	}
	return strings.Join(w, " ")
}

// keepLines, before line i of a paragraph's lines (heights hs, the
// notes they refer to in refs), keeps the lines that must go together
// on one page: its first orphans lines, its last widows lines with
// what follows (tail), the whole paragraph when it is too short to break
// so; a page break can then fall only where both are left.
func (p *pdfWriter) keepLines(i int, hs []float64, lineRefs [][]*note, orphans, widows int, tail float64) {
	n := len(hs)
	span := func(from, to int, extra float64) float64 {
		h := extra
		var refs []*note
		for k := from; k < to; k++ {
			h += hs[k]
			refs = append(refs, lineRefs[k]...)
		}
		if news := p.newNotes(refs, nil); len(news) > 0 && !slices.ContainsFunc(news, func(nt *note) bool { return nt.placed }) {
			h += p.notesRoom(news)
		}
		return h
	}
	if n < orphans+widows {
		if i == 0 && (n > 1 || tail > 0) {
			p.keep(span(0, n, tail))
		}
		return
	}
	switch i {
	case 0:
		if orphans > 1 {
			p.keep(span(0, orphans, 0))
		}
	case n - widows:
		if widows > 1 || tail > 0 {
			p.keep(span(n-widows, n, tail))
		}
	}
}
