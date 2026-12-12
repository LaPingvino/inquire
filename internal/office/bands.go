package office

import (
	"fmt"
	"math"
	"slices"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// Bands: a frame on every page (pages = "all" or "after") that a word
// processor would keep with the page, not the text: in its header or
// footer, or (a margin frame) placed on the page from the header, as
// word processors place what is on every page. RegionsOut puts them
// there; RegionsIn reads them back.

// BandOf is the region a running page frame without one sits in: the
// header or footer when it lies wholly in the top or bottom margin, the
// margin when wholly in a side one; "" for none (on the text).
func BandOf(b *bundle.Bundle, f layout.Frame) string {
	pw, ph, m := Page(b, b.Styles)
	return bandOf(pw, ph, m, f)
}

func bandOf(pw, ph float64, m units.Box, f layout.Frame) string {
	if f.Anchor != layout.AnchorPage || f.Region != "" || f.Pages != "all" && f.Pages != "after" || f.W <= 0 || f.H <= 0 ||
		f.HPos != "" || f.VPos != "" {
		return f.Region
	}
	x, y, w, h := f.X.Pt(), f.Y.Pt(), f.W.Pt(), f.H.Pt()
	const slack = 0.5 // (rounding)
	switch {
	case y+h <= m[0]+slack:
		return layout.RegionHeader
	case y >= ph-m[2]-slack:
		return layout.RegionFooter
	case x+w <= m[3]+slack || x >= pw-m[1]-slack:
		return layout.RegionMargin
	}
	return ""
}

// RegionsOut is b ready for an office file's headers and footers (b
// itself when nothing changes): a running page frame in a band gets its
// region; of the frames of one region (and pages) the first is the
// header's or footer's own, the others (and margin frames) placed on the
// page inside it, as a frame its first paragraph anchors (hrel and vrel
// "page"), so none is lost: a word processor's page has one header and
// one footer. A margin frame with no header to go in gets an empty one.
func RegionsOut(b *bundle.Bundle) *bundle.Bundle {
	if b.Layout == nil || len(b.Layout.AnchoredFrames) == 0 {
		return b
	}
	frames := slices.Clone(b.Layout.AnchoredFrames)
	changed := false
	for i, f := range frames {
		switch {
		case f.Region == layout.RegionMargin && f.Pages != "all" && f.Pages != "after":
			frames[i].Region, changed = "", true // (on one page: a frame of that page's, as any)
			continue
		case b.Layout.Page.Running():
			continue // (the header and footer are the running heads': a frame there would not be written)
		}
		if band := BandOf(b, f); band != f.Region {
			frames[i].Region, changed = band, true
		}
	}
	_, _, m := Page(b, b.Styles)
	order, hosts, guests := regionGroups(frames, m[3])
	if !changed && len(guests) == 0 {
		return b
	}
	nb := *b
	lay := *b.Layout
	nb.Layout = &lay
	doc := *b.Doc
	nb.Doc = &doc
	doc.Blocks = slices.Clone(b.Doc.Blocks)
	for _, k := range order {
		gs := guests[k]
		if len(gs) == 0 {
			continue
		}
		hi, ok := hosts[k]
		if !ok { // no header or footer of its own to go in: an empty one to hold them
			name := map[string]string{layout.RegionHeader: "Header", layout.RegionFooter: "Footer"}[k.region]
			frames = append(frames, layout.Frame{Name: freeName(frames, name), Anchor: layout.AnchorPage, Page: k.page,
				Pages: k.pages, Region: k.region, Grow: true, Wrap: layout.WrapNone})
			hi = len(frames) - 1
			host := &model.Block{Kind: model.Div}
			host.Attr.Set("frame", frames[hi].Name)
			doc.Blocks = append(doc.Blocks, host)
		}
		host := takeFrameDiv(&doc.Blocks, frames[hi].Name, false)
		if host == nil {
			continue
		}
		var inner []*model.Block
		for _, gi := range gs {
			g := &frames[gi]
			div := takeFrameDiv(&doc.Blocks, g.Name, true)
			if div == nil {
				continue
			}
			g.Anchor, g.HRel, g.VRel, g.Region, g.Pages, g.Page = layout.AnchorParagraph, "page", "page", "", "", 0
			if g.Wrap == "" {
				g.Wrap = layout.WrapThrough
			}
			inner = append(inner, div)
		}
		host.Children = append(inner, host.Children...)
	}
	lay.AnchoredFrames = frames
	return &nb
}

// RegionsIn reads a header's or footer's frames placed on the page (as
// RegionsOut writes them, or a word processor's) back as running page
// frames of their own, the region they sit in theirs; a header left
// empty by that (one RegionsOut made) is dropped. page is the page's
// paper and margins as read (a style sheet's [page]).
func RegionsIn(blocks []*model.Block, lay *layout.Layout, page map[string]any) []*model.Block {
	if lay == nil || len(lay.AnchoredFrames) == 0 {
		return blocks
	}
	pw, ph, m := Page(&bundle.Bundle{Layout: &layout.Layout{Page: lay.Page}}, &style.Sheet{Page: page})
	frames := lay.AnchoredFrames
	idx := map[string]int{}
	for i, f := range frames {
		idx[f.Name] = i
	}
	var out []*model.Block
	drop := map[string]bool{}
	for _, top := range blocks {
		hi, ok := idx[top.Attr.Get("frame")]
		if !ok || top.Kind != model.Div || frames[hi].Anchor != layout.AnchorPage ||
			frames[hi].Region != layout.RegionHeader && frames[hi].Region != layout.RegionFooter {
			out = append(out, top)
			continue
		}
		host := frames[hi]
		var keep, lifted []*model.Block
		for _, c := range top.Children {
			gi, ok := idx[c.Attr.Get("frame")]
			if !ok || frames[gi].HRel != "page" || frames[gi].VRel != "page" || frames[gi].Anchor == layout.AnchorPage {
				keep = append(keep, c)
				continue
			}
			g := &frames[gi]
			g.Anchor, g.HRel, g.VRel, g.Page, g.Pages = layout.AnchorPage, "", "", host.Page, host.Pages
			if g.Wrap == layout.WrapThrough {
				g.Wrap = ""
			}
			g.Region = ""
			g.Region = bandOf(pw, ph, m, *g)
			if g.Region == "" {
				g.Region = host.Region
			}
			lifted = append(lifted, c)
		}
		if len(lifted) == 0 {
			out = append(out, top)
			continue
		}
		if len(keep) > 0 {
			c := *top
			c.Children = keep
			out = append(out, &c)
		} else {
			drop[host.Name] = true
		}
		out = append(out, lifted...)
	}
	if len(drop) > 0 {
		lay.AnchoredFrames = slices.DeleteFunc(frames, func(f layout.Frame) bool { return drop[f.Name] })
	}
	return out
}

// DropRegions is b without its frames of the regions named (header,
// footer, margin; a running page frame in a band counts as that band's),
// their text with them, and the frames' names dropped; margin takes the
// margin notes too ({margin-note=…}, counted as one name).
func DropRegions(b *bundle.Bundle, regions []string) (*bundle.Bundle, []string) {
	if len(regions) == 0 {
		return b, nil
	}
	var notes int
	if slices.Contains(regions, layout.RegionMargin) || slices.Contains(regions, "all") {
		var blocks []*model.Block
		if blocks, notes = dropNotes(b.Doc.Blocks); notes > 0 {
			nb := *b
			doc := *b.Doc
			doc.Blocks = blocks
			nb.Doc = &doc
			b = &nb
		}
	}
	nb, names := dropFrames(b, regions)
	if notes > 0 {
		names = append(names, fmt.Sprintf("%d margin note(s)", notes))
	}
	return nb, names
}

// dropNotes are blocks without their margin notes, and how many.
func dropNotes(bs []*model.Block) ([]*model.Block, int) {
	n := 0
	out := slices.Clone(bs)
	for i, x := range bs {
		has := x.Attr.Get("margin-note") != ""
		var kids []*model.Block
		k := 0
		if len(x.Children) > 0 {
			kids, k = dropNotes(x.Children)
		}
		if !has && k == 0 {
			continue
		}
		c := *x
		if has {
			c.Attr.KV = slices.Clone(c.Attr.KV)
			c.Attr.Delete("margin-note")
			c.Attr.Delete("margin-side")
			n++
		}
		if k > 0 {
			c.Children, n = kids, n+k
		}
		out[i] = &c
	}
	return out, n
}

// dropFrames is DropRegions for the layout's frames.
func dropFrames(b *bundle.Bundle, regions []string) (*bundle.Bundle, []string) {
	if b.Layout == nil {
		return b, nil
	}
	gone := map[string]bool{}
	var names []string
	for _, f := range b.Layout.AnchoredFrames {
		if slices.Contains(regions, BandOf(b, f)) || slices.Contains(regions, "all") && BandOf(b, f) != "" {
			gone[f.Name] = true
			names = append(names, f.Name)
		}
	}
	if len(names) == 0 {
		return b, nil
	}
	nb := *b
	lay := *b.Layout
	lay.AnchoredFrames = slices.DeleteFunc(slices.Clone(lay.AnchoredFrames), func(f layout.Frame) bool { return gone[f.Name] })
	nb.Layout = &lay
	doc := *b.Doc
	doc.Blocks = slices.Clone(b.Doc.Blocks)
	for n := range gone {
		takeFrameDiv(&doc.Blocks, n, true)
	}
	nb.Doc = &doc
	return &nb, names
}

// regionKey is a header's or footer's frames' place: the region (a
// margin frame's the header) and the pages.
type regionKey struct {
	region, pages string
	page          int
}

// regionGroups are frames' running page frames by region and pages, in
// order: the first of each starting at the left margin (left) the
// header's or footer's own (hosts: a header's paragraphs start there),
// the others and the margin frames to place on the page inside it
// (guests).
func regionGroups(frames []layout.Frame, left float64) (order []regionKey, hosts map[regionKey]int, guests map[regionKey][]int) {
	hosts, guests = map[regionKey]int{}, map[regionKey][]int{}
	for i, f := range frames {
		if f.Anchor != layout.AnchorPage || f.Region == "" {
			continue
		}
		r := f.Region
		if r == layout.RegionMargin {
			r = layout.RegionHeader
		}
		k := regionKey{r, f.Pages, max(f.Page, 1)}
		_, hosted := hosts[k]
		_, seen := guests[k]
		switch {
		case !hosted && f.Region != layout.RegionMargin && math.Abs(f.X.Pt()-left) <= 1 && f.HPos == "":
			hosts[k] = i
			if !seen {
				order = append(order, k)
			}
			continue
		case !hosted && !seen: // a margin frame, or one off the margin, before (or without) a header's own
			order = append(order, k)
		}
		guests[k] = append(guests[k], i)
	}
	return order, hosts, guests
}

// takeFrameDiv finds the div (or paragraph) of a frame among bs and
// their children; remove takes it out, else it is replaced by a copy
// (to change) that is given.
func takeFrameDiv(bs *[]*model.Block, name string, remove bool) *model.Block {
	for i, x := range *bs {
		if x.Attr.Get("frame") == name {
			if remove {
				*bs = slices.Delete(slices.Clone(*bs), i, i+1)
				return x
			}
			c := *x
			c.Children = slices.Clone(x.Children)
			(*bs)[i] = &c
			return &c
		}
		if len(x.Children) > 0 {
			kids := slices.Clone(x.Children)
			if found := takeFrameDiv(&kids, name, remove); found != nil {
				c := *x
				c.Children = kids
				(*bs)[i] = &c
				return found
			}
		}
	}
	return nil
}

// freeName is a frame name none of frames has.
func freeName(frames []layout.Frame, name string) string {
	for slices.ContainsFunc(frames, func(f layout.Frame) bool { return f.Name == name }) {
		name += "x"
	}
	return name
}
