package sile

import (
	"slices"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/units"
)

// rect is a frame's place on the page, in points.
type rect struct {
	name       string // the layout's name of the frame
	x, y, w, h float64
}

// master is a master page: the frames the text flows through, in order,
// and the rest.
type master struct {
	name  string
	flow  []rect
	fixed []layout.Frame
	bg    string
	image string
}

// gap is the room kept between a page frame and the text around it.
const gap = 6

// masters are the layout's masters (Normal: the page inside its margins,
// for pages the layout gives none).
func (w *writer) masters(lay *layout.Layout) []master {
	names := make([]string, 0, len(lay.Masters))
	for n := range lay.Masters {
		names = append(names, n)
	}
	slices.Sort(names)
	var out []master
	for _, n := range names {
		m := master{name: n, bg: lay.Masters[n].Background, image: lay.Masters[n].Image}
		for _, f := range lay.Frames(n) {
			switch {
			case f.Flow == "main":
				m.flow = append(m.flow, rect{f.Name, f.X.Pt(), f.Y.Pt(), f.W.Pt(), f.H.Pt()})
			case f.Flow != "":
				w.warn("frames of flows other than the main one left out (SILE's masters have one flow)")
			default:
				m.fixed = append(m.fixed, f)
			}
		}
		if len(m.flow) == 0 {
			m.flow = w.columns(lay)
		}
		out = append(out, m)
	}
	need := len(out) == 0 || lay.MasterOf(1) == ""
	for _, s := range lay.Sequence {
		if lay.Masters[s.Master] == nil {
			need = true
		}
	}
	if need {
		m := master{name: "Normal", flow: w.columns(lay)}
		if lay.Page.PageNumbers == nil || *lay.Page.PageNumbers {
			mg := w.margin
			m.fixed = append(m.fixed, layout.Frame{Name: "folio", X: units.Length(mg[3]), Y: units.Length(w.ph - mg[2]/2 - 10),
				W: units.Length(w.pw - mg[1] - mg[3]), H: 20, Text: "{{page}}", Style: "Footer"})
		}
		out = append(out, m)
	}
	return out
}

// columns are the page inside its margins in the layout's columns.
func (w *writer) columns(lay *layout.Layout) []rect {
	m := w.margin
	cols, g := max(lay.Page.Columns, 1), lay.Page.ColumnGap.Pt()
	if cols > 1 && g == 0 {
		g = 12
	}
	x, y, wd, h := m[3], m[0], w.pw-m[1]-m[3], w.ph-m[0]-m[2]
	cw := (wd - g*float64(cols-1)) / float64(cols)
	var out []rect
	for i := range cols {
		name := "body"
		if i > 0 {
			name = "column" + strconv.Itoa(i+1)
		}
		out = append(out, rect{name, x + float64(i)*(cw+g), y, cw, h})
	}
	return out
}

// layout writes the masters, their frames, the page frames and the
// sequence of masters.
//
//nolint:gocyclo // one step a part of the layout, in its order
func (w *writer) layout(s *strings.Builder, lay *layout.Layout, masters []master) {
	byName := map[string]master{}
	for _, m := range masters {
		byName[m.name] = m
		w.template(s, m.name, m.flow)
		if m.bg != "" || m.image != "" {
			s.WriteString(`\inquire:background` + params(nonEmpty("master", m.name, "color", m.bg, "image", m.image)...) + "\n")
		}
		for _, f := range m.fixed {
			if f.Border != "" || f.Radius != 0 {
				w.warn("frames' borders and rounded corners left out")
			}
			kv := nonEmpty("master", m.name, "name", f.Name, "x", ptStr(f.X.Pt()), "y", ptStr(f.Y.Pt()),
				"w", ptStr(f.W.Pt()), "h", ptStr(f.H.Pt()), "background", f.Background, "image", f.Image)
			s.WriteString(`\inquire:frame` + params(kv...) + "{" + w.fixedText(f) + "}\n")
		}
	}
	// the sequence: as the layout says, else Default, else Normal
	steps := lay.Sequence
	if len(steps) == 0 {
		steps = []layout.Step{{Master: lay.MasterOf(1)}}
	}
	for _, st := range steps {
		m := st.Master
		if _, ok := byName[m]; !ok {
			m = "Normal"
		}
		kv := []string{"master", m}
		if st.Pages > 0 {
			kv = append(kv, "pages", strconv.Itoa(st.Pages))
		}
		s.WriteString(`\inquire:sequence` + params(kv...) + "\n")
	}
	// page frames, the text going around them on a master of the page's own
	for _, f := range lay.AnchoredFrames {
		bl := w.divs[f.Name]
		if bl == nil || f.Anchor != layout.AnchorPage {
			continue
		}
		kv := nonEmpty("name", f.Name, "page", strconv.Itoa(max(f.Page, 1)), "pages", f.Pages,
			"x", ptStr(f.X.Pt()), "y", ptStr(f.Y.Pt()), "w", ptStr(f.W.Pt()), "h", ptStr(f.H.Pt()),
			"background", f.Background, "wrap", f.Wrap, "id", bl.Attr.ID)
		if !f.Padding.Zero() {
			kv = append(kv, "padding", ptStr(f.Padding[0])+" "+ptStr(f.Padding[1])+" "+ptStr(f.Padding[2])+" "+ptStr(f.Padding[3]))
		}
		if f.Border != "" || f.Radius != 0 {
			w.warn("frames' borders and rounded corners left out")
		}
		if f.Pages == "" && f.Wrap != layout.WrapThrough {
			n := max(f.Page, 1)
			name := masterOf(lay, n, byName)
			if m, ok := byName[name]; ok {
				var flow []rect
				for _, r := range m.flow {
					flow = append(flow, around(r, rect{f.Name, f.X.Pt(), f.Y.Pt(), f.W.Pt(), f.H.Pt()})...)
				}
				if len(flow) > 0 {
					derived := name + "@" + strconv.Itoa(n)
					m.name, m.flow = derived, flow
					byName[derived] = m
					w.template(s, derived, flow)
				}
			}
		} else if f.Wrap != layout.WrapThrough {
			w.warn("the text does not go around frames on every page (it runs under them)")
		}
		s.WriteString(`\inquire:page-frame` + params(kv...) + "{\n" + w.blocks(bl.Children, ctx{}) + "}\n")
	}
}

// masterOf is the master page n has, as the sequence written says.
func masterOf(lay *layout.Layout, n int, known map[string]master) string {
	m := lay.MasterOf(n)
	if _, ok := known[m]; !ok {
		return "Normal"
	}
	return m
}

// template is a master as SILE's master template: the flow's first
// frame is content, with the footnotes' frame under it.
func (w *writer) template(s *strings.Builder, name string, flow []rect) {
	s.WriteString(`\define-master-template` + params("id", name, "first-content-frame", "content") + "{\n")
	for i, r := range flow {
		id := "content"
		if i > 0 {
			id = frameID(r.name, i)
		}
		kv := []string{"id", id, "inquire-name", r.name, "left", ptStr(r.x), "top", ptStr(r.y), "width", ptStr(r.w)}
		if i == 0 {
			kv = append(kv, "bottom", "top(footnotes)")
		} else {
			kv = append(kv, "height", ptStr(r.h))
		}
		if i+1 < len(flow) {
			kv = append(kv, "next", frameID(flow[i+1].name, i+1))
		}
		s.WriteString(`  \frame` + params(kv...) + "\n")
	}
	if len(flow) > 0 {
		r := flow[0]
		s.WriteString(`  \frame` + params("id", "footnotes", "left", ptStr(r.x), "width", ptStr(r.w), "height", "0",
			"bottom", ptStr(r.y+r.h)) + "\n")
	}
	s.WriteString("}\n")
}

// frameID is a flow frame's id: its name, made unique by its place.
func frameID(name string, i int) string {
	switch name {
	case "", "content", "footnotes", "folio", "page":
		return "flow" + strconv.Itoa(i+1)
	}
	return name
}

// around are the parts of a flow frame the text goes through when a
// page frame lies over it: above it, beside it (on its wider side) and
// below it, in that order.
func around(r, p rect) []rect {
	p = rect{p.name, p.x - gap, p.y - gap, p.w + 2*gap, p.h + 2*gap}
	if p.x >= r.x+r.w || p.x+p.w <= r.x || p.y >= r.y+r.h || p.y+p.h <= r.y {
		return []rect{r}
	}
	const minH, minW = 14, 40
	var out []rect
	if h := p.y - r.y; h >= minH {
		out = append(out, rect{r.name, r.x, r.y, r.w, h})
	}
	top, bottom := max(p.y, r.y), min(p.y+p.h, r.y+r.h)
	left, right := p.x-r.x, r.x+r.w-(p.x+p.w)
	switch {
	case left >= right && left >= minW:
		out = append(out, rect{r.name + "-beside", r.x, top, left, bottom - top})
	case right > left && right >= minW:
		out = append(out, rect{r.name + "-beside", p.x + p.w, top, right, bottom - top})
	}
	if h := r.y + r.h - (p.y + p.h); h >= minH {
		out = append(out, rect{r.name + "-below", r.x, p.y + p.h, r.w, h})
	}
	return out
}

// fixedText is a fixed frame's text: its fields SILE's, in its style.
func (w *writer) fixedText(f layout.Frame) string {
	if f.Text == "" {
		return ""
	}
	var ins []model.Inline
	rest := f.Text
	for {
		i := strings.Index(rest, "{{")
		j := strings.Index(rest[max(i, 0):], "}}")
		if i < 0 || j < 0 {
			break
		}
		if i > 0 {
			ins = append(ins, model.T(rest[:i]))
		}
		ins = append(ins, model.Inline{Kind: model.Field, Text: strings.TrimSpace(rest[i+2 : i+j])})
		rest = rest[i+j+2:]
	}
	if rest != "" {
		ins = append(ins, model.T(rest))
	}
	text := w.inlines(ins)
	if f.Style != "" {
		return styleCmd("style", f.Style) + "{" + text + "}"
	}
	return text
}

// nonEmpty are the pairs whose value is set.
func nonEmpty(kv ...string) []string {
	var out []string
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i+1] != "" {
			out = append(out, kv[i], kv[i+1])
		}
	}
	return out
}
