package odf

import (
	"fmt"
	"hash/fnv"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/units"
)

// A layout master's background (docs/DESIGN.md §5: [master.X] image and
// background) in a fresh ODT: the page layout's background colour and
// picture (stretched over the page); a master not named Default names
// itself in a custom property (LibreOffice drops a page layout whose
// master page has a display name of its own).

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

// pageBackground is the master's background as page-layout-properties'
// attributes and child.
func (w *writer) pageBackground() (attrs, child string) {
	_, m := firstMaster(w.b.Layout)
	if m == nil {
		if lay := w.b.Layout; lay != nil && len(lay.Masters) == 0 && lay.Page.Background != "" { // the page's own
			return w.fill(lay.Page.Background), ""
		}
		return "", ""
	}
	return w.fill(m.Background), w.backgroundImage(m.Image)
}

// fill is a background as a style's attributes: a colour as
// fo:background-color, a linear gradient as draw:fill="gradient" naming
// a draw:gradient of styles.xml's (gradientXML), its first stop's colour
// as fo:background-color for a reader of one colour; "" for none.
func (w *writer) fill(bg string) string {
	if angle, stops, ok := office.Gradient(bg); ok {
		h := fnv.New32a()
		fmt.Fprint(h, angle, stops)
		name := fmt.Sprintf("InQuire_20_Gradient_20_%08x", h.Sum32()) // (the same for the same gradient: a patch's file may have it)
		if x := gradientXML(name, angle, stops); !slices.Contains(*w.gradients, x) {
			*w.gradients = append(*w.gradients, x)
		}
		return ` draw:fill="gradient" draw:fill-gradient-name="` + name + `" fo:background-color="` + stops[0].Color + `"`
	}
	if strings.HasPrefix(bg, "#") {
		return ` fo:background-color="` + office.Attr(bg) + `"`
	}
	if c := office.Solid(bg); c != "" {
		return ` fo:background-color="` + c + `"`
	}
	return ""
}

// gradientNameRE is a draw:gradient's name attribute.
var gradientNameRE = regexp.MustCompile(`draw:name="[^"]*"`)

// gradientXML is a linear draw:gradient: its first and last stops as
// ODF 1.3 has them, every stop as LibreOffice's loext:gradient-stop
// (LibreOffice 7.6 on).
func gradientXML(name string, angle float64, stops []office.GradientStop) string {
	first, last := stops[0], stops[len(stops)-1]
	var b strings.Builder
	fmt.Fprintf(&b, `<draw:gradient draw:name="%s" draw:display-name="%s" draw:style="linear" draw:start-color="%s" draw:end-color="%s"`+
		` draw:start-intensity="100%%" draw:end-intensity="100%%" draw:angle="%ddeg" draw:border="0%%">`,
		name, strings.ReplaceAll(name, "_20_", " "), first.Color, last.Color, office.ODFAngle(angle))
	for _, s := range stops {
		fmt.Fprintf(&b, `<loext:gradient-stop svg:offset="%s" loext:color-type="rgb" loext:color-value="%s"/>`,
			strconv.FormatFloat(s.At, 'f', -1, 64), s.Color)
	}
	b.WriteString(`</draw:gradient>`)
	return b.String()
}

// backgroundImage is a picture of the bundle's stretched over a page or
// frame (style:background-image), taken into the package ("" when the
// bundle has no such file).
func (w *writer) backgroundImage(src string) string {
	data, ok := w.b.Files[src]
	if !ok {
		return ""
	}
	part, ok := w.media[src]
	if !ok {
		part = w.mediaName(src)
		w.media[src] = part
		w.newMedia = append(w.newMedia, office.Part{Name: part, Data: data})
	}
	return `<style:background-image xlink:href="` + office.Attr(part) +
		`" xlink:type="simple" xlink:actuate="onLoad" style:repeat="stretch"/>`
}

// readPageBackground reads a page layout's background colour and
// picture as a layout master's: Default, or the name a custom property
// gives.
func (r *reader) readPageBackground(pp *office.Node) {
	c := pp.Get(FO, "background-color")
	img := ""
	if bi := pp.Child(Style, "background-image"); bi != nil {
		if href := bi.Get(XLink, "href"); href != "" {
			img, _ = r.asset(href)
		}
	}
	if !strings.HasPrefix(c, "#") && img == "" {
		return
	}
	name := "Default"
	if n := r.props[office.PropPrefix+"master"]; n != "" {
		name = n
	}
	m := r.layout.Masters[name]
	if m == nil {
		m = &layout.Master{}
		r.layout.Masters[name] = m
		if name != "Default" && len(r.layout.Sequence) == 0 { // the master of every page
			r.layout.Sequence = []layout.Step{{Master: name}}
		}
	}
	if strings.HasPrefix(c, "#") {
		m.Background = c
	}
	m.Image = img
}

// Headers and footers of a fresh document (docs/DESIGN.md §5.0,
// region): its region frames are the master pages' style:header and
// style:footer, the page layout's header and footer style placing them
// as the frames are (the page's margin to the frame's top or foot, the
// frame's height, its sides from the margins, the room between it and
// the text, its fill, border and padding). Page 1 has a master page of
// its own when its regions are not the other pages' (Standard, going on
// with Rest): LibreOffice shows a first page's header only beside one
// for the other pages. A rounded region is a shape in its header or
// footer holding its text (named as the frame); a region's name is kept
// in a custom property.

// regions are a master page's header and footer frames' blocks.
type regions struct{ header, footer *model.Block }

func (g regions) of(region string) *model.Block {
	if region == layout.RegionHeader {
		return g.header
	}
	return g.footer
}

// pageRegions are page 1's regions and the other pages'.
func (w *writer) pageRegions() (first, rest regions) {
	put := func(g *regions, b *model.Block, region string, over bool) {
		at := &g.footer
		if region == layout.RegionHeader {
			at = &g.header
		}
		if *at == nil || over {
			*at = b
		}
	}
	for _, b := range w.regions {
		f := w.frameOf(b)
		if f.Region != layout.RegionHeader && f.Region != layout.RegionFooter {
			continue
		}
		switch {
		case f.Pages == "" && f.Page <= 1: // page 1's own
			put(&first, b, f.Region, true)
		case f.Pages == "all":
			put(&first, b, f.Region, false)
			put(&rest, b, f.Region, false)
		default: // after page 1 (or from a later page)
			put(&rest, b, f.Region, false)
		}
	}
	return first, rest
}

// mastersXML are a fresh document's page layouts and master pages, the
// automatic styles and pictures their headers and footers use (for
// styles.xml and the package), and the custom properties that keep the
// regions' names.
func (w *writer) mastersXML() (layouts, masters, autos string, media []office.Part, props []office.Prop) {
	first, rest := w.pageRegions()
	hw := newWriter(w.b)
	hw.prefix = "M"
	hw.gradients = w.gradients
	hw.media = w.media
	for _, p := range w.newMedia {
		hw.existing[p.Name] = true
	}
	hw.holdFrames, hw.inLine = true, w.inLine
	if w.ownMasters() {
		layouts, masters = w.runningMasters(hw)
		if w.movedMargins != "" { // (the page's own, its header and footer having moved them)
			props = append(props, office.Prop{Name: office.PropPrefix + "page-margins", Value: w.movedMargins})
		}
		return layouts, masters, strings.Join(hw.autoXML, ""), hw.newMedia, props
	}
	master := func(name, pm string, g regions, next string) string {
		var s strings.Builder
		s.WriteString(`<style:master-page style:name="` + name + `" style:page-layout-name="` + pm + `"`)
		if next != "" {
			s.WriteString(` style:next-style-name="` + next + `"`)
		}
		s.WriteString(">")
		for _, region := range []string{layout.RegionHeader, layout.RegionFooter} {
			b := g.of(region)
			if b == nil {
				continue
			}
			f := w.frameOf(b)
			props = append(props, office.Prop{Name: office.PropPrefix + "region:" + name + "/" + region, Value: f.Name})
			if !f.Grow && f.H > 0 { // its height fixed (written as a least one: regionStyle)
				props = append(props, office.Prop{Name: office.PropPrefix + "region-fixed:" + name + "/" + region, Value: "true"})
			}
			s.WriteString("<style:" + region + ">" + w.regionXML(hw, b, f) + "</style:" + region + ">")
		}
		s.WriteString("</style:master-page>")
		return s.String()
	}
	layouts = w.pageLayout("pm1", first)
	if first == rest {
		masters = master("Standard", "pm1", first, "")
	} else {
		layouts += w.pageLayout("pm2", rest)
		masters = master("Standard", "pm1", first, "Rest") + master("Rest", "pm2", rest, "")
	}
	if w.movedMargins != "" {
		props = append(props, office.Prop{Name: office.PropPrefix + "page-margins", Value: w.movedMargins})
	}
	return layouts, masters, strings.Join(hw.autoXML, ""), hw.newMedia, props
}

// regionXML is a region frame's text as its header's or footer's
// elements; a rounded one's in a shape (the frame's look its own).
func (w *writer) regionXML(hw *writer, b *model.Block, f layout.Frame) string {
	if f.Radius > 0 {
		pw, _, m := office.Page(w.b, w.sheet)
		g := f
		g.Anchor, g.HPos, g.VPos, g.Region, g.Pages, g.Margin = layout.AnchorParagraph, "", "", "", "", nil
		g.X, g.Y = 0, 0
		if f.W <= 0 {
			g.W = units.Length(pw - m[1] - m[3])
		}
		hw.useStyle("paragraph", "Normal")
		return `<text:p text:style-name="` + office.Attr(hw.xname("paragraph", "Normal")) + `">` + hw.freshShape(b, g) + `</text:p>`
	}
	var body strings.Builder
	for _, c := range b.Children {
		for _, u := range unitsOf(c) {
			if !isFrame(u.b) && u.b.Kind != model.Para && u.b.Kind != model.Heading {
				body.WriteString(hw.flushPending())
			}
			body.WriteString(hw.unitXML(u, nil))
		}
	}
	body.WriteString(hw.flushPending())
	if body.Len() == 0 {
		return "<text:p/>"
	}
	return body.String()
}
