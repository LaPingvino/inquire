package ooxml

import (
	"cmp"
	"fmt"
	"math"
	"path"
	"regexp"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
)

// A layout master's background (docs/DESIGN.md §5: [master.X] image and
// background) in a fresh DOCX: its picture over the whole page behind
// the text, anchored in the default header, named so a read finds it
// again; its colour as the document's background.

// masterPrefix starts the name (wp:docPr) of a master's background
// picture.
const masterPrefix = "inquire:master:"

// firstMaster is the master page 1 uses when it has a background.
func firstMaster(lay *layout.Layout) (string, *layout.Master) {
	if lay == nil {
		return "", nil
	}
	name := lay.MasterOf(1)
	m := lay.Masters[name]
	if m == nil || m.Image == "" && m.Background == "" {
		return "", nil
	}
	return name, m
}

var picExt = regexp.MustCompile(`<a:ext cx="\d+" cy="\d+"/>`)

// masterPara is a paragraph holding the master's picture over the
// whole page behind the text, for a header ("" when the master has no
// picture); its relationship goes to the part being written (w.cur).
func (w *writer) masterPara(pw, ph float64) string {
	name, m := firstMaster(w.b.Layout)
	if m == nil || m.Image == "" {
		return ""
	}
	if _, ok := w.b.Files[m.Image]; !ok {
		return ""
	}
	x := w.picture(&model.Inline{Kind: model.Image, URL: m.Image})
	i, j := strings.Index(x, "<a:graphic>"), strings.Index(x, "</wp:inline>")
	if i < 0 || j < i {
		return ""
	}
	cx, cy := int64(pw*emuPerPt), int64(ph*emuPerPt)
	graphic := picExt.ReplaceAllString(x[i:j], fmt.Sprintf(`<a:ext cx="%d" cy="%d"/>`, cx, cy))
	id := w.docPr
	w.docPr++
	return `<w:p><w:r><w:drawing>` +
		`<wp:anchor distT="0" distB="0" distL="0" distR="0" simplePos="0" relativeHeight="0" behindDoc="1" locked="1"` +
		` layoutInCell="1" allowOverlap="1">` +
		`<wp:simplePos x="0" y="0"/><wp:positionH relativeFrom="page"><wp:posOffset>0</wp:posOffset></wp:positionH>` +
		`<wp:positionV relativeFrom="page"><wp:posOffset>0</wp:posOffset></wp:positionV>` +
		fmt.Sprintf(`<wp:extent cx="%d" cy="%d"/><wp:effectExtent l="0" t="0" r="0" b="0"/><wp:wrapNone/>`, cx, cy) +
		fmt.Sprintf(`<wp:docPr id="%d" name="%s"/><wp:cNvGraphicFramePr/>`, id, office.Attr(masterPrefix+name)) +
		graphic + `</wp:anchor></w:drawing></w:r></w:p>`
}

// masterBackground is the document's w:background for the master's
// colour ("" when it has none).
func (w *writer) masterBackground() string {
	bg := ""
	if _, m := firstMaster(w.b.Layout); m != nil {
		bg = m.Background
	} else if lay := w.b.Layout; lay != nil && len(lay.Masters) == 0 {
		bg = lay.Page.Background // (the page's own)
	}
	c := office.Solid(bg)
	if c == "" {
		return ""
	}
	if strings.HasPrefix(bg, "#") && len(bg) == 7 {
		c = bg // (as written)
	}
	angle, stops, ok := office.Gradient(bg)
	if !ok {
		return `<w:background w:color="` + c[1:] + `"/>`
	}
	// Word's page gradient: VML's, two colours (its first and last stops)
	return `<w:background w:color="` + c[1:] + `"><v:background xmlns:v="` + VML + `" id="InQuireBackground" fillcolor="` + c + `">` +
		fmt.Sprintf(`<v:fill type="gradient" color2="%s" angle="%d" focus="100%%"/>`, stops[len(stops)-1].Color, vmlAngle(angle)) +
		`</v:background></w:background>`
}

// pageGradientLosses: a page's gradient of more than two colours, which
// Word's page background (VML's) cannot hold.
func pageGradientLosses(b *bundle.Bundle) []string {
	bg := ""
	if _, m := firstMaster(b.Layout); m != nil {
		bg = m.Background
	} else if b.Layout != nil && len(b.Layout.Masters) == 0 {
		bg = b.Layout.Page.Background
	}
	if _, stops, ok := office.Gradient(bg); ok && len(stops) > 2 {
		return []string{fmt.Sprintf("the page's gradient has %d colours; a DOCX page background has two (its first and last): "+
			"kept as a custom property, read back", len(stops))}
	}
	return nil
}

// vmlAngle is a CSS gradient angle as VML v:fill's angle (0: fillcolor
// at the top, color2 at the foot, as LibreOffice reads it).
func vmlAngle(css float64) int {
	return (540 - int(math.Round(css))) % 360
}

// readMaster reads back what masterHeader and masterBackground wrote:
// the default header's picture named as a master's, and the document's
// background colour when Word shows it.
//
//nolint:gocyclo // one step a property of the page
func (r *reader) readMaster(doc, sect *office.Node) {
	name := ""
	for _, h := range sect.Children(W, "headerReference") {
		if h.Get(W, "type") != "default" && h.Get(W, "type") != "" {
			continue
		}
		target, external := r.rels.target(h.Get(R, "id"))
		if target == "" || external {
			continue
		}
		part := path.Clean(path.Join("word", target))
		data, err := r.pkg.Read(part)
		if err != nil {
			continue
		}
		t, err := office.Parse(data)
		if err != nil || t.Root() == nil {
			continue
		}
		hrels := newRels("rId")
		if d, err := r.pkg.Read(path.Join(path.Dir(part), "_rels", path.Base(part)+".rels")); err == nil {
			hrels = readRels(d, "rId")
		}
		for _, a := range anchors(t.Root()) {
			n, ok := strings.CutPrefix(a.Child(WP, "docPr").Get("", "name"), masterPrefix)
			blip := a.Find(A, "blip")
			if !ok || n == "" || blip == nil {
				continue
			}
			if tg, external := hrels.target(blip.Get(R, "embed")); tg != "" && !external {
				if asset, ok := r.asset(path.Join(path.Dir(target), tg)); ok {
					r.master(n).Image = asset
					name = n
				}
			}
		}
	}
	if bg := doc.Child(W, "background"); bg != nil {
		c := bg.Get(W, "color")
		if len(c) == 6 && r.showsBackground() {
			if name == "" {
				name = cmp.Or(r.props[office.PropPrefix+"master"], "Default")
			}
			r.master(name).Background = "#" + c
		}
	}
}

// anchors are the wp:anchor elements under n.
func anchors(n *office.Node) []*office.Node {
	var out []*office.Node
	for _, k := range n.Elements() {
		if k.Is(WP, "anchor") {
			out = append(out, k)
			continue
		}
		out = append(out, anchors(k)...)
	}
	return out
}

// master is the layout's master of that name, made when missing (and,
// not being the Default, the master of every page).
func (r *reader) master(name string) *layout.Master {
	m := r.layout.Masters[name]
	if m == nil {
		m = &layout.Master{}
		r.layout.Masters[name] = m
		if name != "Default" && len(r.layout.Sequence) == 0 {
			r.layout.Sequence = []layout.Step{{Master: name}}
		}
	}
	return m
}

// showsBackground reports whether Word shows the document's background
// colour (settings' displayBackgroundShape).
func (r *reader) showsBackground() bool {
	d, err := r.pkg.Read("word/settings.xml")
	return err == nil && strings.Contains(string(d), "displayBackgroundShape")
}
