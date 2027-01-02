// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package typeset

import (
	"cmp"
	"math"
	"slices"

	"github.com/LaPingvino/inquire/canvas"
)

// Look is how one block prints, over the PDF's own look (InQuire's
// paragraph styles): a nil Look, and each zero field, is the default.
// Only the PDF reads it; Markdown, DOCX and ODT do not.
type Look struct {
	Size    float64 // the text's size, in points
	Leading float64 // a line's height, in sizes
	Bold    *bool
	Italic  *bool
	Mono    bool
	// Color and Background are RGB; nil: black, none. Background is
	// drawn as a Box filled with it (its lines and the gaps between them
	// one fill) when Box is not set.
	Color      *canvas.Ink
	Background *canvas.Ink
	// Box is a frame drawn round the block's lines (box.go): its fill,
	// borders, padding, rounded corners, a badge
	Box   *Box
	Align Align
	// SpaceBefore and SpaceAfter are the gaps over and under the block,
	// in points (nil: the default gap over it, none under it)
	SpaceBefore, SpaceAfter *float64
	// KeepSpace: SpaceBefore is set on the block itself (its direct
	// formatting), kept at the top of a page or column wherever the block
	// lands (pdfWriter.keptAtTop)
	KeepSpace bool
	// IndentLeft and IndentRight are taken off the text's width;
	// IndentFirst is added to the first line's left (negative: hanging)
	IndentLeft, IndentRight, IndentFirst float64
	// Break is where the block starts: on the next page or frame
	Break Break
	// Master binds the block to a master page by name: it starts a
	// new page on that master (Layout.Frames is told the name), the
	// pages after it falling back to the layout's own choice until
	// the next bound block, so a section opener keeps its master
	// however the text before it reflows. BreakRecto or BreakVerso
	// with it also picks the page's side; any other Break is the
	// page break the binding already asks for
	Master string
	// MasterRest is the master the pages after Master's first page
	// use, until the next bound block (or a ClearMasterRest block):
	// a section whose opener is one master and whose continuation
	// pages are another (wide tables past a two-column opener, or
	// the other way round), instead of the sequence's choice. ""
	// with Master: the sequence, as before. Set alone, the block
	// starts a page on it and it governs the pages after too
	MasterRest string
	// ClearMasterRest ends a MasterRest's governing at this block:
	// the pages from here fall back to the layout's own choice
	// (a new section with no binding of its own)
	ClearMasterRest bool
	// Frame binds the block to a named flow frame of the page's
	// master: it starts in that frame, the flow advancing through
	// the frames before it (and on to the next page's, when the
	// frame is behind the text or the page has none of that name
	// ahead). Already in it, it stays. A name no page ahead has is
	// given up on after a page, not chased for ever
	Frame string
	// KeepWithNext keeps the block on the page of what follows it (a
	// heading with a nil Look is kept with it)
	KeepWithNext bool
	// KeepTogether keeps the block (a paragraph, a group) on one page,
	// when it fits on one; KeepSoft: split without a word when it does
	// not (a callout's own keep, not the document's)
	KeepTogether, KeepSoft bool
	// Widows and Orphans are the fewest lines of a paragraph left alone at
	// a page's top and foot (0: 2; 1: no control)
	Widows, Orphans int
	// Font is the text's family ("": the PDF's own face), printed in the
	// face PDFFonts.Family finds for it
	Font string
	// LineHeight, when set, is an office document's line height: the
	// font's own line (its ascent and descent) times Pct, or Exact, or
	// AtLeast points; lines with taller letters or pictures are taller
	LineHeight LineSpacing
	// Tabs are the paragraph's tab stops, positions from its left
	// indent; after them a stop every TabDistance points (0: 1.25cm)
	Tabs        []TabStop
	TabDistance float64
	// LetterSpacing is the room added after each character, in points
	// (tracking; negative tightens); nil: none
	LetterSpacing *float64
	// SmallCaps sets lower-case letters as capitals at 0.8 of the size
	SmallCaps *bool
	// Weight is Font's weight (100–900; 0: what its name says, else
	// 400): its regular face's, Bold the heavier one
	Weight int
	// Hyphenate breaks words at a line's end by their language's
	// patterns (package hyphen): the block's Lang, else Lang, else the
	// document's
	Hyphenate bool
	Lang      string
	// DropCap is how many lines the paragraph's initial letter spans
	// (under 2: none): set large at its left, the first DropCap lines
	// wrapping round it, then full width
	DropCap int
}

// LineSpacing is an office line height (a zero one is unset).
type LineSpacing struct {
	Pct, Exact, AtLeast float64
}

func (l LineSpacing) set() bool { return l.Pct > 0 || l.Exact > 0 || l.AtLeast > 0 }

// TabStop is a tab stop: its position, in points from the paragraph's
// left indent, its alignment ("left", "center", "right", "decimal"),
// the character a decimal stop aligns, what fills up to it.
type TabStop struct {
	Pos    float64
	Align  string
	Char   string
	Leader string
}

// SpanLook is how a span prints over its paragraph's look.
type SpanLook struct {
	Font      string  // a family; "": the paragraph's
	Size      float64 // points; 0: the paragraph's
	Color     *canvas.Ink
	Underline bool
	Bold      bool
	Italic    bool
	// Rise raises the span by a share of its size (0.35: superscript,
	// -0.15: subscript); its size is then 0.7 of the paragraph's
	Rise float64
	// LetterSpacing is the room added after each character, in points
	// (nil: the paragraph's)
	LetterSpacing *float64
	// SmallCaps sets lower-case letters as capitals at 0.8 of the size
	SmallCaps bool
	// Weight is the font's weight (100–900; 0: the paragraph's)
	Weight int
	// Background is a box behind the span's text (RGB; nil: none), as
	// tall as its letters and Padding further out on each side (top,
	// right, bottom, left: the left and right taken into the line's
	// width), its corners rounded by Radius (a pill)
	Background *canvas.Ink
	Padding    [4]float64
	Radius     float64
}

// Align is a paragraph's alignment.
type Align int

// The alignments (justified: every line but a paragraph's last is
// stretched to the measure by its spaces).
const (
	AlignDefault Align = iota
	AlignLeft
	AlignCenter
	AlignRight
	AlignJustify
)

// Break is a block's start on a new page or frame.
type Break int

// The breaks.
const (
	BreakNone  Break = iota
	BreakPage        // on the next page (none on a page nothing is on yet)
	BreakFrame       // in the next frame of the page (the next page after its last)
	BreakRecto       // on the next right-hand (odd) page, a blank page before it if need be
	BreakVerso       // on the next left-hand (even) page, so
)

// Frame is a rectangle on a page, in points from its top left.
type Frame struct {
	X, Y, W, H float64
	// Name is the frame's name in its master ("" unnamed): a block
	// bound to it (Look.Frame) starts in it
	Name string
	// Grow: the frame takes the room its content needs from the
	// frames after it on the page (they move down and shrink in
	// proportion, their feet staying), instead of the content
	// spilling into them before its frame break: an opener's head
	// frame over columns. It does not grow on a page exclusions
	// (anchored frames) cut the chain on, nor past the room the
	// frames after it have to give
	Grow bool
}

// FrameFill is how full one of a page's flow frames is: the height
// its content (the flowing text, the page's own floats) covers of
// the frame's height, in points.
type FrameFill struct {
	Covered, Area float64
}

// Placed is what is on a page besides the flowing text: a frame filled
// with a colour, a picture stretched over it, blocks laid out in it
// (never past it: what does not fit is cut).
type Placed struct {
	Frame
	Fill *canvas.Ink
	// Gradient, when set, fills it instead of Fill
	Gradient *canvas.Gradient
	Image    *Image
	Blocks   []*Block
	// Rotate turns it about its centre, as a Float's
	Rotate float64
}

// Layout lays a document out on pages of its own size, its text flowing
// through frames (InQuire's master pages): set, the PDF has no page
// numbers of its own (Over draws them, as each page is finished). Its
// pages are counted from the
// text's first: a title page (Doc.TitlePage) before it is none of them.
type Layout struct {
	// W and H are the pages' size, in points.
	W, H float64
	// Frames are the frames page n (from 1) flows text into, in order;
	// none is the page inside an inch's margin. master is the master
	// a block starting the page is bound to (Look.Master), "" when
	// none is: the layout's own choice (a sequence) then.
	Frames func(n int, master string) []Frame
	// FramesAhead: Frames may be asked for pages after the one being
	// laid out (a paragraph's width plan walks them, so lines
	// splitting onto a narrower page break for its frames): set only
	// when Frames is a pure function of n and master, with no state
	// of its own to advance (a presentation's is not: its pages are
	// its slides, counted as they are asked for)
	FramesAhead bool
	// Under is what page n has under its text (a master's background,
	// fixed text that does not need the page count); master as Frames'.
	Under func(n int, master string) []Placed
	// Over is what page n has over its text (a running head or foot),
	// laid out as the page is finished, before the next begins, in
	// both writing modes (PDFOptions.Stream): its glyphs take their
	// font codes then, so the two modes' bytes agree. pages is the
	// number of the text's pages when it is known (Pages, from a
	// laying out before; the last page's own number on the last page),
	// and 0 when more pages follow and the count is not known yet: an
	// Over that shows the count is the caller's to settle first
	// (Pages), as render does for a {{pages}} field. master as Frames'.
	Over func(n, pages int, master string) []Placed
	// FrameOverflow is told when the flowing text overflows a frame
	// of page n: spill, the content before a frame break ran excess
	// points into the frames after frame (the frame the break was
	// written from), so the break lands a frame later than written;
	// else content was set excess points past frame's foot (a line
	// or picture taller than the frame), over what follows. Once a
	// page, frame and kind.
	FrameOverflow func(n, frame int, excess float64, spill bool)
	// Pages is the number of the text's pages, known from a laying out
	// before (0: not known): what Over is told, and Labels.
	Pages int
	// Overflow is told when text did not fit page n's frames and went on
	// to the next page without a break asking for it (a slide too full).
	Overflow func(n int)
	// Cut is told when blocks placed in a frame of page n (Under, Over)
	// are longer than the frame: their last lines run past its foot.
	Cut func(n int)
	// Started is told the page (from 1) a block with a Mark starts on,
	// and whether it starts at the top of the page's first frame.
	Started func(mark string, n int, top bool)
	// Filled is told, when page n's flowing text is done, the height the
	// text took in its frames and the room left at the foot of its last
	// frame, in points; with the height of the page's frames (uncut by
	// floats, summed) its own floats' content and the text cover together
	// when a float has content there (covered; else 0) and the frames'
	// height (area): a page set in frames is full though its flowing
	// text is empty. frames is that coverage frame by frame, always:
	// how full each of the page's flow frames is, in their order.
	Filled func(n int, used, free, covered, area float64, frames []FrameFill)
	// Floats are page n's floats (frames anchored to the page), placed
	// when it starts: the text flows around them.
	Floats func(n int) []*Float
	// Placed is told where what a Box names is drawn: a float whole, a
	// block line by line (a line as wide as the column or box it is set
	// in), a table cell as "box/rRcC" (from 1). Page n counts from the
	// text's first (as Started's); x and y are its top left corner in
	// points from the page's top left, y going down.
	Placed func(box string, n int, x, y, w, h float64)
	// Fitted is told each writing line (WritingLine) set closer to fit
	// its line: its block, its underscores (n), their width as their
	// font sets them, letter spacing included (natural), the width they
	// were fitted to and their size (an office file's letter spacing for
	// them is worked out from it: render.FitWritingLines)
	Fitted func(b *Block, n int, natural, width, size float64)
	// MinPages is the fewest pages the text has (from its first): a page
	// a frame is anchored to is made when the text ends before it.
	MinPages int
	// SpaceAtTop keeps a block's space before it at the top of a frame
	// and the last block's space after it at the foot of a box (a float,
	// a cell), as office documents do
	SpaceAtTop bool
	// DeviceCMYK paints every colour in device CMYK (canvas.Ink.Device):
	// a PDF for a press
	DeviceCMYK bool
	// PressProfile paints for a press condition ("fogra39",
	// "fogra47": package press): colours and RGB pictures separated
	// by its parametric model, the PDF carrying its output intent;
	// PressIntent the rendering intent ("" perceptual)
	PressProfile string
	PressIntent  string
	// Held reports whether page n has frames of its own on it (anchored
	// to it by number): a first page holding them is not empty, so a
	// page break before the text's first block is kept there (a cover
	// of frames, the text from page 2), not dropped as at an empty
	// document's start.
	Held func(n int) bool
	// FirstNumber, if set, is the number the text's first page counts
	// as: the PDF's page labels say so (nil: from 1)
	FirstNumber *int
	// Labels, if set, are the PDF's page labels (over FirstNumber), told
	// the number of the text's pages: from each page given (from 1) on,
	// numbered in a style ("D" decimal, "r"/"R" roman, "a"/"A" letters)
	// from First, or with a Prefix alone
	Labels func(pages int) []PageLabel
	// Blank is told the pages (from 1) left blank so a block starts on
	// the side its break asks (BreakRecto, BreakVerso) or to pad the
	// count (PadTo): nothing is drawn on them, not Under nor Over's
	// (Over is still asked as the page is left: it should leave them so)
	Blank func(n int)
	// PadTo, over 1, pads the document with blank pages to a multiple of
	// it (a book's signatures: 4, 8, 16), the title page counted
	PadTo int
	// Trace, if set, is told each line of the flowing text (its notes',
	// its cells' and floats' too) where it is drawn, what it is and
	// where in its block (trace.go)
	Trace func(Trace)
	// NotePlaced, if set, is told each note set at a page's foot when
	// the writing is done: its first block, the page its call is on
	// and the page its first line is set on (a note carried over
	// differs in the two)
	NotePlaced func(first *Block, callPage, setPage int)
	// Begun is told the page (from 1) a block with Tell set starts on,
	// and whether it starts at the top of the page's first frame
	Begun func(b *Block, n int, top bool)
}

// PageLabel is a run of the PDF's page labels from page Page (of the
// text, from 1): Style "D", "r", "R", "a", "A" from First, or a Prefix.
type PageLabel struct {
	Page   int
	Style  string
	First  int
	Prefix string
}

// filled tells the Layout how full the page's frames got. The page
// is ending: its furniture, if its first content never came (a page
// of anchored frames alone), is drawn first, so what its frames
// cover counts it.
func (p *pdfWriter) filled() {
	p.furniture()
	l := p.doc.Layout
	if l.Filled == nil {
		return
	}
	used := p.usedPage
	if !p.atTop {
		used += p.y - p.top
	}
	covered, area, frames := p.covered()
	l.Filled(p.textPage(), used, max(p.limit()-p.y, 0), covered, area, frames)
	p.usedPage, p.inked, p.bands = 0, nil, nil
}

// startPage sets the page's first frame. What is under its text
// (Under, the page floats) waits for its first content (furniture):
// a block bound to a master (Look.Master) may yet land on the fresh
// page and pick another master for it, and nothing else draws on a
// page before its first block, so the order on the page is the one
// drawing them here would give.
func (p *pdfWriter) startPage() {
	p.pageMaster, p.pendingMaster = p.pendingMaster, ""
	if p.pageMaster == "" {
		p.pageMaster = p.restMaster
	}
	p.blank = false
	p.setFrames()
	p.pageFresh = true
	p.furniturePending = true
}

// setFrames asks the Layout for this page's frames, on its master
// (pageMaster), and sets the text in the first of them.
func (p *pdfWriter) setFrames() {
	l := p.doc.Layout
	p.frames = nil
	if l.Frames != nil {
		p.frames = l.Frames(p.textPage(), p.pageMaster)
	}
	if len(p.frames) == 0 {
		p.frames = []Frame{{X: 72, Y: 72, W: l.W - 144, H: l.H - 144}}
	}
	p.baseFrames, p.excl = slices.Clone(p.frames), nil
	p.frameBase = make([]int, len(p.frames))
	for i := range p.frameBase {
		p.frameBase[i] = i
	}
	p.frame, p.frameBreaks, p.frameUsed = 0, 0, nil
	p.setFrame(p.frames[0])
	p.right -= p.inR // (a box's right inset, the text in it going on)
}

// bindPage puts the fresh page (nothing of the text on it, its
// furniture not drawn) on master: a bound block landing where the
// flow left a fresh page starts there, not a page later.
func (p *pdfWriter) bindPage(master string) {
	if p.pageMaster == master {
		return
	}
	p.pageMaster = master
	p.setFrames()
}

// furniture draws what is under the page's text, once: its master's
// background and fixed text (Under) and its page floats, whose
// exclusions cut its frames. A blank page has none.
func (p *pdfWriter) furniture() {
	if !p.furniturePending || p.blank {
		return
	}
	p.furniturePending = false
	l := p.doc.Layout
	if l.Under != nil {
		p.place(l.Under(p.textPage(), p.pageMaster))
	}
	p.pageFloats(p.textPage())
}

func (p *pdfWriter) setFrame(f Frame) {
	p.left, p.right, p.top, p.bottom = f.X, f.X+f.W, f.Y, f.Y+f.H
	p.y, p.atTop = p.top, true
}

// advance goes on in the next frame, or on the next page after the
// page's last; asked tells whether a break asked for it (else the text
// overflowed).
func (p *pdfWriter) advance(asked bool) {
	for len(p.frameUsed) <= p.frame {
		p.frameUsed = append(p.frameUsed, 0)
	}
	if !p.atTop {
		p.frameUsed[p.frame] = max(p.frameUsed[p.frame], p.y-p.top)
	}
	if p.frame+1 < len(p.frames) && !p.atTop {
		p.usedPage += p.y - p.top
		p.bands = append(p.bands, p.band())
	}
	p.finishPage() // this frame's notes at its foot
	if p.frame+1 < len(p.frames) {
		p.frame++
		p.setFrame(p.frames[p.frame])
		p.right -= p.inR
		return
	}
	if !asked && p.doc.Layout.Overflow != nil {
		p.doc.Layout.Overflow(p.textPage())
	}
	p.newPage()
}

// breaks reports whether a look starts its block somewhere else: a
// break, a master binding, or a named flow frame.
func (l *Look) breaks() bool {
	return l != nil && (l.Break != BreakNone || l.Master != "" || l.MasterRest != "" || l.Frame != "")
}

// breakBefore starts a block where its look says.
func (p *pdfWriter) breakBefore(l *Look) {
	if l == nil || p.collect != nil || p.fixed {
		return
	}
	if p.absorbBreak && !p.measuring && len(p.afterStack) <= p.absorbAt && l.breaks() {
		p.absorbBreak = false // taken already, before the block kept with this one
		return
	}
	p.forced = p.forced || l.breaks() && !p.measuring
	if l.ClearMasterRest && !p.measuring {
		p.restMaster = ""
	}
	if (l.Master != "" || l.MasterRest != "") && !p.measuring {
		p.boundBreak(l)
		if l.Frame != "" {
			p.gotoFrame(l.Frame)
		}
		return
	}
	switch l.Break {
	case BreakPage:
		if !p.pageFresh || p.heldStart() {
			p.newPage()
		}
	case BreakFrame:
		p.frameBreak()
	case BreakRecto, BreakVerso:
		odd := l.Break == BreakRecto // a recto is an odd page of the PDF
		switch {
		case !p.pageFresh || p.heldStart():
			if (p.d.PageNo()+1)%2 == 1 != odd {
				p.blankPage()
			}
			p.newPage()
		case p.d.PageNo()%2 == 1 != odd: // an empty page on the other side: left blank
			p.tellBlank()
			p.newPage()
		}
	}
	if l.Frame != "" && !p.measuring {
		p.gotoFrame(l.Frame)
	}
}

// frameName is the name of the flow frame the text is in (its base
// frame's, when exclusions cut it into bands).
func (p *pdfWriter) frameName() string {
	if p.frame >= 0 && p.frame < len(p.frameBase) && p.frameBase[p.frame] < len(p.baseFrames) {
		return p.baseFrames[p.frameBase[p.frame]].Name
	}
	return ""
}

// gotoFrame advances the flow to the named frame: through the frames
// after the one the text is in, on to the next page when the frame
// is behind it. Already in it, the text stays. A name the next page
// has not got either is given up on there (check says unknown_frame
// for a name no master has; a master without it is the sequence's
// choice, not a chase).
func (p *pdfWriter) gotoFrame(name string) {
	for range 2 {
		for p.frameName() != name {
			if p.frame+1 >= len(p.frames) {
				break
			}
			p.advance(true)
		}
		if p.frameName() == name {
			p.frameBreaks = max(p.frameBreaks, p.frame)
			return
		}
		p.advance(true) // the next page
	}
	p.frameBreaks = max(p.frameBreaks, p.frame)
}

// pullBreak takes, before a block kept with the next one, the break
// a block in its kept row asks for: a kicker (keep-with-next) over a
// headline whose style breaks before it starts the headline's page
// itself, above the headline, instead of stranding at the foot of
// the page before or alone on a near-blank one. The headline's own
// break is then absorbed (absorbBreak); on a page (or frame) nothing
// has flowed on yet, absorbing is all it takes.
func (p *pdfWriter) pullBreak(b *Block) {
	if p.collect != nil || p.fixed || p.measuring || !keptWithNext(b) {
		return
	}
	for _, next := range p.following(8) {
		if next.Look.breaks() {
			fresh := p.pageFresh && !p.heldStart()
			if next.Look.Master == "" && next.Look.MasterRest == "" && (next.Look.Break == BreakFrame || next.Look.Frame != "") {
				fresh = p.atTop && (next.Look.Frame == "" || p.frameName() == next.Look.Frame)
			}
			if !fresh {
				p.breakBefore(&Look{Break: next.Look.Break, Master: next.Look.Master, MasterRest: next.Look.MasterRest, Frame: next.Look.Frame})
			}
			p.absorbBreak, p.absorbAt = true, len(p.afterStack)
			return
		}
		if !keptWithNext(next) {
			return
		}
	}
}

// boundBreak starts a block bound to a master (Look.Master) on a new
// page on that master: the fresh page the flow left, when there is
// one (its furniture not drawn yet, so its master can still change),
// else the next page, a blank one before it when its break asks for
// a side the next page is not.
func (p *pdfWriter) boundBreak(l *Look) {
	p.restMaster = l.MasterRest
	if l.Master == "" {
		l = &Look{Break: l.Break, Master: l.MasterRest, MasterRest: l.MasterRest, Frame: l.Frame}
	}
	odd, sided := l.Break == BreakRecto, l.Break == BreakRecto || l.Break == BreakVerso
	fresh := p.pageFresh && p.frame == 0 && p.furniturePending && !p.heldStart()
	switch {
	case fresh && (!sided || p.d.PageNo()%2 == 1 == odd):
		p.bindPage(l.Master)
	case fresh: // an empty page on the other side: left blank
		p.tellBlank()
		p.pendingMaster = l.Master
		p.newPage()
	default:
		if sided && (p.d.PageNo()+1)%2 == 1 != odd {
			p.blankPage()
		}
		p.pendingMaster = l.Master
		p.newPage()
	}
}

// frameBreak goes on in the next frame, as a block's frame break
// asks. Content that already spilled past the frame the break was
// written from (the breaks taken on this page say which) is told as
// a frame overflow: the break lands a frame later than written, and
// what follows is set where the spilled content already is.
func (p *pdfWriter) frameBreak() {
	intended := p.frameBreaks + 1 // the frame the break lands in, as written
	if p.frame >= intended && !p.measuring {
		spill := 0.0
		if !p.atTop {
			spill = p.y - p.top
		}
		for i := intended; i < p.frame && i < len(p.frameUsed); i++ {
			spill += p.frameUsed[i]
		}
		if spill > 0.5 {
			p.frameOverflow(intended-1, spill, true)
		}
	}
	p.frameBreaks++
	p.advance(true)
}

// frameOverflow tells the Layout a frame of this page overflowed by
// excess points (Layout.FrameOverflow), once a page, frame and kind.
// frame is a frame of the page as the text flows through them; the
// Layout is told the base frame it is a band of.
func (p *pdfWriter) frameOverflow(frame int, excess float64, spill bool) {
	l := p.doc.Layout
	if l == nil || l.FrameOverflow == nil || p.measuring || p.collect != nil || p.fixed {
		return
	}
	base := frame
	if frame >= 0 && frame < len(p.frameBase) {
		base = p.frameBase[frame]
	}
	kind := 0
	if spill {
		kind = 1
	}
	k := [3]int{p.textPage(), base, kind}
	if p.overflowTold[k] {
		return
	}
	if p.overflowTold == nil {
		p.overflowTold = map[[3]int]bool{}
	}
	p.overflowTold[k] = true
	l.FrameOverflow(p.textPage(), base, excess, spill)
}

// blankPage adds a page left blank: nothing under its text, no floats,
// no notes carried on (they go on the page after it).
func (p *pdfWriter) blankPage() {
	if p.textPage() > 0 {
		p.filled()
	}
	p.leavePage(false)
	p.d.AddPage()
	p.y, p.atTop, p.usedPage = p.top, true, 0
	p.tellBlank()
}

// tellBlank tells the Layout this page is blank.
func (p *pdfWriter) tellBlank() {
	p.blank = true
	if l := p.doc.Layout; l != nil && l.Blank != nil && p.textPage() > 0 {
		l.Blank(p.textPage())
	}
}

// heldStart reports whether the text has not begun and its first page
// holds frames of its own (Layout.Held): a break there is kept.
func (p *pdfWriter) heldStart() bool {
	l := p.doc.Layout
	return p.pageFresh && p.textPage() == 1 && l.Held != nil && l.Held(1)
}

// place lays out what is placed on a page, each in its frame, the
// flowing text's place kept.
func (p *pdfWriter) place(ps []Placed) {
	if len(ps) == 0 {
		return
	}
	saved := [6]float64{p.left, p.right, p.top, p.bottom, p.y, 0}
	atTop, fixed, fresh := p.atTop, p.fixed, p.pageFresh
	p.fixed = true
	defer p.asideBoxes()()
	// a page's furniture (a master's background, its fixed text, the
	// page numbers): artifacts, not the document's text
	was := p.tag.SetStruct(nil)
	art := p.tag.Artifacts(true)
	defer func() { p.tag.Artifacts(art); p.tag.SetStruct(was) }()
	for _, pl := range ps {
		if t, dx, ok := turner(p.d); ok && math.Mod(pl.Rotate, 360) != 0 { // turned about its centre, its text across a quarter turn
			cx, cy := pl.X+pl.W/2, pl.Y+pl.H/2
			if math.Mod(math.Abs(pl.Rotate), 180) == 90 {
				pl.W, pl.H = pl.H, pl.W
			}
			pl.X, pl.Y = cx-pl.W/2, cy-pl.H/2
			t.Turn(cx+dx, cy, pl.Rotate)
			pl.Rotate = 0
			p.place([]Placed{pl})
			t.EndTurn()
			continue
		}
		switch {
		case pl.Gradient != nil:
			p.d.FillGradient(pl.X, pl.Y, pl.W, pl.H, 0, *pl.Gradient)
		case pl.Fill != nil:
			p.d.SetFillInk(*pl.Fill)
			p.d.Rect(pl.X, pl.Y, pl.W, pl.H, "F")
		}
		if pl.Image != nil {
			if pc := p.pic(pl.Image); pc.err == nil {
				p.drawFitted(pl.Image, pc, pl.X, pl.Y, pl.W, pl.H, 0)
			}
		}
		if len(pl.Blocks) > 0 {
			p.setFrame(pl.Frame)
			p.blocks(pl.Blocks, 0, false)
		}
	}
	p.left, p.right, p.top, p.bottom, p.y = saved[0], saved[1], saved[2], saved[3], saved[4]
	p.atTop, p.fixed, p.pageFresh = atTop, fixed, fresh
}

// leavePage finishes the current page, for good: its notes at its
// foot, the parts of the boxes the text is in that lie on it (drawn
// under their lines, as the next line on another page would have
// closed them), what is over its text (Layout.Over: none on a title
// page, which is none of the text's pages), and, streaming, its
// content stream flushed and dropped (PDFOptions.Stream). Nothing
// draws on the page afterwards: the footnotes are placed before it
// is left, a box's part is closed here rather than at its next line,
// and links to it are annotations and destinations, written at the
// end from the index that stays. final: it is the document's last
// page, so Over is told the count.
func (p *pdfWriter) leavePage(final bool) {
	if p.d.PageNo() == 0 {
		return
	}
	p.furniture()  // a page nothing flowed on: its master's background, its anchored frames
	p.finishPage() // its notes at its foot
	for _, r := range p.boxStack {
		if r.part != nil && r.part.page == p.d.PageNo() {
			r.close(p, false) // cut at the page's foot; the box goes on
		}
	}
	if l := p.doc.Layout; l != nil && l.Over != nil && p.textPage() >= 1 {
		pages := l.Pages
		if pages == 0 && final {
			pages = p.textPage()
		}
		p.place(l.Over(p.textPage(), pages, p.pageMaster))
	}
	if p.stream {
		if err := p.tag.FlushPage(p.d.PageNo()); err != nil && p.flushErr == nil {
			p.flushErr = err
		}
		if p.flushed != nil {
			p.flushed(p.d.PageNo())
		}
	}
}

// textPage is the page's number counted from the text's first (after a
// title page): the Layout's.
func (p *pdfWriter) textPage() int { return p.d.PageNo() - p.skip }

// looked is the base style with a block's look over it, its face
// found.
func (p *pdfWriter) looked(base style, l *Look) style {
	st := p.resolved(lookedOver(base, l))
	st.hyph = nil
	if l != nil && l.Hyphenate {
		lang := l.Lang
		if p.cur != nil && p.cur.Lang != "" {
			lang = p.cur.Lang
		}
		st.hyph = p.hyphenator(cmp.Or(lang, p.doc.Lang))
	}
	return st
}

func lookedOver(base style, l *Look) style {
	base.widows, base.orphans = widowsOf(l), orphansOf(l)
	if l == nil {
		return base
	}
	if l.Font != "" {
		base.fontName = l.Font
	}
	if l.LineHeight.set() {
		base.lh = l.LineHeight
	}
	if len(l.Tabs) > 0 || l.TabDistance > 0 {
		base.tabs = &tabSet{l.Tabs, l.TabDistance}
	}
	if l.Size > 0 {
		base.size = l.Size
	}
	if l.Leading > 0 {
		base.lead = l.Leading
	}
	if l.Bold != nil {
		base.bold = *l.Bold
	}
	if l.Italic != nil {
		base.italic = *l.Italic
	}
	if l.Mono {
		base.mono = true
	}
	if l.Color != nil {
		base.color = *l.Color
	}
	if l.LetterSpacing != nil {
		base.track = *l.LetterSpacing
	}
	if l.SmallCaps != nil {
		base.smallCaps = *l.SmallCaps
	}
	if l.Weight > 0 {
		base.weight = l.Weight
	}
	if l.DropCap > 0 {
		base.dropCap = l.DropCap
	}
	return base
}

// spanLooked is a span's style with its look over it.
func spanLooked(st style, l *SpanLook) style {
	if l == nil {
		return st
	}
	if l.Size > 0 {
		st.size = l.Size
	}
	if l.Font != "" {
		st.fontName = l.Font
	}
	if l.Color != nil {
		st.color = *l.Color
	}
	st.underline = st.underline || l.Underline
	st.bold = st.bold || l.Bold
	st.italic = st.italic || l.Italic
	if l.Rise != 0 {
		st.rise = st.size * l.Rise
		st.size *= 0.7
	}
	if l.LetterSpacing != nil {
		st.track = *l.LetterSpacing
	}
	if l.SmallCaps {
		st.smallCaps = true
	}
	if l.Weight > 0 {
		st.weight = l.Weight
	}
	if l.Background != nil {
		st.hl = highlight{on: true, color: *l.Background, pad: l.Padding, radius: l.Radius}
	}
	return st
}

// gapBefore is the gap over a block: its look's, else def.
func gapBefore(l *Look, def float64) float64 {
	if l != nil && l.SpaceBefore != nil {
		return *l.SpaceBefore
	}
	return def
}

// gapAfter puts the gap a block's look wants under it.
func (p *pdfWriter) gapAfter(l *Look) {
	if l != nil && l.SpaceAfter != nil {
		p.gap(*l.SpaceAfter)
	}
}

// alignOf is the alignment a look gives (left by default).
func alignOf(l *Look) align {
	if l == nil {
		return alignLeft
	}
	switch l.Align {
	case AlignCenter:
		return alignCenter
	case AlignRight:
		return alignRight
	case AlignJustify:
		return alignJustify
	}
	return alignLeft
}

// indents are the block's left and right edges and its first line's
// indent, by its look.
func indents(l *Look, left, right float64) (float64, float64, float64) {
	if l == nil {
		return left, right, 0
	}
	return left + l.IndentLeft, right - l.IndentRight, l.IndentFirst
}

// shifted draws dx further right: the lines of a block that went on to
// another frame, laid out for the first.
type shifted struct {
	canvas.Drawer
	dx float64
}

// placed tells the Layout's Placed that what the boxes name is drawn at
// x, y (in the drawer's coordinates: those of a float's text are shifted
// to the float), w × h.
func (p *pdfWriter) placed(boxes []string, x, y, w, h float64) {
	l := p.doc.Layout
	if l == nil || l.Placed == nil || len(boxes) == 0 {
		return
	}
	for d := p.d; ; {
		s, ok := d.(shifted)
		if !ok {
			break
		}
		x += s.dx
		d = s.Drawer
	}
	for _, b := range boxes {
		l.Placed(b, p.textPage(), x, y, w, h)
	}
}

func (s shifted) SetXY(x, y float64) { s.Drawer.SetXY(x+s.dx, y) }
func (s shifted) SetX(x float64)     { s.Drawer.SetX(x + s.dx) }
func (s shifted) GetX() float64      { return s.Drawer.GetX() - s.dx }
func (s shifted) Rect(x, y, w, h float64, st string) {
	s.Drawer.Rect(x+s.dx, y, w, h, st)
}
func (s shifted) FillGradient(x, y, w, h, r float64, g canvas.Gradient) {
	s.Drawer.FillGradient(x+s.dx, y, w, h, r, g)
}
func (s shifted) RoundRect(x, y, w, h, r float64, st string) {
	s.Drawer.RoundRect(x+s.dx, y, w, h, r, st)
}
func (s shifted) Link(x, y, w, h float64, link int) { s.Drawer.Link(x+s.dx, y, w, h, link) }
func (s shifted) LinkString(x, y, w, h float64, url string) {
	s.Drawer.LinkString(x+s.dx, y, w, h, url)
}
func (s shifted) PlaceImage(name string, x, y, w, h float64) {
	s.Drawer.PlaceImage(name, x+s.dx, y, w, h)
}

// spaceAtTop tells whether the flowing text keeps a block's space before
// it at a frame's top (Layout.SpaceAtTop), the first block's too.
func (p *pdfWriter) spaceAtTop() bool {
	return p.doc.Layout.SpaceAtTop && !p.fixed && p.collect == nil
}
