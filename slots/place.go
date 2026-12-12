package slots

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/render"
	"github.com/LaPingvino/inquire/style"
)

// Reference is a PDF of the sample's layout, filled (the reference
// language), as read with its geometry: per page its lines in reading
// order and its pictures, in points from the page's top left.
type Reference struct {
	Pages []RefPage
}

// RefPage is a page of a reference.
type RefPage struct {
	N        int // from 1
	W, H     float64
	Lines    []RefLine
	Pictures []RefPicture
}

// RefLine is a line of a reference: its box, its runs; Artifact: no
// part of the text (a tagged PDF's running head, page number).
type RefLine struct {
	X0, Y0, X1, Y1 float64
	Runs           []RefRun
	Artifact       bool
	// page is the line's page's number (0: not known)
	page int
}

// RefRun is text printed in one go, in one look.
type RefRun struct {
	X0, X1       float64
	Text         string
	Size         float64
	Bold, Italic bool
}

// RefPicture is a picture drawn on a page: its box and file.
type RefPicture struct {
	X0, Y0, X1, Y1 float64
	Data           []byte
	Ext            string // ".png", ".jpg"
	Artifact       bool
}

// Text is the line's text.
func (l RefLine) Text() string {
	var parts []string
	for _, r := range l.Runs {
		if t := strings.TrimSpace(r.Text); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, " ")
}

func (l RefLine) size() float64 {
	s := 0.0
	for _, r := range l.Runs {
		s = math.Max(s, r.Size)
	}
	if s == 0 {
		s = l.Y1 - l.Y0
	}
	return s
}

// bold reports whether most of the line's letters are bold.
func (l RefLine) bold() bool {
	b, n := 0, 0
	for _, r := range l.Runs {
		k := utf8.RuneCountInString(strings.TrimSpace(r.Text))
		n += k
		if r.Bold {
			b += k
		}
	}
	return n > 0 && 2*b > n
}

// PlaceReport is what filling by place found: which PDF text went to
// which slot, the slots it had no text for, and the PDF's text that
// landed in no slot.
type PlaceReport struct {
	Matched []PlaceMatch `json:"matched"`
	// Empty are the slots no PDF text went to
	Empty []string `json:"empty,omitempty"`
	// Unplaced are the PDF's lines that went to no slot (page: text);
	// Own are those that are the sample's own text (not filler), and
	// Running the running heads and feet
	Unplaced []string `json:"unplaced,omitempty"`
	Own      []string `json:"own,omitempty"`
	// Dropped are the PDF's lines that stand where the sample has its own
	// text and say something else: not in the result (the sample's text
	// stays), so said apart from Own (page: text, and the sample's)
	Dropped []string `json:"dropped,omitempty"`
	Running []string `json:"running,omitempty"`
	Notes   []string `json:"notes,omitempty"`
}

// Lost is what of the PDF is not in the result: its lines in no slot,
// those dropped, its pictures in no slot.
func (r *PlaceReport) Lost() (unplaced, dropped, pictures int) {
	for _, u := range r.Unplaced {
		if strings.HasSuffix(u, ": a picture") {
			pictures++
		} else {
			unplaced++
		}
	}
	return unplaced, len(r.Dropped), pictures
}

// PlaceMatch is a slot given PDF text.
type PlaceMatch struct {
	Slot  string `json:"slot"`
	Pages []int  `json:"pages"`
	Lines int    `json:"lines"`
	Words int    `json:"words"`
}

// item is a piece of the sample's main flow, in reading order: a slot's
// blocks, a table, or the sample's own text.
type item struct {
	slot  *Slot           // nil: the sample's own
	run   []*Slot         // the slots of its run, slot first (one item: its lines dealt out over them)
	own   string          // the sample's own text there
	words map[string]bool // own's words
	block string          // its (first) block's id
	table *model.Block
	look  lookSum
	boxes []render.Box
	empty bool // the sample has no text there (a fill-in line, a picture)
	lines []int
}

// lookSum is the size and weight text in a place is expected in.
type lookSum struct {
	size float64
	bold bool
}

// FromPDF makes the content a filled reference PDF gives the sample's
// slots: each slot the PDF's text where the slot is in the sample's
// layout, its lines joined into paragraphs (hyphens at line ends undone)
// as the slot's role has them, each block marked {slot=id}. The main
// flow is matched in reading order, by the text's look (size, weight),
// where it stands across the page and how many lines it takes, not by
// exact coordinates (the PDF may come from another program, its lines
// broken elsewhere); frames by where they stand, running heads and feet
// by the page's margins, pictures in order.
func FromPDF(s *Sample, ref *Reference) (*bundle.Bundle, *PlaceReport) {
	p := &placer{s: s, ref: ref, rep: &PlaceReport{}, taken: map[[2]int]bool{}, out: map[string][]*model.Block{},
		files: map[string][]byte{}}
	p.flat()
	p.running()
	p.frames()
	p.pictures()
	p.flow()
	return p.content(), p.rep
}

type placer struct {
	s     *Sample
	ref   *Reference
	rep   *PlaceReport
	lines []RefLine // all lines, pages in order
	at    [][2]int  // each line's page index and index on it
	taken map[[2]int]bool
	out   map[string][]*model.Block // by slot
	order []string                  // slots in the order filled
	files map[string][]byte
	top   float64 // the main flow's top and bottom on a page (points)
	foot  float64
}

func (p *placer) flat() {
	for pi := range p.ref.Pages {
		pg := &p.ref.Pages[pi]
		pg.Lines = sameBaseline(pg.Lines)
		for li, l := range pg.Lines {
			if strings.TrimSpace(l.Text()) == "" {
				continue
			}
			l.page = pi + 1
			p.lines = append(p.lines, l)
			p.at = append(p.at, [2]int{pi, li})
		}
	}
	p.top, p.foot = math.Inf(1), 0
	running := runningFrames(p.s)
	for _, bx := range p.s.Layout {
		if bx.W > 0 && bx.H > 0 && !running(bx.ID) { // the main flow's: headers and footers stand outside it
			p.top = math.Min(p.top, bx.Y)
			p.foot = math.Max(p.foot, bx.Y+bx.H)
		}
	}
	if p.s.Bundle != nil && !math.IsInf(p.top, 1) {
		// the flow's top is the page's top margin, where its first block
		// stands no lower than: a space kept over that block (at the
		// document's start) is not the margin's
		p.top = math.Min(p.top, render.Margins(p.s.Bundle)[0])
	}
	if math.IsInf(p.top, 1) {
		p.top, p.foot = 72, 0
	}
}

// runningFrames reports whether a layout box's id is a header's or a
// footer's (the frame's, or a block in it).
func runningFrames(s *Sample) func(id string) bool {
	var names []string
	if s.Bundle.Layout != nil {
		for _, lf := range s.Bundle.Layout.AnchoredFrames {
			if lf.Region != "" {
				names = append(names, lf.Name)
			}
		}
	}
	return func(id string) bool {
		for _, n := range names {
			if id == n || strings.HasPrefix(id, n+"-") {
				return true
			}
		}
		return false
	}
}

func (p *placer) page(i int) RefPage { return p.ref.Pages[p.at[i][0]] }

func (p *placer) take(i int) { p.taken[p.at[i]] = true }

func (p *placer) free(i int) bool { return !p.taken[p.at[i]] }

func (p *placer) give(sl *Slot, bs ...*model.Block) {
	if _, ok := p.out[sl.ID]; !ok {
		p.order = append(p.order, sl.ID)
	}
	for _, b := range bs {
		b.Attr.Set("slot", sl.ID)
	}
	p.out[sl.ID] = append(p.out[sl.ID], bs...)
}

// sameBaseline joins lines next to each other in reading order that
// stand on the same baseline, one after the other across the page (a
// tagged PDF's list mark and its item, a table row's cells), into one.
func sameBaseline(ls []RefLine) []RefLine {
	var out []RefLine
	for _, l := range ls {
		if n := len(out); n > 0 {
			last := &out[n-1]
			if math.Abs(last.Y1-l.Y1) < 1 && l.X0 >= last.X1-1 && last.Artifact == l.Artifact {
				last.Runs = append(append([]RefRun(nil), last.Runs...), l.Runs...)
				last.X1 = l.X1
				last.Y0 = math.Min(last.Y0, l.Y0)
				continue
			}
		}
		out = append(out, l)
	}
	return out
}

// running gives the header and footer slots the text in the page's
// margins over and under the main flow (the first page's), and sets
// the rest of it aside: a page's number, a running head, are not text
// of the flow.
func (p *placer) running() {
	var head, foot []int
	for i, l := range p.lines {
		pg := p.page(i)
		foot0 := pg.H - p.top // the bottom margin as the top one
		switch {
		case l.Y1 <= p.top-2:
			head = append(head, i)
		case l.Y0 >= foot0-2:
			foot = append(foot, i)
		case l.Artifact:
			p.take(i) // a decoration (a tab's leader line): no text of the flow
		}
	}
	fill := func(container string, idx []int) {
		var sls []*Slot
		for k := range p.s.Slots {
			if p.s.Slots[k].Container == container {
				sls = append(sls, &p.s.Slots[k])
			}
		}
		first := -1 // the first page with any: its text fills the slots
		var mine []int
		for _, i := range idx {
			p.take(i)
			if pageNumber(p.lines[i].Text()) {
				continue
			}
			if first < 0 {
				first = p.at[i][0]
			}
			if p.at[i][0] == first {
				mine = append(mine, i)
			}
		}
		for k, i := range mine {
			if len(sls) == 0 {
				p.rep.Running = append(p.rep.Running, p.where(i))
				continue
			}
			sl := sls[min(k, len(sls)-1)]
			p.give(sl, paraOf(lineInlines([]RefLine{p.lines[i]}, lookSum{})))
			p.matched(sl.ID, i)
		}
	}
	fill(Header, head)
	fill(Footer, foot)
}

var pageNumberRE = regexp.MustCompile(`^(?i)(page\s+)?[0-9ivxlc]+(\s*(/|of)\s*[0-9]+)?$`)

func pageNumber(t string) bool { return pageNumberRE.MatchString(strings.TrimSpace(t)) }

// frames gives each text box's slots the lines standing inside the
// frame across the page, near where the frame is on it.
func (p *placer) frames() {
	byFrame := map[string][]*Slot{}
	var names []string
	for k := range p.s.Slots {
		sl := &p.s.Slots[k]
		if sl.Container != Frame || len(sl.Boxes) == 0 {
			continue
		}
		if _, ok := byFrame[sl.Frame]; !ok {
			names = append(names, sl.Frame)
		}
		byFrame[sl.Frame] = append(byFrame[sl.Frame], sl)
	}
	for _, name := range names {
		sls := byFrame[name]
		box := union(boxesOf(sls))
		if fb := p.frameBox(name); fb.W > 0 {
			box = fb
		}
		var idx []int
		for i, l := range p.lines {
			if !p.free(i) || p.page(i).N != box.Page {
				continue
			}
			tol := math.Max(box.H, 72)
			if l.X0 >= box.X-8 && l.X1 <= box.X+box.W+8 && l.Y1 >= box.Y-tol && l.Y0 <= box.Y+box.H+tol {
				idx = append(idx, i)
			}
		}
		if len(idx) == 0 {
			continue
		}
		for _, i := range idx {
			p.take(i)
		}
		// the frame's slots in order, its lines dealt out over them by
		// their paragraphs
		for k, bs := range deal(sls, paragraphs(p.linesOf(idx), lookSum{})) {
			if len(bs) > 0 {
				p.give(sls[k], bs...)
			}
		}
		p.matchedAll(sls[0].ID, idx)
	}
}

// frameBox is a frame's box in the sample's layout.
func (p *placer) frameBox(name string) render.Box {
	for _, bx := range p.s.Layout {
		if bx.ID == name {
			return bx
		}
	}
	return render.Box{}
}

// pictures gives the picture slots the PDF's pictures, in order (a
// running head's logo and artifacts left out).
func (p *placer) pictures() {
	var pics []struct {
		page int
		pic  RefPicture
	}
	for _, pg := range p.ref.Pages {
		for _, pic := range pg.Pictures {
			if pic.Artifact || pic.Y1 <= p.top-2 || len(pic.Data) == 0 {
				continue
			}
			pics = append(pics, struct {
				page int
				pic  RefPicture
			}{pg.N, pic})
		}
	}
	k := 0
	for i := range p.s.Slots {
		sl := &p.s.Slots[i]
		if sl.Filler != Picture && sl.Role != RolePicture {
			continue
		}
		if k >= len(pics) {
			break
		}
		pic := pics[k].pic
		k++
		name := fmt.Sprintf("assets/place-%d%s", k, pic.Ext)
		p.files[name] = pic.Data
		img := model.Inline{Kind: model.Image, URL: name}
		p.give(sl, &model.Block{Kind: model.Para, Inlines: []model.Inline{img}})
		p.rep.Matched = append(p.rep.Matched, PlaceMatch{Slot: sl.ID, Pages: []int{pics[k-1].page}})
	}
	for ; k < len(pics); k++ {
		p.rep.Unplaced = append(p.rep.Unplaced, fmt.Sprintf("page %d: a picture", pics[k].page))
	}
}

// flow matches the main flow: the sample's top-level blocks in order
// (slots, tables, its own text) against the PDF's lines left, in
// reading order.
func (p *placer) flow() {
	items := p.items()
	var idx []int
	for i := range p.lines {
		if p.free(i) {
			idx = append(idx, i)
		}
	}
	p.align(items, idx)
	for _, it := range items {
		switch {
		case it.table != nil:
			p.fillTable(it)
		case it.slot != nil && len(it.lines) > 0:
			p.fillRun(it)
		case it.slot == nil:
			for _, i := range it.lines {
				p.own(p.page(i).N, p.lines[i].Text(), it.own)
			}
		}
		for _, i := range it.lines {
			p.take(i)
		}
	}
	for _, i := range idx {
		if p.free(i) {
			p.rep.Unplaced = append(p.rep.Unplaced, p.where(i))
		}
	}
	for k := range p.s.Slots {
		sl := &p.s.Slots[k]
		if _, ok := p.out[sl.ID]; !ok {
			p.rep.Empty = append(p.rep.Empty, sl.ID)
		}
	}
}

// items are the sample's main flow in order.
func (p *placer) items() []*item {
	slotOf := map[string]*Slot{}
	cells := map[string]bool{} // tables with a cell slot
	for k := range p.s.Slots {
		sl := &p.s.Slots[k]
		switch sl.Container {
		case Flow:
			for _, id := range sl.Blocks {
				slotOf[id] = sl
			}
		case Cell:
			t, _, _ := strings.Cut(sl.ID, "/")
			cells[t] = true
		}
	}
	sheet := p.s.Bundle.Styles
	if sheet == nil {
		sheet = style.Default()
	}
	var out []*item
	for _, b := range p.s.Bundle.Doc.Blocks {
		id := b.ID()
		if b.Kind == model.Div || b.Kind == model.Footnote {
			continue // a frame (matched by place), a note
		}
		it := &item{block: id, boxes: p.boxes(id)}
		switch {
		case b.Kind == model.Table && cells[id]:
			it.table = b
		case slotOf[id] != nil:
			sl := slotOf[id]
			if n := len(out); n > 0 && out[n-1].goesOn(sl) {
				out[n-1].boxes = append(out[n-1].boxes, it.boxes...)
				continue
			}
			it.slot, it.run = sl, []*Slot{sl}
		}
		it.empty = strings.TrimSpace(model.BlockText(b)) == "" && b.Kind != model.Table
		if it.slot == nil && it.table == nil {
			it.own = model.BlockText(b)
			it.words = set(strings.ToLower(strings.Join(words(it.own), " ")))
		}
		look := render.Look(sheet, b.Attr.Style())
		if b.Kind == model.Heading {
			look = render.Look(sheet, "Heading"+fmt.Sprint(b.Level))
		}
		it.look = lookSum{size: look.Size, bold: look.Bold != nil && *look.Bold}
		out = append(out, it)
	}
	return out
}

// goesOn reports whether a slot's block goes on in an item: a block of
// its slot, or of the next slot of its run (taken into the item's run).
func (it *item) goesOn(sl *Slot) bool {
	if it.slot == nil || it.slot != sl && (sl.run == 0 || it.slot.run != sl.run) {
		return false
	}
	if it.run[len(it.run)-1] != sl {
		it.run = append(it.run, sl)
	}
	return true
}

func (p *placer) boxes(id string) []render.Box {
	var out []render.Box
	for _, bx := range p.s.Layout {
		if bx.ID == id {
			out = append(out, bx)
		}
	}
	return out
}

// align gives the items the lines in order: each item a run of lines
// next to each other (none, for an item the PDF has no text for),
// lines between them left over, at the least cost (dynamic
// programming): a line's look unlike its item's, a line standing
// outside its item across the page, a number of lines far from what the
// sample's layout takes, a slot left empty, a line left over.
//
//nolint:gocyclo // one dynamic programme
func (p *placer) align(items []*item, idx []int) {
	const maxRun = 120
	n, m := len(items), len(idx)
	inf := math.Inf(1)
	// cost[i][j]: the least cost of items[:i] over lines idx[:j]
	cost := make([][]float64, n+1)
	from := make([][]int, n+1) // the j' the item i-1 started at (-1-j': line j-1 left over)
	for i := range cost {
		cost[i] = make([]float64, m+1)
		from[i] = make([]int, m+1)
		for j := range cost[i] {
			cost[i][j] = inf
		}
	}
	cost[0][0] = 0
	for i := 0; i <= n; i++ {
		for j := 0; j <= m; j++ {
			if cost[i][j] == inf {
				continue
			}
			if j < m { // line j left over
				if c := cost[i][j] + 4; c < cost[i][j+1] {
					cost[i][j+1], from[i][j+1] = c, -1-j
				}
			}
			if i == n {
				continue
			}
			it := items[i]
			// item i takes no lines
			c0 := cost[i][j]
			if !it.empty {
				c0 += 5
			}
			if c0 < cost[i+1][j] {
				cost[i+1][j], from[i+1][j] = c0, j
			}
			if it.empty {
				continue
			}
			want := expectedLines(it)
			sum := 0.0
			for k := j; k < m && k-j < maxRun; k++ {
				sum += lineCost(it, p.lines[idx[k]])
				got := float64(k - j + 1)
				c := cost[i][j] + sum + 0.5*math.Abs(math.Log((got+1)/(want+1)))
				if c < cost[i+1][k+1] {
					cost[i+1][k+1], from[i+1][k+1] = c, j
				}
			}
		}
	}
	// back from the end
	i, j := n, m
	for i > 0 || j > 0 {
		f := from[i][j]
		if f < 0 { // line j-1 left over
			j = -1 - f
			continue
		}
		it := items[i-1]
		for k := f; k < j; k++ {
			it.lines = append(it.lines, idx[k])
		}
		i, j = i-1, f
	}
}

// lineCost is what a line costs in an item: its look unlike the
// item's, its standing outside the item across the page, its text
// unlike the sample's own text there.
func lineCost(it *item, l RefLine) float64 {
	c := 0.0
	if it.look.size > 0 {
		c += 3 * math.Abs(l.size()-it.look.size) / it.look.size
	}
	if l.bold() != it.look.bold {
		c += 0.6
	}
	if it.table == nil && len(it.boxes) > 0 {
		bx := it.boxes[0]
		if l.X0 < bx.X-12 || l.X1 > bx.X+bx.W+12 {
			c += 1
		}
	}
	if len(it.words) > 0 { // the sample's own text: the PDF's says the same there
		ws := words(l.Text())
		other := 0
		for _, w := range ws {
			if !it.words[w] {
				other++
			}
		}
		if len(ws) > 0 {
			c += 3 * float64(other) / float64(len(ws))
		}
	}
	return c
}

// fillRun gives an item's slots its lines: a slot alone all of them,
// a run's slots its paragraphs dealt out in order (each as many as it
// has blocks of filler, the last the rest).
func (p *placer) fillRun(it *item) {
	if len(it.run) < 2 {
		p.give(it.slot, p.blocksFor(it)...)
		p.matchedAll(it.slot.ID, it.lines)
		return
	}
	var paras [][]int
	for _, c := range paraCuts(p.linesOf(it.lines)) {
		paras = append(paras, it.lines[c[0]:c[1]])
	}
	for k, got := range deal(it.run, paras) {
		var idx []int
		for _, ls := range got {
			idx = append(idx, ls...)
		}
		if len(idx) == 0 {
			continue
		}
		one := &item{slot: it.run[k], look: it.look, lines: idx}
		p.give(one.slot, p.blocksFor(one)...)
		p.matchedAll(one.slot.ID, idx)
	}
}

// expectedLines is about how many lines an item takes in the sample.
func expectedLines(it *item) float64 {
	h := 0.0
	for _, bx := range it.boxes {
		h += bx.H
	}
	size := it.look.size
	if size <= 0 {
		size = 11
	}
	return math.Max(1, math.Round(h/(size*1.2)))
}

// fillTable gives a table's cell slots the text of their cells: the
// table's lines cut into its rows at the widest gaps, each run into the
// column it stands in.
func (p *placer) fillTable(it *item) {
	t := it.table
	rows := len(t.Rows)
	if rows == 0 || len(it.lines) == 0 {
		return
	}
	ls := it.lines
	// rows: at the rows-1 widest gaps
	type gap struct {
		at int
		h  float64
	}
	var gaps []gap
	for k := 1; k < len(ls); k++ {
		gaps = append(gaps, gap{k, p.lines[ls[k]].Y0 - p.lines[ls[k-1]].Y1})
	}
	sort.SliceStable(gaps, func(a, b int) bool { return gaps[a].h > gaps[b].h })
	var cuts []int
	for k := 0; k < len(gaps) && k < rows-1; k++ {
		cuts = append(cuts, gaps[k].at)
	}
	sort.Ints(cuts)
	cols := p.pdfColumns(ls, len(t.Rows[0]))
	if cols == nil {
		cols = p.columns(t)
	}
	row, start := 0, 0
	cuts = append(cuts, len(ls))
	for _, end := range cuts {
		if row >= rows {
			break
		}
		cellLines := make([][]RefLine, len(cols))
		for _, li := range ls[start:end] {
			l := p.lines[li]
			for _, r := range l.Runs {
				c := colOf(cols, (r.X0+r.X1)/2)
				cell := &cellLines[c]
				if n := len(*cell); n > 0 && math.Abs((*cell)[n-1].Y0-l.Y0) < 1 {
					(*cell)[n-1].Runs = append((*cell)[n-1].Runs, r)
					(*cell)[n-1].X1 = r.X1
					continue
				}
				*cell = append(*cell, RefLine{X0: r.X0, X1: r.X1, Y0: l.Y0, Y1: l.Y1, Runs: []RefRun{r}})
			}
		}
		for c, cl := range cellLines {
			id := fmt.Sprintf("%s/r%dc%d", it.block, row+1, c+1)
			sl := p.s.Slot(id)
			switch {
			case len(cl) == 0:
			case sl == nil:
				own := ""
				if row < len(t.Rows) && c < len(t.Rows[row]) {
					own = model.PlainText(t.Rows[row][c])
				}
				p.own(p.page(ls[start]).N, joinLines(cl), own)
			default:
				p.give(sl, paraOf(lineInlines(cl, lookSum{})))
				p.rep.Matched = append(p.rep.Matched, PlaceMatch{Slot: id, Pages: []int{p.page(ls[start]).N}, Lines: len(cl),
					Words: len(strings.Fields(joinLines(cl)))})
			}
		}
		row++
		start = end
	}
}

// pdfColumns are a table's n columns' left edges as the PDF has them:
// where its runs start, cut into n groups at the n-1 widest gaps (nil
// when they do not make n).
func (p *placer) pdfColumns(ls []int, n int) []float64 {
	var xs []float64
	for _, i := range ls {
		for _, r := range p.lines[i].Runs {
			xs = append(xs, r.X0)
		}
	}
	sort.Float64s(xs)
	if n < 2 || len(xs) < n {
		return nil
	}
	type gap struct{ at, w float64 }
	var gaps []gap
	for k := 1; k < len(xs); k++ {
		if w := xs[k] - xs[k-1]; w > 6 {
			gaps = append(gaps, gap{xs[k], w})
		}
	}
	if len(gaps) < n-1 {
		return nil
	}
	sort.Slice(gaps, func(a, b int) bool { return gaps[a].w > gaps[b].w })
	cols := []float64{xs[0]}
	for _, g := range gaps[:n-1] {
		cols = append(cols, g.at)
	}
	sort.Float64s(cols)
	return cols
}

// columns are a table's columns' left edges, from its cells' boxes in
// the sample's layout (its first row's).
func (p *placer) columns(t *model.Block) []float64 {
	var xs []float64
	for c := range t.Rows[0] {
		bs := p.boxes(fmt.Sprintf("%s/r1c%d", t.ID(), c+1))
		if len(bs) == 0 {
			return evenColumns(p, t)
		}
		xs = append(xs, bs[0].X)
	}
	return xs
}

func evenColumns(p *placer, t *model.Block) []float64 {
	bs := p.boxes(t.ID())
	n := len(t.Rows[0])
	if len(bs) == 0 || n == 0 {
		return []float64{0}
	}
	var xs []float64
	for c := 0; c < n; c++ {
		xs = append(xs, bs[0].X+bs[0].W*float64(c)/float64(n))
	}
	return xs
}

func colOf(cols []float64, x float64) int {
	c := 0
	for k, left := range cols {
		if x >= left-2 {
			c = k
		}
	}
	return c
}

// blocksFor makes an item's lines the blocks its slot's role takes: a
// heading's (title's, caption's…) one paragraph; a list's items; body
// text's paragraphs.
func (p *placer) blocksFor(it *item) []*model.Block {
	ls := p.linesOf(it.lines)
	switch it.slot.Role {
	case RoleList:
		return []*model.Block{listOf(ls, it.look)}
	case RoleQuote, RolePull:
		return []*model.Block{{Kind: model.Quote, Children: paragraphs(ls, it.look)}}
	case RoleBody, RoleSidebar:
		return paragraphs(ls, it.look)
	case RoleLabel:
		ins := lineInlines(ls, it.look)
		if n := len(ins); n > 0 && ins[n-1].Kind == model.Text {
			ins[n-1].Text = strings.TrimRight(leaderRE.ReplaceAllString(ins[n-1].Text, ""), " ")
		}
		return []*model.Block{paraOf(ins)}
	default:
		return []*model.Block{paraOf(lineInlines(ls, it.look))}
	}
}

// leaderRE is a fill-in line's leader printed as text: underscores or
// dots to the line's end (the sample's label has its own).
var leaderRE = regexp.MustCompile(`\s*(_{3,}|\.{4,}|…{2,})\s*$`)

func (p *placer) linesOf(idx []int) []RefLine {
	out := make([]RefLine, len(idx))
	for k, i := range idx {
		out[k] = p.lines[i]
	}
	return out
}

func paraOf(ins []model.Inline) *model.Block { return &model.Block{Kind: model.Para, Inlines: ins} }

// paragraphs cuts lines into paragraphs where the gap over a line is
// wider than a line's usual, or a line starts further in than the
// others (a first line's indent), or its look changes. A new page goes
// on with the paragraph before it unless its first line starts one: a
// line indented or in another look, or the line before it ended short
// of the measure (the new line's first word would have fitted on it).
// A new column (a line above the one before it on the same page) starts
// a paragraph.
func paragraphs(ls []RefLine, look lookSum) []*model.Block {
	var out []*model.Block
	for _, c := range paraCuts(ls) {
		out = append(out, paraOf(lineInlines(ls[c[0]:c[1]], look)))
	}
	return out
}

// paraCuts are the paragraphs lines make (see paragraphs), as ranges
// of them.
func paraCuts(ls []RefLine) [][2]int {
	if len(ls) == 0 {
		return nil
	}
	var pitches []float64
	left, right := map[int]float64{}, map[int]float64{}
	for k, l := range ls {
		if x, ok := left[l.page]; !ok || l.X0 < x {
			left[l.page] = l.X0
		}
		// not across a page or a column, nor a raised line's step
		if d := l.Y0 - ls[max(k-1, 0)].Y0; k > 0 && l.page == ls[k-1].page && d > 0.5*l.size() {
			pitches = append(pitches, d)
		}
	}
	measure := 0.0 // the widest line's width, on any page: a page's own lines may all be short
	for _, l := range ls {
		measure = math.Max(measure, l.X1-left[l.page])
	}
	for pg, x := range left {
		right[pg] = x + measure
	}
	pitch := quartile(pitches) // a line's pitch: in a few short paragraphs the gaps between them may be half the pitches
	var out [][2]int
	start := 0
	for k := 1; k <= len(ls); k++ {
		if k < len(ls) && !startsPara(ls[k-1], ls[k], left, right, pitch) {
			continue
		}
		out = append(out, [2]int{start, k})
		start = k
	}
	return out
}

// startsPara reports whether a line starts a paragraph after prev (see
// paragraphs); left and right are the lines' edges by page.
func startsPara(prev, l RefLine, left, right map[int]float64, pitch float64) bool {
	d := l.Y0 - prev.Y0
	indented := l.X0 > left[l.page]+6 && prev.X0 <= left[prev.page]+6 && !hyphenated(prev.Text())
	looks := l.bold() != prev.bold() || math.Abs(l.size()-prev.size()) > 0.5
	switch {
	case l.page != prev.page: // a new page
		return indented || looks || !hyphenated(prev.Text()) && endsShort(prev, l, right[prev.page])
	case d < 0: // a new column
		return true
	}
	return pitch > 0 && d > 1.4*pitch || indented || looks
}

// endsShort reports whether a line ended short of the measure (right,
// its column's right edge): the next line's first word, and a space,
// would have fitted after it.
func endsShort(prev, next RefLine, right float64) bool {
	if len(next.Runs) == 0 {
		return false
	}
	r := next.Runs[0]
	text := strings.TrimSpace(r.Text)
	n := utf8.RuneCountInString(text)
	if n == 0 || r.X1 <= r.X0 {
		return false
	}
	char := (r.X1 - r.X0) / float64(n)
	first, _, _ := strings.Cut(text, " ")
	return right-prev.X1 > char*float64(utf8.RuneCountInString(first)+1)
}

var markerRE = regexp.MustCompile(`^\s*(\d{1,3}[.)]|[a-z][.)]|[•‣◦▪●■–\-*])\s+`)

// listOf makes lines a list: an item where a line starts with a mark,
// else where a paragraph starts.
func listOf(ls []RefLine, look lookSum) *model.Block {
	list := &model.Block{Kind: model.List, Marker: "-"}
	var cur []RefLine
	flush := func() {
		if len(cur) > 0 {
			list.Children = append(list.Children, &model.Block{Kind: model.Item, Children: []*model.Block{paraOf(lineInlines(cur, look))}})
		}
		cur = nil
	}
	marked := 0
	for _, l := range ls {
		if markerRE.MatchString(l.Text()) {
			marked++
		}
	}
	if marked == 0 {
		for _, b := range paragraphs(ls, look) {
			list.Children = append(list.Children, &model.Block{Kind: model.Item, Children: []*model.Block{b}})
		}
		return list
	}
	for _, l := range ls {
		if m := markerRE.FindStringSubmatch(l.Text()); m != nil {
			flush()
			if unicode.IsDigit(rune(m[1][0])) {
				list.Ordered, list.Marker, list.Start = true, ".", 1
			}
			l = stripMarker(l, m[1])
		}
		cur = append(cur, l)
	}
	flush()
	return list
}

// stripMarker leaves out a line's list mark: its first mark's worth of
// letters, and the spaces after them.
func stripMarker(l RefLine, mark string) RefLine {
	n := len(strings.TrimSpace(mark))
	runs := append([]RefRun(nil), l.Runs...)
	for len(runs) > 0 {
		t := strings.TrimLeft(runs[0].Text, " ")
		if n >= len(t) {
			n -= len(t)
			runs = runs[1:]
			if n == 0 {
				break
			}
			continue
		}
		runs[0].Text = strings.TrimLeft(t[n:], " ")
		break
	}
	l.Runs = runs
	return l
}

// lineInlines joins lines into a paragraph's inlines: a space between
// lines, none where a line ends in a hyphen the next line's lower-case
// word goes on from (the hyphen left out); text bolder or more slanted
// than the paragraph's own as strong or emphasis.
func lineInlines(ls []RefLine, look lookSum) []model.Inline {
	var ps []piece
	chars, boldN, italN := 0, 0, 0
	for k, l := range ls {
		for ri, r := range l.Runs {
			t := trimRun(r.Text, ri == 0, ri == len(l.Runs)-1)
			if t == "" {
				continue
			}
			n := utf8.RuneCountInString(t)
			chars += n
			boldN += n * b2i(r.Bold)
			italN += n * b2i(r.Italic)
			switch {
			case len(ps) > 0 && ri == 0 && k > 0:
				t = joinLine(&ps[len(ps)-1].text, t)
			case len(ps) > 0 && !strings.HasPrefix(r.Text, " ") && !strings.HasSuffix(ps[len(ps)-1].text, " ") &&
				(ri == 0 || gapBefore(l.Runs, ri)):
				t = " " + t
			}
			ps = append(ps, piece{t, r.Bold, r.Italic})
		}
	}
	return marked(ps, chars > 0 && 2*boldN > chars || look.bold, chars > 0 && 2*italN > chars)
}

// piece is text of a paragraph in a look.
type piece struct {
	text         string
	bold, italic bool
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// trimRun is a run's text without the spaces at its line's ends.
func trimRun(t string, first, last bool) string {
	if first {
		t = strings.TrimLeft(t, " ")
	}
	if last {
		t = strings.TrimRight(t, " ")
	}
	return t
}

// marked makes pieces inlines: bolder or more slanted than the
// paragraph's own (allBold, allItalic) as strong or emphasis.
func marked(ps []piece, allBold, allItalic bool) []model.Inline {
	var out []model.Inline
	for _, pc := range ps {
		lead := pc.text[:len(pc.text)-len(strings.TrimLeft(pc.text, " "))]
		in := model.T(strings.TrimLeft(pc.text, " "))
		if pc.italic && !allItalic {
			in = model.Inline{Kind: model.Emph, Children: []model.Inline{in}}
		}
		if pc.bold && !allBold {
			in = model.Inline{Kind: model.Strong, Children: []model.Inline{in}}
		}
		if lead != "" {
			out = appendInl(out, model.T(lead))
		}
		out = appendInl(out, in)
	}
	return out
}

// joinLine joins a line's first text t to the line before it, which
// ends in prev: a hyphen the next line's lower-case word goes on from
// is left out, a compound broken at its own hyphen (well-Known) kept, a
// soft hyphen left out; else a space between them.
func joinLine(prev *string, t string) string {
	switch {
	case hyphenated(*prev) && startsLower(t):
		*prev = strings.TrimSuffix(strings.TrimSuffix(*prev, "-"), "\u00ad")
	case strings.HasSuffix(*prev, "-") && hyphenated(*prev):
	case strings.HasSuffix(*prev, "\u00ad"):
		*prev = strings.TrimSuffix(*prev, "\u00ad")
	default:
		return " " + t
	}
	return t
}

// gapBefore reports whether a run stands apart from the one before it
// (a word space between them that the runs' texts do not hold).
func gapBefore(rs []RefRun, i int) bool {
	if i == 0 {
		return false
	}
	return rs[i].X0-rs[i-1].X1 > 0.15*math.Max(rs[i].Size, 6)
}

func appendInl(out []model.Inline, in model.Inline) []model.Inline {
	if n := len(out); n > 0 && in.Kind == model.Text && out[n-1].Kind == model.Text {
		out[n-1].Text += in.Text
		return out
	}
	if n := len(out); n > 0 && in.Kind == out[n-1].Kind && in.Kind != model.Text && len(in.Children) == 1 &&
		in.Children[0].Kind == model.Text && len(out[n-1].Children) > 0 {
		last := &out[n-1].Children[len(out[n-1].Children)-1]
		if last.Kind == model.Text {
			last.Text += in.Children[0].Text
			return out
		}
	}
	return append(out, in)
}

func hyphenated(t string) bool {
	t = strings.TrimRight(t, " ")
	if strings.HasSuffix(t, "\u00ad") {
		return true
	}
	if !strings.HasSuffix(t, "-") || len(t) < 2 {
		return false
	}
	r, _ := utf8.DecodeLastRuneInString(t[:len(t)-1])
	return unicode.IsLetter(r)
}

func startsLower(t string) bool {
	r, _ := utf8.DecodeRuneInString(strings.TrimLeft(t, " "))
	return unicode.IsLower(r)
}

func joinLines(ls []RefLine) string { return model.PlainText(lineInlines(ls, lookSum{})) }

// quartile is the lower quartile of xs (0 if none).
func quartile(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	return s[len(s)/4]
}

func boxesOf(sls []*Slot) []render.Box {
	var out []render.Box
	for _, sl := range sls {
		out = append(out, sl.Boxes...)
	}
	return out
}

// union is the box around boxes on the first one's page.
func union(bs []render.Box) render.Box {
	if len(bs) == 0 {
		return render.Box{}
	}
	u := bs[0]
	for _, b := range bs[1:] {
		if b.Page != u.Page {
			continue
		}
		x1, y1 := math.Max(u.X+u.W, b.X+b.W), math.Max(u.Y+u.H, b.Y+b.H)
		u.X, u.Y = math.Min(u.X, b.X), math.Min(u.Y, b.Y)
		u.W, u.H = x1-u.X, y1-u.Y
	}
	return u
}

// own reports PDF text that stands where the sample has its own text:
// the sample's own (most of its words are the sample's there), or
// dropped (it says something else, and the sample's text stays).
func (p *placer) own(page int, text, sample string) {
	in := map[string]bool{}
	for _, w := range words(sample) {
		in[w] = true
	}
	ws := words(text)
	same := 0
	for _, w := range ws {
		if in[w] {
			same++
		}
	}
	if len(ws) == 0 || 5*same >= 3*len(ws) {
		p.rep.Own = append(p.rep.Own, fmt.Sprintf("page %d: %s", page, preview(text)))
		return
	}
	p.rep.Dropped = append(p.rep.Dropped, fmt.Sprintf("page %d: %s (where the sample's own %q stands)", page, preview(text),
		preview(sample)))
}

func (p *placer) where(i int) string {
	return fmt.Sprintf("page %d: %s", p.page(i).N, preview(p.lines[i].Text()))
}

func (p *placer) matched(slot string, i int) { p.matchedAll(slot, []int{i}) }

func (p *placer) matchedAll(slot string, idx []int) {
	m := PlaceMatch{Slot: slot, Lines: len(idx)}
	seen := map[int]bool{}
	for _, i := range idx {
		if n := p.page(i).N; !seen[n] {
			seen[n] = true
			m.Pages = append(m.Pages, n)
		}
		m.Words += len(strings.Fields(p.lines[i].Text()))
	}
	p.rep.Matched = append(p.rep.Matched, m)
}

// content is the content bundle: the slots' blocks in the order filled,
// with the pictures.
func (p *placer) content() *bundle.Bundle {
	var bs []*model.Block
	for _, id := range p.order {
		bs = append(bs, p.out[id]...)
	}
	b := bundle.New("document")
	b.SetBlocks(bs)
	for _, sl := range p.s.Slots { // the title's text is the document's title ({{title}})
		if sl.Role == RoleTitle && len(p.out[sl.ID]) > 0 {
			b.Meta.Title = strings.TrimSpace(model.BlockText(p.out[sl.ID][0]))
			break
		}
	}
	for name, data := range p.files {
		b.Files[name] = data
	}
	return b
}
