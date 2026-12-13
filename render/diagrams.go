package render

import (
	"context"
	"sync"

	"github.com/LaPingvino/inquire/diagram"
	"github.com/LaPingvino/inquire/edit"
	"github.com/LaPingvino/inquire/metafile"
	"github.com/LaPingvino/inquire/model"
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

// diagramCache keeps each diagram drawn for a room, across the layings
// out of one render (a crowded map takes seconds to lay out).
type diagramCache struct {
	mu    sync.Mutex
	drawn map[diagramKey]*diagram.Drawn
}

type diagramKey struct {
	b    *model.Block
	w, h float64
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
	img.Make = func(fonts metafile.Fonts, w, h float64) ([]byte, float64, float64) {
		d := r.drawDiagram(b, diagram.Fonts{Fonts: fonts, Family: r.diagramFamily()}, diagram.Room{W: w, H: h})
		if d.Err != nil || len(d.SVG) == 0 {
			return nil, 0, 0 // the placeholder box, saying why (check says it too)
		}
		return d.SVG, d.W, d.H
	}
	out := []*typeset.Block{{Kind: typeset.Para, Spans: []typeset.Span{{Text: caption, Image: img}}, Look: r.look(b, def)}}
	return append(out, r.blocks(b.Children, def)...)
}

// drawDiagram draws b for a room, once a room in a render; the
// renderer keeps the last drawing of each block (Result.Diagrams).
func (r *renderer) drawDiagram(b *model.Block, fonts diagram.Fonts, room diagram.Room) *diagram.Drawn {
	c := r.o.diagrams
	if c == nil { // (PDF makes one for all its layings out)
		c = &diagramCache{}
		r.o.diagrams = c
	}
	k := diagramKey{b, room.W, room.H}
	c.mu.Lock()
	d, ok := c.drawn[k]
	c.mu.Unlock()
	if !ok {
		d = diagram.Draw(context.Background(), b, r.b.Files, fonts, room)
		c.mu.Lock()
		if c.drawn == nil {
			c.drawn = map[diagramKey]*diagram.Drawn{}
		}
		c.drawn[k] = d
		c.mu.Unlock()
	}
	if r.drawn == nil {
		r.drawn = map[*model.Block]*diagram.Drawn{}
	}
	r.drawn[b] = d
	return d
}

// diagramFamily is the family a diagram that names no font prints in:
// the body text's family when its style names one, else the text
// face's kind (sans-serif, serif), which is the document's own face.
func (r *renderer) diagramFamily() string {
	kind := "sans-serif"
	if k := metafile.FaceKind(r.fonts.Regular, 0); r.fonts.Regular != nil && k != "" {
		kind = k
	}
	if p := r.b.Styles.Resolve(style.Paragraph, "Body"); p.Font != nil && *p.Font != "" {
		return *p.Font + ", " + kind
	}
	return kind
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
