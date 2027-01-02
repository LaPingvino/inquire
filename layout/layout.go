// Package layout reads layout.toml (docs/DESIGN.md §5): the page, master
// pages with their frames, and which master each page or slide uses.
package layout

import (
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"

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
	// AnchorTo is the id of the block whose page a page frame stands
	// on, instead of a page number: the frame follows the block when
	// the document reflows (editorial furniture on its section's
	// page, however pagination shifts). It implies AnchorPage; Page
	// is then only where it stands until the block's page is known
	// (and when no block has the id: check says unknown_anchor)
	AnchorTo string `toml:"anchor-to,omitempty"`
	// Pages, for a page's frame: "all" puts it on every page, "after" on
	// every page after Page
	Pages string `toml:"pages,omitempty"`
	// Region is where a word processor keeps the frame: "header" or
	// "footer" of a master page, or "margin" (placed on the page from the
	// header), not in the body; a frame on every page in a band of the
	// page's margins is that band's when it says none (ODT, DOCX)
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
	// widest line, set without wrapping. On a master's flow frame,
	// Grow lets it take the room its content needs from the frames
	// below it in the chain (they move down and shrink, their feet
	// staying): an opener's head frame over columns. It does not
	// grow on a page anchored frames cut the chain on (check's
	// frame_overflow then says the spill)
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
	// Rotate turns it about its centre, degrees counter-clockwise (90:
	// its text reads bottom to top, a book's spine; 270 top to bottom):
	// X, Y, W, H are the box it covers on the page, its text set in that
	// box turned. 90 or "90deg"
	Rotate Angle `toml:"rotate,omitempty"`
	// Clip: false prints what runs past the frame's edges (its text's
	// last lines past its foot); unset or true, what does not fit is cut
	// at its edges, as print layout does (check's text_overflow still
	// says it). A master's fixed frames are not clipped.
	Clip *bool `toml:"clip,omitempty"`
	// Fit is how a picture frame's picture (or a frame's image) fills
	// the frame: "cover" scales it to cover and crops what runs past,
	// "contain" scales it to fit inside and letterboxes on the
	// frame's background; unset, it is stretched to the frame. Focal
	// is where the crop or letterbox is centred ("30% 70%")
	Fit   string `toml:"fit,omitempty"`
	Focal string `toml:"focal,omitempty"`
}

// Angle is an angle in degrees: a number, or a string with deg (or
// turn, rad) after it.
type Angle float64

// UnmarshalTOML reads 90, 90.5, "90deg", "0.25turn", "1.5708rad".
func (a *Angle) UnmarshalTOML(v any) error {
	switch x := v.(type) {
	case int64:
		*a = Angle(x)
		return nil
	case float64:
		*a = Angle(x)
		return nil
	case string:
		s := strings.TrimSpace(x)
		k := 1.0
		for unit, f := range map[string]float64{"deg": 1, "turn": 360, "rad": 180 / math.Pi} {
			if t, ok := strings.CutSuffix(s, unit); ok {
				s, k = strings.TrimSpace(t), f
				break
			}
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			*a = Angle(f * k)
			return nil
		}
	}
	return fmt.Errorf("rotate: %v is not an angle (90, \"90deg\")", v)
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
	// Background is every page's background on a page without a master
	// (a master has its own): a colour ("#f4efe4", "cmyk(…)") or a linear
	// gradient ("linear-gradient(180deg, #001d3d, #003566 60%, #000814)",
	// CSS's form), to the page's edges
	Background string `toml:"background,omitempty"`
	// ColorSpace "cmyk" paints the PDF in device CMYK, for a press: CMYK
	// colours as given, greys and black (InQuire's own black text, its
	// rules) on the black ink alone, any other RGB colour converted
	// without a profile; "fogra39" (coated) or "fogra47" (uncoated)
	// paints for that press condition: colours and RGB pictures
	// separated by InQuire's parametric model for it (package press,
	// not a measured ICC profile), black on the black ink alone, the
	// PDF carrying the condition's output intent; "" or "rgb" as
	// asked (RGB, CMYK where given)
	ColorSpace string `toml:"color-space,omitempty"`
	// ColorIntent is the rendering intent a press color-space
	// separates with: "perceptual" (the default, a painting's),
	// "relative", "saturation" or "absolute"
	ColorIntent string `toml:"color-intent,omitempty"`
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
	// Header and Footer are the running head and foot, text with fields
	// ({{page}}, {{pages}}, {{section}}, {{subsection}}, {{title}}…), on
	// every page; the -recto and -verso ones on right-hand (odd) and
	// left-hand (even) pages instead (docs/SECTIONS.md: the master's
	// right and left variants). Styles Header and Footer, HeaderRecto,
	// HeaderVerso, FooterRecto, FooterVerso
	Header      string `toml:"header,omitempty"`
	Footer      string `toml:"footer,omitempty"`
	HeaderRecto string `toml:"header-recto,omitempty"`
	HeaderVerso string `toml:"header-verso,omitempty"`
	FooterRecto string `toml:"footer-recto,omitempty"`
	FooterVerso string `toml:"footer-verso,omitempty"`
	// Openings is what of the running head and foot prints on an opening
	// page (one whose text starts with a level-1 heading or a part):
	// "footer" (the default), "header", "both" or "none". Blank pages
	// (Blank) have neither
	Openings string `toml:"openings,omitempty"`
	// NumberFormat is the pages' numbers' form: "decimal" (1), "lower-roman"
	// (i), "upper-roman" (I), "lower-alpha" (a), "upper-alpha" (A); a part
	// may restart them in another
	NumberFormat string `toml:"number-format,omitempty"`
	// PadPages, over 1, pads the page count with blank pages to a multiple
	// of it (a book's signatures)
	PadPages int `toml:"pad-pages,omitempty"`
}

// The running content on opening pages (Page.Openings).
const (
	OpeningsFooter = "footer"
	OpeningsHeader = "header"
	OpeningsBoth   = "both"
	OpeningsNone   = "none"
)

// Part is what a part of the document is (docs/SECTIONS.md): a block
// with part=NAME starts it, layout.toml's [parts.NAME] says how.
type Part struct {
	// Master is the master page its first page uses (an opener): the
	// part starts on a new page on it, whatever Start says, and the
	// pages after it go back to the sequence (or MasterRest) until
	// the next binding (a part's master, or a block's {master=NAME})
	Master string `toml:"master,omitempty"`
	// MasterRest is the master its pages after the first use, until
	// the next binding (a part's, a block's {master=NAME}, or an
	// unbound top heading): "" is the sequence, as before
	MasterRest string `toml:"master-rest,omitempty"`
	// Start is where it starts: "page" (a new page), "right" (the next
	// right-hand page, a blank one before it if need be), "left", or
	// "continue" (where the text has got to; the default)
	Start string `toml:"start,omitempty"`
	// Numbering restarts the page numbers at its first page, in a form
	// of its own (nil: they go on)
	Numbering *PartNumbering `toml:"numbering,omitempty"`
}

// PartNumbering is a part's page numbering: the number its first page
// counts as, and the numbers' form (Page.NumberFormat's; "": the one in
// force).
type PartNumbering struct {
	Restart *int   `toml:"restart,omitempty"`
	Format  string `toml:"format,omitempty"`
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
	// Parts are the document's parts, by name (docs/SECTIONS.md)
	Parts map[string]*Part `toml:"parts,omitempty"`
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
	"rotation": "rotate", "angle": "rotate", "turn": "rotate", "orientation-angle": "rotate",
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
	"running-head":     "header", "running-header": "header", "head": "header", "foot": "footer", "running-foot": "footer",
	"header-left": "header-verso", "header-even": "header-verso", "header-right": "header-recto", "header-odd": "header-recto",
	"footer-left": "footer-verso", "footer-even": "footer-verso", "footer-right": "footer-recto", "footer-odd": "footer-recto",
	"page-number-format": "number-format", "numbering-format": "number-format", "folio-format": "number-format",
	"pad-to": "pad-pages", "page-multiple": "pad-pages", "signature": "pad-pages",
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

// HasFlowFrame reports whether any master's main flow has a frame
// of that name: what a block's {frame=name} binds to when no anchored
// frame has the name.
func (l *Layout) HasFlowFrame(name string) bool {
	if l == nil || name == "" {
		return false
	}
	for master := range l.Masters {
		for _, f := range l.FlowFrames(master, "main") {
			if f.Name == name {
				return true
			}
		}
	}
	return false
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

// FormatNumber writes a page's number in a form (Page.NumberFormat):
// decimal, lower-roman, upper-roman, lower-alpha, upper-alpha; a number
// under 1 in roman or letters is written as a decimal.
func FormatNumber(n int, format string) string {
	if n < 1 {
		return strconv.Itoa(n)
	}
	switch format {
	case "lower-roman", "upper-roman":
		vals := []int{1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1}
		syms := []string{"m", "cm", "d", "cd", "c", "xc", "l", "xl", "x", "ix", "v", "iv", "i"}
		var b strings.Builder
		for i, v := range vals {
			for n >= v {
				b.WriteString(syms[i])
				n -= v
			}
		}
		if format == "upper-roman" {
			return strings.ToUpper(b.String())
		}
		return b.String()
	case "lower-alpha", "upper-alpha":
		var s []byte
		for ; n > 0; n = (n - 1) / 26 {
			s = append([]byte{byte('a' + (n-1)%26)}, s...)
		}
		if format == "upper-alpha" {
			return strings.ToUpper(string(s))
		}
		return string(s)
	}
	return strconv.Itoa(n)
}

// PartStart is the break a part's start asks for ("" none, "page",
// "recto", "verso").
func (p *Part) PartStart() string {
	if p == nil {
		return ""
	}
	return map[string]string{"page": "page", "right": "recto", "recto": "recto", "odd": "recto",
		"left": "verso", "verso": "verso", "even": "verso"}[p.Start]
}

// Running reports whether the page has running heads or feet of its
// own ([page] header, footer and their sides).
func (p Page) Running() bool {
	return p.Header != "" || p.Footer != "" || p.HeaderRecto != "" || p.HeaderVerso != "" ||
		p.FooterRecto != "" || p.FooterVerso != ""
}

// BadValues are the layout's values that are none of their key's (each
// "key: the value, what it can be"): they are read as the default.
func (l *Layout) BadValues() []string {
	if l == nil {
		return nil
	}
	formats := map[string]bool{"": true, "decimal": true, "lower-roman": true, "upper-roman": true, "lower-alpha": true, "upper-alpha": true}
	const formatList = "decimal, lower-roman, upper-roman, lower-alpha, upper-alpha"
	var out []string
	if !formats[l.Page.NumberFormat] {
		out = append(out, "[page] number-format = "+strconv.Quote(l.Page.NumberFormat)+": is none of "+formatList+" (decimal is used)")
	}
	if o := l.Page.Openings; o != "" && o != OpeningsFooter && o != OpeningsHeader && o != OpeningsBoth && o != OpeningsNone {
		out = append(out, "[page] openings = "+strconv.Quote(o)+": is none of footer, header, both, none (footer is used)")
	}
	if c := strings.ToLower(l.Page.ColorSpace); c != "" && c != "rgb" && c != "cmyk" && c != "fogra39" && c != "fogra47" {
		out = append(out, "[page] color-space = "+strconv.Quote(l.Page.ColorSpace)+": is none of rgb, cmyk, fogra39, fogra47 (rgb is used)")
	}
	switch strings.ToLower(l.Page.ColorIntent) {
	case "", "perceptual", "relative", "saturation", "absolute":
	default:
		out = append(out, "[page] color-intent = "+strconv.Quote(l.Page.ColorIntent)+": is none of perceptual, relative, saturation, absolute (perceptual is used)")
	}
	if m := l.Page.MarginNotes; m != "" && m != MarginOutside && m != MarginInside && m != "left" && m != "right" {
		out = append(out, "[page] margin-notes = "+strconv.Quote(m)+": is none of outside, inside, left, right (outside is used)")
	}
	for _, name := range slices.Sorted(maps.Keys(l.Parts)) {
		p := l.Parts[name]
		if p == nil {
			continue
		}
		if p.Start != "" && p.Start != "continue" && p.PartStart() == "" {
			out = append(out, "[parts."+name+"] start = "+strconv.Quote(p.Start)+": is none of page, right, left, continue (continue is used)")
		}
		if p.Numbering != nil && !formats[p.Numbering.Format] {
			out = append(out, "[parts."+name+"] numbering format = "+strconv.Quote(p.Numbering.Format)+": is none of "+formatList)
		}
	}
	return out
}
