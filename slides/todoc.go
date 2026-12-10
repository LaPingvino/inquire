package slides

import (
	"fmt"
	"strconv"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

// ToDoc re-groups slides as a document (DESIGN.md §10.2): slide titles
// stay headings at their levels; a bullet {from=ID} gives way to the
// notes block of that id (the original paragraph returns); other notes
// follow their slide's content as paragraphs marked notes=true (so that
// converting back sends them to the notes again); bullets stay lists;
// pauses, incremental and columns are dropped (the columns' contents
// kept in order); what ToSlides made is dropped and the marks it left
// undone.
//
//nolint:gocyclo,funlen // one case a mark
func ToDoc(b *bundle.Bundle) (*bundle.Bundle, Plan) {
	level := Level(b)
	r := newRegrouped(b)
	// the notes blocks by id, and which of them a bullet stands for
	noteByID := map[string]*model.Block{}
	from := map[string]bool{}
	model.Walk(b.Doc.Blocks, func(bl, parent *model.Block) bool {
		if parent != nil && parent.Kind == model.Div && parent.Attr.HasClass("notes") && bl.Attr.ID != "" {
			noteByID[bl.Attr.ID] = bl
		}
		if id := bl.Attr.Get(keyFrom); id != "" {
			from[id] = true
		}
		return true
	})
	var pending []*model.Block // the slide's notes, after its content
	var pendingFrom []string
	flush := func() {
		for i, n := range pending {
			r.add(n, pendingFrom[i], "speaker notes as a paragraph")
		}
		pending, pendingFrom = nil, nil
	}
	for i, bl := range b.Doc.Blocks {
		addr := r.addrs[i]
		slide := bl.Attr.Get("slide")
		if bl.Kind == model.Break || bl.Kind == model.Div && bl.Attr.HasClass("slide") ||
			bl.Kind == model.Heading && (bl.Level <= level || level <= 0) && slide != "same" {
			flush()
		}
		switch {
		case bl.Attr.Get(keyMade) == "slides":
			r.dropped = append(r.dropped, PlanBlock{addr, "a title the conversion made"})
		case bl.Kind == model.Div && bl.Attr.HasClass("notes"):
			for _, n := range bl.Children {
				if n.Attr.ID != "" && from[n.Attr.ID] {
					continue // it returns in its bullet's place
				}
				c := copyBlock(n)
				c.Attr.Set("notes", "true")
				pending = append(pending, c)
				pendingFrom = append(pendingFrom, addr)
			}
		case fromID(bl) != "" && noteByID[fromID(bl)] != nil:
			n := copyBlock(noteByID[fromID(bl)])
			if n.Attr.Get(keyAutoID) == "true" {
				n.Attr.ID = ""
				n.Attr.Delete(keyAutoID)
			}
			r.add(n, addr, "the paragraph its bullet came from")
		case bl.Kind == model.Para && bl.Attr.Get(keyHeading) != "":
			h := copyBlock(bl)
			h.Kind = model.Heading
			h.Level, _ = strconv.Atoi(bl.Attr.Get(keyHeading))
			h.Level = min(max(h.Level, 1), 6)
			h.Attr.Delete(keyHeading)
			if len(bl.Inlines) == 1 && bl.Inlines[0].Kind == model.Strong {
				h.Inlines = bl.Inlines[0].Children
			}
			if h.Attr.Get(keyAutoID) == "true" {
				h.Attr.ID = ""
				h.Attr.Delete(keyAutoID)
			}
			r.add(h, addr, fmt.Sprintf("bold paragraph as heading %d", h.Level))
		case bl.Kind == model.Pause:
			r.dropped = append(r.dropped, PlanBlock{addr, "a pause"})
		default:
			if c, changed := plain(bl); changed {
				for _, x := range c {
					r.add(x, addr, "pauses, incremental and columns dropped")
				}
			} else {
				r.keep(bl, i)
			}
		}
	}
	flush()
	nb := r.bundle("document", b.Meta.SlideLevel)
	return nb, r.docPlan(level)
}

// fromID is the id a first-sentence bullet came from: from= on the
// block, or on its only item's paragraph.
func fromID(bl *model.Block) string {
	if id := bl.Attr.Get(keyFrom); id != "" {
		return id
	}
	if bl.Kind == model.List && len(bl.Children) == 1 && len(bl.Children[0].Children) == 1 {
		return bl.Children[0].Children[0].Attr.Get(keyFrom)
	}
	return ""
}

// plain is a block without slide-only structure: incremental divs and
// columns unwrapped, incremental classes, pauses and the body frame a
// block stood in (frame=body2: a document's frame is an anchored one)
// dropped; changed
// reports whether there was any.
func plain(bl *model.Block) ([]*model.Block, bool) {
	changed := false
	var walk func(bs []*model.Block) []*model.Block
	walk = func(bs []*model.Block) []*model.Block {
		var out []*model.Block
		for _, x := range bs {
			switch {
			case x.Kind == model.Pause:
				changed = true
			case x.Kind == model.Div && (x.Attr.HasClass("incremental") || x.Attr.HasClass("nonincremental") ||
				x.Attr.HasClass("columns") || x.Attr.HasClass("column")) && x.Attr.ID == "":
				changed = true
				out = append(out, walk(x.Children)...)
			default:
				c := x
				if x.Attr.HasClass("incremental") || x.Attr.HasClass("nonincremental") {
					changed = true
					c = copyBlock(x)
					var cls []string
					for _, k := range x.Attr.Classes {
						if k != "incremental" && k != "nonincremental" {
							cls = append(cls, k)
						}
					}
					c.Attr.Classes = cls
				}
				if BodyIndex(x.Attr.Get("frame")) > 0 { // the slide column it stood in
					changed = true
					if c == x {
						c = copyBlock(x)
					}
					c.Attr.Delete("frame")
				}
				if len(x.Children) > 0 {
					kids := walk(x.Children)
					if changed && c == x {
						c = copyBlock(x)
					}
					c.Children = kids
				}
				out = append(out, c)
			}
		}
		return out
	}
	out := walk([]*model.Block{bl})
	return out, changed
}

// docPlan is the document's sections: a slide's title and the blocks
// under it.
func (r *regrouped) docPlan(level int) Plan {
	p := Plan{Direction: "slides → document", Level: level}
	cur := -1
	for _, bl := range r.out {
		if bl.Kind == model.Heading && (bl.Level <= level || level <= 0) || cur < 0 {
			title := ""
			if bl.Kind == model.Heading {
				title = model.PlainText(bl.Inlines)
			}
			p.Slides = append(p.Slides, PlanSlide{N: len(p.Slides) + 1, Title: title})
			cur = len(p.Slides) - 1
		}
		p.Slides[cur].Blocks = append(p.Slides[cur].Blocks, r.planBlock(bl))
	}
	p.Dropped = r.dropped
	return p
}
