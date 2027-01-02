// Package model is InQuire's content model: a tree of blocks with
// attributes, holding inline runs. Documents and slides share it.
// Blocks parsed from text remember the bytes they came from (Src), so an
// edit splices one block and leaves the rest of the file as it was.
package model

import (
	"slices"
	"strings"
	"unicode"
)

// KV is one key=value attribute, kept in the order written.
type KV struct{ Key, Value string }

// Attr is what {…} gives a block or an inline: its classes (the first is
// its style), its id and its other properties.
type Attr struct {
	Classes []string
	ID      string
	KV      []KV
}

// Empty reports whether the attribute set says nothing.
func (a Attr) Empty() bool { return len(a.Classes) == 0 && a.ID == "" && len(a.KV) == 0 }

// Style is the first class: the named paragraph or character style. A
// class that only marks a break (PageBreak) is passed over when a style
// follows it: a standalone {.PageBreak} line before a block with a
// style of its own ({.PageBreak} then # Title {.Part}) gives the block
// both, the break and its style.
func (a Attr) Style() string {
	if i := a.styleAt(); i >= 0 {
		return a.Classes[i]
	}
	return ""
}

// styleAt is the index of the class Style names (-1: none).
func (a Attr) styleAt() int {
	for i, c := range a.Classes {
		if c != PageBreakClass || i == len(a.Classes)-1 {
			return i
		}
	}
	return -1
}

// Unstyled are the classes but the one Style names (a copy).
func (a Attr) Unstyled() []string {
	i := a.styleAt()
	if i < 0 {
		return nil
	}
	out := append([]string{}, a.Classes[:i]...)
	return append(out, a.Classes[i+1:]...)
}

// SetStyle makes s the style class in place of the one Style names ("":
// none), the other classes kept (a PageBreak, which is no style, too).
func (a *Attr) SetStyle(s string) {
	var rest []string
	at := a.styleAt()
	for i, c := range a.Classes {
		if i != at || c == PageBreakClass {
			rest = append(rest, c)
		}
	}
	if s == "" {
		a.Classes = rest
		return
	}
	n := 0 // (after a PageBreak, as written)
	if len(rest) > 0 && rest[0] == PageBreakClass {
		n = 1
	}
	a.Classes = slices.Concat(rest[:n], []string{s}, rest[n:])
}

// PageBreakClass is the class that starts a block on a new page.
const PageBreakClass = "PageBreak"

// Get is the value of key ("" if absent).
func (a Attr) Get(key string) string {
	for _, kv := range a.KV {
		if kv.Key == key {
			return kv.Value
		}
	}
	return ""
}

// Has reports whether key is set.
func (a Attr) Has(key string) bool {
	for _, kv := range a.KV {
		if kv.Key == key {
			return true
		}
	}
	return false
}

// HasClass reports whether c is one of the classes.
func (a Attr) HasClass(c string) bool {
	for _, x := range a.Classes {
		if x == c {
			return true
		}
	}
	return false
}

// Set sets key to value, replacing an existing one.
func (a *Attr) Set(key, value string) {
	for i, kv := range a.KV {
		if kv.Key == key {
			a.KV[i].Value = value
			return
		}
	}
	a.KV = append(a.KV, KV{key, value})
}

// Delete removes key.
func (a *Attr) Delete(key string) {
	for i, kv := range a.KV {
		if kv.Key == key {
			a.KV = append(a.KV[:i], a.KV[i+1:]...)
			return
		}
	}
}

// String writes the attributes as {…} ("" when empty).
func (a Attr) String() string {
	if a.Empty() {
		return ""
	}
	var parts []string
	for _, c := range a.Classes {
		if Name(c, IsNameByte) {
			parts = append(parts, "."+c)
		} else { // not a name (CSS in a class attribute): as a value
			parts = append(parts, "class="+QuoteValue(c))
		}
	}
	if Name(a.ID, IsIDByte) {
		parts = append(parts, "#"+a.ID)
	} else if a.ID != "" {
		parts = append(parts, "id="+QuoteValue(a.ID))
	}
	for _, kv := range a.KV {
		parts = append(parts, kv.Key+"="+QuoteValue(kv.Value))
	}
	return "{" + strings.Join(parts, " ") + "}"
}

// Joined is inlines with each run of adjacent emphasis, strong, sub,
// superscript or code without attributes made one (^a^^b^ is ^ab^):
// what Djot can say of them, as its delimiters of one kind side by side
// close and open again.
func Joined(ins []Inline) []Inline {
	var out []Inline
	for _, in := range ins {
		n := len(out)
		if n > 0 && out[n-1].Kind == in.Kind && joins(in) && joins(out[n-1]) {
			out[n-1].Children = append(append([]Inline{}, out[n-1].Children...), in.Children...)
			out[n-1].Text += in.Text
			continue
		}
		out = append(out, in)
	}
	return out
}

func joins(in Inline) bool {
	switch in.Kind {
	case Emph, Strong, Sub, Sup, CodeSpan:
		return in.Attr.Empty()
	}
	return false
}

// IsNameByte reports whether c may be in a class name or a key.
func IsNameByte(c byte) bool {
	return c == '-' || c == '_' || c == ':' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

// IsIDByte reports whether c may be in an id written #id.
func IsIDByte(c byte) bool { return IsNameByte(c) && c != ':' || c == '.' }

// Name reports whether s is non-empty and every byte of it ok.
func Name(s string, ok func(byte) bool) bool {
	for i := 0; i < len(s); i++ {
		if !ok(s[i]) {
			return false
		}
	}
	return s != ""
}

// QuoteValue quotes an attribute value when it needs it.
func QuoteValue(v string) string {
	if v != "" && !strings.ContainsAny(v, " \t\"{}=\\") && !strings.HasPrefix(v, "#") && !strings.HasPrefix(v, ".") {
		return v
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(v) + `"`
}

// Kind is a block's kind.
type Kind int

// The kinds of block.
const (
	Para     Kind = iota
	Heading       // Level 1–6
	List          // Children: Items; Ordered, Start, Marker
	Item          // Children: the item's blocks
	Quote         // Children: the quoted blocks
	Code          // Text, Lang; Lang "=fmt" is raw content for that format
	Table         // Rows, Align
	Break         // a thematic break: * * * or ---
	Div           // ::: Name … ::: ; Name is its first class
	Raw           // {=fmt #id …}: passthrough kept from an import
	Footnote      // [^Label]: Children
	Pause         // . . .
	Diagram       // a diagram InqWire lays out: Lang and Text inline, or Attr spec= a file (diagram.go)
)

// LastKind is the last kind of block.
const LastKind = Diagram

var kindNames = [...]string{"para", "heading", "list", "item", "quote", "code", "table", "break", "div", "raw", "footnote", "pause",
	"diagram"}

func (k Kind) String() string {
	if int(k) < len(kindNames) {
		return kindNames[k]
	}
	return "?"
}

// Range is a byte range of the source, [Start, End).
type Range struct{ Start, End int }

// Block is one block of the text.
type Block struct {
	Kind     Kind
	Attr     Attr
	Level    int      // a heading's
	Inlines  []Inline // a paragraph's or heading's text
	Children []*Block

	Ordered bool   // a list's
	Start   int    // an ordered list's first number
	Marker  string // the list's mark: "-", "*", "+"; ordered "." or ")", or "()" around the number
	Number  string // an ordered list's numbering: "" decimal, "a"/"A" letters, "i"/"I" roman numerals
	Loose   bool   // a list with blank lines between items

	Lang string // a code block's language; a raw block's format
	Text string // a code block's lines

	Rows   [][][]Inline // a table's cells, the first row the header
	Align  []string     // a table's column alignment: "", "left", "center", "right"
	Header bool         // the table has a header row
	// Spans is a table's cells' spans, parallel to Rows: the span of
	// the cell at the span's origin (how many columns and rows it
	// covers); a cell a span covers holds no text of its own. Nil when
	// no cell spans, and a zero CellSpan is an ordinary 1×1 cell, so a
	// document without spans is exactly as it was. Formats that have
	// no spans write the origin's text once and the covered cells
	// empty, and say so.
	Spans [][]CellSpan
	// CellBackgrounds is a table's cells' own backgrounds, parallel
	// to Rows (a colour: "#dceeff"; "" the table style's): a cell
	// written {background=#dceeff} at its head in .dj. Nil when no
	// cell has one, so a table without is exactly as it was. A
	// spanned cell's background covers its whole span.
	CellBackgrounds [][]string

	Label string // a footnote's label

	// AutoID is the id a heading gets from its text when it has none.
	AutoID string
	// Src is where the block (with its attribute lines) is in the
	// source; TopLevel blocks only (nested ones have a zero Range).
	Src Range
}

// CellSpan is a table cell's span: how many columns (Cols) and rows
// (Rows) the cell at its origin covers. The zero value is an ordinary
// cell, covering one column and one row.
type CellSpan struct {
	Cols, Rows int
}

// CellSpanAt is the span of the cell at row r, column c of a table:
// its CellSpan with a zero dimension read as one.
func (b *Block) CellSpanAt(r, c int) CellSpan {
	s := CellSpan{1, 1}
	if r < len(b.Spans) && c < len(b.Spans[r]) {
		if b.Spans[r][c].Cols > 0 {
			s.Cols = b.Spans[r][c].Cols
		}
		if b.Spans[r][c].Rows > 0 {
			s.Rows = b.Spans[r][c].Rows
		}
	}
	return s
}

// Covered reports whether the cell at row r, column c of a table is
// covered by a span whose origin is another cell.
func (b *Block) Covered(r, c int) bool {
	for or := 0; or <= r && or < len(b.Spans); or++ {
		for oc := 0; oc <= c && oc < len(b.Spans[or]); oc++ {
			if or == r && oc == c {
				continue
			}
			s := b.CellSpanAt(or, oc)
			if r < or+s.Rows && c < oc+s.Cols {
				return true
			}
		}
	}
	return false
}

// Origin is the origin cell of the cell at row r, column c: itself,
// unless a span covers it, when the span's origin (the nearest origin
// up and to the left whose span reaches it).
func (b *Block) Origin(r, c int) (int, int) {
	for or := r; or >= 0; or-- {
		for oc := c; oc >= 0; oc-- {
			if or == r && oc == c {
				continue
			}
			s := b.CellSpanAt(or, oc)
			if (s.Cols > 1 || s.Rows > 1) && r < or+s.Rows && c < oc+s.Cols {
				return or, oc
			}
		}
	}
	return r, c
}

// CellBackgroundAt is the background of the cell at row r, column c
// ("" when it has none of its own).
func (b *Block) CellBackgroundAt(r, c int) string {
	if r < len(b.CellBackgrounds) && c < len(b.CellBackgrounds[r]) {
		return b.CellBackgrounds[r][c]
	}
	return ""
}

// HasCellBackgrounds reports whether any cell of a table has a
// background of its own.
func (b *Block) HasCellBackgrounds() bool {
	for _, row := range b.CellBackgrounds {
		for _, bg := range row {
			if bg != "" {
				return true
			}
		}
	}
	return false
}

// HasSpans reports whether any cell of a table spans.
func (b *Block) HasSpans() bool {
	for _, row := range b.Spans {
		for _, s := range row {
			if s.Cols > 1 || s.Rows > 1 {
				return true
			}
		}
	}
	return false
}

// ID is the block's id: its own, else its automatic one.
func (b *Block) ID() string {
	if b.Attr.ID != "" {
		return b.Attr.ID
	}
	return b.AutoID
}

// InlineKind is an inline's kind.
type InlineKind int

// The kinds of inline.
const (
	Text      InlineKind = iota
	Emph                 // _x_
	Strong               // *x*
	CodeSpan             // `x`
	Link                 // [x](URL)
	Image                // ![Text](URL)
	Span                 // [x]{.Style}
	NoteRef              // [^Text]
	Field                // {{Text}}
	Insert               // {++x++}
	Delete               // {--x--}; Subst: the deleted half of {~~a~>b~~}
	Mark                 // {==x==}: the range a comment is on
	Comment              // {>>Text<<}
	HardBreak            // \ at a line's end
	SoftBreak            // a line break in the source
	Sub                  // ~x~
	Sup                  // ^x^
	RawInline            // `x`{=fmt}: URL is the format
	Strike               // {-x-}, or Markdown's ~~x~~
)

// Inline is a run of text or a container of runs.
type Inline struct {
	Kind     InlineKind
	Text     string
	Children []Inline
	Attr     Attr
	URL      string
	Title    string
	Subst    bool // a Delete followed by its Insert, written {~~a~>b~~}
}

// T makes a text inline.
func T(s string) Inline { return Inline{Kind: Text, Text: s} }

// Doc is a document's content.
type Doc struct {
	Blocks []*Block
}

// PlainText is inlines' text without markup (fields as their name,
// deletions left out, comments left out).
func PlainText(ins []Inline) string {
	var b strings.Builder
	var walk func([]Inline)
	walk = func(ins []Inline) {
		for _, in := range ins {
			switch in.Kind {
			case Text, CodeSpan:
				b.WriteString(in.Text)
			case SoftBreak, HardBreak:
				b.WriteString(" ")
			case Field:
				b.WriteString("{{" + in.Text + "}}")
			case Delete, Comment, NoteRef, RawInline:
			case Image:
				b.WriteString(in.Text)
			default:
				walk(in.Children)
			}
		}
	}
	walk(ins)
	return b.String()
}

// BlockText is a block's plain text, its children's joined by spaces.
func BlockText(b *Block) string {
	switch b.Kind {
	case Code, Raw:
		return b.Text
	case Table:
		var cells []string
		for _, r := range b.Rows {
			for _, c := range r {
				cells = append(cells, PlainText(c))
			}
		}
		return strings.Join(cells, " ")
	}
	if len(b.Children) > 0 {
		var parts []string
		for _, c := range b.Children {
			if t := BlockText(c); t != "" {
				parts = append(parts, t)
			}
		}
		return strings.Join(parts, " ")
	}
	return PlainText(b.Inlines)
}

// Slug is the automatic id of a heading's text: lower case, words joined
// by -.
func Slug(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
		default:
			dash = true
		}
	}
	if b.Len() == 0 {
		return "section"
	}
	return b.String()
}

// Walk calls f on every block, depth first, with its parent (nil at the
// top); f returning false skips the block's children.
func Walk(bs []*Block, f func(b, parent *Block) bool) {
	var walk func(bs []*Block, parent *Block)
	walk = func(bs []*Block, parent *Block) {
		for _, b := range bs {
			if f(b, parent) {
				walk(b.Children, b)
			}
		}
	}
	walk(bs, nil)
}

// WalkInlines calls f on every inline in the blocks (table cells too).
func WalkInlines(bs []*Block, f func(in *Inline)) {
	var walk func(ins []Inline)
	walk = func(ins []Inline) {
		for i := range ins {
			f(&ins[i])
			walk(ins[i].Children)
		}
	}
	Walk(bs, func(b, _ *Block) bool {
		walk(b.Inlines)
		for _, r := range b.Rows {
			for _, c := range r {
				walk(c)
			}
		}
		return true
	})
}

// CloneBlocks is a deep copy of blocks, so that a writer can change a
// copy (a picture's address) and leave the document as it was.
func CloneBlocks(bs []*Block) []*Block {
	if bs == nil {
		return nil
	}
	out := make([]*Block, len(bs))
	for i, b := range bs {
		c := *b
		c.Attr = cloneAttr(b.Attr)
		c.Inlines = CloneInlines(b.Inlines)
		c.Children = CloneBlocks(b.Children)
		if b.Rows != nil {
			c.Rows = make([][][]Inline, len(b.Rows))
			for r, row := range b.Rows {
				c.Rows[r] = make([][]Inline, len(row))
				for k, cell := range row {
					c.Rows[r][k] = CloneInlines(cell)
				}
			}
		}
		c.Align = append([]string(nil), b.Align...)
		if b.Spans != nil {
			c.Spans = make([][]CellSpan, len(b.Spans))
			for r, row := range b.Spans {
				c.Spans[r] = append([]CellSpan(nil), row...)
			}
		}
		out[i] = &c
	}
	return out
}

// CloneInlines is a deep copy of inlines.
func CloneInlines(ins []Inline) []Inline {
	if ins == nil {
		return nil
	}
	out := make([]Inline, len(ins))
	for i, in := range ins {
		out[i] = in
		out[i].Attr = cloneAttr(in.Attr)
		out[i].Children = CloneInlines(in.Children)
	}
	return out
}

func cloneAttr(a Attr) Attr {
	return Attr{Classes: append([]string(nil), a.Classes...), ID: a.ID, KV: append([]KV(nil), a.KV...)}
}

// Linked reports whether a picture is linked rather than embedded: its
// file stays beside the document (linked=true, as a word processor's
// linked picture is read), and a format that can link writes a link to
// it even when the bundle holds its bytes (to draw it).
func (in *Inline) Linked() bool {
	return in.Kind == Image && in.Attr.Get("linked") == "true"
}
