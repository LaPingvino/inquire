package render

import (
	"cmp"
	"context"
	"fmt"
	"runtime"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/diagram"
	"github.com/LaPingvino/inquire/edit"
	"github.com/LaPingvino/inquire/metafile"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/slides"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/typeset"
)

// Diagram is a diagram block as the document drew it (docs/DIAGRAMS.md):
// the block, and InqWire's drawing of it for the room it was laid out
// in (the last laying out's).
type Diagram struct {
	Block *model.Block
	// Address is the block's address as check gives it (#id, else its
	// place)
	Address string
	Drawn   *diagram.Drawn
}

// diagram is a diagram block as a picture drawn for the room it is laid
// out in, its caption under it; the blocks a diagram div holds after it.
func (r *renderer) diagram(b *model.Block, def string) []*typeset.Block {
	caption := b.Attr.Get("caption")
	src := "diagram"
	if id := b.ID(); id != "" {
		src += " #" + id
	}
	img := &typeset.Image{Src: src, Alt: caption, Title: caption}
	if img.Alt == "" {
		img.Alt = "Diagram"
	}
	img.Make = func(fonts metafile.Fonts, room typeset.Room) typeset.Made {
		s := r.settleDiagram(b, r.diagramDoc(fonts), room)
		switch {
		case s.Next:
			return typeset.Made{Next: true}
		case s.Grow != diagram.Room{}:
			return typeset.Made{GrowW: s.Grow.W, GrowH: s.Grow.H}
		}
		d := s.Drawn
		if d.Err != nil || len(d.SVG) == 0 {
			return typeset.Made{} // the placeholder box, saying why (check says it too)
		}
		return typeset.Made{Data: d.SVG, W: d.W, H: d.H}
	}
	out := []*typeset.Block{{Kind: typeset.Para, Spans: []typeset.Span{{Text: caption, Image: img}}, Look: r.look(b, def)}}
	return append(out, r.blocks(b.Children, def)...)
}

// settleDiagram negotiates b's room with the layout (diagram.Settle:
// as given, a frame grown, the next column or page, then its give
// order), drawing it once a room in a render; the renderer keeps the
// last drawing of each block, with how it was placed
// (Result.Diagrams).
func (r *renderer) settleDiagram(b *model.Block, doc diagram.Doc, room typeset.Room) diagram.Settled {
	c := r.o.diagrams
	if c == nil { // (PDF makes one for all its layings out)
		c = &diagram.Cache{}
		r.o.diagrams = c
	}
	if room.Fresh > 0 || room.From > 0 { // the text's flow: its column is the one most maps are laid out in
		c.Ahead(context.Background(), r.diagramBlocks(), doc, diagram.Room{W: room.W, H: cmp.Or(room.Fresh, room.H)}, true, aheadWorkers())
	}
	s := diagram.Settle(context.Background(), c, b, doc, diagram.Offer{
		Room: diagram.Room{W: room.W, H: room.H}, Fresh: room.Fresh, Grow: diagram.Room{W: room.GrowW, H: room.GrowH},
		Page: room.Page, From: room.From, Left: room.Left, Grown: diagram.Room{W: room.GrownW, H: room.GrownH}})
	if s.Drawn != nil {
		if r.drawn == nil {
			r.drawn = map[*model.Block]*diagram.Drawn{}
		}
		r.drawn[b] = s.Drawn
	}
	return s
}

// diagramDoc is what the document gives its diagrams: its files, the
// faces, the family, the house sheet.
func (r *renderer) diagramDoc(fonts metafile.Fonts) diagram.Doc {
	return diagram.Doc{Files: r.b.Files, Fonts: fonts, Family: r.diagramFamily(), Style: r.b.Meta.DiagramStyle}
}

// diagramBlocks are the document's diagram blocks, in its order.
func (r *renderer) diagramBlocks() []*model.Block {
	var out []*model.Block
	model.Walk(r.b.Doc.Blocks, func(b, _ *model.Block) bool {
		if b.Kind == model.Diagram {
			out = append(out, b)
		}
		return true
	})
	return out
}

// aheadWorkers is how many diagrams are drawn beside the laying out
// (diagram.Cache.Ahead): a core is left for the laying out itself.
var aheadWorkers = func() int { return runtime.NumCPU() - 1 }

// diagramFamily is the family a diagram that names no font prints in:
// the body text's family when its style names one, else the text
// face's kind (sans-serif, serif), which is the document's own face.
func (r *renderer) diagramFamily() string { return diagramFamily(r.b, r.fonts) }

func diagramFamily(b *bundle.Bundle, fonts typeset.PDFFonts) string {
	kind := "sans-serif"
	if k := metafile.FaceKind(fonts.Regular, 0); fonts.Regular != nil && k != "" {
		kind = k
	}
	if p := b.Styles.Resolve(style.Paragraph, "Body"); p.Font != nil && *p.Font != "" {
		return *p.Font + ", " + kind
	}
	return kind
}

// DiagramView is b for a format with no diagram blocks of its own (all
// but InQuire's, Markdown and the PDF): each diagram block a picture of
// it, drawn as the PDF draws it (the document's faces, its column's
// width and its page's height as the room), its SVG an asset
// (assets/diagram-ID.svg) the picture names at its printed width, the
// caption its title; what a diagram div holds after it. The SVG keeps
// the spec (diagram.Embed), so a format that keeps the SVG (ODT, DOCX,
// HTML, EPUB) reads back as the diagram block (diagram.Restore). Notes
// says what a diagram lost: one that could not be drawn (its caption,
// or its id, in its place). b itself when it has no diagram block, else
// a copy (b is not changed).
func DiagramView(b *bundle.Bundle) (view *bundle.Bundle, notes []string) {
	if b == nil || b.Doc == nil {
		return b, nil
	}
	has := false
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
		has = has || bl.Kind == model.Diagram
		return !has
	})
	if !has {
		return b, nil
	}
	nb := *b
	nb.Files = make(map[string][]byte, len(b.Files)+1)
	for k, v := range b.Files {
		nb.Files[k] = v
	}
	fonts := docFonts(Options{})
	family := diagramFamily(b, fonts)
	if name := metafile.FaceFamily(fonts.Regular, 0); name != "" && !strings.Contains(family, ",") {
		// an application shows the SVG in the face it names: the text
		// face's own family before its kind
		family = name + ", " + family
	}
	df := diagram.Doc{Files: b.Files, Fonts: fonts.SVGFonts(), Family: family, Style: b.Meta.DiagramStyle}
	pw, ph := PageSize(b)
	m := Margins(b)
	room := diagram.Room{W: pw - m[1] - m[3], H: ph - m[0] - m[2]}
	if cols := b.Layout.Page.Columns; cols > 1 {
		room.W = (room.W - float64(cols-1)*b.Layout.Page.ColumnGap.Pt()) / float64(cols)
	}
	if b.Meta.Slides() { // a slide's body frame (its first master's)
		lay := slides.Layout(b)
		if f, ok := lay.Frame(slides.MasterOf(lay, ""), "body"); ok {
			bf := frameOf(f)
			room = diagram.Room{W: bf.W, H: bf.H}
		}
	}
	// the maps drawn side by side first (each on its own, as it would be
	// drawn in turn; DOT one at a time, when its turn comes)
	var blocks []*model.Block
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
		if bl.Kind == model.Diagram {
			blocks = append(blocks, bl)
		}
		return true
	})
	cache := &diagram.Cache{}
	defer cache.Stop()
	cache.Ahead(context.Background(), blocks, df, room, false, aheadWorkers()+1)
	n := 0
	var lower func(bs []*model.Block) []*model.Block
	lower = func(bs []*model.Block) []*model.Block {
		out := make([]*model.Block, 0, len(bs))
		for _, bl := range bs {
			if bl.Kind != model.Diagram {
				c := *bl
				c.Children = lower(bl.Children)
				out = append(out, &c)
				continue
			}
			n++
			out = append(out, drawnPicture(&nb, cache.Draw(context.Background(), bl, df, room), bl, n, &notes))
			out = append(out, lower(bl.Children)...)
		}
		return out
	}
	nb.Doc = &model.Doc{Blocks: lower(b.Doc.Blocks)}
	return &nb, notes
}

// drawnPicture is a diagram block as a paragraph holding its picture.
func drawnPicture(b *bundle.Bundle, d *diagram.Drawn, bl *model.Block, n int, notes *[]string) *model.Block {
	caption := bl.Attr.Get("caption")
	name := "diagram " + strconv.Itoa(n)
	if id := bl.ID(); id != "" {
		name = "diagram #" + id
	}
	p := &model.Block{Kind: model.Para, Attr: model.Attr{ID: bl.Attr.ID, Classes: bl.Attr.Classes}}
	if d.Err != nil || len(d.SVG) == 0 {
		*notes = append(*notes, name+": not drawn ("+strings.Join(strings.Fields(fmt.Sprint(d.Err)), " ")+"): its caption stands in its place")
		p.Inlines = []model.Inline{model.T(cmp.Or(caption, "["+name+"]"))}
		return p
	}
	base := "assets/diagram-" + strconv.Itoa(n)
	if id := bl.ID(); id != "" {
		base = "assets/diagram-" + model.Slug(id)
	}
	file := base + ".svg"
	for k := 2; b.Files[file] != nil; k++ {
		file = base + "-" + strconv.Itoa(k) + ".svg"
	}
	b.Files[file] = d.SVG
	img := model.Inline{Kind: model.Image, URL: file, Text: cmp.Or(caption, d.Result.Scene.Name, "Diagram"), Title: caption}
	img.Attr.Set("width", strconv.FormatFloat(float64(int64(d.W*100+0.5))/100, 'f', -1, 64)+"pt")
	p.Inlines = []model.Inline{img}
	return p
}

// diagrams are the diagram blocks drawn, in the document's order.
func (r *renderer) diagrams() []Diagram {
	if len(r.drawn) == 0 {
		return nil
	}
	var out []Diagram
	addrs := edit.BlockAddresses(r.b.Doc)
	model.Walk(r.b.Doc.Blocks, func(b, _ *model.Block) bool {
		if d, ok := r.drawn[b]; ok {
			out = append(out, Diagram{Block: b, Address: addrs[b], Drawn: d})
		}
		return true
	})
	return out
}
