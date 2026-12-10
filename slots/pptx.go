package slots

import (
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/render"
	"github.com/LaPingvino/inquire/typeset"
)

// The PresentationML and DrawingML namespaces.
const (
	nsP   = "http://schemas.openxmlformats.org/presentationml/2006/main"
	nsA   = "http://schemas.openxmlformats.org/drawingml/2006/main"
	nsR   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	nsPR  = "http://schemas.openxmlformats.org/package/2006/relationships"
	relSl = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide"
	relLy = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout"
	relMs = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster"
)

// pkgRel is a relationship: its type and its target part.
type pkgRel struct{ typ, target string }

// partRels are a part's relationships by id, targets as part names.
func partRels(pkg *office.Package, part string) map[string]pkgRel {
	out := map[string]pkgRel{}
	d, err := pkg.Read(path.Join(path.Dir(part), "_rels", path.Base(part)+".rels"))
	if err != nil {
		return out
	}
	t, err := office.Parse(d)
	if err != nil || t.Root() == nil {
		return out
	}
	for _, x := range t.Root().Children(nsPR, "Relationship") {
		target := x.Get("", "Target")
		if x.Get("", "TargetMode") != "External" {
			if strings.HasPrefix(target, "/") {
				target = strings.TrimPrefix(target, "/")
			} else {
				target = path.Clean(path.Join(path.Dir(part), target))
			}
		}
		out[x.Get("", "Id")] = pkgRel{x.Get("", "Type"), target}
	}
	return out
}

func relTarget(rels map[string]pkgRel, typ string) string {
	for _, r := range rels {
		if r.typ == typ {
			return r.target
		}
	}
	return ""
}

// ph is a placeholder shape's ph: its type ("body" when it names none)
// and index.
type ph struct {
	typ, idx string
	custom   bool
}

func phOf(sp *office.Node) (ph, bool) {
	n := sp.Path(nsP, "nvSpPr", "nvPr", "ph")
	if n == nil {
		n = sp.Path(nsP, "nvPicPr", "nvPr", "ph")
	}
	if n == nil {
		return ph{}, false
	}
	p := ph{typ: n.Get("", "type"), idx: n.Get("", "idx"), custom: n.Get("", "hasCustomPrompt") == "1"}
	if p.typ == "" {
		p.typ = "body"
	}
	return p, true
}

// key is how a slide's placeholder is named in its slot's id.
func (p ph) key() string {
	if p.idx != "" && p.idx != "0" {
		return p.typ + p.idx
	}
	return p.typ
}

// same reports whether a layout's or master's placeholder is the one a
// slide's inherits from: by index, else by type.
func (p ph) same(o ph) bool {
	if p.idx != "" && o.idx != "" {
		return p.idx == o.idx
	}
	norm := func(t string) string {
		switch t {
		case "ctrTitle":
			return "title"
		case "subTitle", "obj":
			return "body"
		}
		return t
	}
	return norm(p.typ) == norm(o.typ)
}

// shapes are a part's shapes (p:sp, in groups too).
func shapes(root *office.Node) []*office.Node {
	var out []*office.Node
	var walk func(*office.Node)
	walk = func(n *office.Node) {
		for _, k := range n.Elements() {
			if k.Is(nsP, "sp") {
				out = append(out, k)
				continue
			}
			walk(k)
		}
	}
	walk(root.Path(nsP, "cSld", "spTree"))
	return out
}

// shapeText is a shape's text, its paragraphs on lines.
func shapeText(sp *office.Node) string {
	var paras []string
	for _, p := range sp.Path(nsP, "txBody").Children(nsA, "p") {
		var b strings.Builder
		for _, k := range p.Elements() {
			if k.Is(nsA, "r") || k.Is(nsA, "fld") {
				b.WriteString(k.Child(nsA, "t").InnerText())
			}
		}
		paras = append(paras, b.String())
	}
	return strings.TrimSpace(strings.Join(paras, "\n"))
}

// box is a shape's box in points (zero if it has none of its own).
func box(sp *office.Node) (x, y, wd, h float64) {
	xf := sp.Path(nsP, "spPr").Child(nsA, "xfrm")
	if xf == nil {
		return
	}
	f := func(n *office.Node, a string) float64 { v, _ := strconv.ParseFloat(n.Get("", a), 64); return v / 12700 }
	return f(xf.Child(nsA, "off"), "x"), f(xf.Child(nsA, "off"), "y"), f(xf.Child(nsA, "ext"), "cx"), f(xf.Child(nsA, "ext"), "cy")
}

// defaultPrompts are PowerPoint's own prompts for a placeholder that
// has no custom one, by type.
var defaultPrompts = map[string]string{"title": "Click to add title", "ctrTitle": "Click to add title",
	"subTitle": "Click to add subtitle", "body": "Click to add text", "obj": "Click to add text", "pic": "Click icon to add picture"}

// pptxRole is a placeholder type's role.
func pptxRole(typ string) string {
	switch typ {
	case "title", "ctrTitle":
		return RoleTitle
	case "subTitle":
		return RoleSubtitle
	case "pic":
		return RolePicture
	case "dt":
		return RoleDate
	case "ftr":
		return RoleFooter
	}
	return RoleBody
}

// pptxDeck is a deck's slides in order with their layouts and master.
type pptxDeck struct {
	pkg                     *office.Package
	slides, layouts, master []string
}

func readPPTXDeck(pkg *office.Package) (*pptxDeck, error) {
	d := &pptxDeck{pkg: pkg}
	pres, err := pkg.Read("ppt/presentation.xml")
	if err != nil {
		return nil, err
	}
	t, err := office.Parse(pres)
	if err != nil {
		return nil, err
	}
	rels := partRels(pkg, "ppt/presentation.xml")
	for _, s := range t.Root().Path(nsP, "sldIdLst").Children(nsP, "sldId") {
		target := rels[s.Get(nsR, "id")].target
		if target == "" {
			continue
		}
		lay := relTarget(partRels(pkg, target), relLy)
		d.slides, d.layouts = append(d.slides, target), append(d.layouts, lay)
		d.master = append(d.master, relTarget(partRels(pkg, lay), relMs))
	}
	return d, nil
}

func parsePart(pkg *office.Package, name string) *office.Node {
	data, err := pkg.Read(name)
	if err != nil {
		return nil
	}
	t, err := office.Parse(data)
	if err != nil {
		return nil
	}
	return t.Root()
}

// inherited is the placeholder of a layout or master a slide's
// placeholder takes its box and prompt from.
func inherited(root *office.Node, p ph) *office.Node {
	if root == nil {
		return nil
	}
	for _, sp := range shapes(root) {
		if o, ok := phOf(sp); ok && p.same(o) {
			return sp
		}
	}
	return nil
}

// findPPTX reads a deck's slides' placeholder shapes: empty ones (they
// show their layout's prompt, a custom one or PowerPoint's own) and ones
// holding filler.
func findPPTX(data []byte) (*Sample, error) {
	pkg, err := office.OpenPackage(data)
	if err != nil {
		return nil, err
	}
	d, err := readPPTXDeck(pkg)
	if err != nil {
		return nil, fmt.Errorf("pptx: %w", err)
	}
	s := &Sample{}
	for i, part := range d.slides {
		root := parsePart(pkg, part)
		if root == nil {
			s.Notes = append(s.Notes, part+": not read")
			continue
		}
		lay, master := parsePart(pkg, d.layouts[i]), parsePart(pkg, d.master[i])
		for _, sp := range shapes(root) {
			p, ok := phOf(sp)
			if !ok {
				continue
			}
			sl := Slot{ID: fmt.Sprintf("s%d/%s", i+1, p.key()), Container: Shape, Role: pptxRole(p.typ), Part: part, Text: shapeText(sp),
				at: locator{"sp", sp.Start}}
			from := inherited(lay, p)
			if sl.Text == "" {
				sl.Filler, sl.Text = Placeholder, defaultPrompts[p.typ]
				if from != nil {
					if lp, _ := phOf(from); lp.custom {
						sl.Text = shapeText(from)
					}
				}
				if p.typ == "pic" {
					sl.Filler, sl.Container = Picture, PictureBox
				}
			} else if sl.Filler = FillerOf(sl.Text); sl.Filler == "" {
				continue
			}
			x, y, wd, h := box(sp)
			for _, src := range []*office.Node{from, inherited(master, p)} {
				if wd == 0 && src != nil {
					x, y, wd, h = box(src)
				}
			}
			if wd > 0 {
				sl.Boxes = []render.Box{{ID: sl.ID, Page: i + 1, X: round1(x), Y: round1(y), W: round1(wd), H: round1(h)}}
				sl.Capacity.W, sl.Capacity.H = round1(wd), round1(h)
			}
			if sl.Container == Shape && wd > 0 {
				size := 24.0
				if sl.Role == RoleTitle {
					size = 40
				}
				look := &typeset.Look{Size: size}
				const inset = 7.2 // a shape's text inset, left and right
				sl.Capacity.Lines, sl.Capacity.PerLine, sl.Capacity.Words = fitLook(look, wd-2*inset, h-7.2)
			}
			s.Slots = append(s.Slots, sl)
		}
	}
	return s, nil
}
