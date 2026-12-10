package ooxml

import (
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/units"
)

// W10 is VML's Word namespace (w10:wrap).
const W10 = "urn:schemas-microsoft-com:office:word"

// isVMLBox reports whether a run element is a VML text box (w:pict
// holding a shape with v:textbox and w:txbxContent), as older Word and
// other tools write a floating text box.
func isVMLBox(c *office.Node) bool {
	return c.Is(W, "pict") && c.Find(VML, "textbox") != nil && c.Find(W, "txbxContent") != nil
}

// vmlShape is the shape holding the text box.
func vmlShape(pict *office.Node) *office.Node {
	for _, k := range pict.Elements() {
		if k.Name.Space == VML && k.Find(VML, "textbox") != nil {
			return k
		}
	}
	return nil
}

// vmlGeometry is a VML text box's place and look, from its shape's CSS
// style: margin-left and margin-top from the column and paragraph (or
// the page, mso-position-…-relative), width and height, the wrapping
// (w10:wrap), z-index and the fill.
func vmlGeometry(pict *office.Node, name string) layout.Frame {
	lf := layout.Frame{Name: name, Anchor: layout.AnchorParagraph, Wrap: layout.WrapAround}
	sh := vmlShape(pict)
	if sh == nil {
		return lf
	}
	css := map[string]string{}
	for _, decl := range strings.Split(sh.Get("", "style"), ";") {
		if k, v, ok := strings.Cut(decl, ":"); ok {
			css[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	l := func(k string) units.Length {
		pt, _ := units.ParseLength(css[k])
		return units.Length(pt)
	}
	lf.X, lf.Y, lf.W, lf.H = l("margin-left"), l("margin-top"), l("width"), l("height")
	lf.Grow = lf.H == 0 || strings.Contains(sh.Find(VML, "textbox").Get("", "style"), "mso-fit-shape-to-text:t")
	rel := map[string]string{"page": "page", "margin": "margin"}
	lf.HRel, lf.VRel = rel[css["mso-position-horizontal-relative"]], rel[css["mso-position-vertical-relative"]]
	if css["position"] != "absolute" { // in the line
		lf.Anchor, lf.Wrap = layout.AnchorChar, ""
	}
	if z := css["z-index"]; z != "" && z[0] == '-' {
		lf.Z = -1
	}
	if wr := sh.Child(W10, "wrap"); wr != nil {
		lf.Wrap = map[string]string{"topAndBottom": layout.WrapNone, "none": layout.WrapThrough, "square": layout.WrapAround,
			"tight": layout.WrapAround, "through": layout.WrapAround}[wr.Get("", "type")]
	}
	if c := sh.Get("", "fillcolor"); strings.HasPrefix(c, "#") && sh.Get("", "filled") != "f" {
		lf.Background = c
	}
	return lf
}

// objectPicture is the picture an embedded object (w:object: an OLE
// object, a worksheet, an equation) shows: its VML fallback
// (v:imagedata), at the shape's width; the object itself stays in the
// package for passthrough. Its description names the program
// (o:OLEObject's ProgID).
func (r *reader) objectPicture(obj *office.Node) (model.Inline, bool) {
	img := obj.Find(VML, "imagedata")
	target, external := r.rels.target(img.Get(R, "id"))
	if img == nil || target == "" || external {
		return model.Inline{}, false
	}
	asset, ok := r.asset(target)
	if !ok {
		return model.Inline{}, false
	}
	in := model.Inline{Kind: model.Image, URL: asset, Text: "embedded object"}
	var sh *office.Node
	for _, k := range obj.Elements() {
		if k.Name.Local == "OLEObject" && k.Get("", "ProgID") != "" {
			in.Text = "embedded " + k.Get("", "ProgID")
		}
		if k.Name.Space == VML && k.Find(VML, "imagedata") != nil && sh == nil {
			sh = k
		}
	}
	if sh != nil {
		for _, decl := range strings.Split(sh.Get("", "style"), ";") {
			if k, v, ok := strings.Cut(decl, ":"); ok && strings.TrimSpace(k) == "width" {
				if pt, err := units.ParseLength(strings.TrimSpace(v)); err == nil && pt > 0 {
					in.Attr.Set("width", units.Readable(pt))
				}
			}
		}
	}
	return in, true
}
