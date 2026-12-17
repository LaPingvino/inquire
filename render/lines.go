package render

import (
	"strings"

	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/typeset"
)

// Line is a line of a document as laid out (typeset's trace): what it
// is, the block it is of, where it is drawn, and by kind its place in
// its block. A check reads them to say what laying out did, page by page
// (check/layoutcheck).
type Line struct {
	// Kind: "line" (a paragraph's or heading's), "row" (a table's),
	// "picture", "caption", "overflow" (a cell's content wider than its
	// column), "shrunk" (a picture set narrower than asked), "labels" (an
	// SVG's text overlapping, or cut by its edges), "other"
	Kind string `json:"kind"`
	// Block numbers the blocks (the same for every line of one); What is
	// its kind (paragraph, heading, table, grid, code, rule, list, quote);
	// Style its paragraph style or class, Caption: a table's or figure's
	// caption (style Caption, or a counter of figures or tables)
	Block   int    `json:"block"`
	What    string `json:"what"`
	Style   string `json:"style,omitempty"`
	Caption bool   `json:"caption,omitempty"`
	// Address is the top-level block's address, ID the block's own id,
	// Text its first words
	Address string `json:"address,omitempty"`
	ID      string `json:"id,omitempty"`
	Text    string `json:"text,omitempty"`
	// Page (from 1, the text's: a title page not counted) and Frame (its
	// column or frame on the page, from 0); its box, in points from the
	// page's top left
	Page  int     `json:"page"`
	Frame int     `json:"frame"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	W     float64 `json:"w"`
	H     float64 `json:"h"`
	// Line of Lines (a paragraph's, from 0), with the Widows and Orphans
	// it asked for; Row of Rows (a table's, from 0), Header (a header
	// row), Repeat (drawn again at a page's top)
	Line    int  `json:"line,omitempty"`
	Lines   int  `json:"lines,omitempty"`
	Widows  int  `json:"widows,omitempty"`
	Orphans int  `json:"orphans,omitempty"`
	Row     int  `json:"row,omitempty"`
	Col     int  `json:"col,omitempty"`
	Rows    int  `json:"rows,omitempty"`
	Header  bool `json:"header,omitempty"`
	Repeat  bool `json:"repeat,omitempty"`
	// Past: how far its content runs past its box's right edge, in
	// points; Broken: it ends inside a word too long for a line, broken
	// to fit (what of the word it holds); Collected: laid out apart (a note, a cell's or frame's
	// text); Note: what an overflow or a shrunk picture says
	Past   float64 `json:"past,omitempty"`
	Broken string  `json:"broken,omitempty"`
	// Hyphen: the line ends at a hyphen the typesetter put in
	Hyphen bool `json:"hyphen,omitempty"`
	// Forced: the first line after a break the document asks (a page
	// break, a part's start)
	Forced bool `json:"forced,omitempty"`
	// Area is the page's text area (its frames together), in points
	Area      [4]float64 `json:"area"`
	Collected bool       `json:"collected,omitempty"`
	Note      string     `json:"note,omitempty"`
}

var traceKinds = map[typeset.TraceKind]string{typeset.TraceOther: "other", typeset.TraceLine: "line", typeset.TraceRow: "row",
	typeset.TracePicture: "picture", typeset.TraceCaption: "caption", typeset.TraceOverflow: "overflow", typeset.TraceShrunk: "shrunk",
	typeset.TraceLabels: "labels"}

var blockKinds = map[typeset.Kind]string{typeset.Para: "paragraph", typeset.Heading: "heading", typeset.Quote: "quote",
	typeset.List: "list", typeset.Item: "item", typeset.Code: "code", typeset.Rule: "rule", typeset.Table: "table",
	typeset.CellTable: "grid", typeset.Group: "group"}

// lines gathers the trace into Lines.
type lines struct {
	r    *renderer
	list []Line
	seq  map[*typeset.Block]int
}

func (ls *lines) trace(t typeset.Trace) {
	if ls.seq == nil {
		ls.seq = map[*typeset.Block]int{}
	}
	l := Line{Kind: traceKinds[t.Kind], Address: t.Mark, Page: t.Page, Frame: t.Frame, X: round1(t.X), Y: round1(t.Y),
		W: round1(t.W), H: round1(t.H), Line: t.Line, Lines: t.Lines, Widows: t.Widows, Orphans: t.Orphans, Row: t.Row,
		Rows: t.Rows, Col: t.Col, Header: t.Header, Repeat: t.Repeat, Past: round1(t.Past), Collected: t.Collected, Note: t.Note,
		Broken: t.Broken, Hyphen: t.Hyphen, Forced: t.Forced, Area: [4]float64{round1(t.Area.X), round1(t.Area.Y), round1(t.Area.W), round1(t.Area.H)}}
	if b := t.Block; b != nil {
		n, ok := ls.seq[b]
		if !ok {
			n = len(ls.seq) + 1
			ls.seq[b] = n
		}
		l.Block, l.What = n, blockKinds[b.Kind]
		if m := ls.r.from[b]; m != nil {
			l.Style, l.ID = m.Attr.Style(), m.ID()
			l.Caption = isCaption(m)
			l.Text = firstWords(model.BlockText(m))
		}
	}
	ls.list = append(ls.list, l)
}

// isCaption reports whether a block is a caption: in the Caption style,
// or numbered from a counter of figures or tables.
func isCaption(b *model.Block) bool {
	if b.Kind != model.Para {
		return false
	}
	if strings.EqualFold(b.Attr.Style(), "Caption") {
		return true
	}
	switch strings.ToLower(model.CounterName(b)) {
	case "figure", "figures", "table", "tables":
		return true
	}
	return false
}

// firstWords are a text's first words, for a message.
func firstWords(s string) string {
	w := strings.Fields(s)
	if len(w) > 6 {
		w = append(w[:6], "…")
	}
	out := strings.Join(w, " ")
	if r := []rune(out); len(r) > 60 {
		out = string(r[:59]) + "…"
	}
	return out
}
