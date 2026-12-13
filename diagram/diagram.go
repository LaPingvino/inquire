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
	"github.com/LaPingvino/inqwire/label"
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

// ErrNoSpec: a diagram block names a file the bundle does not have.
var ErrNoSpec = errors.New("no such file in the bundle")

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
		return Source{File: name}, fmt.Errorf("spec %q: %w", name, ErrNoSpec)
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

func cmp(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// Fonts are the faces a diagram prints in: Fonts finds a font-family
// list's face (the PDF's, typeset.PDFFonts.SVGFonts), and Family is the
// family list a diagram that names no font of its own prints in (the
// document's text face; "" sans-serif).
type Fonts struct {
	Fonts  metafile.Fonts
	Family string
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
	// W and H are its printed size in points, Type its ordinary label
	// size as printed (InqWire's, and smaller when the drawing had to be
	// shrunk to the room after all).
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
	// and given, a redraw to the column's height.
	Frame []string
	// tall is its height before it was shrunk to the room
	tall float64
	// Err is why it could not be drawn: the spec is missing or does not
	// read (InqWire's error).
	Err error
}

// Settings are a diagram block's attributes, read: width ("100%" of
// the room, or a length), height (a length), fit (width, frame or
// content), size (pocket, page, poster), give (steps, or none), and
// min-type (points).
type Settings struct {
	Width   string
	Height  float64
	Fit     string
	Class   scene.SizeClass
	Give    []scene.GiveStep // nil: the spec's or InqWire's order
	MinType float64
}

// Fit values.
const (
	FitWidth   = "width"   // the room's width (or width=), its own height (the column's at most)
	FitFrame   = "frame"   // the box width × height exactly (height: the column's when not given)
	FitContent = "content" // the size its spec says, shrunk only to the room
)

// SettingsOf reads a diagram block's attributes; an error names the
// first that does not read.
func SettingsOf(b *model.Block) (Settings, error) {
	a := b.Attr
	s := Settings{Width: a.Get("width"), Fit: cmp(a.Get("fit"), FitWidth)}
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
	case FitWidth, FitFrame, FitContent:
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
	return s, nil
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
func Draw(ctx context.Context, b *model.Block, files map[string][]byte, fonts Fonts, room Room) *Drawn {
	d := &Drawn{Room: room}
	src, err := SourceOf(b, files)
	if err != nil {
		d.Err = err
		return d
	}
	set, err := SettingsOf(b)
	if err != nil {
		d.Err = err
		return d
	}
	family := cmp(fonts.Family, "sans-serif")
	m := &measurer{m: metafile.NewTextMeasurer(fonts.Fonts), family: family}
	opt := inqwire.Options{Measurer: m, DOT: gv.Engine{}, Give: set.Give}
	switch src.Lang {
	case model.DiagramDOT:
		opt.Format = inqwire.DOT
	case model.DiagramInqWire:
		opt.Format = inqwire.Map
	}
	if set.MinType > 0 {
		opt.Knobs = map[string]float64{scene.KnobMinType: set.MinType}
	}
	w := d.target(set, room)
	draw := func(t scene.Target) error {
		opt.Target = t
		r, err := inqwire.Draw(ctx, src.Data, opt)
		if err != nil {
			return err
		}
		d.Result = r
		d.render(family, room)
		return nil
	}
	if err := draw(d.Target); err != nil {
		d.Err = err
		return d
	}
	if sc := d.Result.Size.Scale; sc > 1.001 && set.Fit == FitWidth && set.Width == "" && set.Height == 0 {
		// a diagram scaled into its column (DOT) grows no larger than
		// its own size unless asked (width=, fit=frame)
		t := d.Target
		t.Width = d.Target.Width / sc
		if err := draw(t); err == nil {
			d.Target = t
			d.Frame = append(d.Frame, fmt.Sprintf("drawn at its own size, %s pt of its column's %s pt (it would grow %s times; "+
				"width= or fit=frame to fill it)", num(t.Width), num(w), num(sc)))
		}
	}
	if room.H > 0 && d.tall > room.H+0.5 && set.Fit != FitFrame {
		// too tall for its column at that width: fitted to the column's
		// height as well (a narrower drawing, its type kept)
		t := d.Target
		if t.Width <= 0 {
			t.Width = w
		}
		t.Height = room.H
		was := d.tall
		if err := draw(t); err == nil {
			d.Target = t
			d.Frame = append(d.Frame, fmt.Sprintf("%s pt tall at %s pt wide, its column holds %s pt: fitted to %s × %s pt",
				num(was), num(t.Width), num(room.H), num(t.Width), num(room.H)))
		}
	}
	d.SVG = Embed(d.SVG, b, src)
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

// target is the box InqWire is asked to fit (Drawn.Target) for the
// settings and the room, the frame's changes said; and the width.
func (d *Drawn) target(set Settings, room Room) float64 {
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
	case FitWidth:
		d.Target = scene.Target{Width: w, Height: set.Height, Class: set.Class}
	case FitFrame:
		h := set.Height
		if h <= 0 {
			h = room.H
		}
		d.Target = scene.Target{Width: w, Height: h, Class: set.Class}
	case FitContent:
		d.Target = scene.Target{Class: set.Class}
	}
	return w
}

// render draws the result as an SVG at its printed size, no larger
// than the room: the canvas scaled by the result's scale, in points;
// the drawing's default font made family.
func (d *Drawn) render(family string, room Room) {
	s := d.Result.Scene
	if s.Default.FontFamily == "" || s.Default.FontFamily == label.DefaultFamily {
		s.Default.FontFamily = family
	}
	for k, st := range s.Styles {
		if st.FontFamily == label.DefaultFamily {
			st.FontFamily = family
			s.Styles[k] = st
		}
	}
	data := svg.Bytes(s, svg.Options{})
	vw, vh := rootSize(data)
	scale := d.Result.Size.Scale
	if scale <= 0 {
		scale = 1
	}
	d.W, d.H, d.Type = vw*scale, vh*scale, d.Result.Size.Font
	d.tall = d.H
	// the drawing's margin past the target, or a drawing at its own
	// size: shrunk to the room, its type as printed said
	// (the SVG's margin round a drawing scaled into its target may take
	// it past the target: past the room only it shrinks)
	maxW, maxH := room.W, room.H
	if maxW > 0 && d.W > maxW+0.01 {
		d.H *= maxW / d.W
		d.Type *= maxW / d.W
		d.W = maxW
	}
	if maxH > 0 && d.H > maxH+0.01 {
		d.W *= maxH / d.H
		d.Type *= maxH / d.H
		d.H = maxH
	}
	d.SVG = sized(data, d.W, d.H)
}

var (
	rootRE   = regexp.MustCompile(`<svg\b[^>]*>`)
	widthRE  = regexp.MustCompile(`\swidth="([^"]*)"`)
	heightRE = regexp.MustCompile(`\sheight="([^"]*)"`)
)

// rootSize is an SVG's root width and height (InqWire's: canvas points).
func rootSize(data []byte) (w, h float64) {
	root := rootRE.Find(data)
	if m := widthRE.FindSubmatch(root); m != nil {
		w, _ = strconv.ParseFloat(string(m[1]), 64)
	}
	if m := heightRE.FindSubmatch(root); m != nil {
		h, _ = strconv.ParseFloat(string(m[1]), 64)
	}
	return w, h
}

// sized gives an SVG's root its printed width and height in points.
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

// measurer is InqWire's text.Measurer over the faces the PDF prints in:
// a font-family list measured as the SVG reader measures it, InqWire's
// default family as the document's.
type measurer struct {
	m      *metafile.TextMeasurer
	family string
}

func (m *measurer) Measure(s string, f text.Font) text.Extent {
	family := f.Family
	if family == "" || family == label.DefaultFamily {
		family = m.family
	}
	weight := 400
	if f.Bold {
		weight = 700
	}
	w, a, d := m.m.Measure(family, weight, f.Italic, s, f.Size)
	return text.Extent{Width: w, Ascent: a, Descent: d}
}
