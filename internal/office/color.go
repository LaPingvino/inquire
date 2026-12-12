package office

import (
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// Colours in ODT and DOCX (docs/DESIGN.md §4.1, colours): both write a
// colour as RGB only, so a CMYK colour ("cmyk(0, 60, 100, 0)") goes out
// as the RGB that stands for it (units.CMYKToRGB) and the colour itself
// is kept in a custom property by where it is: a style's colour,
// background or border, an anchored or master frame's, a master's or the
// page's background (ColorProp). Reading the file back, a colour the
// office suite left as written is the CMYK one again (ColorsIn); one
// changed there is the new one. A CMYK colour given on a block or a span
// itself has no such place: it is RGB from then on (ColorLosses).

// cmykRE is a CMYK colour inside a value (a border's, a gradient's).
var cmykRE = regexp.MustCompile(`(?i)(?:device-)?cmyk\([^)]*\)`)

// rgbText is s with every CMYK colour in it as its RGB stand-in.
func rgbText(s string) string {
	return cmykRE.ReplaceAllStringFunc(s, units.Hex)
}

// hasCMYK reports whether s has a CMYK colour in it.
func hasCMYK(s string) bool {
	return cmykRE.MatchString(s)
}

// kept reports whether a background, colour or border is one the office
// formats cannot write as such: a CMYK colour, a gradient (written as
// the formats have it, or as its first colour where they have none).
func kept(s string) bool {
	_, isGradient := canvas.GradientOf(s)
	return hasCMYK(s) || isGradient
}

// ColorProp is the custom property keeping the colour at where ("style:
// paragraph/Body/color", "frame:Box/background", "master:Default/
// background", "page/background").
func ColorProp(where string) string { return PropPrefix + "color:" + where }

// Solid is a background's one colour as "#rrggbb": a colour's own (a
// CMYK one's stand-in), a gradient's first stop's; "" for anything else.
func Solid(s string) string {
	if g, ok := canvas.GradientOf(s); ok {
		c := g.Stops[0].Ink
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	if _, _, _, ok := units.Color(s); ok {
		return units.Hex(s)
	}
	return ""
}

// GradientStop is a gradient's stop as the office formats write it.
type GradientStop struct {
	Color string  // "#rrggbb" (a CMYK stop's stand-in)
	At    float64 // 0–1
}

// Gradient is a background's linear gradient (canvas.GradientOf): its
// CSS angle (degrees clockwise from "to top": 180 top to bottom) and its
// stops; ok false when s is none.
func Gradient(s string) (angle float64, stops []GradientStop, ok bool) {
	g, ok := canvas.GradientOf(s)
	if !ok {
		return 0, nil, false
	}
	for _, st := range g.Stops {
		stops = append(stops, GradientStop{Color: fmt.Sprintf("#%02x%02x%02x", st.Ink.R, st.Ink.G, st.Ink.B), At: st.At})
	}
	return g.Angle, stops, true
}

// colorFields are the places in a sheet's styles that hold a colour.
var colorFields = map[string]func(p *style.Props) **string{
	"color":      func(p *style.Props) **string { return &p.Color },
	"background": func(p *style.Props) **string { return &p.Background },
	"border":     func(p *style.Props) **string { return &p.Border },
}

func families(s *style.Sheet) map[string]map[string]*style.Props {
	return map[string]map[string]*style.Props{"paragraph": s.Paragraph, "character": s.Character, "table": s.Table}
}

// ColorsOut is b with every CMYK colour as its RGB stand-in (b itself
// when it has none), and the custom properties keeping the CMYK colours
// and gradients of its styles, frames, masters and page (ColorProp), and
// the page's background (which a reader takes for a master's).
func ColorsOut(b *bundle.Bundle) (*bundle.Bundle, []Prop) {
	if !needsOut(b) {
		return b, nil
	}
	nb := *b
	var props []Prop
	keep := func(where string, v *string) {
		if v == nil || !kept(*v) {
			return
		}
		props = append(props, Prop{Name: ColorProp(where), Value: *v})
		*v = rgbText(*v)
	}
	if b.Styles != nil {
		sh := *b.Styles
		fams := map[string]*map[string]*style.Props{"paragraph": &sh.Paragraph, "character": &sh.Character, "table": &sh.Table}
		for _, fam := range slices.Sorted(maps.Keys(fams)) {
			m := fams[fam]
			if *m == nil {
				continue
			}
			nm := make(map[string]*style.Props, len(*m))
			for _, name := range slices.Sorted(maps.Keys(*m)) {
				p := *(*m)[name]
				for _, field := range slices.Sorted(maps.Keys(colorFields)) {
					f := colorFields[field](&p)
					if *f != nil && kept(**f) {
						v := **f
						keep("style:"+fam+"/"+name+"/"+field, &v)
						*f = &v
					}
				}
				nm[name] = &p
			}
			*m = nm
		}
		nb.Styles = &sh
	}
	if b.Layout != nil {
		l := *b.Layout
		if l.Page.Background != "" && len(l.Masters) == 0 { // (any: written as every page's, read as a master's)
			props = append(props, Prop{Name: ColorProp("page/background"), Value: l.Page.Background})
			l.Page.Background = rgbText(l.Page.Background)
		}
		frames := func(fs []layout.Frame) []layout.Frame {
			out := slices.Clone(fs)
			for i := range out {
				keep("frame:"+out[i].Name+"/background", &out[i].Background)
				keep("frame:"+out[i].Name+"/border", &out[i].Border)
			}
			return out
		}
		l.AnchoredFrames = frames(l.AnchoredFrames)
		if l.Masters != nil {
			l.Masters = maps.Clone(l.Masters)
			for _, name := range slices.Sorted(maps.Keys(l.Masters)) {
				if l.Masters[name] == nil {
					continue
				}
				m := *l.Masters[name]
				keep("master:"+name+"/background", &m.Background)
				m.Frames = frames(m.Frames)
				l.Masters[name] = &m
			}
		}
		nb.Layout = &l
	}
	if b.Doc != nil {
		doc := *b.Doc
		doc.Blocks = rgbBlocks(b.Doc.Blocks)
		nb.Doc = &doc
	}
	return &nb, props
}

// FlatView is b as a format with one colour a place and RGB only writes
// it (HTML, EPUB, LaTeX, RTF, .doc, PowerPoint, Impress…): every CMYK
// colour as its RGB stand-in (keepCMYK: as given, for a format with CMYK
// colours: Scribus), every gradient as its first colour; b itself when
// it has neither. losses say what went, for format's convert warnings.
func FlatView(b *bundle.Bundle, format string, keepCMYK bool) (*bundle.Bundle, []string) {
	nb, props := ColorsOut(b)
	if nb == b {
		return b, nil
	}
	var cmyk, grads int
	for _, p := range props {
		if strings.HasPrefix(p.Value, "linear-gradient") {
			grads++
		} else if hasCMYK(p.Value) {
			cmyk++
		}
	}
	cmyk += len(directCMYK(b))
	if keepCMYK { // (ColorsOut's RGB undone: the bundle's own, its gradients flat)
		nb = b
	}
	flat := func(v *string) {
		if g, ok := canvas.GradientOf(*v); ok {
			c := g.Stops[0].Ink
			*v = fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
			if keepCMYK && c.CMYK {
				*v = units.CMYKString(c.C, c.M, c.Y, c.K)
			}
		}
	}
	if l := nb.Layout; l != nil && (grads > 0 || keepCMYK) {
		c := *l
		c.Page.Background = l.Page.Background
		flat(&c.Page.Background)
		c.AnchoredFrames = slices.Clone(l.AnchoredFrames)
		for i := range c.AnchoredFrames {
			flat(&c.AnchoredFrames[i].Background)
		}
		c.Masters = maps.Clone(l.Masters)
		for name, m := range c.Masters {
			if m == nil {
				continue
			}
			mm := *m
			flat(&mm.Background)
			mm.Frames = slices.Clone(m.Frames)
			for i := range mm.Frames {
				flat(&mm.Frames[i].Background)
			}
			c.Masters[name] = &mm
		}
		if nb == b {
			cp := *b
			nb = &cp
		}
		nb.Layout = &c
	}
	var losses []string
	if grads > 0 {
		losses = append(losses, fmt.Sprintf("%d gradient background(s) written to %s as their first colour", grads, format))
	}
	if cmyk > 0 && !keepCMYK {
		losses = append(losses, fmt.Sprintf("%d CMYK colour(s) written to %s as the RGB that stands for them", cmyk, format))
	}
	return nb, losses
}

// directColor reports whether a direct attribute holds a colour.
func directColor(kv model.KV) bool {
	switch kv.Key {
	case "color", "background", "border", "bg", "fill":
		return hasCMYK(kv.Value)
	}
	return false
}

func rgbAttr(a model.Attr) (model.Attr, bool) {
	if !slices.ContainsFunc(a.KV, directColor) {
		return a, false
	}
	a.KV = slices.Clone(a.KV)
	for i, kv := range a.KV {
		if directColor(kv) {
			a.KV[i].Value = rgbText(kv.Value)
		}
	}
	return a, true
}

func rgbBlocks(bs []*model.Block) []*model.Block {
	out := make([]*model.Block, len(bs))
	for i, x := range bs {
		c := *x
		c.Attr, _ = rgbAttr(x.Attr)
		c.Inlines = rgbInlines(x.Inlines)
		c.Children = rgbBlocks(x.Children)
		out[i] = &c
	}
	return out
}

func rgbInlines(ins []model.Inline) []model.Inline {
	if ins == nil {
		return nil
	}
	out := make([]model.Inline, len(ins))
	for i, in := range ins {
		in.Attr, _ = rgbAttr(in.Attr)
		in.Children = rgbInlines(in.Children)
		out[i] = in
	}
	return out
}

func needsOut(b *bundle.Bundle) bool {
	found := false
	if b.Styles != nil {
		for _, m := range families(b.Styles) {
			for _, p := range m {
				for _, f := range colorFields {
					found = found || *f(p) != nil && kept(**f(p))
				}
			}
		}
	}
	if l := b.Layout; l != nil {
		found = found || l.Page.Background != ""
		for _, f := range l.AnchoredFrames {
			found = found || kept(f.Background) || hasCMYK(f.Border)
		}
		for _, m := range l.Masters {
			if m == nil {
				continue
			}
			found = found || kept(m.Background)
			for _, f := range m.Frames {
				found = found || kept(f.Background) || hasCMYK(f.Border)
			}
		}
	}
	return found || len(directCMYK(b)) > 0
}

// directCMYK are the CMYK colours given on blocks and spans themselves,
// as "key=value", in order.
func directCMYK(b *bundle.Bundle) []string {
	if b.Doc == nil {
		return nil
	}
	var out []string
	note := func(a model.Attr) {
		for _, kv := range a.KV {
			if directColor(kv) {
				out = append(out, kv.Key+"="+kv.Value)
			}
		}
	}
	var ins func([]model.Inline)
	ins = func(xs []model.Inline) {
		for _, x := range xs {
			note(x.Attr)
			ins(x.Children)
		}
	}
	model.Walk(b.Doc.Blocks, func(x, _ *model.Block) bool {
		note(x.Attr)
		ins(x.Inlines)
		return true
	})
	return out
}

// ColorLosses are what ColorsOut cannot keep of b's colours, said: those
// given on blocks and spans themselves, written as RGB.
func ColorLosses(b *bundle.Bundle, format string) []string {
	d := directCMYK(b)
	if len(d) == 0 {
		return nil
	}
	return []string{fmt.Sprintf("%d CMYK colour(s) given on a block or span itself (%s) are written to %s as the RGB that stands "+
		"for them and read back as RGB (a style's, a frame's or a page's CMYK colour is kept)", len(d), d[0], format)}
}

// ColorsIn sets back the CMYK colours (and gradients) ColorsOut kept in
// custom properties, where the file still has the colour written for
// them (one changed in the office suite is kept as changed): got is the
// colour read there.
func ColorsIn(sheet *style.Sheet, l *layout.Layout, props map[string]string) {
	prefix := ColorProp("")
	for _, name := range slices.Sorted(maps.Keys(props)) {
		where, ok := strings.CutPrefix(name, prefix)
		if !ok {
			continue
		}
		want := props[name]
		if where == "page/background" && l != nil {
			pageBackIn(l, want)
			continue
		}
		if v := colorAt(sheet, l, where); v != nil && sameColor(*v, want) {
			*v = want
		}
	}
}

// pageBackIn sets back the page's background (a master's on a page
// without one) that a writer wrote as the background of every page,
// which a reader reads as a master Default's.
func pageBackIn(l *layout.Layout, want string) {
	if l.Page.Background != "" {
		if sameColor(l.Page.Background, want) {
			l.Page.Background = want
		}
		return
	}
	m := l.Masters["Default"]
	if len(l.Masters) != 1 || m == nil || len(m.Frames) > 0 || m.Image != "" || len(l.Sequence) > 0 || !sameColor(m.Background, want) {
		return
	}
	delete(l.Masters, "Default")
	l.Page.Background = want
}

// sameColor reports whether got is what a writer wrote for want: its
// RGB stand-in, a gradient's first stop for a reader that reads one
// colour, a border with its colour so.
func sameColor(got, want string) bool {
	if strings.EqualFold(got, rgbText(want)) || strings.EqualFold(got, want) {
		return true
	}
	if s := Solid(want); s != "" && strings.EqualFold(got, s) {
		return true
	}
	gf, wf := units.Fields(got), units.Fields(rgbText(want))
	if len(gf) == 0 || len(gf) != len(wf) { // a border: its colour the same, its width or style as read
		return false
	}
	for i := range gf {
		if strings.HasPrefix(wf[i], "#") && !strings.EqualFold(gf[i], wf[i]) {
			return false
		}
	}
	return slices.ContainsFunc(wf, func(s string) bool { return strings.HasPrefix(s, "#") })
}

// colorAt is the place a ColorProp names, nil when the document read has
// no such place.
func colorAt(sheet *style.Sheet, l *layout.Layout, where string) *string {
	switch {
	case strings.HasPrefix(where, "style:"):
		parts := strings.Split(strings.TrimPrefix(where, "style:"), "/")
		if sheet == nil || len(parts) != 3 {
			return nil
		}
		p := families(sheet)[parts[0]][parts[1]]
		f := colorFields[parts[2]]
		if p == nil || f == nil || *f(p) == nil {
			return nil
		}
		return *f(p)
	case l == nil:
		return nil
	case where == "page/background":
		return &l.Page.Background
	case strings.HasPrefix(where, "master:"):
		name, field, _ := strings.Cut(strings.TrimPrefix(where, "master:"), "/")
		if m := l.Masters[name]; m != nil && field == "background" {
			return &m.Background
		}
	case strings.HasPrefix(where, "frame:"):
		name, field, _ := strings.Cut(strings.TrimPrefix(where, "frame:"), "/")
		for _, list := range frameLists(l) {
			for i := range *list {
				if f := &(*list)[i]; f.Name == name {
					switch field {
					case "background":
						return &f.Background
					case "border":
						return &f.Border
					}
				}
			}
		}
	}
	return nil
}

func frameLists(l *layout.Layout) []*[]layout.Frame {
	out := []*[]layout.Frame{&l.AnchoredFrames}
	for _, name := range slices.Sorted(maps.Keys(l.Masters)) {
		if m := l.Masters[name]; m != nil {
			out = append(out, &m.Frames)
		}
	}
	return out
}

// ODFAngle is a CSS gradient angle as ODF's draw:angle (degrees,
// counter-clockwise, 0 top to bottom) and DrawingMLAngle as a:lin's ang
// (60000ths of a degree, clockwise, 0 left to right).
func ODFAngle(css float64) int {
	return int(math.Round(math.Mod(540-css, 360))) % 360
}

func DrawingMLAngle(css float64) int64 {
	return int64(math.Round(math.Mod(css-90+360, 360) * 60000))
}
