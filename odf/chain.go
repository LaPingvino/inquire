package odf

import (
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/render"
	"github.com/LaPingvino/inquire/units"
)

// The main flow through masters' frames (docs/DESIGN.md §5: a frame with
// flow = "main") is, in a fresh ODT, a chain of linked text boxes
// (draw:chain-next-name): on each page InQuire lays the document out
// on, its master's flow frames as boxes anchored to the page, the flow's
// text in the first (LibreOffice flows it on through the others). A box
// is named master/frame/page, so reading it back gives the same masters
// and sequence. Read back, a chain whose boxes hold the document's text
// (the body has none of its own) is the main flow: its first box's text
// the body's (majors), its boxes the masters' flow frames.

// chainXML is the main flow's text (flow) in a chain of text boxes over
// the pages InQuire's own layout takes, when the layout's masters have
// flow frames ("" when they have none).
func (w *writer) chainXML(flow string) string {
	lay := w.b.Layout
	if lay == nil || !slices.ContainsFunc(slices.Collect(maps.Keys(lay.Masters)), func(m string) bool {
		return len(lay.FlowFrames(m, "main")) > 0
	}) {
		return ""
	}
	n := 1
	if res, err := render.PDF(w.b, io.Discard, render.Options{}); err == nil {
		n = max(len(res.Pages), 1)
	}
	type box struct {
		page int
		name string
		f    layout.Frame
	}
	var boxes []box
	pw, ph, m := office.Page(w.b, w.sheet)
	for i, fs := range lay.FlowPages(n) {
		if len(fs) == 0 { // a page whose master has no flow frames: the text inside its margins
			fs = []layout.Frame{{Name: "body", X: units.Length(m[3]), Y: units.Length(m[0]),
				W: units.Length(pw - m[1] - m[3]), H: units.Length(ph - m[0] - m[2])}}
		}
		for _, f := range fs {
			name := lay.MasterOf(i+1) + "/" + f.Name + "/" + strconv.Itoa(i+1)
			boxes = append(boxes, box{i + 1, name, f})
		}
	}
	if len(boxes) == 0 {
		return ""
	}
	if flow == "" {
		flow = "<text:p/>"
	}
	var s strings.Builder
	for i, bx := range boxes {
		f := layout.Frame{Name: bx.name, Anchor: layout.AnchorPage, Page: bx.page, X: bx.f.X, Y: bx.f.Y, W: bx.f.W, H: bx.f.H,
			Wrap: layout.WrapThrough, Background: bx.f.Background}
		s.WriteString(`<draw:frame draw:style-name="` + w.graphicStyle(f, false) + `"` + placeOf(f) + w.frameSize(f, false) +
			` draw:z-index="0"><draw:text-box`)
		if i+1 < len(boxes) {
			s.WriteString(` draw:chain-next-name="` + office.Attr(boxes[i+1].name) + `"`)
		}
		s.WriteString(">")
		if i == 0 {
			s.WriteString(flow)
		} else {
			s.WriteString("<text:p/>")
		}
		s.WriteString("</draw:text-box></draw:frame>")
	}
	return s.String()
}

// textBoxOf is a draw:frame's text box (nil if it has none).
func textBoxOf(e *office.Node) *office.Node {
	if !e.Is(Draw, "frame") {
		return nil
	}
	return e.Child(Draw, "text-box")
}

// mainChain is the chain of linked text boxes among office:text's
// elements that holds the document's text, from its first box: the one
// with the most text, when the body has no text of its own beside its
// frames (nil when it has, or has no chain).
func mainChain(els []*office.Node) []*office.Node {
	byName := map[string]*office.Node{}
	linked := map[string]bool{}
	for _, e := range els {
		tb := textBoxOf(e)
		if tb == nil {
			if (e.Is(Text, "p") || e.Is(Text, "h")) && strings.TrimSpace(e.InnerText()) == "" && len(hostedFrames(e)) == 0 {
				continue // an empty paragraph
			}
			if !e.Is(Draw, "frame") && !e.Is(Draw, "custom-shape") {
				return nil // the body's own text: chains are frames beside it
			}
			continue
		}
		byName[e.Get(Draw, "name")] = e
		if next := tb.Get(Draw, "chain-next-name"); next != "" {
			linked[next] = true
		}
	}
	var best []*office.Node
	most := -1
	for _, e := range els {
		tb := textBoxOf(e)
		if tb == nil || tb.Get(Draw, "chain-next-name") == "" || linked[e.Get(Draw, "name")] {
			continue
		}
		chain := []*office.Node{e}
		for cur := tb; ; {
			nx := byName[cur.Get(Draw, "chain-next-name")]
			if nx == nil || slices.Contains(chain, nx) {
				break
			}
			chain = append(chain, nx)
			cur = textBoxOf(nx)
		}
		if l := len(e.InnerText()); l > most {
			best, most = chain, l
		}
	}
	return best
}

// flowPages are a main chain's boxes as the pages' flow frames: a box
// named master/frame/page (InQuire's) gives its master and frame names.
func flowPages(chain []*office.Node) []layout.FlowPage {
	var out []layout.FlowPage
	for _, e := range chain {
		page := max(atoi(e.Get(Text, "anchor-page-number")), 1)
		name, master := layout.FrameName(e.Get(Draw, "name")), ""
		if parts := strings.Split(e.Get(Draw, "name"), "/"); len(parts) >= 3 {
			if n, err := strconv.Atoi(parts[len(parts)-1]); err == nil && n == page {
				master, name = strings.Join(parts[:len(parts)-2], "/"), layout.FrameName(parts[len(parts)-2])
			}
		}
		l := func(k string) units.Length {
			if v := readLen(e.Get(SVG, k)); v != nil {
				return *v
			}
			return 0
		}
		f := layout.Frame{Name: name, X: l("x"), Y: l("y"), W: l("width"), H: l("height"), Flow: "main"}
		if k := len(out); k > 0 && out[k-1].Page == page {
			out[k-1].Frames = append(out[k-1].Frames, f)
			continue
		}
		out = append(out, layout.FlowPage{Page: page, Master: master, Frames: []layout.Frame{f}})
	}
	slices.SortStableFunc(out, func(a, b layout.FlowPage) int { return a.Page - b.Page })
	return out
}
