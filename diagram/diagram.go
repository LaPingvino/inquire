// Package diagram draws a document's diagram blocks (model.Diagram)
// with InqWire (github.com/LaPingvino/inqwire): their spec read from
// the block or the bundle, laid out for the room the document gives
// them (the column's width, the frame's height), measured in the faces
// that print them, and drawn as an SVG that the PDF prints as vectors
// (metafile) and other formats keep (View). What InqWire finds, and how
// each diagram was fitted, is said in check's terms (Problems).
// docs/DIAGRAMS.md.
//
// InQuire imports InqWire; InqWire never imports InQuire.
package diagram

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/LaPingvino/inqwire"
	"github.com/LaPingvino/inqwire/gv"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/svg"
	"github.com/LaPingvino/inqwire/text"

	"github.com/LaPingvino/inquire/metafile"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/units"
)

// Source is a diagram's spec: its language (model.DiagramInqWire or
// model.DiagramDOT), its bytes, and the file it is in ("" inline).
type Source struct {
	Lang string
	Data []byte
	File string
}

// ErrNoFile: a diagram block names a file the bundle does not have (its
// spec, a style sheet). check says it as missing_asset.
var ErrNoFile = errors.New("no such file in the bundle")

// SourceOf is a diagram block's spec: its text, or the file its spec=
// names among files (a DOT file by its extension .dot or .gv, else by
// its first word).
func SourceOf(b *model.Block, files map[string][]byte) (Source, error) {
	name := b.DiagramSpec()
	if name == "" {
		return Source{Lang: cmp(b.Lang, model.DiagramInqWire), Data: []byte(b.Text)}, nil
	}
	data, ok := files[name]
	if !ok {
		return Source{File: name}, fmt.Errorf("spec %q: %w", name, ErrNoFile)
	}
	lang := ""
	switch strings.ToLower(path.Ext(name)) {
	case ".dot", ".gv":
		lang = model.DiagramDOT
	case ".toml":
		lang = model.DiagramInqWire
	}
	return Source{Lang: lang, Data: data, File: name}, nil
}

// dir is the folder of the spec's file, where the data files it names
// are looked for first (bundle.FindData); "" for a spec written inline.
func (s Source) dir() string {
	if s.File == "" {
		return ""
	}
	return path.Dir(path.Clean(s.File))
}

func cmp(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}

// Doc is what the document gives each diagram it draws: its files (the
// specs and style sheets, by the names the document gives them), the
// faces it prints in (Fonts finds a font-family list's face: the PDF's,
// typeset.PDFFonts.SVGFonts), the family a diagram that names no font
// of its own prints in (the document's text face; "" sans-serif), and
// the house style sheet (Style: meta's diagram-style).
type Doc struct {
	Files  map[string][]byte
	Fonts  metafile.Fonts
	Family string
	// Style is the sheet a diagram is drawn in when neither it (style=)
	// nor its spec names one: a sheet InqWire ships by name, or a .toml
	// file among Files; "" none.
	Style string
}

// Room is the room the document gives a diagram: its column's (or
// frame's) width, and the most height it may take there (0: any).
type Room struct {
	W, H float64
}

// Drawn is a diagram as drawn for a room.
type Drawn struct {
	// Result is InqWire's: the scene, its problems, the assertions'
	// outcomes, the fit report, nodes, labels, lines, groups, legend.
	// nil when the spec could not be read (Err).
	Result *inqwire.Result
	// SVG is the drawing at its printed size (width and height in pt),
	// the spec kept in it (Embed): what the PDF prints and other
	// formats keep.
	SVG []byte
	// W and H are its printed size in points (InqWire's print size,
	// its margin included), Type its ordinary label size as printed
	// (smaller when the drawing had to be shrunk to the room after all:
	// Result.ShrinkTo, said in the fit report as the host's scale).
	W, H, Type float64
	// Floor is the least type size it may print at: the fit's floor
	// (min-type, else the size class's), or the class's for the size it
	// prints at when it had no target.
	Floor float64
	// Target is the box InqWire was asked to fit (zero: fit=content).
	Target scene.Target
	// Room is the room the document gave it.
	Room Room
	// Frame says how the frame was settled, in order: the width asked
	// and given, a drawing narrowed (or scaled) to the column's height.
	Frame []string
	// Placed is how the document placed it (the negotiation: moved to
	// another page, its frame grown, fitted as given); set on the copy a
	// laying out keeps (Settle), never on a drawing shared between them.
	Placed Placement
	// wide and tall are its printed size before it was shrunk to the
	// room (Result.ShrinkTo)
	wide, tall float64
	// Sheet is the style sheet it was drawn in (none: the zero Sheet),
	// with where it came from, or why it could not be used.
	Sheet Sheet
	// Data are the data files its spec read (a map's [areas] geojson),
	// by their names in the bundle; kept in its SVG (Embed).
	Data map[string][]byte
	// stamp is what it was drawn from (Cache: a drawing of other files
	// is not taken)
	stamp stamp
	// Err is why it could not be drawn: the spec is missing or does not
	// read (InqWire's error).
	Err error
}

// Settings are a diagram block's attributes, read: width ("100%" of
// the room, or a length), height (a length: a frame's, the most a width fit takes), fit (width, frame or
// content; "" when the block names none: its sheet's, else width), size (pocket, page, poster), give (steps, or none),
// min-type (points), margin (the printed margin round the drawing,
// inside its frame: InqWire's fit.margin), reflow (false: a DOT
// diagram is laid out as written, never turned or staggered for its
// frame: fit.reflow = 0) and reduce (never, needed, always: whether a
// directed DOT diagram leaves out the edges a longer path implies,
// InqWire's graph.reduce).
type Settings struct {
	Width    string
	Height   float64
	Fit      string
	Class    scene.SizeClass
	Give     []scene.GiveStep // nil: the spec's or InqWire's order
	MinType  float64
	Margin   *float64 // nil: InqWire's (4 pt)
	NoReflow bool
	Reduce   string // "": the sheet's or InqWire's (needed)
}

// reduceModes are reduce='s words, as InqWire's graph.reduce.
var reduceModes = map[string]float64{"never": scene.ReduceNever, "needed": scene.ReduceNeeded, "always": scene.ReduceAlways}

// Fit values.
const (
	FitWidth   = "width"   // the room's width (or width=), its own height (height=, else the column's, at most)
	FitFrame   = "frame"   // the box width × height exactly (height: the column's when not given)
	FitContent = "content" // the size its spec says, shrunk only to the room
)

// SettingsOf reads a diagram block's attributes; an error names the
// first that does not read.
func SettingsOf(b *model.Block) (Settings, error) {
	a := b.Attr
	s := Settings{Width: a.Get("width"), Fit: strings.TrimSpace(a.Get("fit"))}
	if s.Width != "" {
		if _, err := widthOf(s.Width, 100); err != nil {
			return s, err
		}
	}
	if h := a.Get("height"); h != "" {
		v, err := units.ParseLength(h)
		if err != nil || v <= 0 {
			return s, fmt.Errorf("height: not a length: %q", h)
		}
		s.Height = v
	}
	switch s.Fit {
	case "", FitWidth, FitFrame, FitContent:
	default:
		return s, fmt.Errorf("fit: %q is none of width, frame, content", s.Fit)
	}
	if c := a.Get("size"); c != "" {
		k := scene.SizeClass(c)
		if _, ok := k.Spec(); !ok {
			return s, fmt.Errorf("size: %q is none of pocket, page, poster", c)
		}
		s.Class = k
	}
	if a.Has("give") {
		g := strings.TrimSpace(a.Get("give"))
		s.Give = []scene.GiveStep{}
		if g != "none" && g != "" {
			steps, err := scene.ParseGive(g)
			if err != nil {
				return s, fmt.Errorf("give: %w", err)
			}
			s.Give = steps
		}
	}
	if m := a.Get("min-type"); m != "" {
		v, err := units.ParseLength(m)
		if err != nil || v <= 0 {
			return s, fmt.Errorf("min-type: not a size: %q", m)
		}
		s.MinType = v
	}
	if a.Has("margin") {
		m := strings.TrimSpace(a.Get("margin"))
		v, err := units.ParseLength(m)
		if m == "0" {
			v, err = 0, nil
		}
		if err != nil || v < 0 {
			return s, fmt.Errorf("margin: not a length: %q", m)
		}
		s.Margin = &v
	}
	if a.Has("reflow") {
		switch v := strings.TrimSpace(a.Get("reflow")); v {
		case "false", "no", "off":
			s.NoReflow = true
		case "true", "yes", "on", "":
		default:
			return s, fmt.Errorf("reflow: %q is neither true nor false", v)
		}
	}
	if a.Has("reduce") {
		s.Reduce = strings.TrimSpace(a.Get("reduce"))
		if _, ok := reduceModes[s.Reduce]; !ok {
			return s, fmt.Errorf("reduce: %q is none of never, needed, always", s.Reduce)
		}
	}
	return s, nil
}

// knobs are the style properties a block's settings set in InqWire:
// min-type, margin, reflow, reduce, and (own) a diagram scaled into its column
// that grows no larger than its own size.
func (s Settings) knobs(own bool) map[string]float64 {
	k := map[string]float64{}
	if s.MinType > 0 {
		k[scene.KnobMinType] = s.MinType
	}
	if s.Margin != nil {
		k[scene.KnobMargin] = *s.Margin
	}
	if s.NoReflow {
		k[scene.KnobReflow] = 0
	}
	if s.Reduce != "" {
		k[scene.KnobReduce] = reduceModes[s.Reduce]
	}
	if own {
		k[scene.KnobGrow] = 1
	}
	if len(k) == 0 {
		return nil
	}
	return k
}

// own reports whether a diagram grows no larger than its own size: one
// fitted to its column's width with neither width= nor height= asking
// for more (fit.grow = 1, FitReport.Held "grow").
func (s Settings) own() bool { return s.Fit == FitWidth && s.Width == "" && s.Height == 0 }

// plan is a diagram block read for drawing: its spec, its settings (its
// sheet's fit when it names none), the sheet it is drawn in, and
// InqWire's options for it.
type plan struct {
	src   Source
	set   Settings
	sheet Sheet
	opt   inqwire.Options
}

// prepare reads a diagram block for drawing in doc. The error is the
// block's (its spec missing or unreadable, an attribute that does not
// read); a sheet that cannot be used is said in plan.sheet.Err, and the
// diagram is drawn without it.
// Every file of the bundle it looks for is recorded in rec (nil: not).
func prepare(ctx context.Context, b *model.Block, doc Doc, rec *reads) (*plan, error) {
	src, err := SourceOf(b, doc.Files)
	if name := b.DiagramSpec(); name != "" {
		rec.spec(name, src.Data, err == nil)
	}
	if err != nil {
		return nil, err
	}
	set, err := SettingsOf(b)
	if err != nil {
		return nil, err
	}
	p := &plan{src: src, set: set, opt: options(src, doc)}
	p.opt.Give, p.opt.Fit = set.Give, set.Fit
	sheet, fit, err := chooseSheet(ctx, b, src, doc, &p.opt, rec)
	if err != nil {
		return nil, err
	}
	p.sheet = sheet
	// the fit: the block's, else its sheet's (InqWire's choice), else
	// the column's width; InqWire is told it, the block's winning
	p.set.Fit = cmp(set.Fit, fit, FitWidth)
	p.opt.Fit = p.set.Fit
	p.opt.Knobs = p.set.knobs(p.set.own())
	if p.sheet.setsFont() {
		// the sheet names the face: it wins over the document's (still
		// the measurer's for text that names none)
		p.opt.Family = ""
	}
	return p, nil
}

// options are InqWire's options for a block: its format, the house
// font, the measurer over the PDF's faces, the give order (knobs, fit
// and sheets follow from its sheet: prepare).
func options(src Source, doc Doc) inqwire.Options {
	family := cmp(doc.Family, "sans-serif")
	opt := inqwire.Options{Measurer: newMeasurer(doc.Fonts, family), DOT: gv.Engine{}, Family: family}
	switch src.Lang {
	case model.DiagramDOT:
		opt.Format = inqwire.DOT
	case model.DiagramInqWire:
		opt.Format = inqwire.Map
	}
	return opt
}

// widthOf is a width attribute in points: a share of room ("60%") or a
// length.
func widthOf(v string, room float64) (float64, error) {
	v = strings.TrimSpace(v)
	if p, ok := strings.CutSuffix(v, "%"); ok {
		f, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || f <= 0 {
			return 0, fmt.Errorf("width: not a share: %q", v)
		}
		return room * f / 100, nil
	}
	l, err := units.ParseLength(v)
	if err != nil || l <= 0 {
		return 0, fmt.Errorf("width: not a length or a share: %q", v)
	}
	return l, nil
}

// Draw lays a diagram block out for room and draws it. The error in
// Drawn.Err is one the spec has (missing, unreadable); everything
// InqWire finds is in Result.Problems.
func Draw(ctx context.Context, b *model.Block, doc Doc, room Room) *Drawn {
	d := &Drawn{Room: room}
	rec := &reads{}
	defer func() { d.stamp = rec.stamp(b, doc) }()
	p, err := prepare(ctx, b, doc, rec)
	if err != nil {
		d.Err = err
		return d
	}
	src, set, opt := p.src, p.set, p.opt
	d.Sheet = p.sheet
	d.target(set, room)
	opt.Target = d.Target
	r, err := inqwire.Draw(ctx, src.Data, opt)
	if err != nil {
		d.Err = rec.noFile(err)
		return d
	}
	d.Data = rec.dataFiles()
	d.Result = r
	d.wide, d.tall = r.Size.PrintWidth, r.Size.PrintHeight
	if f := d.Result.Fit; f != nil && d.capBound() {
		// too tall for its column (or its height=) at its width: InqWire
		// drew a map narrower, its height free (its band kept), drew it
		// as a frame of its width and the cap's height (nothing narrower
		// kept its legend's band, or the frame drew with fewer errors), or
		// scaled a DOT diagram into the width and that height
		most := fmt.Sprintf("the %s pt its column holds", num(f.MaxHeight))
		if set.Height > 0 && (room.H <= 0 || set.Height < room.H) {
			most = fmt.Sprintf("its height= of %s pt", num(f.MaxHeight))
		}
		switch {
		case f.Framed: // (its report says why, and how tall it is at its width)
			d.Frame = append(d.Frame, "framed at "+most+", its width kept")
		case f.Narrowed > 0:
			d.Frame = append(d.Frame, "narrowed to "+most)
		default:
			d.Frame = append(d.Frame, "scaled into "+most)
		}
	}
	if f := d.Result.Fit; f != nil && f.Held == "grow" && set.own() {
		d.Frame = append(d.Frame, "its own size (width= or fit=frame to fill the column)")
	}
	// what is still past the room (a drawing at its own size, fit=
	// content): shrunk to it, InqWire told (the report, the floor and
	// text_too_small then speak of it as printed)
	d.Result.ShrinkTo(room.W, room.H)
	sz := d.Result.Size
	d.W, d.H, d.Type = sz.PrintWidth, sz.PrintHeight, sz.Font
	d.SVG = Embed(sized(svg.Bytes(d.Result.Scene, svg.Options{}), d.W, d.H), b, src, doc.Style, d.sheetFiles(doc), d.Data)
	switch {
	case set.MinType > 0:
		d.Floor = set.MinType
	case d.Result.Fit != nil:
		d.Floor = d.Result.Fit.MinType
	default:
		_, spec := scene.Target{Width: d.W, Class: set.Class}.Resolve()
		d.Floor = spec.MinFont
	}
	return d
}

// capBound reports whether a width fit's height cap bound the drawing:
// a map drawn narrower under it or as a frame of its height, a DOT
// diagram scaled into it (printing
// narrower than its width and as tall as the cap, not held at its own
// size).
func (d *Drawn) capBound() bool {
	f := d.Result.Fit
	if f == nil || f.MaxHeight <= 0 {
		return false
	}
	return f.Narrowed > 0 || f.Framed || f.Held == "" && d.wide < d.Target.Width-0.5 && d.tall >= f.MaxHeight-0.5
}

// target is the box InqWire is asked to fit (Drawn.Target) for the
// settings and the room, the frame's changes said: under a width fit
// the height is the most it may print (InqWire's height cap).
func (d *Drawn) target(set Settings, room Room) {
	w := room.W
	if set.Width != "" && room.W > 0 {
		asked, _ := widthOf(set.Width, room.W)
		if asked > room.W+0.5 {
			d.Frame = append(d.Frame, fmt.Sprintf("asked %s pt wide, its column is %s pt: set at the column's width", num(asked), num(room.W)))
		} else {
			w = asked
			d.Frame = append(d.Frame, fmt.Sprintf("width %s: %s pt of its column's %s pt", set.Width, num(w), num(room.W)))
		}
	}
	switch set.Fit {
	case FitWidth: // its height its own, at most tallest
		d.Target = scene.Target{Width: w, Height: tallest(set, room), Class: set.Class}
	case FitFrame:
		h := set.Height
		if h <= 0 {
			h = room.H
		}
		d.Target = scene.Target{Width: w, Height: h, Class: set.Class}
	case FitContent:
		d.Target = scene.Target{Class: set.Class}
	}
}

// tallest is the most height a diagram fitted to its width may take:
// its height=, else its column's (0: any).
func tallest(set Settings, room Room) float64 {
	if set.Height > 0 && (room.H <= 0 || set.Height < room.H) {
		return set.Height
	}
	return room.H
}

var (
	rootRE   = regexp.MustCompile(`<svg\b[^>]*>`)
	widthRE  = regexp.MustCompile(`\swidth="([^"]*)"`)
	heightRE = regexp.MustCompile(`\sheight="([^"]*)"`)
)

// sized gives an SVG's root its printed width and height in points
// (InqWire writes them unitless, which an SVG reader takes as pixels).
func sized(data []byte, w, h float64) []byte {
	loc := rootRE.FindIndex(data)
	if loc == nil {
		return data
	}
	root := data[loc[0]:loc[1]]
	root = widthRE.ReplaceAll(root, []byte(` width="`+num(w)+`pt"`))
	root = heightRE.ReplaceAll(root, []byte(` height="`+num(h)+`pt"`))
	return bytes.Join([][]byte{data[:loc[0]], root, data[loc[1]:]}, nil)
}

// num is a number as the SVG and messages write it: two decimals at
// most.
func num(f float64) string { return strconv.FormatFloat(float64(int64(f*100+0.5))/100, 'f', -1, 64) }

// newMeasurer is the measurer a diagram is laid out with (a test counts
// what it measures).
var newMeasurer = func(fonts metafile.Fonts, family string) text.Measurer {
	return &measurer{m: metafile.NewTextMeasurer(fonts), family: family}
}

// measurer is InqWire's text.Measurer over the faces the PDF prints in:
// a font-family list measured as the SVG reader measures it. InqWire
// asks for the house font (Options.Family) by name; family is for text
// that names none at all. It is safe for concurrent use, as InqWire's
// Ask draws several widths at once (metafile.TextMeasurer is).
type measurer struct {
	m      *metafile.TextMeasurer
	family string
}

func (m *measurer) Measure(s string, f text.Font) text.Extent {
	family := cmp(f.Family, m.family)
	weight := 400
	if f.Bold {
		weight = 700
	}
	w, a, d := m.m.Measure(family, weight, f.Italic, s, f.Size)
	return text.Extent{Width: w, Ascent: a, Descent: d}
}
