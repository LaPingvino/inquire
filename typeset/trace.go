// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package typeset

// The layout's trace (Layout.Trace): what was drawn where, line by line,
// so a check can say what laying out did (a heading stranded at a page's
// foot, a table's header left alone, a widow that could not be kept off)
// with the page it happened on.

// TraceKind is what a traced line is.
type TraceKind int

// The kinds of lines traced.
const (
	TraceOther   TraceKind = iota // a code line, a rule, a list mark's empty line
	TraceLine                     // a line of a paragraph or heading
	TraceRow                      // a table's row (Row, Rows; Header, Repeat)
	TracePicture                  // a picture on a line of its own
	TraceCaption                  // a line of a picture's caption
	TraceOverflow                 // a table cell's content wider than its column: Note says what
	TraceLabels                   // an SVG whose text overlaps or is cut by its edges: Note says what
	TraceShrunk                   // a picture asked wider than its column, set smaller: Note says how
)

// Trace is a line laid out: its kind, the block it is of (and the
// top-level block's Mark), the page (from 1, the text's) and frame it is
// in, its box (in points from the page's top left, y going down), and by
// kind its place in its block.
type Trace struct {
	Kind  TraceKind
	Block *Block
	Mark  string
	Page  int
	Frame int
	// Box: the line's left, top, width (its column's, or the cell's)
	// and height
	X, Y, W, H float64
	// Line of Lines: a paragraph's or heading's line, from 0; Widows and
	// Orphans the fewest it asked for at a page's top and foot
	Line, Lines     int
	Widows, Orphans int
	// Row of Rows: a table's row, from 0; Header: a header row; Repeat:
	// a header row drawn again at the top of a page the table goes on to
	Row, Rows      int
	Header, Repeat bool
	// Col is an overflowing cell's column, from 0
	Col int
	// Area is the page's text area where it is drawn (its frames
	// together): what it should stay inside
	Area Frame
	// Forced: the first line after a block's break (page-break-before, a
	// part's start, a PageBreak)
	Forced bool
	// Broken: the line ends inside a word too long for it, broken to
	// fit; what of the word is on the line
	Broken string
	// Hyphen: the line ends at a hyphen the typesetter put in (the
	// word goes on on the next line)
	Hyphen bool
	// Past is how far the line's own content (its text, a picture) goes
	// past the right edge of its box, in points (0: inside it)
	Past float64
	// Collected: laid out apart and drawn where it goes (a note at a
	// page's foot, a cell's or a frame's lines)
	Collected bool
	// Note is what an Overflow or Shrunk line says
	Note string
}

// traceHere is the trace the next line emitted is told with: its kind
// and place in its block (the rest is filled where it is drawn).
func (p *pdfWriter) traceHere(t Trace) { p.trace = t }

// traced tells the Layout's Trace what was drawn at x, y, w × h in the
// drawer's coordinates (a cell's or float's text shifted to it).
func (p *pdfWriter) traced(t Trace, x, y, w, h float64) {
	l := p.doc.Layout
	if l == nil || l.Trace == nil {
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
	t.Page, t.Frame, t.Area = p.textPage(), p.frame, p.textArea()
	t.X, t.Y, t.W, t.H = x, y, w, h
	l.Trace(t)
}

// tell tells the Layout's Trace a finding laid out but not drawn as a
// line of its own (a cell's overflow, a picture shrunk), at the box given.
func (p *pdfWriter) tell(kind TraceKind, note string, x, y, w, h float64) {
	if p.collect != nil && p.measuring || p.fixed {
		return
	}
	p.traced(Trace{Kind: kind, Block: p.cur, Mark: p.topMark, Note: note}, x, y, w, h)
}

// tellCell tells the Layout's Trace a table cell (row ri, column c)
// whose content (what, a word broken to fit) is wider than its column.
func (p *pdfWriter) tellCell(ri, c int, what string, x, y, w, h float64) {
	if p.collect != nil && p.measuring || p.fixed {
		return
	}
	p.traced(Trace{Kind: TraceOverflow, Block: p.cur, Mark: p.topMark, Row: ri, Col: c, Note: what}, x, y, w, h)
}
