package odf

import (
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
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
		return "", ""
	}
	if strings.HasPrefix(m.Background, "#") {
		attrs = ` fo:background-color="` + office.Attr(m.Background) + `"`
	}
	if data, ok := w.b.Files[m.Image]; ok {
		part, ok := w.media[m.Image]
		if !ok {
			part = w.mediaName(m.Image)
			w.media[m.Image] = part
			w.newMedia = append(w.newMedia, office.Part{Name: part, Data: data})
		}
		child = `<style:background-image xlink:href="` + office.Attr(part) + `" xlink:type="simple" xlink:actuate="onLoad" style:repeat="stretch"/>`
	}
	return attrs, child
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

// regionsXML is the master page's headers and footers from a fresh
// document's region frames (w.regions): style:header, style:footer, and
// style:header-first/footer-first for page 1's own; their automatic
// styles and pictures, which go into styles.xml and the package.
func (w *writer) regionsXML() (xml, autos string, media []office.Part) {
	if len(w.regions) == 0 {
		return "", "", nil
	}
	hw := newWriter(w.b)
	hw.prefix = "M"
	hw.media = w.media
	for _, p := range w.newMedia {
		hw.existing[p.Name] = true
	}
	hw.holdFrames, hw.inLine = true, w.inLine
	type key struct{ region, first string }
	frames := map[key]*model.Block{}
	for _, b := range w.regions {
		f := w.frameOf(b)
		first := ""
		if f.Pages == "" && f.Page <= 1 {
			first = "-first"
		}
		if frames[key{f.Region, first}] == nil {
			frames[key{f.Region, first}] = b
		}
	}
	var s strings.Builder
	for _, k := range []key{{layout.RegionHeader, ""}, {layout.RegionHeader, "-first"}, {layout.RegionFooter, ""}, {layout.RegionFooter, "-first"}} {
		b := frames[k]
		if b == nil {
			if d := frames[key{k.region, ""}]; k.first != "" && d != nil && w.frameOf(d).Pages == "after" {
				s.WriteString("<style:" + k.region + "-first/>") // page 1 without one
			}
			continue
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
		s.WriteString("<style:" + k.region + k.first + ">" + body.String() + "</style:" + k.region + k.first + ">")
	}
	return s.String(), strings.Join(hw.autoXML, ""), hw.newMedia
}
