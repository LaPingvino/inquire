// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

// Package typeset lays a document out on pages and draws it as a PDF
// (canvas, pdfw): line breaking and justification, tab stops, pages and
// the frames text flows through, frames anchored to a page or a
// paragraph that the text wraps around, footnotes (at the page's foot,
// after each chapter or after the text), tables, pictures, a title page,
// a tagged PDF's structure. It takes a document already lowered into
// boxes of text: blocks with their look (Look) and spans of formatted
// text. render lowers InQuire's model (model, style, layout) into it;
// nothing else makes one, so a document has one model, InQuire's, and
// one typesetter, this.
package typeset

import (
	"github.com/LaPingvino/inquire/canvas"
	"io/fs"
	"strings"
	"time"

	"github.com/LaPingvino/inquire/images"
	"github.com/LaPingvino/inquire/metafile"
	"github.com/LaPingvino/inquire/pace"
)

// Kind is a block's kind.
type Kind int

const (
	Para      Kind = iota
	Heading        // Level 1–6
	Quote          // Children: the quoted blocks
	List           // Children: Items; Ordered, Start
	Item           // Children: the item's blocks
	Code           // Text: the lines, as they are
	Rule           // a break: * * *
	Table          // Rows: cells of spans, the first the header
	CellTable      // Grid: a table whose cells hold blocks
	Group          // Children: blocks that print as they are, one element (Tag) in the structure
)

// Block is a paragraph, a heading, a quote, a list or one of its items, a
// piece of code, a break or a table.
type Block struct {
	Kind     Kind
	Level    int
	Spans    []Span
	Children []*Block
	Ordered  bool
	Start    int // an ordered list's first number
	// Marks are a list's items' marks as written ("c)", "(iv)", "➢");
	// nil: numbers from Start, or bullets
	Marks []string
	Text  string
	Rows  [][][]Span
	// CellSpans is a Table's cells' spans, parallel to Rows (nil:
	// none); a covered cell's place is skipped when the table prints.
	CellSpans [][]CellSpan
	// Headless: a table whose first row is no header
	Headless bool
	// TableLook is a Table's look (its table style's): nil, the PDF's own
	TableLook *TableLook
	// ID is a heading's anchor (a link to #id goes to it; "" if none)
	ID string
	// Lang is the block's language where it is not the document's (a
	// BCP 47 tag): its structure element's /Lang in a tagged PDF.
	Lang string
	// Tag is the structure element a paragraph is tagged as when it is
	// not a P (a slide's title, drawn as a paragraph: H2; "" P), or a
	// Group (a quotation, its paragraphs styled: BlockQuote; "" Div).
	Tag string
	// Mark names the block to a Layout's Started (InQuire's address);
	// it is not printed.
	Mark string
	// MarginNote is a block printed in the page's margin beside the
	// block's first line (its first baseline on the block's), on the
	// side Doc.MarginNotes says or MarginSide; a note over one before it
	// on that side of the page goes down under it
	MarginNote *Block
	MarginSide string
	// Tell has the Layout's Begun told the page the block starts on
	Tell bool
	// Boxes name the block to a Layout's Placed (InQuire's block ids, an
	// outer one first): every line it lays out, its own blocks' too, is
	// told under each.
	Boxes []string
	// Look is how the block prints over the default (nil: the default;
	// pdf_layout.go)
	Look *Look
	// Float makes the block a frame anchored where it stands (floats.go):
	// placed in its column from where the text has got to, not flowed
	Float *Float
	// Grid is a CellTable block's table (grid.go)
	Grid *Grid
}

// TableLook is how a simple table (Table) prints: its cells' text in
// Cell's look over the body text's, its header row bold (unless
// HeaderPlain), Padding inside each cell's border (top, right, bottom,
// left), its rules Border wide in Rule's colour (Border < 0: none), its
// header row on Fill, and its columns Cols wide: a width in points, a
// share of the text's width (Pct, 0–1), a share of what is left after
// those (Share, a weight), or (all 0) as wide as their text needs.
// CellSpan is a table cell's span: how many columns (Cols) and rows
// (Rows) the cell at its origin covers; the zero value is 1×1. Cols is
// laid out (the cell is set across its columns); Rows is laid out too:
// the cell's content is shared over its rows (what they lack is added
// to them evenly), its box spans them, and a group of rows one cell
// spans over is kept on one page when it fits one — a group taller
// than a page is split at the break, the cell drawn in segments, a
// piece on each of its rows, its lines flowing from row to row.
type CellSpan struct {
	Cols, Rows int
}

// SpanAt is the span of the cell at row r, column c (1×1 by default).
func (b *Block) SpanAt(r, c int) CellSpan {
	s := CellSpan{1, 1}
	if r < len(b.CellSpans) && c < len(b.CellSpans[r]) {
		if b.CellSpans[r][c].Cols > 0 {
			s.Cols = b.CellSpans[r][c].Cols
		}
		if b.CellSpans[r][c].Rows > 0 {
			s.Rows = b.CellSpans[r][c].Rows
		}
	}
	return s
}

// CoveredAt reports whether the cell at row r, column c is covered by
// another cell's span.
func (b *Block) CoveredAt(r, c int) bool {
	for or := 0; or <= r && or < len(b.CellSpans); or++ {
		for oc := 0; oc <= c && oc < len(b.CellSpans[or]); oc++ {
			if or == r && oc == c {
				continue
			}
			s := b.SpanAt(or, oc)
			if r < or+s.Rows && c < oc+s.Cols {
				return true
			}
		}
	}
	return false
}

type TableLook struct {
	Cell        *Look
	HeaderPlain bool
	Padding     *[4]float64
	Border      float64
	Rule        *canvas.Ink
	Fill        *canvas.Ink
	// CellFill fills the body rows' cells (its table style's background;
	// nil: none); Fill the header row's (its header-background, else
	// CellFill, else the default grey)
	CellFill *canvas.Ink
	// HeaderInk is the header row's text colour (its table style's
	// header-color, else black or white reading on its
	// header-background; nil: the cells' colour)
	HeaderInk *canvas.Ink
	// CellFills are cells' own fills, parallel to Rows (nil entry: the
	// row's fill); a spanned cell's fill covers its whole span, its
	// padding included
	CellFills [][]*canvas.Ink
	Cols      []ColWidth
	// Align are the columns' alignments (AlignDefault: left, or right
	// in a table read right to left)
	Align []Align
}

// ColWidth is a table column's width as the document asks it: Pt
// points, Pct of the text's width, or Share of what is left (none:
// as its text needs).
type ColWidth struct {
	Pt, Pct, Share float64
}

// Span is text in one format, a line break, a footnote, a picture or a
// frame set as a character.
type Span struct {
	Text                 string
	Bold, Italic, Strike bool
	Code                 bool   // in a monospaced font
	Link                 string // where the text links to
	// PlainLink prints a link as the text around it, not blue and
	// underlined (a table of contents' entry, as word processors show it)
	PlainLink bool
	Break     bool // a line break, without text
	Note      []*Block
	// Image, when set, makes the span a picture (Text its alt text).
	Image *Image
	// Look is how the span prints over its paragraph (nil: as the
	// paragraph)
	Look *SpanLook
	// Box, when set, makes the span a frame set as a character in the
	// line (its Y from the baseline: negative, its top above it)
	Box *Float
}

// Image is a picture in the text: Src as the document names it, its alt
// text and its title (a block picture's caption), Data its file (nil:
// what Src holds in itself, a data: URI; one on the web is never
// fetched, it prints as a placeholder).
type Image struct {
	Src, Alt, Title string
	Data            []byte
	// W and H are its size in points when the document gives it (0: the
	// picture's own)
	W, H float64
	// Fit is how it fills its slot (W by H, a frame's box): "cover"
	// scales it to cover the slot and crops what runs past, "contain"
	// scales it to fit inside and letterboxes; "" stretches it to a
	// slot given both sides, else keeps its proportions. FocalX and
	// FocalY are where the crop or letterbox is centred, shares of
	// the slot (0.5, 0.5 the centre; FocalSet false: the centre)
	Fit            string
	FocalX, FocalY float64
	FocalSet       bool
	// Mat is a block picture's frame drawn tight round its slot (and
	// its caption under it): its fill behind the picture (a contain
	// letterbox shows it), its padding the mat's width, its border
	// and rounded corners, the picture clipped to them. Nil: none
	Mat *Box
	// Anchored: drawn X, Y from its paragraph's left edge and top (a
	// picture anchored to the paragraph in a frame's text). The
	// paragraph's text goes on under it, unless Through (the text runs
	// over it); a paragraph with no text keeps its line under the
	// picture's top.
	Anchored bool
	Through  bool
	X, Y     float64
	// Make, if set, draws the picture for the room it is laid out in (a
	// diagram InqWire lays out for its column, docs/DIAGRAMS.md), fonts
	// the faces an SVG's text prints in. It is offered the room where it
	// stands and what the layout could give it instead (Room), and gives
	// the picture (an SVG) and its size in points, or asks for that
	// room first (Made.Next, Made.GrowW/GrowH); it is asked again for
	// another room. Data is what it gave last.
	Make func(fonts metafile.Fonts, room Room) Made
}

// Room is the room a picture drawn for its room (Image.Make) is offered
// where it is laid out, and what the layout could give it instead: the
// next column or page in the text's flow, a frame grown within its
// page.
type Room struct {
	// W is the column's (or frame's) width, H the most height it may
	// take there under its caption (in the text's flow: what is left of
	// the column).
	W, H float64
	// Fresh is the height under its caption at the top of the next
	// column or page; 0 when it cannot move (at the top already, in a
	// frame, a note, a table cell).
	Fresh float64
	// GrowW and GrowH are the most room it may take in a frame that
	// may grow within its page (0: it cannot).
	GrowW, GrowH float64
	// Page is the page it is laid out on, counted as check counts them
	// (from 1, a title page not counted); From the page it was
	// moved from (Made.Next; 0: not moved) and Left the height that was
	// left there.
	Page, From int
	Left       float64
	// GrownW and GrownH are the room it had before its frame grew
	// (Made.GrowW/GrowH; 0: not grown).
	GrownW, GrownH float64
}

// Made is what Image.Make gives: the picture and its printed size, or a
// request for more room first.
type Made struct {
	Data []byte
	W, H float64
	// Next asks to be moved, caption and all, to the next column or
	// page, and asked again there.
	Next bool
	// GrowW and GrowH ask its frame to grow so that its room is this
	// large (within Room.GrowW/GrowH).
	GrowW, GrowH float64
}

// Picture is the picture a paragraph is, when it holds one alone (and
// spaces): a block picture, printed on a line of its own at the text's
// width (never larger), its title under it.
func (b *Block) Picture() *Image {
	if b.Kind != Para {
		return nil
	}
	var img *Image
	for _, s := range b.Spans {
		switch {
		case s.Image != nil && img == nil && !s.Image.Anchored:
			img = s.Image
		case s.Image != nil, s.Box != nil, s.Note != nil, !s.Break && strings.TrimSpace(s.Text) != "":
			return nil
		}
	}
	return img
}

// Doc is a document to lay out.
type Doc struct {
	// Title is the PDF's title (its metadata)
	Title  string
	Blocks []*Block
	// TitlePage is a page of its own before the text, its lines centred
	// (the title, then who wrote it); nil: none.
	TitlePage []string
	// NotesAt is where the footnotes print, NotesPerChapter whether their
	// numbers start again in each chapter.
	NotesAt         NotesPlace
	NotesPerChapter bool
	// Lang is the document's language, a BCP 47 tag ("en", "ar"; "": not
	// known): what a screen reader reads its PDF in, and the language the
	// computer's fonts are asked in for the characters the PDF's fonts
	// have not got (Han characters in its region's forms).
	Lang string
	// Layout is the pages' size and the frames the text flows through
	// (pdf_layout.go); nil: A4 pages, the text an inch inside their edges.
	Layout *Layout
	// Warn, if set, is told what is drawn otherwise than asked, by a
	// code (InQuire's check codes) and a message: a picture that cannot
	// be drawn, an SVG element left out, a font not found.
	Warn func(code, msg string)
	// MarginNotes is where blocks' margin notes go (margin.go)
	MarginNotes MarginNotes
	// Created is when the PDF says it was made (its dates); zero: now.
	// Set, the same document laid out the same way is the same bytes.
	Created time.Time
}

// MarginNotes is where a block's margin note (Block.MarginNote) prints:
// Side "outside" (the default: a recto's right, a verso's left),
// "inside", "left" or "right"; Gap points from the text; Width (0: the
// margin less twice the gap).
type MarginNotes struct {
	Side       string
	Gap, Width float64
}

// warn tells Warn, if set.
func (d *Doc) warn(code, msg string) {
	if d.Warn != nil {
		d.Warn(code, msg)
	}
}

// noFiles reads no file: a picture without its data is what its address
// holds in itself (a data: URI), else a placeholder.
var noFiles = images.New(images.FilesFunc(func(string) ([]byte, error) { return nil, fs.ErrNotExist }))

// picture is the picture img names, read.
func (d *Doc) picture(img *Image) *images.Picture {
	if img.Data != nil {
		p := &images.Picture{Src: img.Src, Data: img.Data}
		p.Image, p.Err = images.Decode(img.Data, img.Src)
		return p
	}
	return noFiles.Load(img.Src)
}

// NotesPlace is where a PDF's footnotes print.
type NotesPlace int

const (
	NotesAtPageFoot   NotesPlace = iota // at the foot of the page that refers to them
	NotesAtChapterEnd                   // after each chapter (its top-level heading's)
	NotesAtEnd                          // after the document
)

// collapse makes each run of spaces, tabs and line breaks one space (a
// loop: the regexp it was took half of reading a novel's passages).
func collapse(s string) string {
	if !strings.ContainsAny(s, "\t\r\n") && !strings.Contains(s, "  ") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	space := false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case ' ', '\t', '\r', '\n':
			if !space {
				b.WriteByte(' ')
			}
			space = true
		default:
			b.WriteByte(c)
			space = false
		}
	}
	return b.String()
}

// text is the document's text and its title page's, the notes' after
// it: the characters its fonts are looked up for.
func (d *Doc) text() string {
	var b strings.Builder
	var walk func(bs []*Block)
	spans := func(ss []Span) {
		for _, s := range ss {
			b.WriteString(s.Text)
			if s.Note != nil {
				walk(s.Note)
			}
			b.WriteByte(' ')
		}
	}
	walk = func(bs []*Block) {
		for _, bl := range bs {
			pace.Yield()
			spans(bl.Spans)
			b.WriteString(bl.Text)
			for _, r := range bl.Rows {
				for _, c := range r {
					spans(c)
				}
			}
			walk(bl.Children)
			walk(cellBlocks(bl))
			if bl.Look != nil && bl.Look.Box != nil && bl.Look.Box.Badge != nil { // a badge's glyph
				spans(bl.Look.Box.Badge.Text)
			}
			if bl.Float != nil {
				walk(bl.Float.Blocks)
			}
			b.WriteByte('\n')
		}
	}
	walk(d.Blocks)
	b.WriteString(strings.Join(d.TitlePage, "\n"))
	return b.String()
}

// spansText is spans' text, unformatted.
func spansText(spans []Span) string {
	var b strings.Builder
	for _, s := range spans {
		if s.Break {
			b.WriteString(" ")
		}
		b.WriteString(s.Text)
	}
	return strings.TrimSpace(collapse(b.String()))
}

// a4 is A4's size, in points.
var a4 = [2]float64{595.28, 841.89}
