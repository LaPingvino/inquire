package slides

import (
	"sort"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/units"
)

var defaultLayout = func() *layout.Layout {
	l, err := layout.Parse(layout.DefaultSlides)
	if err != nil {
		panic(err)
	}
	return l
}()

// Layout is the layout slides use: the bundle's when it defines masters,
// else layout.DefaultSlides.
func Layout(b *bundle.Bundle) *layout.Layout {
	if b.Layout != nil && len(b.Layout.Masters) > 0 {
		return b.Layout
	}
	return defaultLayout
}

// Size is the slide size in points: the layout's paper, else meta's,
// else 16:9.
func Size(b *bundle.Bundle) (w, h float64) {
	for _, p := range []string{Layout(b).Page.Paper, b.Meta.Paper, "16:9"} {
		if p == "" {
			continue
		}
		if w, h, err := units.Paper(p); err == nil {
			return w, h
		}
	}
	return 960, 540
}

// Masters are the layout's master names: Title, Section and Content
// first (those it has), then the others sorted.
func Masters(l *layout.Layout) []string {
	var out, rest []string
	for _, n := range []string{TitleMaster, SectionMaster, ContentMaster} {
		if _, ok := l.Masters[n]; ok {
			out = append(out, n)
		}
	}
	for n := range l.Masters {
		if n != TitleMaster && n != SectionMaster && n != ContentMaster {
			rest = append(rest, n)
		}
	}
	sort.Strings(rest)
	return append(out, rest...)
}

// MasterOf is the master a slide's master name resolves to in the
// layout: itself when the layout has it, else Content, else the first.
func MasterOf(l *layout.Layout, name string) string {
	if _, ok := l.Masters[name]; ok {
		return name
	}
	if _, ok := l.Masters[ContentMaster]; ok {
		return ContentMaster
	}
	if ms := Masters(l); len(ms) > 0 {
		return ms[0]
	}
	return ""
}

// Box is a rectangle in points.
type Box struct{ X, Y, W, H float64 }

// FrameBox is a master's frame of that name as a box; with no such frame
// a title falls back to the top of the slide and a body to the area
// under it.
func FrameBox(l *layout.Layout, master, name string, w, h float64) (Box, bool) {
	if f, ok := l.Frame(master, name); ok {
		return Box{f.X.Pt(), f.Y.Pt(), f.W.Pt(), f.H.Pt()}, true
	}
	switch name {
	case "title":
		return Box{0.0625 * w, 0.05 * h, 0.875 * w, 0.15 * h}, false
	case "body":
		return Box{0.0625 * w, 0.22 * h, 0.875 * w, 0.7 * h}, false
	}
	return Box{}, false
}
