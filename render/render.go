// Package render lays a document out as a PDF (docs/DESIGN.md §8): its
// content lowered into the typesetter's boxes (package typeset), each
// block with the look its paragraph style resolves to, on the pages and
// frames of layout.toml, its title page and its notes where layout.toml
// puts them. It is the one way from InQuire's model to pages. The same
// drawing rasterises a page to PNG (render --png), so a model can see
// the layout.
package render

import (
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/pdfw/sysfont"
	"github.com/LaPingvino/inquire/typeset"

	"github.com/LaPingvino/inquire/biblio"
	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/diagram"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/edit"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/metafile"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// Options change how a document renders.
type Options struct {
	// Final accepts every tracked change and leaves comments out;
	// otherwise insertions are underlined, deletions struck through and
	// comments shown in brackets.
	Final bool
	// Fonts are the faces the text prints in (nil: Noto Sans, the PDF's
	// own); Family, when they have none, is the computer's (Family)
	Fonts *typeset.PDFFonts
	// Stream writes each page as it is finished and records no marks
	// (Result.Drawing has the pages' numbers and sizes only, so PNG
	// and a check of what is drawn need Resident): a long document in
	// bounded memory, the same PDF bytes. Resident keeps every page
	// and mark. Neither set, PDF chooses: resident while the
	// estimated resident size fits the budget, streaming past it
	// (memory.go). Both set is an error.
	Stream, Resident bool
	// Memory is the resident budget in bytes the estimate is weighed
	// against: 0, half the memory available (256 MB to 2 GB); a
	// negative value never streams on its own (Stream still does).
	Memory int64
	// Created is when the PDF says it was made; zero: now. Set, the
	// same document renders to the same bytes, either mode.
	Created time.Time
	// Flushed, if set, is told each page (from 1, a title page
	// counted) as its content is flushed, streaming only.
	Flushed func(n int)

	// stream is the mode chosen, estimate and budget what chose it;
	// measure: a laying out to settle the numbers, streamed to
	// nowhere, its lines, boxes and diagrams not kept
	stream   bool
	estimate estimate
	budget   int64
	measure  bool

	// pages, when a page's frame shows {{pages}}, is the number of
	// pages a first laying out found (0: not known yet); prev what it
	// found of them (running.go)
	pages int
	prev  *running
	// toc are the headings' pages a laying out found, as printed, by id
	// (a table of contents' numbers; nil: none known yet)
	toc map[string]string
	// refPages are the pages blocks with an id were laid out on, as
	// printed, by id (a {{pageref:id}} field's numbers; nil: none
	// known yet)
	refPages map[string]string
	// anchorPages are the pages blocks with an id were laid out on,
	// by id, for page frames anchored to a block (anchor-to)
	anchorPages map[string]int
	// diagrams keeps the diagrams drawn, across layings out
	diagrams *diagram.Cache
}

// Result is a rendered document: its PDF's drawing, and what laying it
// out found.
type Result struct {
	// Drawing is the pages as drawn; streaming, their numbers and
	// sizes only (no marks: PNG of it is not supported)
	Drawing canvas.Drawing
	// Memory is how the PDF was written and what it was expected to
	// cost (memory.go)
	Memory MemoryReport
	// Overflow are the pages (from 1) of a presentation whose slide's
	// body did not fit its frame and went on to a page of its own. A
	// document's text going on to the next page is not overflow: that is
	// how a document flows.
	Overflow []int
	// Cut are the pages where text placed in a fixed frame (a master's
	// running head or foot) is longer than the frame.
	Cut []int
	// Slides, for a presentation: the page each slide starts on
	Slides []int
	// Pages, for a document: what each page holds
	Pages []Page
	// Words are the document's words (tracked deletions and comments
	// left out)
	Words int
	// BodyLine is the height of a line of body text, in points
	BodyLine float64
	// Boxes are where each block and frame with an id was drawn, in the
	// order drawn (a document's; a presentation has none yet)
	Boxes []Box
	// Warnings are what laying out found drawn otherwise than asked (a
	// picture that cannot be drawn, an SVG element not drawn, a font
	// not found): each said once, by check's code (check.Codes)
	Warnings []Warning
	// Blank are the pages (from 1) left blank: to start a block on a
	// recto or verso, or to pad the count ([page] pad-pages)
	Blank []int
	// Lines are the document's lines as laid out, in the order drawn
	// (lines.go): what layout did, for check's layout report
	Lines []Line
	// Refs are the page references ({{pageref:id}}) the document
	// printed: each one's target and the number it printed
	Refs []Ref
	// RefPages are the pages the blocks with an id were laid out on,
	// as printed, by id: what a page reference to one should print
	RefPages map[string]string
	// Notes are the notes set at pages' feet: each one's label, the
	// page its call is on and the page it is set on (a carried note's
	// differ); NotesPlaced says the document sets its notes at pages'
	// feet at all (else they print at a chapter's or the document's
	// end, and Notes is empty)
	Notes       []NotePage
	NotesPlaced bool
	run         *running
	toc         map[string]string // the headings' pages, as printed, by id
	anchorAt    map[string]int    // first page of each block id (anchor-to settling)
	fits        map[int]fit       // the writing lines fitted to their line, by place (writingline.go)
	// Diagrams are the diagram blocks as drawn, in the document's order
	// (InqWire's results: problems, assertions, the fit; diagrams.go)
	Diagrams []Diagram
}

// Ref is a page reference the document printed ({{pageref:id}}): its
// target block's id and the page number it printed for it.
type Ref struct {
	Target  string
	Printed string
}

// NotePage is a note set at a page's foot: its label (its reference's
// text), the page its call is on and the page it is set on.
type NotePage struct {
	Label string
	Call  int
	Page  int
}

// Warning is something drawn otherwise than the document asks: its
// code (check.Codes) and what happened.
type Warning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// warnings gathers Warnings, each once.
type warnings struct {
	list []Warning
	seen map[Warning]bool
}

func (w *warnings) warn(code, msg string) {
	k := Warning{code, msg}
	if w.seen[k] {
		return
	}
	if w.seen == nil {
		w.seen = map[Warning]bool{}
	}
	w.seen[k] = true
	w.list = append(w.list, k)
}

// Box is where a block, frame or table cell is on a page: its id (a
// cell's "table/rRcC", from 1), the page (from 1, a title page not
// counted, as Pages), and its top left corner and size in points, from
// the page's top left, y going down. A block's lines on one page in one
// column (or frame) make one box: it is as wide as that column or frame
// (not its text), from its first line's top to its last line's foot. A
// block going on to another column or page has a box there too; a frame
// on every page (a running head) one a page.
type Box struct {
	ID   string  `json:"id"`
	Page int     `json:"page"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	W    float64 `json:"w"`
	H    float64 `json:"h"`
}

// BoxesOf are the boxes of an id, in the order drawn.
func (res *Result) BoxesOf(id string) []Box {
	var out []Box
	for _, b := range res.Boxes {
		if b.ID == id {
			out = append(out, b)
		}
	}
	return out
}

// boxes gathers what Placed tells into Boxes: a line under the last box
// of its id on the same page, overlapping it across, joins it.
type boxes struct {
	list []Box
	last map[string]int
}

func (bs *boxes) placed(id string, n int, x, y, w, h float64) {
	if bs.last == nil {
		bs.last = map[string]int{}
	}
	if i, ok := bs.last[id]; ok {
		b := &bs.list[i]
		const gap = 24 // between a block's lines and paragraphs: a paragraph's space, a picture's
		if b.Page == n && x < b.X+b.W && b.X < x+w && y >= b.Y-0.01 && y <= b.Y+b.H+gap {
			right, foot := max(b.X+b.W, x+w), max(b.Y+b.H, y+h)
			b.X = min(b.X, x)
			b.W, b.H = right-b.X, foot-b.Y
			return
		}
	}
	bs.last[id] = len(bs.list)
	bs.list = append(bs.list, Box{ID: id, Page: n, X: x, Y: y, W: w, H: h})
}

func (bs *boxes) rounded() []Box {
	for i := range bs.list {
		b := &bs.list[i]
		b.X, b.Y, b.W, b.H = round1(b.X), round1(b.Y), round1(b.W), round1(b.H)
	}
	return bs.list
}

// Page is what a page of a document holds: the top-level block that
// starts first on it (by address), the one going on from the page before
// when the page does not start with a block of its own, and the height
// its text takes and leaves free at its foot, in points (and what its
// frames' content covers beside it).
type Page struct {
	N         int    `json:"page"`
	First     string `json:"first,omitempty"`
	Continues string `json:"continues,omitempty"`
	// Master is the master page it uses: a bound block's ({master=…},
	// a part's master) on an opener, else the sequence's
	Master string  `json:"master,omitempty"`
	Used   float64 `json:"used_pt"`
	Free   float64 `json:"free_pt"`
	// Covered is the height of its text area (Area, its frames' summed)
	// its text and its own anchored frames' content cover together, set
	// when a frame has content there: its fill is Covered/Area then
	Covered float64 `json:"covered_pt,omitempty"`
	Area    float64 `json:"area_pt,omitempty"`
	// Frames is each flow frame's fill, in the master's order: the
	// height its content covers of its own. A page with no master
	// has the one unnamed frame its text flows in (or its columns)
	Frames []FrameFill `json:"frames,omitempty"`
}

// FrameFill is how full one of a page's flow frames is.
type FrameFill struct {
	Name    string  `json:"name,omitempty"`
	Covered float64 `json:"covered_pt"`
	Area    float64 `json:"area_pt"`
}

// PDF writes the document as a PDF, resident or streaming as Options
// says or the estimate chooses (memory.go): the same bytes either
// way. A document whose running content or table of contents needs
// the pages first is laid out in measure passes (streamed to nowhere,
// nothing kept but the numbers) until they settle, then written once.
func PDF(b *bundle.Bundle, w io.Writer, o Options) (*Result, error) {
	if o.Stream && o.Resident {
		return nil, fmt.Errorf("render: Stream and Resident both set")
	}
	b = biblio.View(b, biblio.Resolve, false) // citations, sources, lang (a copy, if any)
	if o.diagrams == nil {
		o.diagrams = &diagram.Cache{}
		defer o.diagrams.Stop() // what it drew ahead and no laying out asked for is not begun, or cancelled
	}
	o.estimate = estimateOf(b)
	o.budget = o.Memory
	if o.budget == 0 {
		o.budget = defaultBudget()
	}
	o.stream = o.Stream || !o.Resident && o.Memory >= 0 && o.estimate.bytes > o.budget
	var res *Result
	var err error
	if b.Meta.Slides() && Slides != nil {
		res, err = Slides(b, w, o)
	} else {
		r := &renderer{b: b, o: o}
		doc := r.document()
		// a page's frame shows {{pages}}, a table of contents the headings'
		// pages, a page reference its block's: laid out until they settle
		if (r.needPages || r.needFirst || r.hasTOC || r.hasRefs || r.needAnchor) && o.pages == 0 {
			res, err = settled(b, w, o, r.hasTOC)
		} else {
			res, err = r.once(doc, w)
		}
	}
	if err != nil {
		return nil, err
	}
	mode := "resident"
	if o.stream {
		mode = "streaming"
	}
	res.Memory = MemoryReport{Mode: mode, Estimated: o.estimate.bytes, Budget: o.budget,
		Words: o.estimate.words, Pictures: o.estimate.pictures, Peak: peakRSS()}
	return res, nil
}

// docFonts are the faces a document prints in: Options' if given,
// else the host's registered faces (typeset.RegisterHostFonts: the
// command line's hostfonts, a browser host's fetched faces — core
// embeds none), a family's from the computer (Face, Family), and a
// script's from the host (FaceForScript).
func docFonts(o Options) typeset.PDFFonts {
	fonts, _ := typeset.HostFonts()
	if o.Fonts != nil {
		fonts = *o.Fonts
	}
	if fonts.Face == nil && fonts.Family == nil {
		fonts.Face = Face
	}
	if fonts.Family == nil {
		fonts.Family = Family
	}
	if fonts.FaceForScript == nil {
		fonts.FaceForScript = FaceForScript
	}
	return fonts
}

// once lays a document out once, with what earlier layings out found
// (Options' pages, prev, toc).
func once(b *bundle.Bundle, w io.Writer, o Options) (*Result, error) {
	r := &renderer{b: b, o: o}
	return r.once(r.document(), w)
}

func (r *renderer) once(doc *typeset.Doc, w io.Writer) (*Result, error) {
	b, o := r.b, r.o
	var warned warnings
	doc.Warn = warned.warn
	res := &Result{Words: words(b.Doc), BodyLine: bodyLine(b.Styles)}
	page := func(n int) *Page {
		for len(res.Pages) < n {
			res.Pages = append(res.Pages, Page{N: len(res.Pages) + 1})
		}
		return &res.Pages[n-1]
	}
	last := ""
	doc.Layout.Started = func(mark string, n int, top bool) {
		pg := page(n)
		if pg.First == "" {
			pg.First = mark
			if !top && n > 1 && last != "" {
				pg.Continues = last
			}
		}
		last = mark
	}
	doc.Layout.Filled = func(n int, used, free, covered, area float64, frames []typeset.FrameFill) {
		pg := page(n)
		pg.Used, pg.Free, pg.Covered, pg.Area = round1(used), round1(free), round1(covered), round1(area)
		pg.Frames = nil
		names := b.Layout.FlowFrames(r.pageMasters[n], "main")
		for i, f := range frames {
			name := ""
			if i < len(names) {
				name = names[i].Name
			}
			pg.Frames = append(pg.Frames, FrameFill{Name: name, Covered: round1(f.Covered), Area: round1(f.Area)})
		}
		if pg.First == "" && n > 1 && last != "" {
			pg.Continues = last
		}
	}
	doc.Layout.Cut = func(n int) { res.Cut = append(res.Cut, n) }
	doc.Layout.FrameOverflow = func(n, frame int, excess float64, spill bool) {
		master := r.pageMasters[n]
		name := "frame " + strconv.Itoa(frame+1)
		if fs := b.Layout.FlowFrames(master, "main"); frame >= 0 && frame < len(fs) && fs[frame].Name != "" {
			name = strconv.Quote(fs[frame].Name)
		}
		where := "page " + strconv.Itoa(n) + ": frame " + name
		if master != "" {
			where += " of master " + master
		}
		if spill {
			warned.warn("frame_overflow", fmt.Sprintf(
				"%s: the content before a frame break overflowed it by %.0fpt into the next frame(s), "+
					"so the break lands a frame later than written and what follows is set where the spilled "+
					"content already is (grow = true on the frame lets it take the room from the frames below)",
				where, excess))
		} else {
			warned.warn("frame_overflow", fmt.Sprintf(
				"%s: content runs %.0fpt past the frame's foot, over what follows", where, excess))
		}
	}
	var placed boxes
	traced := &lines{r: r}
	// placed boxes are kept even in a measure pass: a page
	// reference's number is the page of its block's first box, and
	// settling needs it (the boxes are structure-sized, and a measure
	// pass's result is dropped but for its numbers)
	doc.Layout.Placed = placed.placed
	if !o.measure { // a measure pass keeps the numbers, not the lines
		doc.Layout.Trace = traced.trace
	}
	doc.Layout.Fitted = func(tb *typeset.Block, n int, natural, width, size float64) {
		if k, ok := r.writing[tb]; ok {
			if res.fits == nil {
				res.fits = map[int]fit{}
			}
			res.fits[k] = fit{n, natural, width, size}
		}
	}
	res.NotesPlaced = doc.NotesAt == typeset.NotesAtPageFoot
	if res.NotesPlaced {
		byFirst := map[*typeset.Block]string{}
		for label, bs := range r.lowNotes {
			if len(bs) > 0 {
				byFirst[bs[0]] = label
			}
		}
		doc.Layout.NotePlaced = func(first *typeset.Block, call, set int) {
			res.Notes = append(res.Notes, NotePage{Label: byFirst[first], Call: call, Page: set})
		}
	}
	fonts := docFonts(o)
	r.fonts = fonts
	flushed := o.Flushed
	if o.measure {
		flushed = nil // a measure pass's pages go nowhere; progress is the writing's
	}
	d, err := doc.WritePDFOpts(w, fonts, typeset.PDFOptions{Stream: o.stream || o.measure, Flushed: flushed})
	if err != nil {
		return nil, err
	}
	res.Drawing = d
	if !o.measure {
		res.Diagrams = r.diagrams()
	}
	res.Boxes = placed.rounded()
	res.anchorAt = map[string]int{}
	for _, bx := range res.Boxes {
		if strings.Contains(bx.ID, "/") {
			continue
		}
		if _, ok := res.anchorAt[bx.ID]; !ok {
			res.anchorAt[bx.ID] = bx.Page
		}
	}
	res.Refs = r.refs
	// the page of each block with an id, as printed (a page
	// reference's number): the block's first box; a cell's or margin
	// box (its id has a / in it) is not the block's place
	res.RefPages = map[string]string{}
	for _, bx := range res.Boxes {
		if strings.Contains(bx.ID, "/") {
			continue
		}
		if _, ok := res.RefPages[bx.ID]; !ok {
			res.RefPages[bx.ID] = r.run.label(b.Layout, bx.Page)
		}
	}
	res.Lines = traced.list
	r.blankFrames(warned.warn)
	r.braces(warned.warn)
	res.Warnings = warned.list
	res.run = r.run
	res.toc = r.run.tocLabels(b.Layout)
	for n := range r.run.blank {
		res.Blank = append(res.Blank, n)
	}
	slices.Sort(res.Blank)
	pages := len(d.Pages) // the text's: a title page is none of them
	if len(doc.TitlePage) > 0 {
		pages--
	}
	if len(res.Pages) > pages {
		res.Pages = res.Pages[:pages]
	}
	for len(res.Pages) < pages {
		page(len(res.Pages) + 1)
	}
	for i := range res.Pages {
		res.Pages[i].Master = r.pageMasters[res.Pages[i].N]
	}
	return res, nil
}

func round1(f float64) float64 { return math.Round(f*10) / 10 }

// words counts a document's words as printed.
func words(d *model.Doc) int {
	n := 0
	model.Walk(d.Blocks, func(b, _ *model.Block) bool {
		if len(b.Children) == 0 {
			n += len(strings.Fields(model.BlockText(b)))
		}
		return true
	})
	return n
}

// bodyLine is the height of a line of Body text.
func bodyLine(sheet *style.Sheet) float64 {
	l := Look(sheet, "Body")
	size, lead := l.Size, l.Leading
	if size <= 0 {
		size = 11
	}
	if lead <= 0 {
		lead = 1.3
	}
	return size * lead
}

// Slides renders a presentation (set by the slides renderer).
var Slides func(b *bundle.Bundle, w io.Writer, o Options) (*Result, error)

// PNG writes page n (from 1) of a rendered document as a PNG, scale
// pixels a point (0: about 1000 pixels wide). A streaming Result has
// no marks to draw: render Resident for a PNG.
func PNG(res *Result, n int, scale float64, w io.Writer) error {
	if n < 1 || n > len(res.Drawing.Pages) {
		return &PageError{N: n, Pages: len(res.Drawing.Pages)}
	}
	if scale <= 0 {
		scale = 1000 / res.Drawing.Pages[n-1].Width
	}
	return png.Encode(w, res.Drawing.Image(n-1, scale))
}

// Image is page n (from 1) as a picture.
func Image(res *Result, n int, scale float64) image.Image {
	return res.Drawing.Image(n-1, scale)
}

// PageError is a page a document has not got.
type PageError struct{ N, Pages int }

func (e *PageError) Error() string {
	return "no page " + strconv.Itoa(e.N) + ": the document has " + strconv.Itoa(e.Pages)
}

// renderer lowers a bundle into the typesetter's boxes.
type renderer struct {
	b *bundle.Bundle
	// fonts are the faces the PDF prints in (once: before laying out);
	// drawn the diagrams drawn, by block (diagrams.go)
	fonts typeset.PDFFonts
	drawn map[*model.Block]*diagram.Drawn
	// writing are the writing lines' blocks lowered, each with its
	// place among the document's (writingline.go)
	writing map[*typeset.Block]int
	lines   map[*model.Block]int
	// numbers are the document's counters: a numbered heading's or
	// caption's label goes before its text
	numbers *model.Numbers
	o       Options
	notes   map[string]*model.Block
	// lowNotes are the notes lowered, by label
	lowNotes map[string][]*typeset.Block
	page     string // the page number a fixed frame shows
	pages    string
	// listStyle, on a slide, is the body frame's style: lists print in it
	// and headings inside the body are bold paragraphs of it
	listStyle string
	// unboxedStyle is the style of the callout being lowered (a div
	// drawing a box): its blocks in that style take none of its box
	unboxedStyle string
	// pageFloats are the frames anchored to each page
	pageFloats map[int][]*typeset.Float
	// lastFloatPage is the last page a frame is anchored to
	lastFloatPage int
	// everyFloats are those on every page from a page on (headers)
	everyFloats []pageFloat
	// numbered are the page frames whose text has a page field
	// ({{page}}, {{pages}}: a running foot), by float: laid out again on
	// each page they are on; needPages: one shows {{pages}}
	numbered  map[*typeset.Float]*model.Block
	needPages bool
	// hasRefs: the text has a page reference ({{pageref:id}}), whose
	// number only a laying out knows; refs are the ones printed, in
	// the order printed
	hasRefs bool
	refs    []Ref
	// needFirst: a page frame shows what only a first laying out knows
	// (the section on its page, a part's numbers); run is what this one
	// finds (running.go); section and subsection the headings a fixed
	// frame shows
	needFirst bool
	// needAnchor: a page frame is anchored to a block (anchor-to),
	// whose page only a laying out knows
	needAnchor          bool
	run                 *running
	section, subsection string
	// heldPages are the pages frames of their own are anchored to (not
	// a header or footer): a page break before the text is kept on one
	heldPages map[int]bool
	// frameBlocks are the frames' blocks by name; inlineFrames the frames
	// set as characters that a paragraph has a place for
	frameBlocks  map[string]*model.Block
	inlineFrames map[string]bool
	// from is the block each typeset block was lowered from
	from map[*typeset.Block]*model.Block
	// hasTOC: the document has a table of contents (its page numbers
	// settle over layings out)
	hasTOC bool
	// pageMasters are the masters the pages use, by page (a bound
	// block's or the sequence's), as their frames are asked for
	pageMasters map[int]string
}

// PageSize is the document's paper, in points: layout.toml's, styles'
// [page], meta's, else A4 (16:9 for slides).
func PageSize(b *bundle.Bundle) (w, h float64) {
	paper := b.Layout.Page.Paper
	if paper == "" {
		if p, ok := b.Styles.Page["paper"].(string); ok {
			paper = p
		}
	}
	if paper == "" {
		paper = b.Meta.Paper
	}
	if paper == "" && b.Meta.Slides() {
		paper = "16:9"
	}
	w, h, err := units.Paper(paper)
	if err != nil {
		w, h, _ = units.Paper("a4")
	}
	return w, h
}

// margins are the page's margins (top, right, bottom, left): an inch,
// or layout's or styles' [page] margins.
func margins(b *bundle.Bundle, w float64) units.Box {
	for _, v := range []any{b.Layout.Page.Margins, b.Styles.Page["margins"]} {
		if v == nil {
			continue
		}
		if box, err := units.ParseBox(v); err == nil {
			return box
		}
	}
	m := 72.0
	if w < 450 {
		m = 54
	}
	return units.Box{m, m, m, m}
}

func (r *renderer) document() *typeset.Doc {
	b := r.b
	r.run = newRunning()
	r.lines = writingLines(b.Doc.Blocks)
	r.collectNotes(b.Doc.Blocks)
	r.collectFrames(b.Doc.Blocks)
	w, h := PageSize(b)
	doc := &typeset.Doc{Title: b.Meta.Title, Lang: b.Meta.Lang, Blocks: r.topBlocks(b.Doc.Blocks), Created: r.o.Created}
	lay := &typeset.Layout{W: w, H: h, FramesAhead: true}
	if r.o.pages > 0 {
		lay.Pages = r.o.pages // known from a laying out before: Over shows the count
	}
	if fixedShowsPages(b.Layout) {
		r.needPages = true // a running head, foot or master's frame shows {{pages}}: settle first
	}
	pageM := func(n int) units.Box { return pageMargins(b, w, n) }
	plainOf := func(n int) []typeset.Frame {
		m := pageM(n)
		area := typeset.Frame{X: m[3], Y: m[0], W: w - m[1] - m[3], H: h - m[0] - m[2]}
		return columns(b.Layout.Page.Columns, b.Layout.Page.ColumnGap.Pt(), area)
	}
	lay.SpaceAtTop = b.Layout.Page.SpaceAtTop
	lay.DeviceCMYK = strings.EqualFold(b.Layout.Page.ColorSpace, "cmyk")
	if cs := strings.ToLower(b.Layout.Page.ColorSpace); cs == "fogra39" || cs == "fogra47" {
		lay.PressProfile = cs
		lay.PressIntent = strings.ToLower(b.Layout.Page.ColorIntent)
	}
	ownFoot := !b.Layout.HasRegion(layout.RegionFooter) // a footer of its own has the numbers it shows
	if b.Layout.Page.PageNumbers != nil {
		ownFoot = *b.Layout.Page.PageNumbers
	}
	if b.Layout.Page.PageNumbers == nil && (b.Layout.Page.Footer != "" || b.Layout.Page.FooterRecto != "" ||
		b.Layout.Page.FooterVerso != "") {
		ownFoot = false // its own footer has the numbers it shows
	}
	// masterOf is page n's master: the one a block starting it is
	// bound to, else the sequence's (the fallback for unbound pages)
	masterOf := func(n int, bound string) string {
		if bound != "" {
			return bound
		}
		return b.Layout.MasterOf(n)
	}
	if len(b.Layout.Masters) == 0 {
		lay.Frames = func(n int, _ string) []typeset.Frame { return plainOf(n) }
		if c, g := rgb(b.Layout.Page.Background), gradient(b.Layout.Page.Background); c != nil || g != nil {
			lay.Under = func(int, string) []typeset.Placed {
				return []typeset.Placed{{Frame: typeset.Frame{W: w, H: h}, Fill: c, Gradient: g}}
			}
		}
		lay.Over = func(n, pages int, _ string) []typeset.Placed {
			// pages 0: more pages follow (typeset.Layout.Over), so the
			// document is no one-pager and its number prints; pages 1
			// is the one page there is, and it goes unnumbered
			if pages == 1 || !ownFoot ||
				n == 1 && b.Layout.Page.NumberFirstPage != nil && !*b.Layout.Page.NumberFirstPage {
				return nil
			}
			m := pageM(n)
			return []typeset.Placed{r.fixed(layout.Frame{X: units.Length(m[3]), Y: units.Length(h - m[2] + m[2]/2 - 10),
				W: units.Length(w - m[1] - m[3]), H: 20, Text: "{{page}}", Style: "Footer"}, n, pages)}
		}
	} else {
		lay.Frames = func(n int, bound string) []typeset.Frame {
			master := masterOf(n, bound)
			if r.pageMasters == nil {
				r.pageMasters = map[int]string{}
			}
			r.pageMasters[n] = master
			var fs []typeset.Frame
			for _, f := range b.Layout.FlowFrames(master, "main") {
				fs = append(fs, frameOf(f))
			}
			if len(fs) == 0 {
				return plainOf(n)
			}
			return fs
		}
		lay.Under = func(n int, bound string) []typeset.Placed { return r.under(masterOf(n, bound), w, h) }
		lay.Over = func(n, pages int, bound string) []typeset.Placed {
			return r.over(masterOf(n, bound), n, pages)
		}
	}
	over := lay.Over
	lay.Over = func(n, pages int, bound string) []typeset.Placed { // none on a blank page; the running head and foot
		if r.run.blank[n] {
			return nil
		}
		return append(over(n, pages, bound), r.runningOver(n, pages, w, h)...)
	}
	lay.Blank = func(n int) { r.run.blank[n] = true }
	lay.Begun = r.run.begun
	lay.PadTo = b.Layout.Page.PadPages
	if b.Layout.Page.NumberFormat != "" || len(b.Layout.Parts) > 0 {
		lay.Labels = func(pages int) []typeset.PageLabel { return r.run.labels(b.Layout, pages) }
	}
	lay.Floats = func(n int) []*typeset.Float {
		var fs []*typeset.Float
		for _, f := range r.pageFloats[n] {
			fs = append(fs, r.onPage(f, n, false))
		}
		for _, e := range r.everyFloats {
			if n >= e.from {
				fs = append(fs, r.onPage(e.f, n, n > e.from))
			}
		}
		return fs
	}
	lay.MinPages = r.lastFloatPage
	if _, imported := b.Files[office.IndexFile]; !imported { // a word processor's file prints as the suite prints it
		lay.Held = func(n int) bool { return r.heldPages[n] }
	}
	if b.Layout.Page.FirstNumber != nil {
		first := *b.Layout.Page.FirstNumber
		lay.FirstNumber = &first
	}
	doc.Layout = lay
	if b.Layout.Page.TitlePage {
		doc.TitlePage = b.TitleLines()
	}
	doc.NotesAt = map[string]typeset.NotesPlace{layout.NotesChapter: typeset.NotesAtChapterEnd,
		layout.NotesEnd: typeset.NotesAtEnd}[b.Layout.Page.Notes]
	doc.NotesPerChapter = b.Layout.Page.NotesPerChapter
	doc.MarginNotes = typeset.MarginNotes{Side: b.Layout.Page.MarginNotes, Gap: b.Layout.Page.MarginNoteGap.Pt(),
		Width: b.Layout.Page.MarginNoteWidth.Pt()}
	return doc
}

func frameOf(f layout.Frame) typeset.Frame {
	return typeset.Frame{X: f.X.Pt(), Y: f.Y.Pt(), W: f.W.Pt(), H: f.H.Pt(), Grow: f.Grow, Name: f.Name}
}

// under is a master's background and its frames' fills and pictures.
func (r *renderer) under(master string, w, h float64) []typeset.Placed {
	m := r.b.Layout.Masters[master]
	if m == nil {
		return nil
	}
	var out []typeset.Placed
	if c, g := rgb(m.Background), gradient(m.Background); c != nil || g != nil {
		out = append(out, typeset.Placed{Frame: typeset.Frame{W: w, H: h}, Fill: c, Gradient: g})
	}
	if m.Image != "" {
		out = append(out, typeset.Placed{Frame: typeset.Frame{W: w, H: h}, Image: r.image(m.Image)})
	}
	for _, f := range r.b.Layout.Frames(master) {
		if c, g := rgb(f.Background), gradient(f.Background); c != nil || g != nil {
			out = append(out, typeset.Placed{Frame: frameOf(f), Fill: c, Gradient: g, Rotate: float64(f.Rotate)})
		}
		if f.Image != "" {
			img := r.image(f.Image)
			frameFit(img, f)
			out = append(out, typeset.Placed{Frame: frameOf(f), Image: img, Rotate: float64(f.Rotate)})
		}
	}
	return out
}

// over is a master's fixed-text frames on page n.
func (r *renderer) over(master string, n, pages int) []typeset.Placed {
	var out []typeset.Placed
	for _, f := range r.b.Layout.Frames(master) {
		if f.Text != "" && f.Flow == "" {
			out = append(out, r.fixed(f, n, pages))
		}
	}
	return out
}

// fixed is a frame's fixed text, its fields filled in.
func (r *renderer) fixed(f layout.Frame, n, pages int) typeset.Placed {
	r.page = r.run.label(r.b.Layout, n)
	r.pages = ""
	if pages > 0 {
		r.pages = strconv.Itoa(pages)
	}
	r.section, r.subsection = r.run.heading(n, 1), r.run.heading(n, 2)
	defer func() { r.page, r.pages, r.section, r.subsection = "", "", "", "" }()
	st := f.Style
	if st == "" {
		st = "Footer"
	}
	bl := &model.Block{Kind: model.Para, Attr: model.Attr{Classes: []string{st}}, Inlines: djot.ParseInlines(f.Text)}
	return typeset.Placed{Frame: frameOf(f), Blocks: r.blocks([]*model.Block{bl}, ""), Rotate: float64(f.Rotate)}
}

func (r *renderer) image(src string) *typeset.Image {
	return &typeset.Image{Src: src, Data: r.b.Files[src]}
}

// gradient is a linear gradient (canvas.GradientOf); nil for anything
// else.
func gradient(s string) *canvas.Gradient {
	g, ok := canvas.GradientOf(s)
	if !ok {
		return nil
	}
	return &g
}

// rgb is a colour as the PDF paints it (RGB, or device CMYK); nil for
// none or no colour.
func rgb(s string) *canvas.Ink {
	if s == "" {
		return nil
	}
	c, ok := canvas.InkOf(s)
	if !ok {
		return nil
	}
	return &c
}

// collectNotes finds the footnotes' texts by label.
func (r *renderer) collectNotes(bs []*model.Block) {
	r.notes = map[string]*model.Block{}
	model.Walk(bs, func(b, _ *model.Block) bool {
		if b.Kind == model.Footnote {
			r.notes[b.Label] = b
		}
		return true
	})
}

// ownFamily is the family the host's text face is ("Noto Sans" for
// the command line's hostfonts, a browser host's Serif for
// holywritings), "" when no host face is registered: a style naming
// that family prints in the PDF's own face.
func ownFamily() string {
	if h, ok := typeset.HostFonts(); ok && h.Regular != nil {
		return metafile.FaceFamily(h.Regular, 0)
	}
	return ""
}

// Family is the face a family prints in, the computer's (or its
// metric-compatible stand-in's); nil for the PDF's own face's family
// (ownFamily) and for a family the computer has not got. (A variable:
// the host and the tests set their own.)
var Family = func(name string, bold, italic bool) []byte {
	if own := ownFamily(); own != "" && strings.EqualFold(name, own) {
		return nil
	}
	return canvas.SystemFamily(name, bold, italic)
}

// Face is the face a family prints in at a weight and slant (the
// computer's, or its metric-compatible stand-in's: canvas.SystemFace),
// and which face that is; the PDF's own face's family at 400 or 700
// is the PDF's own face (Data nil). (A variable: the host and the
// tests set their own.)
var Face = func(name string, weight int, italic bool) (typeset.FaceFound, bool) {
	base, named, _ := sysfont.SplitStyle(name)
	if weight == 0 {
		weight = named
	}
	if own := ownFamily(); own != "" && strings.EqualFold(base, own) && (weight == 0 || weight == 400 || weight == 700) {
		return typeset.FaceFound{}, true
	}
	data, f, ok := canvas.SystemFace(name, weight, italic)
	if !ok {
		return typeset.FaceFound{Problem: f.Problem}, false
	}
	return typeset.FaceFound{Data: data, Family: f.Family, Sub: f.Sub, Weight: f.Weight, Italic: f.Italic, StandIn: f.StandIn}, true
}

// FaceForScript is the face a script prints in (ISO 15924: "Arab",
// "Deva", "Hans", …) in a language at a weight and slant: the
// per-script registration a mixed-script book needs, which Face,
// asked by family name alone, cannot express (Serif for Latn, Naskh
// for Arab). Nil: no per-script faces; Arabic then prints in a
// proportional face of the computer's, else the mono face. A host
// sets it (or PDFFonts.FaceForScript per document); bold and italic
// faces are asked for by weight and slant, as Face is.
var FaceForScript func(script, lang string, weight int, italic bool) (typeset.FaceFound, bool)

// Look is the PDF look a paragraph style resolves to.
func Look(sheet *style.Sheet, name string) *typeset.Look {
	return LookOf(resolveLine(sheet, name))
}

// resolveLine is the paragraph style name resolved, its line at least
// the exact one it inherits when its size is bigger (style.Sheet.GrownLine).
func resolveLine(sheet *style.Sheet, name string) style.Props {
	p := sheet.Resolve(style.Paragraph, name)
	if g := sheet.GrownLine(name); g != "" {
		p.LineHeight = &g
	}
	return p
}

// LookOf is the PDF look of a paragraph's properties.
//
//nolint:gocyclo,funlen // one property after another
func LookOf(p style.Props) *typeset.Look {
	l := &typeset.Look{Bold: p.Bold, Italic: p.Italic, SmallCaps: p.SmallCaps}
	if p.Font != nil {
		l.Font = *p.Font
	}
	if p.LineHeight != nil {
		if lh, ok := style.ParseLineHeight(*p.LineHeight); ok {
			l.LineHeight = typeset.LineSpacing{Pct: lh.Pct, Exact: lh.Exact, AtLeast: lh.AtLeast}
		}
	}
	if p.Tabs != nil {
		for _, t := range style.ParseTabs(*p.Tabs) {
			l.Tabs = append(l.Tabs, typeset.TabStop{Pos: t.Pos, Align: t.Align, Char: t.Char, Leader: t.Leader})
		}
	}
	if p.TabDistance != nil {
		l.TabDistance = p.TabDistance.Pt()
	}
	if p.Size != nil {
		l.Size = p.Size.Pt()
	}
	if p.LetterSpacing != nil {
		ls := p.LetterSpacing.Pt()
		l.LetterSpacing = &ls
	}
	if p.Weight != nil {
		l.Weight = int(*p.Weight)
	}
	if p.Leading != nil {
		l.Leading = *p.Leading
	}
	if p.Mono != nil {
		l.Mono = *p.Mono
	}
	if p.Color != nil {
		l.Color = rgb(*p.Color)
	}
	if p.Background != nil {
		l.Background = rgb(*p.Background)
	}
	if p.Align != nil {
		l.Align = map[string]typeset.Align{"left": typeset.AlignLeft, "center": typeset.AlignCenter, "centre": typeset.AlignCenter,
			"right": typeset.AlignRight, "justify": typeset.AlignJustify}[strings.ToLower(*p.Align)]
	}
	before, after := 0.0, 0.0
	if p.SpaceBefore != nil {
		before = p.SpaceBefore.Pt()
	}
	if p.SpaceAfter != nil {
		after = p.SpaceAfter.Pt()
	}
	l.SpaceBefore, l.SpaceAfter = &before, &after
	if p.IndentLeft != nil {
		l.IndentLeft = p.IndentLeft.Pt()
	}
	if p.IndentRight != nil {
		l.IndentRight = p.IndentRight.Pt()
	}
	if p.IndentFirst != nil {
		l.IndentFirst = p.IndentFirst.Pt()
	}
	if p.KeepWithNext != nil {
		l.KeepWithNext = *p.KeepWithNext
	}
	if p.KeepTogether != nil {
		l.KeepTogether = *p.KeepTogether
	}
	if p.Widows != nil {
		l.Widows = max(*p.Widows, 1)
	}
	if p.Orphans != nil {
		l.Orphans = max(*p.Orphans, 1)
	}
	if p.Hyphenation != nil {
		l.Hyphenate = *p.Hyphenation
	}
	if p.Lang != nil {
		l.Lang = *p.Lang
	}
	if p.DropCap != nil {
		l.DropCap = *p.DropCap
	}
	l.Break = breakOf(p.PageBreakBefore)
	return l
}

// styleOf is the paragraph style a block prints in: its class if that is
// a paragraph style, else what its kind and place give.
func (r *renderer) styleOf(b *model.Block, def string) string {
	if s := b.Attr.Style(); s != "" && r.b.Styles.Has(style.Paragraph, s) {
		return s
	}
	return def
}

// lookProps are a block's properties: its style resolved, its direct
// formatting over it (a callout's block without the callout's box).
func (r *renderer) lookProps(b *model.Block, def string) (style.Props, bool) {
	name := r.styleOf(b, def)
	p := resolveLine(r.b.Styles, name)
	if name == r.unboxedStyle && b.Attr.Style() != name { // a callout's block: the box is the callout's
		p = style.Unboxed(p)
	}
	d, direct := style.Direct(b.Attr, false)
	if direct { // its direct formatting over its style
		p = style.GrownBy(p, d) // (a bigger size under an exact line: at least it)
	}
	return p, direct && d.SpaceBefore != nil
}

func (r *renderer) look(b *model.Block, def string) *typeset.Look {
	p, keepSpace := r.lookProps(b, def)
	l := LookOf(p)
	l.Box = r.boxOf(p)
	l.KeepSpace = keepSpace // (kept at a page's top)
	if b.Attr.HasClass("PageBreak") && l.Break == typeset.BreakNone {
		l.Break = typeset.BreakPage
	}
	if b.Attr.Get("frame-break") == "true" {
		l.Break = typeset.BreakFrame
	}
	if b.Attr.Get("keep-with-next") == "true" {
		l.KeepWithNext = true
	}
	return l
}

// topBlocks lowers the document's blocks, the first typeset block of
// each marked with its address (for the page report).
func (r *renderer) topBlocks(bs []*model.Block) []*typeset.Block {
	addrs := edit.Addresses(&model.Doc{Blocks: bs})
	var out []*typeset.Block
	for i, b := range bs {
		if r.inLine(b) {
			continue
		}
		pbs, isFrame := r.framed(b)
		if !isFrame {
			pbs = r.block(b, "")
		}
		if len(pbs) > 0 {
			pbs[0].Mark = addrs[i]
		}
		out = append(out, pbs...)
	}
	return joinBoxes(out)
}

// blocks lowers blocks into typeset's boxes; def is the paragraph style
// for paragraphs without one ("" is Body).
func (r *renderer) blocks(bs []*model.Block, def string) []*typeset.Block {
	var out []*typeset.Block
	for _, b := range bs {
		out = append(out, r.block(b, def)...)
	}
	return joinBoxes(out)
}

// labelled is a block's text with its counter's label before it, if it
// draws from one.
func (r *renderer) labelled(b *model.Block) []model.Inline {
	if r.numbers == nil {
		r.numbers = r.b.Numbers()
	}
	l, ok := r.numbers.Labels[b]
	if !ok || l == "" {
		return b.Inlines
	}
	return append([]model.Inline{model.T(l + " ")}, b.Inlines...)
}

// block lowers a block; a block with lang= tags what it makes with it
// (a tagged PDF's /Lang).
func (r *renderer) block(b *model.Block, def string) []*typeset.Block {
	pbs := r.lowered(b, def)
	if r.from == nil {
		r.from = map[*typeset.Block]*model.Block{}
	}
	for _, pb := range pbs {
		if r.from[pb] == nil {
			r.from[pb] = b
		}
	}
	r.tell(b, pbs)
	r.bindMaster(b, pbs)
	r.bindFrame(b, pbs)
	if n := b.Attr.Get("margin-note"); n != "" && len(pbs) > 0 && (b.Kind == model.Para || b.Kind == model.Heading) {
		note := &typeset.Block{Kind: typeset.Para, Spans: r.spans(djot.ParseInlines(n)), Look: r.look(&model.Block{}, "MarginNote")}
		if id := b.ID(); id != "" {
			note.Boxes = []string{id + "/margin"}
		}
		pbs[0].MarginNote, pbs[0].MarginSide = note, b.Attr.Get("margin-side")
	}
	if id := b.ID(); id != "" { // its boxes are told under its id (Result.Boxes)
		for _, pb := range pbs {
			pb.Boxes = append([]string{id}, pb.Boxes...)
		}
	}
	if lang := b.Attr.Get("lang"); lang != "" {
		for _, pb := range pbs {
			if pb.Lang == "" {
				pb.Lang = lang
			}
		}
	}
	return pbs
}

// bindMaster binds a block to a master page: its own {master=NAME},
// else its part's master ([parts.NAME] master in layout.toml). The
// block starts a page on that master (typeset.Look.Master); the
// pages after it use {master-rest=NAME} (or the part's master-rest)
// when one is bound, else fall back to the sequence, until the next
// binding or an unbound top heading (a new section: ClearMasterRest).
// A div's binding is its first block's, and a first block's own
// binding wins over its container's, each of master and master-rest
// on its own. A master layout.toml has not got is not bound: the
// sequence's page is used, and check says it (unknown_master, in
// LayerKeys, as render's own warnings include).
func (r *renderer) bindMaster(b *model.Block, pbs []*typeset.Block) {
	if len(pbs) == 0 || r.listStyle != "" { // a slide's master is the slide's (slides.go)
		return
	}
	name, rest := b.Attr.Get("master"), b.Attr.Get("master-rest")
	if part := b.Attr.Get("part"); part != "" && r.b.Layout.Parts[part] != nil {
		if name == "" {
			name = r.b.Layout.Parts[part].Master
		}
		if rest == "" {
			rest = r.b.Layout.Parts[part].MasterRest
		}
	}
	lk := typeset.Look{}
	if pbs[0].Look != nil {
		lk = *pbs[0].Look
	}
	if name == "" && rest == "" {
		if b.Kind == model.Heading && b.Level == 1 && lk.Master == "" && lk.MasterRest == "" {
			lk.ClearMasterRest = true
			pbs[0].Look = &lk
		}
		return
	}
	if _, ok := r.b.Layout.Masters[name]; name != "" && ok && lk.Master == "" {
		lk.Master = name
	}
	if _, ok := r.b.Layout.Masters[rest]; rest != "" && ok && lk.MasterRest == "" {
		lk.MasterRest = rest
	}
	pbs[0].Look = &lk
}

// bindFrame binds a block to a named flow frame of the page's
// master: its own {frame=name}, when no anchored frame has that name
// (an anchored frame's block is a float, lowered by framed, and
// never reaches here as flow) and some master's main flow does. The
// block starts in that frame (typeset.Look.Frame); a div's binding
// is its first block's, and a first block's own binding wins over
// its container's. A name neither kind of frame has is not bound:
// the block flows where it is, and check says it (unknown_frame).
func (r *renderer) bindFrame(b *model.Block, pbs []*typeset.Block) {
	if len(pbs) == 0 || r.listStyle != "" {
		return
	}
	name := layout.FrameOf(b)
	if name == "" || pbs[0].Look != nil && pbs[0].Look.Frame != "" {
		return
	}
	if _, anchored := r.b.Layout.Anchored(name); anchored || !r.b.Layout.HasFlowFrame(name) {
		return
	}
	lk := typeset.Look{}
	if pbs[0].Look != nil {
		lk = *pbs[0].Look
	}
	lk.Frame = name
	pbs[0].Look = &lk
}

//nolint:gocyclo,funlen // one case a kind of block
func (r *renderer) lowered(b *model.Block, def string) []*typeset.Block {
	if def == "" {
		def = "Body"
	}
	switch b.Kind {
	case model.Para:
		tb := &typeset.Block{Kind: typeset.Para, Spans: r.spans(r.labelled(b)), Look: r.look(b, def)}
		if pic := tb.Picture(); pic != nil {
			if in := layout.FramePicture(b); in != nil {
				// a picture block's box is its mat, tight round it:
				// its paragraph's style and attributes under the
				// picture's own ({.Framed} on either)
				para, _ := r.lookProps(b, def)
				merged := style.Over(para, r.pictureProps(in))
				pic.Mat = r.matOf(merged)
				applyFit(pic, merged)
				tb.Look.Box, tb.Look.Background = nil, nil
			}
		}
		if k, ok := r.lines[b]; ok {
			if r.writing == nil {
				r.writing = map[*typeset.Block]int{}
			}
			r.writing[tb] = k
		}
		return []*typeset.Block{tb}
	case model.Heading:
		if r.listStyle != "" {
			return r.block(slideHeading(b), r.listStyle)
		}
		lv := min(max(b.Level, 1), 6)
		return []*typeset.Block{{Kind: typeset.Heading, Level: lv, ID: b.ID(), Spans: r.spans(r.labelled(b)),
			Look: r.look(b, "Heading"+strconv.Itoa(lv))}}
	case model.List:
		item := "ListBullet"
		if b.Ordered {
			item = "ListNumber"
		}
		if r.listStyle != "" {
			item = r.listStyle
		}
		if s := b.Attr.Style(); s != "" && r.b.Styles.Has(style.Paragraph, s) {
			item = s
		}
		l := &typeset.Block{Kind: typeset.List, Ordered: b.Ordered, Start: b.Start, Marks: listMarks(b), Look: r.blockLook(b)}
		for _, it := range b.Children {
			l.Children = append(l.Children, &typeset.Block{Kind: typeset.Item, Children: r.blocks(it.Children, item)})
		}
		return []*typeset.Block{l}
	case model.Quote:
		var out []*typeset.Block
		for _, c := range b.Children {
			pbs := r.block(c, r.styleOf(b, "Quote"))
			if c.Attr.Style() == biblio.Attribution && len(out) > 0 { // the source close under the quote
				if l := out[len(out)-1].Look; l != nil {
					closeGap := 1.5
					l.SpaceAfter = &closeGap
				}
			}
			out = append(out, pbs...)
		}
		if len(out) == 0 {
			return nil
		}
		// its paragraphs in the quotation's style, read as one quotation
		return []*typeset.Block{{Kind: typeset.Group, Tag: "BlockQuote", Children: out}}
	case model.Div:
		if model.IsTOC(b) {
			return r.toc(b, def)
		}
		if b.Attr.Style() == "notes" {
			return nil // speaker notes are not printed
		}
		if b.Attr.Get("table") == "grid" {
			return []*typeset.Block{r.grid(b, def)}
		}
		if p := r.divProps(b); style.HasBox(p) {
			return []*typeset.Block{r.callout(b, p, def)}
		}
		inner := r.blocks(b.Children, r.styleOf(b, def))
		if br := r.blockLook(b); br.Break != typeset.BreakNone { // {.PageBreak} on a div: its first block on a new page
			if len(inner) == 0 {
				return []*typeset.Block{{Kind: typeset.Group, Look: br}} // (an empty one: what follows)
			}
			lk := typeset.Look{}
			if inner[0].Look != nil {
				lk = *inner[0].Look
			}
			if lk.Break == typeset.BreakNone {
				lk.Break = br.Break
			}
			inner[0].Look = &lk
		}
		if l := r.divKeep(b); l != nil && len(inner) > 0 {
			if l.KeepTogether { // its blocks on one page: one group
				return []*typeset.Block{{Kind: typeset.Group, Children: inner, Look: l}}
			}
			last := inner[len(inner)-1] // kept with what follows: its last block is
			lk := typeset.Look{}
			if last.Look != nil {
				lk = *last.Look
			}
			lk.KeepWithNext = true
			last.Look = &lk
		}
		return inner
	case model.Diagram:
		return r.diagram(b, def)
	case model.Code:
		if strings.HasPrefix(b.Lang, "=") {
			return nil // raw content for another format
		}
		return []*typeset.Block{{Kind: typeset.Code, Text: b.Text, Look: r.look(b, "Code")}}
	case model.Table:
		t := &typeset.Block{Kind: typeset.Table, Look: r.tableKeeps(b, r.blockLook(b)), TableLook: r.tableLook(b, def)}
		for _, row := range b.Rows {
			var cells [][]typeset.Span
			for _, c := range row {
				cells = append(cells, r.spans(c))
			}
			t.Rows = append(t.Rows, cells)
		}
		if b.HasSpans() {
			for _, row := range b.Spans {
				var cs []typeset.CellSpan
				for _, s := range row {
					cs = append(cs, typeset.CellSpan{Cols: s.Cols, Rows: s.Rows})
				}
				t.CellSpans = append(t.CellSpans, cs)
			}
		}
		t.Headless = !b.Header
		return []*typeset.Block{t}
	case model.Break:
		return []*typeset.Block{{Kind: typeset.Rule}}
	case model.Raw:
		if k := b.Attr.Get("kind"); (k == "text:p" || k == "w:p") && b.Attr.Get("text") == "" {
			// an empty paragraph a word processor kept: a line of space
			return []*typeset.Block{{Kind: typeset.Para, Spans: []typeset.Span{{Text: "\u00a0"}}, Look: r.look(b, def)}}
		}
	}
	return nil // footnotes print where they are referred to; raw blocks and pauses not at all
}

// divKeep is the look of a div kept together or with the next block
// (its own keep-together or keep-with-next, or its style's), nil if it
// is neither.
func (r *renderer) divKeep(b *model.Block) *typeset.Look {
	var p style.Props
	if s := b.Attr.Style(); s != "" && r.b.Styles.Has(style.Paragraph, s) {
		p = r.b.Styles.Resolve(style.Paragraph, s)
	}
	if d, ok := style.Direct(b.Attr, false); ok {
		p = style.Over(p, d)
	}
	together, next := p.KeepTogether != nil && *p.KeepTogether, p.KeepWithNext != nil && *p.KeepWithNext
	if !together && !next {
		return nil
	}
	return &typeset.Look{KeepTogether: together, KeepWithNext: next}
}

// blockLook is the look of a container: its breaks and gaps only.
func (r *renderer) blockLook(b *model.Block) *typeset.Look {
	l := &typeset.Look{}
	if br, ok := style.ParseBreak(b.Attr.Get("page-break-before")); ok {
		l.Break = breakOf(&br)
	}
	if b.Attr.HasClass("PageBreak") && l.Break == typeset.BreakNone {
		l.Break = typeset.BreakPage
	}
	return l
}

// listMarks are a list's items' marks when they are not plain numbers
// or bullets: letters, roman numerals, an enclosed number, a bullet of
// its own (a symbol font's glyph left unmapped prints as the usual
// bullet: the font is not there to draw it).
func listMarks(b *model.Block) []string {
	var marks []string
	switch {
	case b.Ordered && (b.Number != model.Decimal || b.Marker == ")" || b.Marker == "()"):
		n := b.Start
		if n == 0 && b.Number == model.Decimal {
			n = 1
		}
		for i := range b.Children {
			marks = append(marks, model.ListMark(b, n+i))
		}
	case !b.Ordered && b.Attr.Get("bullet") != "" && b.Attr.Get("bullet-font") == "":
		for range b.Children {
			marks = append(marks, b.Attr.Get("bullet"))
		}
	}
	return marks
}

// Margins are the page's margins in points (top, right, bottom, left),
// as written: with mirror-margins its right is the outside, its left the
// inside (without the gutter).
func Margins(b *bundle.Bundle) units.Box {
	w, _ := PageSize(b)
	return margins(b, w)
}

// pageMargins are text page n's margins (from 1): mirrored margins
// swapped on a verso, the gutter on the inside. A title page before the
// text is the first page the side is counted from.
func pageMargins(b *bundle.Bundle, w float64, n int) units.Box {
	m := margins(b, w)
	if b.Layout.Page.TitlePage {
		n++
	}
	m[3], m[1] = b.Layout.Page.SideMargins(n, m[3], m[1])
	return m
}

// InsideMargin is the margin on the binding's side, in points, and how
// it comes about: with mirror-margins the inside (left) margin and the
// gutter; else the smaller of left (with the gutter) and right, since a
// recto's inside is its left and a verso's its right.
func InsideMargin(b *bundle.Bundle) (float64, string) {
	m := Margins(b)
	g := b.Layout.Page.Gutter.Pt()
	if b.Layout.Page.MirrorMargins {
		return m[3] + g, "the inside margin and the gutter, mirrored"
	}
	return min(m[1], m[3]+g), "the smaller of left and right: a verso's inside is its right"
}

// breakOf is the typesetter's break for a page-break-before.
func breakOf(b *style.PageBreak) typeset.Break {
	switch {
	case b == nil || !b.On():
		return typeset.BreakNone
	case *b == style.BreakRecto:
		return typeset.BreakRecto
	case *b == style.BreakVerso:
		return typeset.BreakVerso
	}
	return typeset.BreakPage
}
