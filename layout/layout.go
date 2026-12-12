// Package layout reads layout.toml (docs/DESIGN.md §5): the page, master
// pages with their frames, and which master each page or slide uses.
package layout

import (
	"fmt"
	"reflect"
	"slices"

	"github.com/BurntSushi/toml"

	"github.com/LaPingvino/inquire/internal/tomlkeys"
	"github.com/LaPingvino/inquire/units"
)

// Frame is a rectangle on a master page, or, in Layout.Frames, one the
// content anchors (docs/DESIGN.md §5): a text frame or a picture placed
// on a page or by the block after it, which the text wraps around.
type Frame struct {
	Name       string       `toml:"name"`
	X          units.Length `toml:"x"`
	Y          units.Length `toml:"y"`
	W          units.Length `toml:"w"`
	H          units.Length `toml:"h"`
	Flow       string       `toml:"flow,omitempty"`  // the story it is part of ("main")
	Text       string       `toml:"text,omitempty"`  // fixed text, with fields
	Style      string       `toml:"style,omitempty"` // the paragraph style of its text
	Background string       `toml:"background,omitempty"`
	Image      string       `toml:"image,omitempty"`

	// An anchored frame's place: Anchor (AnchorPage, AnchorParagraph,
	// AnchorChar), its page; HPos and VPos (left, center, right; top,
	// middle, bottom) align it in the column or page instead of x and y
	Anchor string `toml:"anchor,omitempty"`
	Page   int    `toml:"page,omitempty"`
	// Pages, for a page's frame: "all" puts it on every page, "after" on
	// every page after Page
	Pages string `toml:"pages,omitempty"`
	// Region is where a word processor keeps the frame: "header" or
	// "footer" of a master page (not in the body)
	Region string `toml:"region,omitempty"`
	HPos   string `toml:"hpos,omitempty"`
	VPos   string `toml:"vpos,omitempty"`
	// HRel and VRel, for a frame a paragraph anchors, measure x and y
	// (and align it) from the page ("page") or its margins ("margin")
	// instead of the column and the paragraph, on the paragraph's page
	HRel string `toml:"hrel,omitempty"`
	VRel string `toml:"vrel,omitempty"`
	// Grow: h is the least height, the frame grows with its text;
	// FitWidth: w is the least width, the frame widens to its text's
	// widest line, set without wrapping
	Grow     bool `toml:"grow,omitempty"`
	FitWidth bool `toml:"fit-width,omitempty"`
	// Wrap is how the text goes around it (WrapNone, …); Z its place in
	// the stack (higher over lower)
	Wrap string `toml:"wrap,omitempty"`
	Z    int    `toml:"z,omitempty"`
	// Border ("0.5pt #469fbe"), Padding inside it (one to four lengths,
	// as CSS: top, right, bottom, left), Margin (one to four lengths) the
	// room kept between it and the text around it
	Border  string    `toml:"border,omitempty"`
	Padding units.Box `toml:"padding,omitempty"`
	Margin  any       `toml:"margin,omitempty"`
	// Radius rounds its corners (its fill and border): the corners'
	// radius
	Radius units.Length `toml:"radius,omitempty"`
}

// Master is a master page.
type Master struct {
	BasedOn    string  `toml:"based-on,omitempty"`
	Background string  `toml:"background,omitempty"`
	Image      string  `toml:"image,omitempty"`
	Frames     []Frame `toml:"frames"`
}

// Step is a run of pages on one master (Pages 0: the rest).
type Step struct {
	Master string `toml:"master"`
	Pages  int    `toml:"pages,omitempty"`
}

// Page is the page's size and margins, and the columns the text flows
// in on a page without a master.
type Page struct {
	Paper     string       `toml:"paper,omitempty"`
	Margins   any          `toml:"margins,omitempty"`
	Columns   int          `toml:"columns,omitempty"`
	ColumnGap units.Length `toml:"column-gap,omitempty"`
	// PageNumbers false: no page numbers of InQuire's own at the foot (an
	// office document prints those its footer has)
	PageNumbers *bool `toml:"page-numbers,omitempty"`
	// FirstNumber is the number the first page counts as (nil: 1; 0: a
	// cover before page 1): {{page}}, InQuire's page numbers, the PDF's
	// page labels; ODF style:page-number, DOCX w:pgNumType w:start. The
	// document's part's numbering restart (docs/SECTIONS.md), said
	// for the whole document.
	FirstNumber *int `toml:"first-number,omitempty"`
	// NumberFirstPage false: InQuire's own page number is not printed on
	// the first page (a cover), as Word's "different first page" and
	// ODF's First Page style leave it off (SECTIONS.md: the master's
	// first variant without the number)
	NumberFirstPage *bool `toml:"number-first-page,omitempty"`
	// MirrorMargins: margins' right is the outside and left the inside,
	// swapping with the page's side (a recto's inside is its left, a
	// verso's its right), as a bound book's are: ODF style:page-usage
	// "mirrored", DOCX w:mirrorMargins
	MirrorMargins bool `toml:"mirror-margins,omitempty"`
	// Gutter is room added to the inside margin for the binding (to the
	// left without mirror-margins): DOCX w:gutter, ODF loext:margin-gutter
	Gutter units.Length `toml:"gutter,omitempty"`
	// SpaceAtTop: a paragraph's space before it is kept at the top of a
	// page or column too, as office suites keep it
	SpaceAtTop bool `toml:"space-at-top,omitempty"`
	// TitlePage: a page of its own before the text, the title and the
	// author (meta's) centred on it, not numbered
	TitlePage bool `toml:"title-page,omitempty"`
	// Notes is where a PDF prints the footnotes: NotesFoot ("", at the
	// foot of the page that refers to them), NotesChapter (after each
	// chapter: its top-level heading's), NotesEnd (after the text).
	// Word and OpenDocument keep theirs as footnotes.
	Notes string `toml:"notes,omitempty"`
	// NotesPerChapter: the notes' numbers start again in each chapter
	NotesPerChapter bool `toml:"notes-per-chapter,omitempty"`
	// MarginNotes is the side blocks' margin notes ({margin-note="12"})
	// print on: MarginOutside (the default: a recto's right, a verso's
	// left), MarginInside, "left" or "right"; MarginNoteGap the room
	// between the note and the text (9pt), MarginNoteWidth its width (the
	// margin less twice the gap)
	MarginNotes     string       `toml:"margin-notes,omitempty"`
	MarginNoteGap   units.Length `toml:"margin-note-gap,omitempty"`
	MarginNoteWidth units.Length `toml:"margin-note-width,omitempty"`
}

// The sides of the page a margin note goes on (Page.MarginNotes).
const (
	MarginOutside = "outside"
	MarginInside  = "inside"
)

// Where the notes print (Page.Notes).
const (
	NotesFoot    = "foot"
	NotesChapter = "chapter"
	NotesEnd     = "end"
)

// Layout is layout.toml.
type Layout struct {
	Page     Page               `toml:"page"`
	Masters  map[string]*Master `toml:"master"`
	Sequence []Step             `toml:"sequence"`
	// Frames are the anchored frames: placed by the blocks that name
	// them (frame=name), not by a master
	AnchoredFrames []Frame `toml:"frames"`
	// Check is how `inquire check` checks the document (docs/CHECKS.md):
	// it travels with it; the command's flags override it
	Check *Check `toml:"check,omitempty"`
	// Unknown are the keys layout.toml has that InQuire does not read (a
	// typo, another program's name): check and render say them
	Unknown []tomlkeys.Key `toml:"-"`
}

// Aliases are other programs' names for layout.toml's keys, for the key
// a warning suggests.
var Aliases = map[string]string{
	"width": "w", "height": "h", "left": "x", "top": "y",
	"background-color": "background", "bg": "background", "fill": "background", "colour": "background", "color": "background",
	"border-radius": "radius", "corner-radius": "radius", "rounded": "radius",
	"z-index": "z", "layer": "z", "src": "image", "picture": "image",
	"anchor-page": "page", "on-page": "page",
	"paper-size": "paper", "page-size": "paper", "size": "paper", "format": "paper",
	"margin": "margins", "page-margins": "margins",
	"page-numbering": "page-numbers", "numbers": "page-numbers", "numbering": "page-numbers", "folio": "page-numbers",
	"cols": "columns", "column-count": "columns", "gap": "column-gap", "gutter-width": "column-gap",
	"mirror": "mirror-margins", "mirrored": "mirror-margins", "mirrored-margins": "mirror-margins",
	"facing-pages": "mirror-margins", "binding": "gutter", "binding-offset": "gutter",
	"wrapping": "wrap", "text-wrap": "wrap", "auto-height": "grow",
	"margin-note": "margin-notes", "sidenotes": "margin-notes", "side-notes": "margin-notes", "marginalia": "margin-notes",
	"margin-note-side": "margin-notes",
}


// Parse reads layout.toml ("" is no layout: flow on plain pages).
func Parse(src string) (*Layout, error) {
	l := &Layout{}
	md, err := toml.Decode(src, l)
	if err != nil {
		return nil, fmt.Errorf("layout: %w", err)
	}
	l.Unknown = tomlkeys.Unknown(md, reflect.TypeFor[Layout](), Aliases)
	if l.Masters == nil {
		l.Masters = map[string]*Master{}
	}
	return l, nil
}

// Frames are the master's frames with those of the masters it is based
// on (a frame of the same name replaced).
func (l *Layout) Frames(master string) []Frame {
	var chain []*Master
	var seen []string
	for master != "" && !slices.Contains(seen, master) {
		m := l.Masters[master]
		if m == nil {
			break
		}
		seen = append(seen, master)
		chain = append(chain, m)
		master = m.BasedOn
	}
	var out []Frame
	for i := len(chain) - 1; i >= 0; i-- {
		// a master that gives frames for a flow drops its base's frames of
		// that flow (TwoColumn's left and right replace Default's body)
		flows := map[string]bool{}
		for _, f := range chain[i].Frames {
			if f.Flow != "" {
				flows[f.Flow] = true
			}
		}
		out = slices.DeleteFunc(out, func(g Frame) bool { return g.Flow != "" && flows[g.Flow] })
		for _, f := range chain[i].Frames {
			if j := slices.IndexFunc(out, func(g Frame) bool { return g.Name == f.Name }); j >= 0 && f.Name != "" {
				out[j] = f
				continue
			}
			out = append(out, f)
		}
	}
	return out
}

// MasterOf is the master page n (from 1) uses ("" if the layout says
// none).
func (l *Layout) MasterOf(n int) string {
	at := 0
	for _, s := range l.Sequence {
		if s.Pages == 0 || n <= at+s.Pages {
			return s.Master
		}
		at += s.Pages
	}
	if len(l.Sequence) > 0 {
		return l.Sequence[len(l.Sequence)-1].Master
	}
	if _, ok := l.Masters["Default"]; ok {
		return "Default"
	}
	return ""
}

// FlowFrames are the master's frames of the flow, in order.
func (l *Layout) FlowFrames(master, flow string) []Frame {
	var out []Frame
	for _, f := range l.Frames(master) {
		if f.Flow == flow {
			out = append(out, f)
		}
	}
	return out
}

// Frame is the master's frame of that name.
func (l *Layout) Frame(master, name string) (Frame, bool) {
	for _, f := range l.Frames(master) {
		if f.Name == name {
			return f, true
		}
	}
	return Frame{}, false
}

// DefaultSlides is the layout slides use when the document has none:
// 16:9, a title master and a content master (DESIGN.md §5.1).
const DefaultSlides = `
[page]
paper = "16:9"

[master.Title]
frames = [
  { name = "title", x = "1in", y = "2.4in", w = "11.333in", h = "1.5in", style = "SlideTitle" },
  { name = "body",  x = "1in", y = "4.0in", w = "11.333in", h = "2.0in", style = "SlideSubtitle" },
]

[master.Section]
frames = [
  { name = "title", x = "1in", y = "3in", w = "11.333in", h = "1.5in", style = "SlideTitle" },
]

[master.Content]
frames = [
  { name = "title", x = "0.6in", y = "0.4in", w = "12.133in", h = "1.0in", style = "SlideTitle" },
  { name = "body",  x = "0.6in", y = "1.5in", w = "12.133in", h = "5.6in", style = "SlideBody" },
  { name = "number", x = "12.2in", y = "7.0in", w = "0.8in", h = "0.35in", text = "{{page}}", style = "Footer" },
]
`

// FirstNumber is the number the first page counts as: [page]
// first-number, else 1.
func (l *Layout) FirstNumber() int {
	if l != nil && l.Page.FirstNumber != nil {
		return *l.Page.FirstNumber
	}
	return 1
}

// PageNumber is page n's (from 1) number as printed.
func (l *Layout) PageNumber(n int) int { return n - 1 + l.FirstNumber() }

// SideMargins are the left and right margins of physical page n (from
// 1: odd a recto, even a verso) given the margins' left and right:
// mirrored, a verso's swap; the gutter added on the inside (the left
// without mirroring).
func (p Page) SideMargins(n int, left, right float64) (float64, float64) {
	g := p.Gutter.Pt()
	if !p.MirrorMargins {
		return left + g, right
	}
	inside, outside := left+g, right
	if n%2 == 0 {
		return outside, inside
	}
	return inside, outside
}
