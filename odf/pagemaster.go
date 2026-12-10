package odf

import (
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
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
