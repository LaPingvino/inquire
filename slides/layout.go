package slides

import (
	"sort"
	"strconv"
	"strings"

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

// BodyFrame is the name of a master's n-th body frame (from 1): "body",
// then "body2", "body3", … A layout with two content placeholders side
// by side (PowerPoint's Two Content and Comparison, LibreOffice's two
// outline frames) has a body frame for each, and a slide's blocks name
// the one they stand in with frame=body2 (the first needs no name).
func BodyFrame(n int) string {
	if n <= 1 {
		return "body"
	}
	return "body" + strconv.Itoa(n)
}

// BodyIndex is a body frame's number (1 for "body", 2 for "body2"), 0
// when the name is not a body frame's.
func BodyIndex(name string) int {
	if name == "body" {
		return 1
	}
	rest, ok := strings.CutPrefix(name, "body")
	if !ok || rest == "" || rest[0] == '0' {
		return 0
	}
	n, err := strconv.Atoi(rest)
	if err != nil || n < 2 {
		return 0
	}
	return n
}

// BodyFrames are the master's body frames by number, in order ("body"
// first when it has one).
func BodyFrames(l *layout.Layout, master string) []string {
	var out []string
	for _, f := range l.Frames(master) {
		if BodyIndex(f.Name) > 0 {
			out = append(out, f.Name)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return BodyIndex(out[i]) < BodyIndex(out[j]) })
	return out
}

// Framed is the part of a slide one body frame holds.
type Framed struct {
	Name  string // the frame: "body", "body2", …
	Slide Slide  // the slide with the frame's blocks as its body
}

// ByFrame divides a slide's body among the master's body frames: a
// block naming another body frame the master has (frame=body2) goes
// there, every other block into "body". The first part is "body"'s and
// keeps the title, footnotes and notes (and so the pictures that stand
// in them); the others hold their blocks only. Frames that get no
// blocks are left out, except "body".
func ByFrame(l *layout.Layout, master string, s Slide) []Framed {
	have := map[string]bool{}
	for _, n := range BodyFrames(l, master) {
		have[n] = true
	}
	first := s
	first.Body = nil
	other := map[string]*Slide{}
	var order []string
	for _, bl := range s.Body {
		name := layout.FrameOf(bl)
		if BodyIndex(name) < 2 || !have[name] {
			first.Body = append(first.Body, bl)
			continue
		}
		if other[name] == nil {
			other[name] = &Slide{Master: s.Master}
			order = append(order, name)
		}
		other[name].Body = append(other[name].Body, bl)
	}
	sort.SliceStable(order, func(i, j int) bool { return BodyIndex(order[i]) < BodyIndex(order[j]) })
	out := []Framed{{"body", first}}
	for _, n := range order {
		out = append(out, Framed{n, *other[n]})
	}
	return out
}
