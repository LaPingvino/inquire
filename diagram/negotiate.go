package diagram

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/LaPingvino/inqwire"
	"github.com/LaPingvino/inqwire/scene"

	"github.com/LaPingvino/inquire/model"
)

// The negotiation (docs/DIAGRAMS.md, InqWire's docs/STYLES.md): before
// a diagram gives way, the document gives it room. Settle asks InqWire
// what the diagram needs of its column (inqwire.Ask: the smallest
// frame with nothing given) and, when what is left where it stands is
// not that, the document gives room in this order:
//
//  1. as given: the room where it stands holds it (fitted exactly when
//     nothing had to give);
//  2. a frame grows within its page, toward what the diagram needs with
//     nothing given (or after the fewest give steps its page allows);
//  3. in the text's flow it moves, with its caption, to the top of the
//     next column or page, where the column's whole height is free;
//  4. only then does it give way, by its give order, in the room it
//     has.
//
// Each outcome is said in the fit note (Placed). A diagram fixed by its
// author (fit=frame) takes its box: it is moved like a picture when the
// box does not fit what is left of the page, its frame never grown.

// Offer is what the document can give a diagram where it is laid out.
type Offer struct {
	// Room is the room where it stands: the column's (or frame's) width
	// and the height left there under its caption (0: any).
	Room Room
	// Fresh is the height under its caption at the top of the next
	// column or page; 0 when it cannot move there (it is at the top
	// already, or in a frame, a note, a table).
	Fresh float64
	// Grow is the most room its frame may grow to within its page; zero
	// when it cannot grow (the text's flow, a frame of no fixed height).
	Grow Room
	// Page is the page it is laid out on (0: a format without pages);
	// From the page it was moved from (0: not moved), Left the height
	// that was left under its caption there.
	Page, From int
	Left       float64
	// Grown is the room its frame had before it grew (zero: not grown).
	Grown Room
}

// Settled is what the negotiation came to: the drawing to print, or
// the room the document is asked to give before it is asked again.
type Settled struct {
	// Drawn is the drawing to print, a copy carrying Placed; nil when
	// Next or Grow asks for more room first.
	Drawn *Drawn
	// Next: move it, caption and all, to the next column or page and
	// ask again there (From set, Fresh 0).
	Next bool
	// Grow is the room its frame is asked to grow to; ask again with
	// that room (Grown the room before, Grow zero).
	Grow Room
}

// Placement is how the document placed a diagram, said in its fit
// note.
type Placement struct {
	// Page is the page it prints on, From the page it was moved from
	// (0: not moved; the same page: the next column).
	Page, From int
	// Left is the height that was left where it stood when it moved or
	// was fitted to what was left.
	Left float64
	// Grown is the room its frame had before it grew (zero: not grown);
	// the room it grew to is Drawn.Room.
	Grown Room
	// Need is what it asks with nothing given (inqwire.Ask's first
	// step), when it was asked.
	Need *inqwire.Need
	// FittedLeft: drawn to the height left on its page, which holds what
	// it needs with nothing given.
	FittedLeft bool
	// Limit: its frame grew as far as its page allows, which is less
	// than it needs with nothing given.
	Limit bool
}

// String says the placement for the fit note ("" for none: a format
// without pages that did not negotiate).
func (p Placement) String(d *Drawn) string {
	var parts []string
	switch {
	case p.From > 0 && p.Page == p.From:
		parts = append(parts, fmt.Sprintf("moved to the next column of page %d (%s pt were left)", p.Page, num(p.Left)))
	case p.From > 0:
		parts = append(parts, fmt.Sprintf("moved to page %d (%s pt were left on page %d)", p.Page, num(p.Left), p.From))
	case p.Grown != Room{}:
		g := fmt.Sprintf("frame grown from %s × %s to %s × %s pt within its page", num(p.Grown.W), num(p.Grown.H), num(d.Room.W), num(d.Room.H))
		if p.Limit {
			g += ", as far as its page allows"
		}
		parts = append(parts, g)
	case p.FittedLeft:
		parts = append(parts, fmt.Sprintf("fitted to the %s pt left on its page", num(d.Room.H)))
	case d.exact() && d.given():
		parts = append(parts, "fitted exactly")
	case p.Page > 0:
		parts = append(parts, "in the room given")
	}
	if p.Page > 0 && p.From == 0 {
		parts[len(parts)-1] += fmt.Sprintf(" (page %d)", p.Page)
	}
	if n := p.Need; n != nil {
		if n.Found {
			parts = append(parts, fmt.Sprintf("it needs %s × %s pt with nothing given (%s pt type)", num(n.Width), num(n.Height), num(n.Font)))
		} else {
			parts = append(parts, "it finds no frame that holds it with nothing given")
		}
	}
	return strings.Join(parts, "; ")
}

// exact reports whether the drawing fitted its room with nothing given
// and nothing shrunk: what the fit note calls fitted exactly.
func (d *Drawn) exact() bool {
	f := d.Result.Fit
	if f == nil { // at its own size, not shrunk
		return true
	}
	return f.Fits && len(f.Gave) == 0 && (f.HostScale <= 0 || f.HostScale >= 0.9999)
}

// given reports whether the drawing took nothing from its give order in
// the room it was drawn for: it fits, gave no step, and prints at least
// at its size class's ordinary type (else a scaled diagram has given
// type), unless a growth limit held it smaller. More room would not
// make it better.
func (d *Drawn) given() bool {
	f := d.Result.Fit
	if f == nil {
		return true
	}
	if !f.Fits || len(f.Gave) > 0 {
		return false
	}
	if f.Held != "" {
		return true
	}
	_, spec := d.Result.Scene.ResolveTarget(d.Target)
	return f.Font >= spec.Font-0.01
}

// Cache keeps each diagram drawn for a room, and what it asks of a
// column's width, across the layings out of one render: a crowded map
// takes seconds to lay out, and Ask draws it at several widths. Its
// zero value is ready; a nil Cache keeps nothing.
type Cache struct {
	mu    sync.Mutex
	drawn map[drawKey]*Drawn
	needs map[askKey]asked
}

type drawKey struct {
	b    *model.Block
	w, h float64
}

type askKey struct {
	b *model.Block
	w float64
}

type asked struct {
	n   *inqwire.Needs
	err error
}

// Draw is Draw, once a block and room.
func (c *Cache) Draw(ctx context.Context, b *model.Block, files map[string][]byte, fonts Fonts, room Room) *Drawn {
	if c == nil {
		return Draw(ctx, b, files, fonts, room)
	}
	k := drawKey{b, room.W, room.H}
	c.mu.Lock()
	d, ok := c.drawn[k]
	c.mu.Unlock()
	if ok {
		return d
	}
	d = Draw(ctx, b, files, fonts, room)
	c.mu.Lock()
	if c.drawn == nil {
		c.drawn = map[drawKey]*Drawn{}
	}
	c.drawn[k] = d
	c.mu.Unlock()
	return d
}

// Ask is what a diagram block needs of a column w points wide
// (inqwire.Ask, the column's width as the target, its size class and
// settings as Draw gives them), once a block and width.
func (c *Cache) Ask(ctx context.Context, b *model.Block, files map[string][]byte, fonts Fonts, w float64) (*inqwire.Needs, error) {
	k := askKey{b, w}
	if c != nil {
		c.mu.Lock()
		a, ok := c.needs[k]
		c.mu.Unlock()
		if ok {
			return a.n, a.err
		}
	}
	n, err := Ask(ctx, b, files, fonts, w)
	if c != nil {
		c.mu.Lock()
		if c.needs == nil {
			c.needs = map[askKey]asked{}
		}
		c.needs[k] = asked{n, err}
		c.mu.Unlock()
	}
	return n, err
}

// Ask is what a diagram block needs of a column w points wide:
// inqwire.Ask with the column's width as the target (its width= share
// of it when it sets one), in its size class, with its settings.
func Ask(ctx context.Context, b *model.Block, files map[string][]byte, fonts Fonts, w float64) (*inqwire.Needs, error) {
	src, err := SourceOf(b, files)
	if err != nil {
		return nil, err
	}
	set, err := SettingsOf(b)
	if err != nil {
		return nil, err
	}
	if set.Width != "" {
		if asked, err := widthOf(set.Width, w); err == nil && asked < w {
			w = asked
		}
	}
	opt := options(src, set, fonts)
	opt.Target = scene.Target{Width: w, Class: set.Class}
	return inqwire.Ask(ctx, src.Data, opt)
}

// Settle negotiates a diagram's room with the document (the order is
// above) and draws it, through c.
func Settle(ctx context.Context, c *Cache, b *model.Block, files map[string][]byte, fonts Fonts, o Offer) Settled {
	st := settler{ctx: ctx, c: c, b: b, files: files, fonts: fonts, o: o}
	set, err := SettingsOf(b)
	switch {
	case err != nil:
		return st.place(st.draw(o.Room), Placement{})
	case o.Fresh > 0: // the text's flow, below the top of its column
		return st.flow(set)
	case o.Grow != Room{} && set.Fit != FitFrame: // a frame that may grow
		return st.frame(set)
	}
	// at the top of its column, moved there, grown, or fixed: drawn for
	// the room it has
	p := Placement{}
	d := st.draw(o.Room)
	switch {
	case set.Fit == FitFrame:
	case o.Grown != (Room{}):
		p.Need = st.need(o.Grown.W) // (asked of the frame's width before it grew)
		p.Limit = p.Need != nil && !fits(*p.Need, o.Room)
	case o.From > 0 || d.Err == nil && !d.given(): // moved, or giving where nothing more can be given
		p.Need = st.need(o.Room.W)
	}
	return st.place(d, p)
}

// settler is one negotiation.
type settler struct {
	ctx   context.Context
	c     *Cache
	b     *model.Block
	files map[string][]byte
	fonts Fonts
	o     Offer
}

func (st settler) draw(r Room) *Drawn { return st.c.Draw(st.ctx, st.b, st.files, st.fonts, r) }

// need is what the diagram needs of a column w wide with nothing given;
// nil when InqWire cannot say.
func (st settler) need(w float64) *inqwire.Need {
	n, err := st.c.Ask(st.ctx, st.b, st.files, st.fonts, w)
	if err != nil || len(n.Steps) == 0 {
		return nil
	}
	s := n.Steps[0]
	return &s
}

// place is the drawing to print, a copy carrying its placement.
func (st settler) place(d *Drawn, p Placement) Settled {
	cp := *d
	p.Page = st.o.Page
	if p.From == 0 {
		p.From, p.Left = st.o.From, st.o.Left
	}
	if p.Grown == (Room{}) {
		p.Grown = st.o.Grown
	}
	cp.Placed = p
	return Settled{Drawn: &cp}
}

// flow settles a diagram in the text's flow below the top of its
// column: it stays when what is left holds it as a fresh column draws
// it, or holds what it needs with nothing given (it is then fitted to
// what is left); else it moves on.
func (st settler) flow(set Settings) Settled {
	o := st.o
	if o.Room.H < 1 { // nothing left here (a room of no height is any height)
		return Settled{Next: true}
	}
	d := st.draw(Room{W: o.Room.W, H: o.Fresh})
	if d.Err != nil || d.H <= o.Room.H+0.01 { // (the typesetter's own tolerance)
		p := Placement{}
		if d.Err == nil && set.Fit != FitFrame && !d.given() { // gives as a fresh column would: say what it needs
			p.Need = st.need(o.Room.W)
		}
		return st.place(d, p)
	}
	if set.Fit == FitWidth {
		if n := st.need(o.Room.W); n != nil && fits(*n, o.Room) {
			// what InqWire promised, held to: drawn there it must give
			// nothing and fit, else the document gives more room
			if l := st.draw(o.Room); l.Err == nil && l.given() && l.H <= o.Room.H+0.01 {
				return st.place(l, Placement{Need: n, FittedLeft: true})
			}
		}
	}
	return Settled{Next: true}
}

// frame settles a diagram in a frame that may grow: as it is when it
// gives nothing there, else grown toward the first give step its page
// allows it to reach with fewer steps given (toward what it needs with
// nothing given, as far as the page allows, when no step fits even
// there).
func (st settler) frame(set Settings) Settled {
	o := st.o
	d := st.draw(o.Room)
	if d.Err != nil || d.given() && d.wide <= o.Room.W+0.5 && (o.Room.H <= 0 || d.tall <= o.Room.H+0.5) {
		return st.place(d, Placement{})
	}
	var steps []inqwire.Need
	if set.Fit == FitContent { // its own size is what it needs
		steps = []inqwire.Need{{Width: d.wide, Height: d.tall, Font: d.Result.Size.Font, Found: true}}
	} else if n, err := st.c.Ask(st.ctx, st.b, st.files, st.fonts, o.Room.W); err == nil {
		steps = n.Steps
	}
	if len(steps) == 0 {
		return st.place(d, Placement{})
	}
	here, there := reach(steps, o.Room), reach(steps, o.Grow)
	if there < here || there == len(steps) && here == there {
		s := steps[0]
		if there < len(steps) {
			s = steps[there]
		}
		g := Room{W: min(max(o.Room.W, s.Width), o.Grow.W), H: min(max(o.Room.H, s.Height), o.Grow.H)}
		if g.W > o.Room.W+0.5 || g.H > o.Room.H+0.5 {
			return Settled{Grow: g}
		}
	}
	return st.place(d, Placement{Need: &steps[0]})
}

// fits reports whether a need fits a room (a room of no height holds
// any height).
func fits(n inqwire.Need, r Room) bool {
	return n.Found && n.Width <= r.W+0.5 && (r.H <= 0 || n.Height <= r.H+0.5)
}

// reach is how many give steps a drawing must take to fit a room: the
// index of the first need that fits it, len(steps) for none.
func reach(steps []inqwire.Need, r Room) int {
	for i, s := range steps {
		if fits(s, r) {
			return i
		}
	}
	return len(steps)
}
