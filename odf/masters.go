package odf

import (
	"slices"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/units"
)

// Headers and footers (docs/DESIGN.md §5.0): those of the master page
// the document starts with, and of the master its pages go on with, are
// frames anchored to the page (every page, the first, or those after
// it) at the top or foot of the text area, the text kept below or above
// them. Their blocks stand at the end of content.dj in the frame's
// div. They live in styles.xml, which an export does not patch: an edit
// to them is not written back, and check says so.

// masterOf is the master page a paragraph style starts, through its
// parents ("" when none).
func (r *reader) masterOf(fam, name string) string {
	for i := 0; i < 20 && name != ""; i++ {
		s := r.auto(fam + "/" + name)
		if s == nil {
			s = r.named[fam+"/"+name]
		}
		if s == nil {
			return ""
		}
		if s.Has(Style, "master-page-name") {
			return s.Get(Style, "master-page-name")
		}
		name = s.Get(Style, "parent-style-name")
	}
	return ""
}

// firstNumber is the number the body's first paragraph's page style
// counts from (style:page-number, through its styles), nil when it does
// not restart the count.
func (r *reader) firstNumber(text *office.Node) *int {
	for _, e := range majors(text) {
		if !e.Is(Text, "p") && !e.Is(Text, "h") {
			continue
		}
		name := e.Get(Text, "style-name")
		for i := 0; i < 20 && name != ""; i++ {
			s := r.auto("paragraph/" + name)
			if s == nil {
				s = r.named["paragraph/"+name]
			}
			if s == nil {
				return nil
			}
			if pp := s.Child(Style, "paragraph-properties"); pp != nil {
				if n, err := strconv.Atoi(pp.Get(Style, "page-number")); err == nil {
					return &n
				}
			}
			name = s.Get(Style, "parent-style-name")
		}
		return nil
	}
	return nil
}

// firstMaster is the master page the body's first paragraph starts.
func (r *reader) firstMaster(text *office.Node) string {
	for _, e := range majors(text) {
		if e.Is(Text, "p") || e.Is(Text, "h") {
			return r.masterOf("paragraph", e.Get(Text, "style-name"))
		}
		if e.Is(Table, "table") {
			return r.masterOf("table", e.Get(Table, "style-name"))
		}
	}
	return ""
}

// masterFrames are the header and footer frames' blocks of the masters the
// document's pages use: the first page's, and the one it goes on with.
func (r *reader) masterFrames(text *office.Node) []*model.Block {
	if r.masterStyles == nil {
		return nil
	}
	masters := r.masterStyles.Children(Style, "master-page")
	if len(masters) == 0 {
		return nil
	}
	byName := map[string]*office.Node{}
	for _, m := range masters {
		byName[m.Get(Style, "name")] = m
	}
	first := byName[r.firstMaster(text)]
	if first == nil {
		first = byName["Standard"]
	}
	if first == nil {
		first = masters[0]
	}
	var out []*model.Block
	next := byName[first.Get(Style, "next-style-name")]
	if next == nil || next == first {
		return r.masterRegions(first, 1, "all")
	}
	out = append(out, r.masterRegions(first, 1, "")...)
	return append(out, r.masterRegions(next, 1, "after")...)
}

// masterRegions are a master page's header and footer as page frames.
func (r *reader) masterRegions(m *office.Node, page int, pages string) []*model.Block {
	pl := r.pageLayouts[m.Get(Style, "page-layout-name")]
	pp := pl.Child(Style, "page-layout-properties")
	l := func(n *office.Node, k string) units.Length {
		if v := readLen(n.Get(FO, k)); v != nil {
			return *v
		}
		return 0
	}
	pw, ml, mr := l(pp, "page-width"), l(pp, "margin-left"), l(pp, "margin-right")
	var out []*model.Block
	type part struct{ region, el, pages string }
	var parts []part
	for _, region := range []string{layout.RegionHeader, layout.RegionFooter} {
		if f := m.Child(Style, region+"-first"); pages == "all" && f != nil && f.Get(Style, "display") != "false" {
			parts = append(parts, part{region, region + "-first", ""}, part{region, region, "after"}) // page 1 has its own
			continue
		}
		parts = append(parts, part{region, region, pages})
	}
	for _, pt := range parts {
		region, pages := pt.region, pt.pages
		n := m.Child(Style, pt.el)
		if n == nil || n.Get(Style, "display") == "false" || len(majors(n)) == 0 {
			continue
		}
		hf := pl.Path(Style, region+"-style", "header-footer-properties")
		// named as InQuire's frame was (a custom property keeps it), else
		// as a DOCX's are (Header, Footer, Header First: page 1's own),
		// so a header keeps its name through ODT and Word alike
		label := strings.ToUpper(region[:1]) + region[1:]
		if pt.el != region || pages == "" {
			label += " First"
		}
		own := r.props[office.PropPrefix+"region:"+m.Get(Style, "name")+"/"+region]
		lf := layout.Frame{Anchor: layout.AnchorPage, Page: page, Pages: pages, Region: region,
			X: ml + l(hf, "margin-left"), W: pw - ml - mr - l(hf, "margin-left") - l(hf, "margin-right"),
			H: l(hf, "min-height"), Grow: true, Wrap: layout.WrapNone}
		if h := readLen(hf.Get(SVG, "height")); lf.H == 0 && h != nil {
			lf.H, lf.Grow = *h, false
		}
		// the height counts the room to the text (LibreOffice's box is
		// the height less it)
		room := l(hf, "margin-bottom")
		if region == layout.RegionFooter {
			room = l(hf, "margin-top")
		}
		lf.H = max(lf.H-room, 0)
		if r.props[office.PropPrefix+"region-fixed:"+m.Get(Style, "name")+"/"+region] == "true" {
			lf.Grow = false // InQuire's frame of a fixed height
		}
		look(&lf, func(space, local string) string { return hf.Get(space, local) }, func(s string) units.Length {
			if v := readLen(s); v != nil {
				return *v
			}
			return 0
		})
		if region == layout.RegionHeader {
			lf.Y = l(pp, "margin-top")
			lf.Margin = "0cm 0cm " + layout.Cm(l(hf, "margin-bottom")) + " 0cm"
		} else {
			lf.VPos, lf.VRel = "bottom", "margin"
			if !lf.Grow && lf.H > 0 { // its height fixed: its place, the page's margin under it
				lf.VPos, lf.VRel, lf.Y = "", "", l(pp, "page-height")-l(pp, "margin-bottom")-lf.H
			}
			lf.Margin = layout.Cm(l(hf, "margin-top")) + " 0cm 0cm 0cm"
		}
		if own != "" && pages == "after" { // the first page's region again: one on every page
			if i := slices.IndexFunc(r.layout.AnchoredFrames, func(f layout.Frame) bool {
				return f.Name == own && f.Region == region && f.Pages == "" && f.Page == 1
			}); i >= 0 {
				r.layout.AnchoredFrames[i].Pages = "all"
				continue
			}
		}
		var b *model.Block
		if own != "" && validID(own) && !r.used[own] {
			b = r.regionBlock(n, own)
			if lf.Name = own; !r.unwrapShape(b, own, &lf) {
				lf.Name = r.uniqueName(own)
			}
		} else {
			lf.Name = r.uniqueName(layout.FrameName(label))
			b = r.regionBlock(n, lf.Name)
		}
		r.layout.AnchoredFrames = append(r.layout.AnchoredFrames, lf)
		out = append(out, r.top([]item{{kind: "frame", block: b, slot: -1,
			opaque: []string{"style:" + region + " (kept in styles.xml: an edit is not exported)"}}}))
	}
	return out
}

// unwrapShape makes a header or footer that holds one shape named as its
// region frame (a rounded region, written so) the frame itself: the
// shape's look and text are the region's. b is the region's block, read
// (its frames named) before the region is.
func (r *reader) unwrapShape(b *model.Block, name string, lf *layout.Frame) bool {
	var shape *model.Block
	for _, c := range b.Children {
		switch {
		case layout.FrameOf(c) == name && shape == nil:
			shape = c
		case c.Kind == model.Raw && strings.TrimSpace(c.Text) == "", c.Kind == model.Para && len(c.Inlines) == 0:
		default:
			return false
		}
	}
	i := slices.IndexFunc(r.layout.AnchoredFrames, func(f layout.Frame) bool { return f.Name == name })
	if shape == nil || i < 0 || r.layout.AnchoredFrames[i].Radius <= 0 {
		return false
	}
	sf := r.layout.AnchoredFrames[i]
	r.layout.AnchoredFrames = slices.Delete(r.layout.AnchoredFrames, i, i+1)
	lf.Radius, lf.Background, lf.Border, lf.Padding = sf.Radius, sf.Background, sf.Border, sf.Padding
	lf.H, lf.Grow = sf.H, sf.Grow
	b.Children = shape.Children
	return true
}

// regionBlock reads a header or footer's elements as a frame's body:
// the frames in its paragraphs blocks of their own, as in the body's.
func (r *reader) regionBlock(n *office.Node, name string) *model.Block {
	saved, savedIn, savedPrefix, savedRegion := r.entries, r.inFrame, r.prefix, r.region
	r.entries, r.inFrame, r.prefix, r.region = nil, false, name+"-", true
	els := majors(n)
	items := make([]item, len(els))
	for i, e := range els {
		items[i] = r.element(e)
		items[i].slot, items[i].el = i, e
	}
	blocks := r.group(items)
	r.frameEntries[name] = r.entries
	r.entries, r.inFrame, r.prefix, r.region = saved, savedIn, savedPrefix, savedRegion
	b := &model.Block{Kind: model.Div, Children: blocks}
	b.Attr.ID = name
	b.Attr.Set("frame", name)
	return b
}

// uniqueName is a name no block has taken yet.
func (r *reader) uniqueName(name string) string {
	for r.used[name] {
		name += "x"
	}
	r.used[name] = true
	return name
}
