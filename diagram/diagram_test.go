package diagram

import (
	"bytes"
	"context"
	"os"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LaPingvino/inqwire"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/text"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/metafile"
	"github.com/LaPingvino/inquire/model"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestDrawFixtures(t *testing.T) {
	for _, c := range []struct {
		name string
		b    *model.Block
	}{
		{"map", &model.Block{Kind: model.Diagram, Attr: model.Attr{ID: "harbour", KV: []model.KV{{Key: "spec", Value: "maps/harbour.toml"}}}}},
		{"dot", &model.Block{Kind: model.Diagram, Lang: "dot", Text: string(fixture(t, "flow.dot"))}},
	} {
		t.Run(c.name, func(t *testing.T) {
			files := map[string][]byte{"maps/harbour.toml": fixture(t, "harbour.toml")}
			start := time.Now()
			d := Draw(context.Background(), c.b, Doc{Files: files}, Room{W: 300, H: 600})
			if d.Err != nil {
				t.Fatal(d.Err)
			}
			t.Logf("%s in %v: %s", c.name, time.Since(start), d.FitNote())
			if d.W <= 0 || d.W > 300.01 || d.H <= 0 {
				t.Errorf("printed %v × %v", d.W, d.H)
			}
			v, err := metafile.DecodeSVG(d.SVG)
			if err != nil {
				t.Fatal(err)
			}
			if len(v.Unsupported) > 0 {
				t.Errorf("not drawn: %v", v.Unsupported)
			}
			k, ok := Extract(d.SVG)
			b, file, spec := k.Block, k.File, k.Spec
			if !ok || b.ID() != c.b.ID() || b.Text != c.b.Text || (file != "") != c.b.DiagramFromFile() {
				t.Errorf("kept %+v %q", b, file)
			}
			if file != "" && string(spec) != string(files[file]) {
				t.Error("the spec file is not kept whole")
			}
		})
	}
}

// A picture read from another file whose kept spec names a layer, or a
// place outside the bundle, is left a picture.
func TestRestoreRefusesLayers(t *testing.T) {
	for _, name := range []string{"styles.toml", "../x.toml", "content.dj", "maps/ok.toml"} {
		b := &model.Block{Kind: model.Diagram, Attr: model.Attr{KV: []model.KV{{Key: "spec", Value: name}}}}
		svg := Embed([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"></svg>`), b, Source{File: name, Data: []byte("[map]\n")}, "", nil, nil)
		bd := &bundle.Bundle{Doc: &model.Doc{Blocks: []*model.Block{{Kind: model.Para, Inlines: []model.Inline{{Kind: model.Image, URL: "a.svg"}}}}},
			Files: map[string][]byte{"a.svg": svg}}
		n := Restore(bd)
		if want := map[bool]int{true: 1, false: 0}[name == "maps/ok.toml"]; n != want {
			t.Errorf("%s: %d restored, want %d", name, n, want)
		}
	}
}

func dotBlock(text string, kv ...model.KV) *model.Block {
	return &model.Block{Kind: model.Diagram, Lang: "dot", Text: text, Attr: model.Attr{KV: kv}}
}

// The SVG's root is the printed size InqWire reports (its margin
// included), not the canvas times the scale again.
func TestDrawPrintSize(t *testing.T) {
	b := dotBlock(string(fixture(t, "flow.dot")), model.KV{Key: "width", Value: "60%"})
	d := Draw(context.Background(), b, Doc{}, Room{W: 300, H: 600})
	if d.Err != nil {
		t.Fatal(d.Err)
	}
	sz := d.Result.Size
	if sz.Scale > 0.999 && sz.Scale < 1.001 {
		t.Fatalf("scale %v: the test needs a scaled diagram", sz.Scale)
	}
	if d.W != sz.PrintWidth || d.H != sz.PrintHeight {
		t.Errorf("printed %v × %v, InqWire's print size %v × %v", d.W, d.H, sz.PrintWidth, sz.PrintHeight)
	}
	v, err := metafile.DecodeSVG(d.SVG)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := v.W, v.H; w < d.W-0.02 || w > d.W+0.02 || h < d.H-0.02 || h > d.H+0.02 {
		t.Errorf("the SVG is %v × %v pt, printed %v × %v", w, h, d.W, d.H)
	}
}

// margin= is InqWire's fit.margin (0 allowed), reflow=false its
// fit.reflow = 0; a diagram kept at its own size has fit.grow = 1.
func TestDrawAttributes(t *testing.T) {
	chain := "digraph { rankdir=LR; a -> b -> c -> d -> e -> f -> g -> h -> i -> j -> k -> l }"
	ctx := context.Background()
	for _, c := range []struct {
		kv     []model.KV
		margin float64
		reflow bool
	}{
		{nil, 4, true},
		{[]model.KV{{Key: "margin", Value: "0"}}, 0, true},
		{[]model.KV{{Key: "margin", Value: "10pt"}, {Key: "reflow", Value: "false"}}, 10, false},
	} {
		d := Draw(ctx, dotBlock(chain, c.kv...), Doc{}, Room{W: 200, H: 600})
		if d.Err != nil {
			t.Fatal(d.Err)
		}
		s := d.Result.Scene
		if m := s.Knob(scene.KnobMargin); m != c.margin {
			t.Errorf("%v: margin %v, want %v", c.kv, m, c.margin)
		}
		if got := d.Result.Fit.Reflow != ""; got != c.reflow {
			t.Errorf("%v: reflowed %q, want %v", c.kv, d.Result.Fit.Reflow, c.reflow)
		}
		if g := s.Knob(scene.KnobGrow); g != 1 {
			t.Errorf("%v: fit.grow %v, want 1 (its own size)", c.kv, g)
		}
	}
	d := Draw(ctx, dotBlock(chain, model.KV{Key: "width", Value: "100%"}), Doc{}, Room{W: 200, H: 600})
	if g := d.Result.Scene.Knob(scene.KnobGrow); g == 1 {
		t.Error("width= asked for the column, yet it is kept at its own size")
	}
	if _, err := SettingsOf(dotBlock(chain, model.KV{Key: "reflow", Value: "maybe"})); err == nil {
		t.Error("reflow=maybe read")
	}
	if _, err := SettingsOf(dotBlock(chain, model.KV{Key: "margin", Value: "-2pt"})); err == nil {
		t.Error("margin=-2pt read")
	}
}

// The fit note says InqWire's report once (its print size, its host
// scale) and the frame; a drawing shrunk to its room says the shrink.
func TestFitNote(t *testing.T) {
	b := &model.Block{Kind: model.Diagram, Lang: "inqwire", Text: "[map]\nwidth = 900\nheight = 300\n[station.a]\nname = \"Alpha\"\n" +
		"at = [9.70, 47.55]\n[station.b]\nname = \"Beta\"\nat = [9.80, 47.56]\n[line.r]\nname = \"Red\"\ncolour = \"#E2001A\"\n" +
		"stations = [\"a\", \"b\"]\n", Attr: model.Attr{KV: []model.KV{{Key: "fit", Value: "content"}}}}
	d := Draw(context.Background(), b, Doc{}, Room{W: 450, H: 600})
	if d.Err != nil {
		t.Fatal(d.Err)
	}
	note := d.FitNote()
	for _, want := range []string{"the host scaled it by 0.5", "prints 450 × 150 pt", "frame: 450 pt wide, as given"} {
		if !strings.Contains(note, want) {
			t.Errorf("no %q in %q", want, note)
		}
	}
	if n := strings.Count(note, "prints"); n != 1 {
		t.Errorf("the print size said %d times: %q", n, note)
	}
}

// Settle gives room in its order: what is left where it stands, a
// frame grown, the next column or page; a box fixed by fit=frame takes
// what it is given. The outcome is in the note, success included.
func TestSettle(t *testing.T) {
	ctx := context.Background()
	chain := "digraph { a -> b -> c -> d -> e -> f }"
	c := &Cache{}
	b := dotBlock(chain)
	settle := func(b *model.Block, o Offer) Settled { return Settle(ctx, c, b, Doc{}, o) }
	// room enough where it stands
	s := settle(b, Offer{Room: Room{W: 240, H: 500}, Fresh: 600, Page: 3})
	if s.Drawn == nil || !strings.Contains(s.Drawn.FitNote(), "placed: fitted exactly (page 3)") {
		t.Fatalf("room enough: %+v", s)
	}
	// too little left: moves; asked again there, it says so, and what
	// it needs (a map giving nothing there, that it gives nothing in
	// the frame it has: TestSettleMovedMap)
	if s = settle(b, Offer{Room: Room{W: 240, H: 40}, Fresh: 600, Page: 3}); !s.Next {
		t.Fatalf("40 pt left: %+v", s)
	}
	s = settle(b, Offer{Room: Room{W: 240, H: 600}, Page: 4, From: 3, Left: 40})
	if s.Drawn == nil || !strings.Contains(s.Drawn.FitNote(), "placed: moved to page 4 (40 pt were left on page 3); it needs ") {
		t.Fatalf("moved: %+v", s.Drawn.FitNote())
	}
	m := mapBlock(string(fixture(t, "harbour.toml")))
	s = settle(m, Offer{Room: Room{W: 300, H: 600}, Page: 4, From: 3, Left: 40})
	if s.Drawn == nil || !s.Drawn.given() || !strings.HasSuffix(s.Drawn.FitNote(), "placed: moved to page 4 (40 pt were left on page 3); it gives nothing in 300 × 225 pt (7 pt type)") {
		t.Fatalf("moved map: %+v", s.Drawn.FitNote())
	}
	// in a frame that may grow: it asks for what it needs
	s = settle(b, Offer{Room: Room{W: 240, H: 40}, Grow: Room{W: 240, H: 600}, Page: 1})
	if s.Grow.H <= 40 || s.Grow.H > 600 {
		t.Fatalf("frame: %+v", s)
	}
	g := settle(b, Offer{Room: s.Grow, Page: 1, Grown: Room{W: 240, H: 40}})
	if n := g.Drawn.FitNote(); !strings.Contains(n, "placed: frame grown from 240 × 40 to 240 × ") || strings.Contains(n, "as far as") {
		t.Errorf("grown: %s", n)
	}
	// a page with less room than it needs: grown as far as it allows
	s = settle(b, Offer{Room: Room{W: 240, H: 40}, Grow: Room{W: 240, H: 80}, Page: 1})
	if s.Grow.H != 80 {
		t.Fatalf("limited frame: %+v", s)
	}
	if n := settle(b, Offer{Room: s.Grow, Page: 1, Grown: Room{W: 240, H: 40}}).Drawn.FitNote(); !strings.Contains(n, "as far as its page allows") {
		t.Errorf("limited: %s", n)
	}
	// fit=frame: its box, never grown
	fixed := dotBlock(chain, model.KV{Key: "fit", Value: "frame"})
	if s = settle(fixed, Offer{Room: Room{W: 240, H: 40}, Grow: Room{W: 240, H: 600}, Page: 1}); s.Drawn == nil || s.Grow != (Room{}) {
		t.Errorf("fit=frame grown: %+v", s)
	}
	if len(c.needs) != 3 {
		// the chain moved (its room), the chain in frames (its width
		// alone, once for both frames and their growth), the map moved
		t.Errorf("asked %d times, want 3", len(c.needs))
	}
}

// In the flow, a map that gives in a fresh column is not drawn for the
// less that is left (narrower under its cap, it gives at least as
// much): it moves on, drawn once.
func TestFlowGivingMovesOn(t *testing.T) {
	ctx := context.Background()
	c := &Cache{}
	m := mapBlock(string(fixture(t, "harbour.toml")), kv("size", "pocket"))
	fresh := Room{W: 90, H: 600}
	d := c.Draw(ctx, m, Doc{}, fresh)
	if d.Err != nil || d.given() {
		t.Fatalf("drawn: %v; gives nothing at %v pt wide: %s", d.Err, fresh.W, d.FitNote())
	}
	s := Settle(ctx, c, m, Doc{}, Offer{Room: Room{W: fresh.W, H: d.H / 2}, Fresh: fresh.H, Page: 1})
	if !s.Next {
		t.Errorf("not moved on: %+v", s)
	}
	if len(c.drawn) != 1 {
		t.Errorf("drawn for %d rooms, want the fresh column's alone", len(c.drawn))
	}
}

// A map moved on that gives nothing where it lands is asked what it
// needs at no cost: InqWire answers from the drawing (NotBelow, the
// drawing as its prior), measuring nothing more.
func TestSettleMovedMap(t *testing.T) {
	ctx := context.Background()
	var n atomic.Int64
	was := newMeasurer
	newMeasurer = func(fonts metafile.Fonts, family string) text.Measurer {
		return countingMeasurer{was(fonts, family), &n}
	}
	defer func() { newMeasurer = was }()
	c := &Cache{}
	m := mapBlock(string(fixture(t, "harbour.toml")))
	room := Room{W: 300, H: 600}
	if d := c.Draw(ctx, m, Doc{}, room); d.Err != nil || !d.given() {
		t.Fatalf("drawn: %v, gives", d.Err)
	}
	n.Store(0)
	s := Settle(ctx, c, m, Doc{}, Offer{Room: room, Page: 4, From: 3, Left: 40})
	if s.Drawn == nil || s.Drawn.Placed.Need == nil || !s.Drawn.Placed.Need.AtTarget {
		t.Fatalf("moved map: %+v", s.Drawn.Placed)
	}
	if got := n.Load(); got != 0 {
		t.Errorf("measured %d times asking what it needs, want none", got)
	}
}

// reduce= is InqWire's graph.reduce: always leaves out the edge a
// longer path implies (said: edges_omitted), never keeps it, over its
// sheet's; a word that is neither does not read.
func TestDrawReduce(t *testing.T) {
	src := "digraph { a -> b -> c; a -> c }"
	omitted := func(mode string) int {
		d := Draw(context.Background(), dotBlock(src, kv("reduce", mode)), Doc{}, Room{W: 300, H: 300})
		if d.Err != nil {
			t.Fatal(d.Err)
		}
		said := false
		for _, p := range d.Result.Problems {
			said = said || p.Code == "edges_omitted"
		}
		if said != (len(d.Result.Scene.Omitted) > 0) {
			t.Errorf("%s: %d omitted, said %v", mode, len(d.Result.Scene.Omitted), said)
		}
		return len(d.Result.Scene.Omitted)
	}
	if a, n := omitted("always"), omitted("never"); a != 1 || n != 0 {
		t.Errorf("omitted %d always, %d never: want 1, 0", a, n)
	}
	// the block's wins over its sheet's (dependencies: always)
	d := Draw(context.Background(), dotBlock(src, kv("reduce", "never"), kv("style", "dependencies")), Doc{}, Room{W: 300, H: 300})
	if d.Err != nil || d.Sheet.Name != "dependencies" || len(d.Result.Scene.Omitted) != 0 {
		t.Errorf("reduce=never in dependencies: %v, sheet %q, %d omitted", d.Err, d.Sheet.Name, len(d.Result.Scene.Omitted))
	}
	if _, err := SettingsOf(dotBlock(src, kv("reduce", "sometimes"))); err == nil || !strings.Contains(err.Error(), "reduce") {
		t.Errorf("reduce=sometimes: %v", err)
	}
}

// A diagram smaller than its column at its own size stays so: scale 1,
// held at its grow limit (fit.grow = 1), said in the note.
func TestDrawOwnSize(t *testing.T) {
	b := dotBlock("digraph { node [fontsize=8]; a -> b -> c }")
	d := Draw(context.Background(), b, Doc{}, Room{W: 450, H: 600})
	if d.Err != nil {
		t.Fatal(d.Err)
	}
	f := d.Result.Fit
	if f.Scale < 0.999 || f.Scale > 1.001 || f.Held != "grow" || !strings.Contains(d.FitNote(), "held at its grow limit") {
		t.Errorf("scale %v, held %q: %s", f.Scale, f.Held, d.FitNote())
	}
}

// margin=, reflow= and reduce= are kept in the SVG with the spec (Principle 7):
// read back, the block has them.
func TestEmbedKeepsFitAttributes(t *testing.T) {
	b := dotBlock("digraph { a -> b }", model.KV{Key: "margin", Value: "0"}, model.KV{Key: "reflow", Value: "false"}, kv("reduce", "never"))
	d := Draw(context.Background(), b, Doc{}, Room{W: 300, H: 300})
	if d.Err != nil {
		t.Fatal(d.Err)
	}
	k, ok := Extract(d.SVG)
	got := k.Block
	if !ok || got.Attr.Get("margin") != "0" || got.Attr.Get("reflow") != "false" || got.Attr.Get("reduce") != "never" {
		t.Errorf("read back %+v", got)
	}
}

// The house font reaches every text of a drawing that names none: node
// names, edge labels, group titles.
func TestDrawHouseFont(t *testing.T) {
	b := dotBlock(`digraph { subgraph cluster_x { label="Group"; a -> b [label="edge"] } b -> c }`)
	d := Draw(context.Background(), b, Doc{Family: "House Face, serif"}, Room{W: 300, H: 300})
	if d.Err != nil {
		t.Fatal(d.Err)
	}
	fams := regexp.MustCompile(`font-family="([^"]*)"`).FindAllSubmatch(d.SVG, -1)
	if len(fams) == 0 {
		t.Fatal("no font-family in the SVG")
	}
	for _, f := range fams {
		if !strings.Contains(string(f[1]), "House Face") {
			t.Errorf("text in %q", f[1])
		}
	}
}

// Graphviz is InqWire's to lock: DOT diagrams drawn from many goroutines
// at once each draw as drawn alone.
func TestDrawDOTConcurrent(t *testing.T) {
	ctx := context.Background()
	b := dotBlock(string(fixture(t, "flow.dot")))
	want := Draw(ctx, b, Doc{}, Room{W: 300, H: 600})
	if want.Err != nil {
		t.Fatal(want.Err)
	}
	got := make([]*Drawn, 8)
	var wg sync.WaitGroup
	for i := range got {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got[i] = Draw(ctx, b, Doc{}, Room{W: 300, H: 600})
		}()
	}
	wg.Wait()
	for i, d := range got {
		if d.Err != nil || !bytes.Equal(d.SVG, want.SVG) {
			t.Errorf("drawing %d: %v, drawn otherwise", i, d.Err)
		}
	}
}

// The measurer is measured from several goroutines at once (InqWire's
// Ask draws widths side by side): each answer is the one alone.
func TestMeasurerConcurrent(t *testing.T) {
	m := newMeasurer(nil, "sans-serif")
	f := text.Font{Family: "serif", Size: 9}
	want := m.Measure("Cais do Sodré", f)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 50 {
				if got := m.Measure("Cais do Sodré", f); got != want {
					t.Errorf("measured %+v, alone %+v", got, want)
					return
				}
			}
		}()
	}
	wg.Wait()
}

// countingMeasurer counts what it measures.
type countingMeasurer struct {
	text.Measurer
	n *atomic.Int64
}

func (c countingMeasurer) Measure(s string, f text.Font) text.Extent {
	c.n.Add(1)
	return c.Measurer.Measure(s, f)
}

// Ask takes a drawing Draw made as its prior, measuring less than
// without it, and answers the same: the one made for its room (capped
// and narrowed to the room's height too), or one made for a room as wide
// whose cap did not bind (a free height draws the same).
func TestAskPrior(t *testing.T) {
	ctx := context.Background()
	var n atomic.Int64
	was := newMeasurer
	newMeasurer = func(fonts metafile.Fonts, family string) text.Measurer {
		return countingMeasurer{was(fonts, family), &n}
	}
	defer func() { newMeasurer = was }()
	b := mapBlock(string(fixture(t, "harbour.toml")), kv("size", "pocket"))
	measured := func(c *Cache, drawn *Room, asked Room) (*inqwire.Needs, int64) {
		t.Helper()
		if drawn != nil {
			if d := c.Draw(ctx, b, Doc{}, *drawn); d.Err != nil {
				t.Fatal(d.Err)
			}
		}
		n.Store(0)
		needs, err := c.Ask(ctx, b, Doc{}, asked, false)
		if err != nil {
			t.Fatal(err)
		}
		return needs, n.Load()
	}
	for _, c := range []struct {
		name         string
		drawn, asked Room
		bound        string // how the cap bound it: "", narrowed, framed
	}{
		{"free, asked of another height", Room{W: 160, H: 900}, Room{W: 160}, ""},
		{"narrowed, asked of its room", Room{W: 160, H: 170}, Room{W: 160, H: 170}, "narrowed"},
		{"framed, asked of its room", Room{W: 160, H: 90}, Room{W: 160, H: 90}, "framed"},
	} {
		d := Draw(ctx, b, Doc{}, c.drawn)
		bound := ""
		switch f := d.Result.Fit; {
		case f.Narrowed > 0:
			bound = "narrowed"
		case f.Framed:
			bound = "framed"
		}
		if bound != c.bound || (bound != "") != d.capBound() {
			t.Fatalf("%s: the cap bound it as %q (capBound %v), want %q", c.name, bound, d.capBound(), c.bound)
		}
		cold, coldN := measured(&Cache{}, nil, c.asked)
		warm, warmN := measured(&Cache{}, &c.drawn, c.asked)
		if warmN >= coldN {
			t.Errorf("%s: measured %d times with the drawing as prior, %d without: not used", c.name, warmN, coldN)
		}
		if !reflect.DeepEqual(cold.Steps, warm.Steps) {
			t.Errorf("%s: needs with a prior %+v, without %+v", c.name, warm.Steps, cold.Steps)
		}
	}
}

// The block's fit= is InqWire's (Options.Fit) and the sheet is handed
// as it is: a diagram too tall for its column at its width is kept to
// the column's height, whether its width fit is the default, the
// block's or its sheet's (InqWire's height cap: a DOT diagram scaled
// into the width and that height, a map drawn narrower, its band kept,
// or framed at its width and that height when narrower would lose it);
// height= is the most it may take. Its fit stays a width fit.
func TestDrawTallWidthFit(t *testing.T) {
	ctx := context.Background()
	files := map[string][]byte{"width.toml": []byte("[style]\nname = \"w\"\n[style.fit]\nfit = \"width\"\n")}
	chain := "digraph { a -> b -> c -> d -> e -> f -> g -> h }"
	plain := kv("reflow", "false") // (laid out across, it would not be too tall)
	harbour := string(fixture(t, "harbour.toml"))
	for _, c := range []struct {
		name string
		b    *model.Block
		room Room
		most float64
		note string
	}{
		{"default", dotBlock(chain, plain), Room{W: 200, H: 120}, 120, "scaled into the 120 pt its column holds"},
		{"block", dotBlock(chain, plain, kv("fit", "width")), Room{W: 200, H: 120}, 120, "scaled into the 120 pt its column holds"},
		{"sheet", dotBlock(chain, plain, kv("style", "width.toml")), Room{W: 200, H: 120}, 120, "scaled into the 120 pt its column holds"},
		{"height=", dotBlock(chain, plain, kv("height", "90pt")), Room{W: 200, H: 600}, 90, "scaled into its height= of 90 pt"},
		{"map", mapBlock(harbour), Room{W: 300, H: 180}, 180, "narrowed to the 180 pt its column holds"},
		{"map height=", mapBlock(harbour, kv("height", "180pt")), Room{W: 300, H: 600}, 180, "narrowed to its height= of 180 pt"},
		// narrower would lose its legend's band: a frame of its width
		// and the cap's height, never narrowed under its type
		{"map framed", mapBlock(harbour), Room{W: 300, H: 140}, 140, "framed at the 140 pt its column holds, its width kept"},
		{"map framed height=", mapBlock(harbour, kv("height", "140pt")), Room{W: 300, H: 600}, 140, "framed at its height= of 140 pt, its width kept"},
	} {
		d := Draw(ctx, c.b, Doc{Files: files}, c.room)
		if d.Err != nil {
			t.Fatalf("%s: %v", c.name, d.Err)
		}
		if d.Target.Height != c.most || d.H > c.most+0.5 || d.Result.Sheet.Fit != FitWidth {
			t.Errorf("%s: target %+v, prints %v tall, fit %q: want at most %v pt, a width fit", c.name, d.Target, d.H, d.Result.Sheet.Fit, c.most)
		}
		if !strings.Contains(d.FitNote(), "frame: "+c.note) {
			t.Errorf("%s: %s", c.name, d.FitNote())
		}
		f := d.Result.Fit
		shrunk := f.HostScale != 0 && f.HostScale != 1
		switch framed := strings.Contains(c.name, "framed"); {
		case c.b.Lang != model.DiagramInqWire:
		case framed && (!f.Framed || f.Narrowed != 0 || d.W < 299.5 || f.FreeHeight <= c.most || shrunk):
			t.Errorf("%s: framed %v, narrowed from %v to %v pt wide, %v pt tall free, shrunk %v: want a frame of its width, not shrunk",
				c.name, f.Framed, f.Narrowed, d.W, f.FreeHeight, f.HostScale)
		case !framed && (f.Framed || f.Narrowed != 300 || d.W >= 300 || shrunk):
			t.Errorf("%s: narrowed from %v to %v pt wide, shrunk %v: want narrowed, not shrunk", c.name, f.Narrowed, d.W, f.HostScale)
		}
		if sh := d.Sheet.Sheet; sh != nil && sh.Fit.Fit != FitWidth {
			t.Errorf("%s: the sheet's fit changed to %q", c.name, sh.Fit.Fit)
		}
	}
}

// Stop cancels what Ahead is drawing; the laying out that asks for it
// later gets it drawn whole, never the cancelled one.
func TestAheadStopRedraws(t *testing.T) {
	ctx := context.Background()
	b := mapBlock(string(fixture(t, "harbour.toml")))
	room := Room{W: 300, H: 600}
	for range 3 {
		c := &Cache{}
		c.Ahead(ctx, []*model.Block{b}, Doc{}, room, true, 2)
		c.Stop()
		if d := c.Draw(ctx, b, Doc{}, room); d.Err != nil || d.Result == nil {
			t.Fatalf("drawn after Stop: %v", d.Err)
		}
		if _, err := c.Ask(ctx, b, Doc{}, room, false); err != nil {
			t.Fatalf("asked after Stop: %v", err)
		}
	}
}

// fit=content keeps its size class: a pocket drawing at its own size
// prints smaller type than a poster one.
func TestDrawContentClass(t *testing.T) {
	for _, b := range []func(...model.KV) *model.Block{
		func(kv ...model.KV) *model.Block { return dotBlock("digraph { a -> b }", kv...) },
		func(kv ...model.KV) *model.Block { return mapBlock(string(fixture(t, "harbour.toml")), kv...) },
	} {
		font := func(class string) float64 {
			d := Draw(context.Background(), b(kv("fit", "content"), kv("size", class)), Doc{}, Room{W: 2000, H: 3000})
			if d.Err != nil {
				t.Fatal(d.Err)
			}
			return d.Result.Size.Font
		}
		if p, q := font("pocket"), font("poster"); p >= q {
			t.Errorf("%s: type %v pt at pocket, %v pt at poster", b().Lang, p, q)
		}
	}
	// a map is drawn at its own size in its class (InqWire's content fit
	// keeps the class), not at the class's width
	m := func(kv ...model.KV) *Drawn {
		d := Draw(context.Background(), mapBlock(string(fixture(t, "harbour.toml")), kv...), Doc{}, Room{W: 2000, H: 3000})
		if d.Err != nil {
			t.Fatal(d.Err)
		}
		return d
	}
	own, pocket := m(kv("fit", "content")), m(kv("fit", "content"), kv("size", "pocket"))
	if f := pocket.Result.Fit; f == nil || f.Class != "pocket" || pocket.W < own.W-0.5 || pocket.W > own.W+0.5 {
		t.Errorf("pocket at its own size: %v pt wide (own %v pt): %s", pocket.W, own.W, pocket.FitNote())
	}
}
