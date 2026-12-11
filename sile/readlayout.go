package sile

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// props are a declared style's properties.
func props(n *node) style.Props {
	var a model.Attr
	for _, o := range n.opts {
		a.Set(o.k, o.v)
	}
	p, _ := style.Direct(a, false)
	p.BasedOn, p.Next = n.opt("based-on"), n.opt("next")
	if v, err := strconv.ParseFloat(n.opt("leading"), 64); err == nil {
		p.Leading = &v
	}
	b := func(k string) *bool {
		if v, err := strconv.ParseBool(n.opt(k)); err == nil {
			return &v
		}
		return nil
	}
	p.Mono, p.HeaderBold = b("mono"), b("header-bold")
	if v, err := strconv.Atoi(n.opt("outline-level")); err == nil {
		p.OutlineLevel = &v
	}
	if v := n.opt("border"); v != "" {
		p.Border = &v
	}
	return p
}

// finishStyles makes the styles declared that are not InQuire's own the
// document's styles.
func (rd *reader) finishStyles() error {
	def := style.Default()
	sheet := rd.b.Styles
	if sheet == nil {
		sheet = style.Default()
	}
	own := len(rd.page) > 0
	if own {
		sheet.Page = rd.page
	}
	for _, fn := range rd.order {
		p := props(rd.styles[fn[0]][fn[1]])
		if d := def.Get(fn[0], fn[1]); d != nil && slices.Equal(styleParams(*d), styleParams(p)) {
			continue
		}
		sheet.Set(fn[0], fn[1], &p)
		own = true
	}
	if !own {
		return nil
	}
	rd.b.Styles = sheet
	var err error
	rd.b.StylesTOML, err = sheet.Encode()
	return err
}

var ref = regexp.MustCompile(`^(left|right|top|bottom|width|height)\(([^)]+)\)$`)

// length is a SILE measurement in points: a length, a share of the page
// (%pw, %ph), or another frame's edge (top(footnotes)).
func (rd *reader) length(s string, frames map[string]map[string]string, depth int) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" || depth > 8 {
		return 0, false
	}
	if m := ref.FindStringSubmatch(s); m != nil {
		return rd.edge(m[2], m[1], frames, depth+1)
	}
	for _, u := range []struct {
		suf  string
		of   float64
		page bool
	}{{"%pw", rd.paper[0], true}, {"%ph", rd.paper[1], true}} {
		if v, ok := strings.CutSuffix(s, u.suf); ok {
			f, err := strconv.ParseFloat(v, 64)
			return f / 100 * u.of, err == nil && u.of > 0
		}
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return f, true
	}
	f, err := units.ParseLength(s)
	return f, err == nil
}

// edge is a frame's edge or size.
func (rd *reader) edge(id, what string, frames map[string]map[string]string, depth int) (float64, bool) {
	f := frames[id]
	if f == nil {
		return 0, false
	}
	get := func(k string) (float64, bool) {
		if v, ok := f[k]; ok {
			return rd.length(v, frames, depth)
		}
		return 0, false
	}
	if v, ok := get(what); ok {
		return v, true
	}
	l, lok := get("left")
	r, rok := get("right")
	t, tok := get("top")
	b, bok := get("bottom")
	w, wok := get("width")
	h, hok := get("height")
	switch what {
	case "left":
		return r - w, rok && wok
	case "right":
		return l + w, lok && wok
	case "width":
		return r - l, rok && lok
	case "top":
		return b - h, bok && hok
	case "bottom":
		return t + h, tok && hok
	case "height":
		return b - t, bok && tok
	}
	return 0, false
}

// layoutCmd reads a command of the layout; false when it cannot be.
//
//nolint:gocyclo // one case a command
func (rd *reader) layoutCmd(n *node) bool {
	lay := rd.lay
	master := func(name string) *layout.Master {
		if lay.Masters[name] == nil {
			lay.Masters[name] = &layout.Master{}
		}
		return lay.Masters[name]
	}
	switch n.cmd {
	case "define-master-template":
		name := n.opt("id")
		if strings.Contains(name, "@") { // a page's own, around its page frames: written anew
			return true
		}
		frames := map[string]map[string]string{}
		names := map[string]string{}
		for _, k := range n.kids {
			if k.cmd != "frame" {
				continue
			}
			f := map[string]string{}
			for _, o := range k.opts {
				f[o.k] = o.v
			}
			frames[k.opt("id")] = f
			names[k.opt("id")] = k.opt("inquire-name")
		}
		var flow []layout.Frame
		seen := map[string]bool{}
		for id := n.opt("first-content-frame"); id != "" && !seen[id] && frames[id] != nil; id = frames[id]["next"] {
			seen[id] = true
			x, ok1 := rd.edge(id, "left", frames, 0)
			y, ok2 := rd.edge(id, "top", frames, 0)
			w, ok3 := rd.edge(id, "width", frames, 0)
			h, ok4 := rd.edge(id, "height", frames, 0)
			if !ok1 || !ok2 || !ok3 || !ok4 {
				return false
			}
			fname := names[id]
			if fname == "" {
				fname = id
			}
			flow = append(flow, layout.Frame{Name: fname, X: units.Length(round(x)), Y: units.Length(round(y)),
				W: units.Length(round(w)), H: units.Length(round(h)), Flow: "main"})
		}
		if len(flow) == 0 {
			return false
		}
		m := master(name)
		m.Frames = append(flow, m.Frames...)
	case "inquire:frame":
		f := layout.Frame{Name: n.opt("name"), Background: n.opt("background"), Image: n.opt("image")}
		for _, d := range []struct {
			k string
			v *units.Length
		}{{"x", &f.X}, {"y", &f.Y}, {"w", &f.W}, {"h", &f.H}} {
			v, ok := rd.length(n.opt(d.k), nil, 0)
			if !ok {
				return false
			}
			*d.v = units.Length(round(v))
		}
		kids := n.kids
		if k := onlyCommand(kids); k != nil && strings.HasPrefix(k.cmd, "style:") {
			f.Style = strings.TrimPrefix(k.cmd, "style:")
			kids = k.kids
		}
		f.Text = fieldText(trimInlines(rd.inlines(kids)))
		m := master(n.opt("master"))
		m.Frames = append(m.Frames, f)
	case "inquire:background":
		m := master(n.opt("master"))
		m.Background, m.Image = n.opt("color"), n.opt("image")
	case "inquire:sequence":
		st := layout.Step{Master: n.opt("master")}
		st.Pages, _ = strconv.Atoi(n.opt("pages"))
		lay.Sequence = append(lay.Sequence, st)
	}
	return true
}

func round(f float64) float64 { return math.Round(f*100) / 100 }

// onlyCommand is the one command among nodes (text but space aside).
func onlyCommand(nodes []*node) *node {
	var c *node
	for _, n := range nodes {
		switch {
		case n.cmd == "" && strings.TrimSpace(n.text) == "":
		case n.cmd != "" && c == nil:
			c = n
		default:
			return nil
		}
	}
	return c
}

// fieldText is a fixed frame's text: its fields {{name}}.
func fieldText(ins []model.Inline) string {
	var s strings.Builder
	for _, in := range ins {
		switch in.Kind {
		case model.Field:
			s.WriteString("{{" + in.Text + "}}")
		case model.SoftBreak:
			s.WriteString(" ")
		case model.Text:
			s.WriteString(in.Text)
		default:
			s.WriteString(model.PlainText([]model.Inline{in}))
		}
	}
	return s.String()
}

// pageFrame is a frame on a page and the division of its text.
func (rd *reader) pageFrame(n *node) []*model.Block {
	f := layout.Frame{Name: n.opt("name"), Anchor: layout.AnchorPage, Pages: n.opt("pages"),
		Background: n.opt("background"), Wrap: n.opt("wrap")}
	f.Page, _ = strconv.Atoi(n.opt("page"))
	for _, d := range []struct {
		k string
		v *units.Length
	}{{"x", &f.X}, {"y", &f.Y}, {"w", &f.W}, {"h", &f.H}} {
		v, _ := rd.length(n.opt(d.k), nil, 0)
		*d.v = units.Length(round(v))
	}
	if p := n.opt("padding"); p != "" {
		f.Padding, _ = units.ParseBox(p)
	}
	rd.lay.AnchoredFrames = append(rd.lay.AnchoredFrames, f)
	div := &model.Block{Kind: model.Div, Children: rd.blocks(n.kids, "")}
	div.Attr.ID = n.opt("id") // the div's own id (often the frame's name)
	div.Attr.Set("frame", f.Name)
	return []*model.Block{div}
}

// finishLayout makes the masters read the layout: the page inside its
// margins (Normal, alone) as margins and columns.
func (rd *reader) finishLayout() error {
	lay := rd.lay
	if rd.paper[0] > 0 {
		lay.Page.Paper = office.PaperName(rd.paper[0], rd.paper[1])
	}
	if n := lay.Masters["Normal"]; n != nil && len(lay.Masters) == 1 {
		if rd.plainPage(n) {
			lay.Masters = nil
			lay.Sequence = nil
		}
	}
	if len(lay.Sequence) == 1 && lay.Sequence[0].Pages == 0 && (lay.Sequence[0].Master == "Default" ||
		len(lay.Masters) <= 1) {
		lay.Sequence = nil
	}
	// what InQuire gives a document without a layout is not said
	dw, dh, dm := office.Page(bundle.New("document"), rd.b.Styles)
	if lay.Page.Paper == office.PaperName(dw, dh) {
		lay.Page.Paper = ""
		if m, err := units.ParseBox(lay.Page.Margins); err == nil && m == dm {
			lay.Page.Margins = nil
		}
	}
	if lay.Empty() {
		rd.b.Layout, rd.b.LayoutTOML = lay, ""
		return nil
	}
	rd.b.LayoutTOML = lay.Encode()
	var err error
	rd.b.Layout, err = layout.Parse(rd.b.LayoutTOML)
	return err
}

// plainPage reads the page inside its margins, in columns, and whether
// it has its number at the foot.
func (rd *reader) plainPage(m *layout.Master) bool {
	var flow []layout.Frame
	numbers := false
	for _, f := range m.Frames {
		switch {
		case f.Flow == "main":
			flow = append(flow, f)
		case f.Name == "folio" && strings.TrimSpace(f.Text) == "{{page}}":
			numbers = true
		default:
			return false
		}
	}
	if len(flow) == 0 || rd.paper[0] == 0 {
		return false
	}
	first, last := flow[0], flow[len(flow)-1]
	for _, f := range flow {
		if f.Y != first.Y || f.H != first.H || f.W != first.W {
			return false
		}
	}
	top, left := first.Y.Pt(), first.X.Pt()
	right := rd.paper[0] - (last.X.Pt() + last.W.Pt())
	bottom := rd.paper[1] - (first.Y.Pt() + first.H.Pt())
	rd.lay.Page.Margins = office.Margins(top, right, bottom, left)
	if len(flow) > 1 {
		rd.lay.Page.Columns = len(flow)
		g := round(flow[1].X.Pt() - (first.X.Pt() + first.W.Pt()))
		if g != 12 {
			rd.lay.Page.ColumnGap = units.Length(g)
		}
	}
	if !numbers {
		f := false
		rd.lay.Page.PageNumbers = &f
	}
	return true
}

// paperSize is papersize's: "595pt x 842pt", or a paper's name.
func paperSize(s string) [2]float64 {
	if a, b, ok := strings.Cut(s, " x "); ok {
		w, e1 := units.ParseLength(strings.TrimSpace(a))
		h, e2 := units.ParseLength(strings.TrimSpace(b))
		if e1 == nil && e2 == nil {
			return [2]float64{w, h}
		}
	}
	if w, h, err := units.Paper(strings.ToLower(strings.TrimSpace(s))); err == nil {
		return [2]float64{w, h}
	}
	return [2]float64{}
}
