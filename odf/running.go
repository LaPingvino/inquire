package odf

import (
	"fmt"
	"strings"

	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/units"
)

// Running heads and feet, parts and recto/verso starts in a fresh ODT
// (office.Sections): master pages. Standard has the running head and
// foot (style:header, and style:header-left for left-hand pages when
// the sides differ), its page layout the numbers' form (style:num-format).
// A section's first paragraph names the master page its first page has
// (style:master-page-name, style:page-number restarting the numbers): an
// opening one (what [page] openings leaves of the head and foot) or a
// side's (style:page-usage right or left), going on with the running
// master of the section's number form.

// odfNumFormats are the numbers' forms as style:num-format.
var odfNumFormats = map[string]string{"decimal": "1", "lower-roman": "i", "upper-roman": "I", "lower-alpha": "a", "upper-alpha": "A"}

// ownMasters reports whether the master pages are the running content's
// and the sections' (else the region frames': a document with both
// keeps its frames, its sections' sides and number forms said lost).
func (w *writer) ownMasters() bool {
	if w.b.Layout == nil {
		return false
	}
	return w.b.Layout.Page.Running() || len(w.sections) > 0 && len(w.regions) == 0
}

// runningMaster is the running master page for a number form.
func (w *writer) runningMaster(format string) string {
	if len(w.sections) == 0 || format == w.sections[0].Format {
		return "Standard"
	}
	return "Running-" + format
}

// sectionMaster is the master page section k's first page has.
func (w *writer) sectionMaster(k int) string {
	s := w.sections[k]
	switch {
	case !w.ownMasters():
		return "Standard"
	case !w.b.Layout.Page.Running():
		if s.Side != "" || s.Format != w.sections[0].Format {
			return "Side-" + cmpOr(s.Format, "decimal") + "-" + cmpOr(s.Side, "page")
		}
		return "Standard"
	case s.Opening:
		return "Opening-" + cmpOr(s.Format, "decimal") + "-" + cmpOr(s.Side, "page")
	case s.Side != "":
		return "Side-" + cmpOr(s.Format, "decimal") + "-" + s.Side
	}
	return w.runningMaster(s.Format)
}

// runningRegion is a running head or foot (region) for a side ("",
// "recto", "verso") as a frame's block, its frame kept in w.running; nil
// when there is none or it is off.
func (w *writer) runningRegion(region, side string, on bool) *model.Block {
	pg := w.b.Layout.Page
	text, st := office.RunningText(pg, region, side)
	if text == "" || !on {
		return nil
	}
	if !w.sheet.Has("paragraph", st) {
		st = strings.TrimSuffix(strings.TrimSuffix(st, "Recto"), "Verso")
	}
	pw, ph, m := office.Page(w.b, w.sheet)
	name := "Running " + region + " " + side
	y := m[0]/2 - 10
	if region == layout.RegionFooter {
		y = ph - m[2]/2 - 10
	}
	if w.running == nil {
		w.running = map[string]layout.Frame{}
	}
	w.running[name] = layout.Frame{Name: name, Anchor: layout.AnchorPage, Region: region, Pages: "all",
		X: units.Length(m[3]), W: units.Length(pw - m[1] - m[3]), Y: units.Length(y), H: 20}
	p := &model.Block{Kind: model.Para, Inlines: djot.ParseInlines(text)}
	p.Attr.Classes = []string{st}
	div := &model.Block{Kind: model.Div, Children: []*model.Block{p}}
	div.Attr.Set("frame", name)
	return div
}

// runningPage is a master page and its page layout: for pages of a side
// ("right", "left"; "" every page), its numbers in a form, going on with
// master next; an opening one has what [page] openings leaves.
func (w *writer) runningPage(hw *writer, name, side, format, next string, opening bool) (layoutXML, masterXML string) {
	pg := w.b.Layout.Page
	sided := office.Sided(pg)
	on := func(r string) bool { return !opening || office.OnOpening(pg, r) }
	mainSide := ""
	if sided {
		mainSide = "recto"
	}
	if side == "left" {
		mainSide = "verso"
	}
	g := regions{w.runningRegion(layout.RegionHeader, mainSide, on(layout.RegionHeader)),
		w.runningRegion(layout.RegionFooter, mainSide, on(layout.RegionFooter))}
	pm := "pm-" + strings.ReplaceAll(name, " ", "")
	var s strings.Builder
	fmt.Fprintf(&s, `<style:master-page style:name="%s" style:page-layout-name="%s"`, office.Attr(name), pm)
	if next != "" && next != name {
		s.WriteString(` style:next-style-name="` + office.Attr(next) + `"`)
	}
	s.WriteString(">")
	both := sided && side == "" && !opening // (the left-hand pages their own)
	for _, r := range []string{layout.RegionHeader, layout.RegionFooter} {
		left := w.runningRegion(r, "verso", both)
		switch b := g.of(r); {
		case b != nil:
			s.WriteString("<style:" + r + ">" + w.regionXML(hw, b, w.frameOf(b)) + "</style:" + r + ">")
		case left != nil: // (a left-hand one needs one beside it)
			s.WriteString("<style:" + r + `><text:p/></style:` + r + ">")
		}
		if left != nil {
			s.WriteString("<style:" + r + "-left>" + w.regionXML(hw, left, w.frameOf(left)) + "</style:" + r + "-left>")
		}
	}
	s.WriteString("</style:master-page>")
	return w.pageLayoutAs(pm, g, side, format), s.String()
}

// runningMasters are the page layouts and master pages of a document
// with running heads and feet or sections: the running master of each
// number form, and each section's first page's.
func (w *writer) runningMasters(hw *writer) (layouts, masters string) {
	done := map[string]bool{}
	add := func(name, side, format, next string, opening bool) {
		if !done[name] {
			done[name] = true
			l, m := w.runningPage(hw, name, side, format, next, opening)
			layouts, masters = layouts+l, masters+m
		}
	}
	formats := []string{w.sections0Format()}
	for _, sec := range w.sections {
		formats = append(formats, sec.Format)
	}
	for _, f := range formats {
		add(w.runningMaster(f), "", f, "", false)
	}
	for k, sec := range w.sections {
		side := map[string]string{"recto": "right", "verso": "left"}[sec.Side]
		add(w.sectionMaster(k), side, sec.Format, w.runningMaster(sec.Format), sec.Opening)
	}
	return layouts, masters
}

// sections0Format is the first section's number form.
func (w *writer) sections0Format() string {
	if len(w.sections) == 0 {
		return w.b.Layout.Page.NumberFormat
	}
	return w.sections[0].Format
}
