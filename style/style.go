// Package style reads styles.toml (docs/DESIGN.md §4): paragraph,
// character and table styles with based-on, over a default set, and
// resolves a style to the properties it ends up with.
package style

import (
	_ "embed"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strconv"

	"github.com/BurntSushi/toml"

	"github.com/LaPingvino/inquire/internal/tomlkeys"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/units"
)

// Props are a style's properties; nil is "not set here" (inherited).
type Props struct {
	BasedOn string        `toml:"based-on,omitempty"`
	Next    string        `toml:"next,omitempty"`
	Font    *string       `toml:"font,omitempty"`
	Size    *units.Length `toml:"size,omitempty"`
	Leading *float64      `toml:"leading,omitempty"`
	// Weight is the font's weight (100–900, or a name: "light"); bold
	// makes it heavier (700, or 900 over 600 and more)
	Weight    *Weight `toml:"weight,omitempty"`
	Bold      *bool   `toml:"bold,omitempty"`
	Italic    *bool   `toml:"italic,omitempty"`
	Underline *bool   `toml:"underline,omitempty"`
	// SmallCaps sets lower-case letters as smaller capitals
	// (synthesized in the PDF; w:smallCaps, fo:font-variant and
	// CSS font-variant where those formats have it)
	SmallCaps *bool `toml:"small-caps,omitempty"`
	Strike    *bool `toml:"strike,omitempty"`
	// LetterSpacing is the room added after each character (tracking;
	// negative tightens): ODF fo:letter-spacing, DOCX w:spacing in w:rPr
	LetterSpacing *units.Length `toml:"letter-spacing,omitempty"`
	Mono          *bool         `toml:"mono,omitempty"`
	Color         *string       `toml:"color,omitempty"`
	Background    *string       `toml:"background,omitempty"`
	Align         *string       `toml:"align,omitempty"`
	SpaceBefore   *units.Length `toml:"space-before,omitempty"`
	SpaceAfter    *units.Length `toml:"space-after,omitempty"`
	IndentLeft    *units.Length `toml:"indent-left,omitempty"`
	IndentRight   *units.Length `toml:"indent-right,omitempty"`
	IndentFirst   *units.Length `toml:"indent-first,omitempty"`
	KeepWithNext  *bool         `toml:"keep-with-next,omitempty"`
	// KeepTogether keeps the paragraph's lines on one page (ODF
	// fo:keep-together, DOCX w:keepLines); on a div, its blocks
	KeepTogether *bool `toml:"keep-together,omitempty"`
	// Widows and Orphans are the fewest lines of a paragraph left alone
	// at the top of a page and at the foot of one (2 by default; 1:
	// none): ODF fo:widows/fo:orphans, DOCX w:widowControl (2 only)
	// Hyphenation breaks words at the line's end by their language's
	// patterns (package hyphen), justified or not: ODF fo:hyphenate,
	// DOCX w:autoHyphenation and w:suppressAutoHyphens
	Hyphenation *bool `toml:"hyphenation,omitempty"`
	// Lang is the text's language (a BCP 47 tag: "eo", "pt-BR"), which its
	// hyphenation goes by; a block's lang= and the document's are over and
	// under it: ODF fo:language and fo:country, DOCX w:lang
	Lang            *string    `toml:"lang,omitempty"`
	Widows          *int       `toml:"widows,omitempty"`
	Orphans         *int       `toml:"orphans,omitempty"`
	PageBreakBefore *PageBreak `toml:"page-break-before,omitempty"`
	OutlineLevel    *int       `toml:"outline-level,omitempty"`
	// Border is a width and a colour ("0.5pt #888888"; a CSS style word
	// such as solid is read past): a table style's cells' rules, a
	// paragraph style's box round its lines on all four sides;
	// BorderTop, BorderRight, BorderBottom, BorderLeft one side's over
	// it (an accent bar: border-left = "4pt #007a33"; "none": no border
	// there)
	Border       *string `toml:"border,omitempty"`
	BorderTop    *string `toml:"border-top,omitempty"`
	BorderRight  *string `toml:"border-right,omitempty"`
	BorderBottom *string `toml:"border-bottom,omitempty"`
	BorderLeft   *string `toml:"border-left,omitempty"`
	HeaderBold   *bool   `toml:"header-bold,omitempty"`
	// Padding is the room inside a box, one to four lengths in CSS
	// order (top right bottom left): on a character style the room
	// around its text inside its background (a pill), on a table style
	// each cell's room inside its borders, on a paragraph style the room
	// between its box's edges and its lines; PaddingTop … PaddingLeft
	// one side's over it
	Padding       *Padding      `toml:"padding,omitempty"`
	PaddingTop    *units.Length `toml:"padding-top,omitempty"`
	PaddingRight  *units.Length `toml:"padding-right,omitempty"`
	PaddingBottom *units.Length `toml:"padding-bottom,omitempty"`
	PaddingLeft   *units.Length `toml:"padding-left,omitempty"`
	// Radius rounds a character style's background box's corners, and
	// a paragraph style's box's
	Radius *units.Length `toml:"radius,omitempty"`
	// Fit is how a picture fills its slot (the width and height it is
	// given, a frame's box): "cover" scales it to cover the slot and
	// crops what runs past, "contain" scales it to fit inside and
	// letterboxes on the background (its mat); unset, a picture given
	// both sides is stretched to them. Focal is where the crop or the
	// letterbox is centred ("30% 70%", CSS object-position's words:
	// left, center, right, top, bottom; the centre by default)
	Fit   *string `toml:"fit,omitempty"`
	Focal *string `toml:"focal,omitempty"`
	// DropCap is how many lines a paragraph's initial letter spans
	// (a drop cap: 3, the following lines wrapping round it, then
	// full width; under 2, none). A paragraph style's, or a
	// paragraph's own attribute ({drop-cap=3}); HTML and EPUB carry
	// it as CSS initial-letter
	DropCap *int `toml:"drop-cap,omitempty"`
	// HeaderBackground is a table style's header row's fill, over
	// its Background (every cell's): header tiles of one colour on
	// body cells of another. HeaderColor is the header row's text
	// colour over Color (every cell's); with a header-background and
	// no header-color, the header text takes black or white,
	// whichever reads on the fill (Props.HeaderInk) — a black header
	// bar never eats its own text
	HeaderBackground *string `toml:"header-background,omitempty"`
	HeaderColor      *string `toml:"header-color,omitempty"`
	// Badge is a mark over a corner of a paragraph style's box (a
	// callout's icon): Badge its text (a glyph: "💡", "!", a word),
	// BadgeImage a picture's file, in a circle BadgeSize across filled
	// with BadgeFill (none: no circle), the text in BadgeColor, on
	// BadgeCorner ("top-left", the default; "top-right", "bottom-left",
	// "bottom-right")
	Badge       *string       `toml:"badge,omitempty"`
	BadgeImage  *string       `toml:"badge-image,omitempty"`
	BadgeSize   *units.Length `toml:"badge-size,omitempty"`
	BadgeFill   *string       `toml:"badge-fill,omitempty"`
	BadgeColor  *string       `toml:"badge-color,omitempty"`
	BadgeCorner *string       `toml:"badge-corner,omitempty"`
	// LineHeight is an office line height: "150%" of the font's own
	// single line, "12pt" exactly, "at-least 12pt"; set, it is used
	// instead of Leading
	LineHeight *string `toml:"line-height,omitempty"`
	// Tabs are the tab stops: "8.5cm center; 17cm right ." (a position
	// from the text's left edge, left, center, right or decimal, and a
	// leader character); TabDistance the default stops' distance after them
	Tabs        *string       `toml:"tabs,omitempty"`
	TabDistance *units.Length `toml:"tab-distance,omitempty"`
}

// Families of style.
const (
	Paragraph = "paragraph"
	Character = "character"
	Table     = "table"
)

// Sheet is a document's styles: the defaults with styles.toml over them.
type Sheet struct {
	Page      map[string]any    `toml:"page"`
	Paragraph map[string]*Props `toml:"paragraph"`
	Character map[string]*Props `toml:"character"`
	Table     map[string]*Props `toml:"table"`
	// Numbering are the named counters' definitions ([numbering.NAME]:
	// headings, captions, appendices; docs/DESIGN.md §3.9)
	Numbering map[string]model.Counter   `toml:"numbering"`
	Own       map[string]map[string]bool `toml:"-"` // the styles styles.toml defines, by family
	// Unknown are the keys styles.toml has that InQuire does not read
	// (a typo, another program's name): check and render say them
	Unknown []tomlkeys.Key `toml:"-"`
}

//go:embed defaults.toml
var defaultsTOML string

// DefaultsTOML is the default styles as TOML.
func DefaultsTOML() string { return defaultsTOML }

// Parse reads styles.toml over the defaults.
func Parse(src string) (*Sheet, error) {
	s := &Sheet{}
	if _, err := toml.Decode(defaultsTOML, s); err != nil {
		return nil, fmt.Errorf("default styles: %w", err)
	}
	own := &Sheet{}
	md, err := toml.Decode(src, own)
	if err != nil {
		return nil, fmt.Errorf("styles: %w", err)
	}
	s.Unknown = unknownKeys(md, own)
	s.Own = map[string]map[string]bool{Paragraph: {}, Character: {}, Table: {}}
	merge := func(fam string, dst *map[string]*Props, src map[string]*Props) {
		if *dst == nil {
			*dst = map[string]*Props{}
		}
		for k, v := range src {
			(*dst)[k] = v
			s.Own[fam][k] = true
		}
	}
	merge(Paragraph, &s.Paragraph, own.Paragraph)
	merge(Character, &s.Character, own.Character)
	merge(Table, &s.Table, own.Table)
	if s.Page == nil {
		s.Page = map[string]any{}
	}
	for k, v := range own.Page {
		s.Page[k] = v
	}
	s.Numbering = own.Numbering
	return s, nil
}

// Default is the default sheet.
func Default() *Sheet {
	s, err := Parse("")
	if err != nil {
		panic(err)
	}
	return s
}

func (s *Sheet) family(fam string) map[string]*Props {
	switch fam {
	case Character:
		return s.Character
	case Table:
		return s.Table
	}
	return s.Paragraph
}

// Has reports whether the family has the style.
func (s *Sheet) Has(fam, name string) bool { _, ok := s.family(fam)[name]; return ok }

// Names are the family's styles, sorted.
func (s *Sheet) Names(fam string) []string {
	var ns []string
	for k := range s.family(fam) {
		ns = append(ns, k)
	}
	sort.Strings(ns)
	return ns
}

// Get is the style as written (nil if none).
func (s *Sheet) Get(fam, name string) *Props { return s.family(fam)[name] }

// Chain is the style and those it is based on, itself first (a loop is
// cut where it closes).
func (s *Sheet) Chain(fam, name string) []string {
	var chain []string
	for name != "" && !slices.Contains(chain, name) {
		p := s.family(fam)[name]
		if p == nil {
			break
		}
		chain = append(chain, name)
		name = p.BasedOn
	}
	return chain
}

// Resolve is the style with everything it inherits filled in, over the
// base paragraph style "Normal" for paragraphs.
func (s *Sheet) Resolve(fam, name string) Props {
	chain := s.Chain(fam, name)
	if fam == Paragraph && !slices.Contains(chain, "Normal") {
		chain = append(chain, s.Chain(Paragraph, "Normal")...)
	}
	var out Props
	for i := len(chain) - 1; i >= 0; i-- {
		out = Over(out, *s.family(fam)[chain[i]])
	}
	if len(chain) > 0 {
		out.BasedOn = s.family(fam)[chain[0]].BasedOn
	}
	return out
}

// Over is base with top's set properties over it.
//
//nolint:gocyclo // one line a property
func Over(base, top Props) Props {
	o := base
	set := func(dst **units.Length, v *units.Length) {
		if v != nil {
			*dst = v
		}
	}
	setB := func(dst **bool, v *bool) {
		if v != nil {
			*dst = v
		}
	}
	setS := func(dst **string, v *string) {
		if v != nil {
			*dst = v
		}
	}
	o.Next = top.Next
	setS(&o.Font, top.Font)
	set(&o.Size, top.Size)
	if top.Leading != nil { // InQuire's own leading over an office line height it inherits
		o.Leading = top.Leading
		if top.LineHeight == nil {
			o.LineHeight = nil
		}
	}
	if top.Weight != nil {
		o.Weight = top.Weight
	}
	setB(&o.Bold, top.Bold)
	setB(&o.Italic, top.Italic)
	setB(&o.Underline, top.Underline)
	setB(&o.SmallCaps, top.SmallCaps)
	setB(&o.Strike, top.Strike)
	set(&o.LetterSpacing, top.LetterSpacing)
	setB(&o.Mono, top.Mono)
	setS(&o.Color, top.Color)
	setS(&o.Background, top.Background)
	setS(&o.Align, top.Align)
	set(&o.SpaceBefore, top.SpaceBefore)
	set(&o.SpaceAfter, top.SpaceAfter)
	set(&o.IndentLeft, top.IndentLeft)
	set(&o.IndentRight, top.IndentRight)
	set(&o.IndentFirst, top.IndentFirst)
	setB(&o.KeepWithNext, top.KeepWithNext)
	setB(&o.KeepTogether, top.KeepTogether)
	setB(&o.Hyphenation, top.Hyphenation)
	setS(&o.Lang, top.Lang)
	if top.Widows != nil {
		o.Widows = top.Widows
	}
	if top.Orphans != nil {
		o.Orphans = top.Orphans
	}
	if top.PageBreakBefore != nil {
		o.PageBreakBefore = top.PageBreakBefore
	}
	if top.OutlineLevel != nil {
		o.OutlineLevel = top.OutlineLevel
	}
	setS(&o.Border, top.Border)
	setS(&o.BorderTop, top.BorderTop)
	setS(&o.BorderRight, top.BorderRight)
	setS(&o.BorderBottom, top.BorderBottom)
	setS(&o.BorderLeft, top.BorderLeft)
	setB(&o.HeaderBold, top.HeaderBold)
	if top.Padding != nil {
		o.Padding = top.Padding
	}
	set(&o.PaddingTop, top.PaddingTop)
	set(&o.PaddingRight, top.PaddingRight)
	set(&o.PaddingBottom, top.PaddingBottom)
	set(&o.PaddingLeft, top.PaddingLeft)
	set(&o.Radius, top.Radius)
	setS(&o.Fit, top.Fit)
	setS(&o.Focal, top.Focal)
	if top.DropCap != nil {
		o.DropCap = top.DropCap
	}
	setS(&o.HeaderBackground, top.HeaderBackground)
	setS(&o.HeaderColor, top.HeaderColor)
	setS(&o.Badge, top.Badge)
	setS(&o.BadgeImage, top.BadgeImage)
	set(&o.BadgeSize, top.BadgeSize)
	setS(&o.BadgeFill, top.BadgeFill)
	setS(&o.BadgeColor, top.BadgeColor)
	setS(&o.BadgeCorner, top.BadgeCorner)
	setS(&o.LineHeight, top.LineHeight)
	setS(&o.Tabs, top.Tabs)
	set(&o.TabDistance, top.TabDistance)
	return o
}

// Encode writes the styles a document defines (not the defaults) as
// styles.toml, a length with a readable unit ("1cm", "13pt"; never a
// bare number of points), the properties in a style's own order.
func (s *Sheet) Encode() (string, error) { return s.encode(true) }

// HashText is the styles as the passthrough index hashes them (lengths
// as numbers of points, as InQuire 0.4 wrote them: the hashes of a
// bundle imported then stay the same).
func (s *Sheet) HashText() (string, error) { return s.encode(false) }

func (s *Sheet) encode(readable bool) (string, error) {
	own := struct {
		Page      map[string]any           `toml:"page,omitempty"`
		Paragraph map[string]any           `toml:"paragraph,omitempty"`
		Character map[string]any           `toml:"character,omitempty"`
		Table     map[string]any           `toml:"table,omitempty"`
		Numbering map[string]model.Counter `toml:"numbering,omitempty"`
	}{Paragraph: map[string]any{}, Character: map[string]any{}, Table: map[string]any{}, Numbering: s.Numbering}
	if len(s.Page) > 0 {
		own.Page = s.Page
	}
	for fam, names := range s.Own {
		for n := range names {
			var own2 any = s.family(fam)[n]
			if readable {
				own2 = readableProps(s.family(fam)[n])
			}
			switch fam {
			case Paragraph:
				own.Paragraph[n] = own2
			case Character:
				own.Character[n] = own2
			case Table:
				own.Table[n] = own2
			}
		}
	}
	return encode(own)
}

// Set defines (or replaces) a style the document owns.
func (s *Sheet) Set(fam, name string, p *Props) {
	m := s.family(fam)
	if m == nil {
		m = map[string]*Props{}
		switch fam {
		case Character:
			s.Character = m
		case Table:
			s.Table = m
		default:
			s.Paragraph = m
		}
	}
	m[name] = p
	if s.Own == nil {
		s.Own = map[string]map[string]bool{Paragraph: {}, Character: {}, Table: {}}
	}
	s.Own[fam][name] = true
}

// readableLength is a length TOML gets as a string with a readable unit.
type readableLength units.Length

func (l readableLength) MarshalTOML() ([]byte, error) {
	return []byte(strconv.Quote(units.Readable(float64(l)))), nil
}

var (
	lengthPtr   = reflect.TypeFor[*units.Length]()
	readableTyp = func() reflect.Type {
		t := reflect.TypeFor[Props]()
		fs := make([]reflect.StructField, t.NumField())
		for i := range fs {
			fs[i] = t.Field(i)
			if fs[i].Type == lengthPtr {
				fs[i].Type = reflect.TypeFor[*readableLength]()
			}
		}
		return reflect.StructOf(fs)
	}()
)

// Rounded is a style's properties as styles.toml gives them back: its
// lengths in their readable units (Encode), which the passthrough index
// hashes, so that an unchanged style is known as unchanged.
func Rounded(p *Props) *Props {
	s := Sheet{Paragraph: map[string]*Props{"x": p}, Own: map[string]map[string]bool{Paragraph: {"x": true}}}
	t, err := s.Encode()
	if err != nil {
		return p
	}
	var back Sheet
	if _, err := toml.Decode(t, &back); err != nil || back.Paragraph["x"] == nil {
		return p
	}
	return back.Paragraph["x"]
}

// readableProps is a style's properties with its lengths readable.
func readableProps(p *Props) any {
	if p == nil {
		return p
	}
	src := reflect.ValueOf(p).Elem()
	v := reflect.New(readableTyp)
	for i := range src.NumField() {
		f := src.Field(i)
		if f.Type() == lengthPtr {
			if !f.IsNil() {
				l, _ := f.Interface().(*units.Length)
				r := readableLength(*l)
				v.Elem().Field(i).Set(reflect.ValueOf(&r))
			}
			continue
		}
		v.Elem().Field(i).Set(f)
	}
	return v.Interface()
}

func encode(v any) (string, error) {
	var b bytesBuffer
	enc := toml.NewEncoder(&b)
	enc.Indent = ""
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return b.String(), nil
}

type bytesBuffer struct{ b []byte }

func (w *bytesBuffer) Write(p []byte) (int, error) { w.b = append(w.b, p...); return len(p), nil }
func (w *bytesBuffer) String() string              { return string(w.b) }
