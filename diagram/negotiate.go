package diagram

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/LaPingvino/inqwire"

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
		switch {
		case n.AtTarget: // (InqWire's NotBelow: a frame it fits in, not the smallest)
			parts = append(parts, fmt.Sprintf("it gives nothing in %s × %s pt (%s pt type)", num(n.Width), num(n.Height), num(n.Font)))
		case n.Found:
			parts = append(parts, fmt.Sprintf("it needs %s × %s pt with nothing given (%s pt type)", num(n.Width), num(n.Height), num(n.Font)))
		default:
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

// free reports whether a drawing fitted to its width is the one a free
// height makes: its height cap did not bind (capBound), and neither
// InqWire nor the document shrank it.
func (d *Drawn) free() bool {
	f := d.Result.Fit
	return f == nil || !d.capBound() && (f.HostScale <= 0 || f.HostScale >= 0.9999)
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
// takes seconds to lay out, and Ask draws it at several widths. A
// drawing or answer being made is waited for, never made twice; Ahead
// makes them before they are asked for. Its zero value is ready; a nil
// Cache keeps nothing.
type Cache struct {
	mu    sync.Mutex
	drawn map[drawKey]*cached[*Drawn]
	needs map[askKey]*cached[asked]
	// ahead: Ahead has started (once a cache); stop ends what it has
	// not begun, cancel what it is making
	ahead  bool
	stop   chan struct{}
	cancel context.CancelFunc
}

type drawKey struct {
	b    *model.Block
	w, h float64
}

type askKey struct {
	b        *model.Block
	w, h     float64
	notBelow bool
}

type asked struct {
	n     *inqwire.Needs
	err   error
	stamp stamp
}

// cached is a value being made or made: done is closed when v is set.
type cached[T any] struct {
	done chan struct{}
	v    T
}

// once is m[k]'s value, made by make if no one has made or is making
// it (the others wait for that one). A value made by a call that was
// cancelled (Stop) is not kept: whoever waited for it makes it again;
// one made of other files than the caller's (fresh false: a spec, sheet
// or data file changed since) is made again and replaces it.
func once[K comparable, T any](c *Cache, m *map[K]*cached[T], k K, make func() T, cancelled, fresh func(T) bool) T {
	for {
		c.mu.Lock()
		if *m == nil {
			*m = map[K]*cached[T]{}
		}
		e, ok := (*m)[k]
		if !ok {
			e = &cached[T]{done: make0()}
			(*m)[k] = e
		}
		c.mu.Unlock()
		if ok {
			<-e.done
			if cancelled(e.v) {
				continue
			}
			if !fresh(e.v) {
				c.mu.Lock()
				if (*m)[k] == e {
					delete(*m, k)
				}
				c.mu.Unlock()
				continue
			}
			return e.v
		}
		e.v = make()
		if cancelled(e.v) {
			c.mu.Lock()
			delete(*m, k)
			c.mu.Unlock()
		}
		close(e.done)
		return e.v
	}
}

func make0() chan struct{} { return make(chan struct{}) }

// Draw is Draw, once a block and room.
func (c *Cache) Draw(ctx context.Context, b *model.Block, doc Doc, room Room) *Drawn {
	if c == nil {
		return Draw(ctx, b, doc, room)
	}
	return c.draw(ctx, b, b, doc, room)
}

// draw is Draw of b kept as key's (Ahead draws a copy of the block).
func (c *Cache) draw(ctx context.Context, key, b *model.Block, doc Doc, room Room) *Drawn {
	return once(c, &c.drawn, drawKey{key, room.W, room.H}, func() *Drawn { return Draw(ctx, b, doc, room) },
		func(d *Drawn) bool { return errors.Is(d.Err, context.Canceled) },
		func(d *Drawn) bool { return d.stamp.fresh(b, doc) })
}

// Ask is what a diagram block needs of a column room (inqwire.Ask, the
// target Draw gives it there: the column's width, its height the most a
// width fit prints, its size class and settings), once a block, room
// and notBelow (InqWire's AskOptions.NotBelow: a step that fits there
// is answered with that drawing, not searched below it). A drawing of
// the block already made that InqWire can take is its prior (prior: it
// draws that width no more); the search takes InqWire's workers.
func (c *Cache) Ask(ctx context.Context, b *model.Block, doc Doc, room Room, notBelow bool) (*inqwire.Needs, error) {
	if c == nil {
		return Ask(ctx, b, doc, room, inqwire.AskOptions{NotBelow: notBelow})
	}
	return c.ask(ctx, b, b, doc, room, notBelow)
}

// ask is Ask of b kept as key's.
func (c *Cache) ask(ctx context.Context, key, b *model.Block, doc Doc, room Room, notBelow bool) (*inqwire.Needs, error) {
	a := once(c, &c.needs, askKey{key, room.W, room.H, notBelow}, func() asked {
		return ask(ctx, b, doc, room, inqwire.AskOptions{Prior: c.prior(b, key, doc, room), NotBelow: notBelow})
	}, func(a asked) bool { return errors.Is(a.err, context.Canceled) },
		func(a asked) bool { return a.stamp.fresh(b, doc) })
	return a.n, a.err
}

// prior is a drawing of key's that InqWire can take as Ask's prior for
// room: the one made for that room, else one made for a room as wide
// whose height cap did not bind (not narrowed, not shrunk, printing
// within room's height: the drawing a free height makes, which InqWire
// takes under any cap it fits); nil for none made yet. Drawings of
// that kind at one width are the same drawing, so which is taken does
// not change the answer. Only a drawing of b's files as doc has them is
// taken (InqWire's Prior knows the spec's bytes, not the files it read).
func (c *Cache) prior(b, key *model.Block, doc Doc, room Room) *inqwire.Result {
	c.mu.Lock()
	defer c.mu.Unlock()
	made := func(e *cached[*Drawn]) *Drawn {
		select {
		case <-e.done:
			if e.v.Err == nil && e.v.Result != nil && e.v.stamp.fresh(b, doc) {
				return e.v
			}
		default:
		}
		return nil
	}
	if e, ok := c.drawn[drawKey{key, room.W, room.H}]; ok {
		if d := made(e); d != nil {
			return d.Result
		}
	}
	for k, e := range c.drawn {
		if k.b != key || k.w != room.W {
			continue
		}
		if d := made(e); d != nil && d.free() && (room.H <= 0 || d.tall <= room.H+0.01) {
			return d.Result
		}
	}
	return nil
}

// Ahead starts, once a cache, what the laying out of a document's flow
// will most likely ask of its diagrams (docs/DIAGRAMS.md, "Cost"): each
// diagram block's drawing for a fresh column (room) and, with needs, for
// one that gives way there, what it needs of the column's width; in the
// document's order, on up to workers goroutines (0 or 1: none), each Ask
// on InqWire's own workers, as one the laying out makes (the laying out
// waits longest for an Ask). Each is what Draw and Ask would make when
// asked, so the outcome is the same, sooner (InqWire takes Graphviz one
// call at a time itself). Stop ends what has not begun and
// cancels what it is making.
func (c *Cache) Ahead(ctx context.Context, blocks []*model.Block, doc Doc, room Room, needs bool, workers int) {
	if c == nil || workers < 2 {
		return
	}
	c.mu.Lock()
	if c.ahead {
		c.mu.Unlock()
		return
	}
	c.ahead = true
	if c.stop == nil {
		c.stop = make(chan struct{})
	}
	stop := c.stop
	ctx, c.cancel = context.WithCancel(ctx)
	select {
	case <-stop: // stopped before it began
		c.cancel()
	default:
	}
	c.mu.Unlock()
	// what the goroutines read is theirs: the caller may change its
	// bundle once the render is done, while one is still drawing
	doc.Files = maps.Clone(doc.Files)
	type job struct{ key, b *model.Block }
	var todo []job
	for _, b := range blocks {
		if b.Kind == model.Diagram {
			todo = append(todo, job{b, copyBlock(b)})
		}
	}
	var jobs []func()
	for _, m := range todo {
		// a map that gives in a fresh column is asked what it needs
		// there (Settle asks that of every diagram that gives)
		jobs = append(jobs, func() {
			if d := c.draw(ctx, m.key, m.b, doc, room); needs && d.Err == nil && !d.given() {
				_, _ = c.ask(ctx, m.key, m.b, doc, room, false)
			}
		})
	}
	queue := make(chan func())
	go func() {
		defer close(queue)
		for _, j := range jobs {
			select {
			case queue <- j:
			case <-stop:
				return
			}
		}
	}()
	for range min(workers, len(jobs)) {
		go func() {
			for j := range queue {
				j()
			}
		}()
	}
}

// Stop ends what Ahead has not begun and cancels what it is making
// (InqWire stops a drawing or an Ask with its context); a laying out
// that asks for one later makes it then.
func (c *Cache) Stop() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stop == nil {
		c.stop = make(chan struct{})
	}
	select {
	case <-c.stop:
	default:
		close(c.stop)
	}
	if c.cancel != nil {
		c.cancel()
	}
}

// copyBlock is a diagram block as Draw reads it, sharing nothing that
// may change: its attributes, language and text.
func copyBlock(b *model.Block) *model.Block {
	return &model.Block{Kind: b.Kind, Lang: b.Lang, Text: b.Text, Attr: model.Attr{ID: b.Attr.ID,
		Classes: slices.Clone(b.Attr.Classes), KV: slices.Clone(b.Attr.KV)}}
}

// Ask is what a diagram block needs of a column room: inqwire.Ask with
// the target Draw gives it there (its width= share of the column's
// width when it sets one; under a width fit the room's height as the
// most it prints; its size class), with its settings and sheet; ao
// tunes the search (Prior: a Result of Draw for the same target, which
// InqWire ignores when it is not; NotBelow).
func Ask(ctx context.Context, b *model.Block, doc Doc, room Room, ao inqwire.AskOptions) (*inqwire.Needs, error) {
	a := ask(ctx, b, doc, room, ao)
	return a.n, a.err
}

// ask is Ask, with the stamp of what it read.
func ask(ctx context.Context, b *model.Block, doc Doc, room Room, ao inqwire.AskOptions) (a asked) {
	rec := &reads{}
	defer func() { a.stamp = rec.stamp(b, doc) }()
	p, err := prepare(ctx, b, doc, rec)
	if err != nil {
		return asked{err: err}
	}
	var d Drawn
	d.target(p.set, room)
	opt := p.opt
	opt.Target, opt.Ask = d.Target, ao
	n, err := inqwire.Ask(ctx, p.src.Data, opt)
	return asked{n: n, err: rec.noFile(err)}
}

// Settle negotiates a diagram's room with the document (the order is
// above) and draws it, through c.
func Settle(ctx context.Context, c *Cache, b *model.Block, doc Doc, o Offer) Settled {
	st := settler{ctx: ctx, c: c, b: b, doc: doc, o: o}
	pl, err := prepare(ctx, b, doc, nil)
	var set Settings
	if pl != nil {
		set = pl.set
	}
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
		p.Need = st.need(Room{W: o.Grown.W}, false) // (asked as the frame was before it grew: frame)
		p.Limit = p.Need != nil && !fits(*p.Need, o.Room)
	case d.Err == nil && !d.given(): // giving where nothing more can be given (moved here or not)
		p.Need = st.need(o.Room, false)
	case d.Err == nil && o.From > 0:
		// moved, giving nothing: what it needs is said at no cost (a map
		// is answered from its drawing, InqWire's NotBelow)
		p.Need = st.need(o.Room, true)
	}
	return st.place(d, p)
}

// settler is one negotiation.
type settler struct {
	ctx context.Context
	c   *Cache
	b   *model.Block
	doc Doc
	o   Offer
}

func (st settler) draw(r Room) *Drawn { return st.c.Draw(st.ctx, st.b, st.doc, r) }

// need is what the diagram needs of a column r with nothing given (with
// notBelow, a frame it fits in when its drawing there gives nothing);
// nil when InqWire cannot say.
func (st settler) need(r Room, notBelow bool) *inqwire.Need {
	n, err := st.c.Ask(st.ctx, st.b, st.doc, r, notBelow)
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
	fresh := Room{W: o.Room.W, H: o.Fresh}
	d := st.draw(fresh)
	if d.Err != nil || d.H <= o.Room.H+0.01 { // (the typesetter's own tolerance)
		p := Placement{}
		if d.Err == nil && set.Fit != FitFrame && !d.given() { // gives as a fresh column would: say what it needs there
			p.Need = st.need(fresh, false)
		}
		return st.place(d, p)
	}
	if set.Fit == FitWidth && d.given() {
		// drawn there it must give nothing and fit, and InqWire must say
		// it needs no more than that; the drawing is made first, as it
		// costs a drawing (a search of a few under its cap) and the
		// answer more (InqWire takes the drawing as its prior, and
		// NotBelow answers one that fits from it). One that gives in a
		// fresh column is not tried: in less height it is narrower, and
		// gives at least as much.
		if l := st.draw(o.Room); l.Err == nil && l.given() && l.H <= o.Room.H+0.01 {
			if n := st.need(o.Room, true); n != nil && fits(*n, o.Room) {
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
	} else if n, err := st.c.Ask(st.ctx, st.b, st.doc, Room{W: o.Room.W}, false); err == nil {
		// asked of its width alone: the frame's height is what is
		// negotiated, and capped by it InqWire would answer for the
		// frame's shape (a diagram laid out across to fit 40 pt)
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
