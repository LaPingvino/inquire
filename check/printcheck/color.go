package printcheck

import (
	"fmt"
	"image"
	"maps"
	"slices"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/check"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// rgbColors: under the print profile, what the PDF paints in RGB, which
// a press converts to its inks by a profile of its own (black text as a
// rich black of all four, a colour shifting): its own colours when it
// paints any in RGB (canvas.Drawing.RGB; [layout.page] color-space =
// "cmyk" paints them in device CMYK), naming those the document gives in
// RGB (to be given as cmyk(…), the conversion being a guess); and each
// RGB picture (a CMYK or grey one is not).
func rgbColors(b *bundle.Bundle, d canvas.Drawing) []check.Problem {
	var ps []check.Problem
	if d.RGB {
		given := rgbGiven(b)
		msg := `the PDF paints colours in RGB, which a press converts by its own profile (a black into all four inks): ` +
			`[layout.page] color-space = "cmyk" paints them in device CMYK, black on the black ink alone`
		if len(given) > 0 {
			msg += fmt.Sprintf("; give these as cmyk(c, m, y, k) for colours of your own choosing, not a conversion's: %s",
				strings.Join(given, ", "))
		}
		ps = append(ps, check.Problem{Severity: check.Warning, Code: check.CodeRGBColor, Message: msg})
	}
	pics := map[string]int{}
	for i, pg := range d.Pages {
		for _, m := range pg.Marks {
			im, ok := m.(canvas.Image)
			if !ok || strings.HasPrefix(im.Name, "vector#") {
				continue
			}
			if src := d.Images[im.Name]; src != nil && rgbImage(src) {
				name := cmpOr(d.Sources[im.Name], im.Name)
				if _, ok := pics[name]; !ok {
					pics[name] = i + 1
				}
			}
		}
	}
	for _, name := range sortedKeys(pics) {
		ps = append(ps, check.Problem{Severity: check.Warning, Code: check.CodeRGBColor, Address: name,
			Message: fmt.Sprintf("picture %s (page %d) is RGB: a press converts it by its own profile; "+
				"a CMYK copy made for the press (its profile) prints as you saw it", name, pics[name])})
	}
	return ps
}

// rgbImage reports whether a picture's pixels are RGB (not CMYK, not
// grey).
func rgbImage(m image.Image) bool {
	switch m.(type) {
	case *image.CMYK, *image.Gray, *image.Gray16:
		return false
	}
	return true
}

// rgbGiven are the colours the document gives in RGB, where: "style
// paragraph Normal color #444444", "frame Box background", "page
// background"…
func rgbGiven(b *bundle.Bundle) []string {
	var out []string
	rgb := func(v string) bool {
		for _, f := range units.Fields(strings.NewReplacer(",", " ", "(", " ", ")", " ").Replace(v)) {
			if strings.HasPrefix(f, "#") {
				if _, _, _, ok := units.Color(f); ok {
					return true
				}
			}
		}
		return false
	}
	note := func(where, v string) {
		if rgb(v) {
			out = append(out, where+" "+v)
		}
	}
	if s := b.Styles; s != nil {
		for _, fam := range []string{style.Paragraph, style.Character, style.Table} {
			for _, name := range s.Names(fam) {
				if !s.Own[fam][name] {
					continue // (InQuire's own defaults: color-space paints them)
				}
				p := s.Get(fam, name)
				for k, v := range map[string]*string{"color": p.Color, "background": p.Background, "border": p.Border} {
					if v != nil {
						note(fam+" "+name+" "+k, *v)
					}
				}
			}
		}
	}
	if l := b.Layout; l != nil {
		note("page background", l.Page.Background)
		for _, f := range l.AnchoredFrames {
			note("frame "+f.Name+" background", f.Background)
			note("frame "+f.Name+" border", f.Border)
		}
		for _, name := range slices.Sorted(maps.Keys(l.Masters)) {
			if m := l.Masters[name]; m != nil {
				note("master "+name+" background", m.Background)
				for _, f := range m.Frames {
					note("master "+name+" frame "+f.Name+" background", f.Background)
				}
			}
		}
	}
	if b.Doc != nil { // on blocks and spans themselves
		var ins func([]model.Inline)
		attr := func(a model.Attr) {
			for _, k := range []string{"color", "background"} {
				if v := a.Get(k); v != "" {
					note(k+"="+v+" on a block or span", v)
				}
			}
		}
		ins = func(xs []model.Inline) {
			for _, x := range xs {
				attr(x.Attr)
				ins(x.Children)
			}
		}
		model.Walk(b.Doc.Blocks, func(x, _ *model.Block) bool {
			attr(x.Attr)
			ins(x.Inlines)
			return true
		})
	}
	slices.Sort(out)
	return slices.Compact(out)
}
