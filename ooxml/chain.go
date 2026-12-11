package ooxml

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
// flow = "main") is, in a fresh DOCX, a chain of linked text boxes: the
// first a wps:txbx holding the flow's text, the others wps:linkedTxbx
// of the same id in their order (seq). Word has no frame anchored to a
// page number, so the body is a paragraph for each page InQuire lays the
// document out on (a page break before each after the first), holding
// that page's boxes and frames. A box is named master/frame/page, so
// reading it back gives the same masters and sequence. Read back, a
// chain whose boxes hold the document's text (the body has none of its
// own) is the main flow: its first box's text the body's (majors), its
// boxes the masters' flow frames.

// chainBox is one of a chain's boxes: its page and its frame.
type chainBox struct {
	page int
	f    layout.Frame
}

// chainBoxes are the main flow's boxes over the pages InQuire's own
// layout takes, when the layout's masters have flow frames (nil when
// they have none), and the number of pages.
func (w *writer) chainBoxes() ([]chainBox, int) {
	lay := w.b.Layout
	if lay == nil || !slices.ContainsFunc(slices.Collect(maps.Keys(lay.Masters)), func(m string) bool {
		return len(lay.FlowFrames(m, "main")) > 0
	}) {
		return nil, 0
	}
	n := 1
	if res, err := render.PDF(w.b, io.Discard, render.Options{}); err == nil {
		n = max(len(res.Pages), 1)
	}
	pw, ph, m := office.Page(w.b, w.sheet)
	var boxes []chainBox
	for i, fs := range lay.FlowPages(n) {
		if len(fs) == 0 { // a page whose master has no flow frames: the text inside its margins
			fs = []layout.Frame{{Name: "body", X: units.Length(m[3]), Y: units.Length(m[0]),
				W: units.Length(pw - m[1] - m[3]), H: units.Length(ph - m[0] - m[2])}}
		}
		for _, f := range fs {
			name := lay.MasterOf(i+1) + "/" + f.Name + "/" + strconv.Itoa(i+1)
			boxes = append(boxes, chainBox{i + 1, layout.Frame{Name: name, Anchor: layout.AnchorPage, Page: i + 1,
				X: f.X, Y: f.Y, W: f.W, H: f.H, Wrap: layout.WrapThrough, Background: f.Background}})
		}
	}
	return boxes, n
}

// chainBody is the body as a chain of text boxes: the flow's text
// (flow) in the first, the frames anchored to each page (pageFrames, by
// page) beside its boxes.
func (w *writer) chainBody(boxes []chainBox, pages int, flow string, pageFrames map[int][]string) string {
	if flow == "" {
		flow = "<w:p/>"
	}
	runs := make([][]string, pages+1)
	for i, bx := range boxes {
		txbx := `<wps:linkedTxbx id="1" seq="` + strconv.Itoa(i) + `"/>`
		if i == 0 {
			txbx = `<wps:txbx id="1"><w:txbxContent>` + flow + `</w:txbxContent></wps:txbx>`
		}
		id := w.docPr
		w.docPr++
		d := `<mc:AlternateContent xmlns:mc="` + MC + `" xmlns:wps="` + WPS + `"><mc:Choice Requires="wps"><w:drawing>` +
			anchorXML(bx.f, id, wspGraphic(bx.f, txbx)) + `</w:drawing></mc:Choice></mc:AlternateContent>`
		runs[bx.page] = append(runs[bx.page], d)
	}
	var s strings.Builder
	for k := 1; k <= pages; k++ {
		s.WriteString("<w:p>")
		if k > 1 {
			s.WriteString(`<w:pPr><w:pageBreakBefore/></w:pPr>`)
		}
		if len(runs[k]) > 0 {
			s.WriteString("<w:r>" + strings.Join(runs[k], "") + "</w:r>")
		}
		s.WriteString("</w:p>")
		if len(pageFrames[k]) > 0 { // the page's own frames: a paragraph of their own, read as frames are
			s.WriteString("<w:p><w:r>" + strings.Join(pageFrames[k], "") + "</w:r></w:p>")
		}
	}
	return s.String()
}

// chainHost reports whether a body element only hosts drawings (and a
// page break): a page's paragraph of a chain.
func chainHost(e *office.Node) bool {
	if !e.Is(W, "p") {
		return false
	}
	for _, k := range e.Elements() {
		switch {
		case k.Is(W, "pPr"), k.Name.Space == W && minor[k.Name.Local]:
		case k.Is(W, "r"):
			for _, c := range k.Elements() {
				pageBreak := c.Is(W, "br") && c.Get(W, "type") == "page"
				if !c.Is(W, "rPr") && !c.Is(W, "drawing") && !c.Is(MC, "AlternateContent") && !c.Is(W, "lastRenderedPageBreak") && !pageBreak {
					return false
				}
			}
		default:
			return false
		}
	}
	return true
}

// chainLink is a body run element's linked text box: its chain's id,
// its place (seq; -1 for the first, which holds the text), its drawing.
func chainLink(c *office.Node) (id string, seq int, d *office.Node) {
	d = c
	if c.Is(MC, "AlternateContent") {
		d = c.Child(MC, "Choice").Child(W, "drawing")
	}
	if d == nil || !d.Is(W, "drawing") {
		return "", 0, nil
	}
	if tb := d.Find(WPS, "txbx"); tb != nil && tb.Get("", "id") != "" {
		return tb.Get("", "id"), -1, d
	}
	if l := d.Find(WPS, "linkedTxbx"); l != nil {
		seq, _ := strconv.Atoi(l.Get("", "seq"))
		return l.Get("", "id"), seq, d
	}
	return "", 0, nil
}

// chainRead is the chain of linked text boxes that holds a body's
// text: its first box's content, its boxes' drawings in their order and
// their pages, and the body paragraphs that host them.
type chainRead struct {
	head  *office.Node // the first box's w:txbxContent
	boxes []*office.Node
	pages []int
	hosts map[*office.Node]bool
	first *office.Node // the paragraph hosting the first box
}

// mainChain is the chain of linked text boxes among a body's elements
// that holds the document's text, when the body's paragraphs only host
// drawings (the chain's boxes, frames); nil when there is none such.
func mainChain(els []*office.Node) *chainRead {
	type link struct {
		seq  int
		d    *office.Node
		page int
		host *office.Node
	}
	chains := map[string][]link{}
	page := 1
	for i, e := range els {
		if !chainHost(e) {
			return nil
		}
		if i > 0 && e.Path(W, "pPr", "pageBreakBefore") != nil {
			page++
		}
		for _, r := range e.Elements() {
			if !r.Is(W, "r") {
				continue
			}
			for _, c := range r.Elements() {
				if c.Is(W, "br") {
					page++
					continue
				}
				if id, seq, d := chainLink(c); d != nil {
					chains[id] = append(chains[id], link{seq, d, page, e})
				}
			}
		}
	}
	var best *chainRead
	most := -1
	for _, ls := range chains {
		slices.SortStableFunc(ls, func(a, b link) int { return a.seq - b.seq })
		if len(ls) < 2 || ls[0].seq != -1 {
			continue
		}
		head := ls[0].d.Find(W, "txbxContent")
		if head == nil {
			continue
		}
		if l := len(head.InnerText()); l > most {
			c := &chainRead{head: head, hosts: map[*office.Node]bool{}, first: ls[0].host}
			for _, x := range ls {
				c.boxes, c.pages = append(c.boxes, x.d), append(c.pages, x.page)
				c.hosts[x.host] = true
			}
			best, most = c, l
		}
	}
	return best
}

// flowPages are a main chain's boxes as the pages' flow frames.
func (c *chainRead) flowPages() []layout.FlowPage {
	var out []layout.FlowPage
	for i, d := range c.boxes {
		page := c.pages[i]
		raw := d.Find(WP, "docPr").Get("", "name")
		name, master := layout.FrameName(raw), ""
		if parts := strings.Split(raw, "/"); len(parts) >= 3 {
			if n, err := strconv.Atoi(parts[len(parts)-1]); err == nil && n == page {
				master, name = strings.Join(parts[:len(parts)-2], "/"), layout.FrameName(parts[len(parts)-2])
			}
		}
		a := d.Child(WP, "anchor")
		off := func(axis string) units.Length {
			if p := a.Child(WP, "position"+axis); p != nil {
				if o := p.Child(WP, "posOffset"); o != nil {
					return emu(o.InnerText())
				}
			}
			return 0
		}
		ext := a.Child(WP, "extent")
		f := layout.Frame{Name: name, X: off("H"), Y: off("V"), W: emu(ext.Get("", "cx")), H: emu(ext.Get("", "cy")), Flow: "main"}
		if k := len(out); k > 0 && out[k-1].Page == page {
			out[k-1].Frames = append(out[k-1].Frames, f)
			continue
		}
		out = append(out, layout.FlowPage{Page: page, Master: master, Frames: []layout.Frame{f}})
	}
	return out
}
