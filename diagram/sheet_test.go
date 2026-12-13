package diagram

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LaPingvino/inqwire"
	iwstyle "github.com/LaPingvino/inqwire/style"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

func mapBlock(text string, kv ...model.KV) *model.Block {
	return &model.Block{Kind: model.Diagram, Lang: model.DiagramInqWire, Text: text, Attr: model.Attr{KV: kv}}
}

func kv(k, v string) model.KV { return model.KV{Key: k, Value: v} }

func assertSources(d *Drawn) []string {
	var out []string
	for _, o := range d.Result.Assertions {
		out = append(out, o.Source)
	}
	return out
}

// A diagram is drawn in its style= sheet, else its spec's own, else the
// document's; the sheet's assertions are checked on it, and each
// outcome's source is the assertion as the sheet writes it.
func TestSheetPrecedence(t *testing.T) {
	ctx := context.Background()
	harbour := string(fixture(t, "harbour.toml"))
	own := strings.Replace(harbour, "[map]\n", "[map]\nstyle = \"mainline\"\n", 1)
	room := Room{W: 300, H: 600}
	for _, c := range []struct {
		name       string
		b          *model.Block
		house      string
		sheet      string
		from       string
		assertions []string
	}{
		{"none", mapBlock(harbour), "", "", "", nil},
		{"house", mapBlock(harbour), "pocket-guide", "pocket-guide", SheetDoc, []string{"min-type:6", "label-distance:2.4em", "legend-clear"}},
		{"block over house", mapBlock(harbour, kv("style", "schematic")), "pocket-guide", "schematic", SheetBlock, []string{"angles-in:octilinear:not=ferry"}},
		{"spec over house", mapBlock(own), "pocket-guide", "mainline", SheetSpec, []string{"markers:interchange=circle"}},
		{"block over spec", mapBlock(own, kv("style", "gridline")), "", "gridline", SheetBlock, []string{"markers:station=dot"}},
		{"dot", dotBlock("digraph { a -> b }", kv("style", "technical")), "", "technical", SheetBlock, []string{"labels:horizontal"}},
		{"dot house", dotBlock("digraph { a -> b }"), "technical", "technical", SheetDoc, []string{"legend-clear"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := Draw(ctx, c.b, Doc{Style: c.house}, room)
			if d.Err != nil {
				t.Fatal(d.Err)
			}
			if d.Sheet.Name != c.sheet || d.Sheet.From != c.from || d.Sheet.Err != nil || (c.sheet != "") != (d.Sheet.Sheet != nil) {
				t.Errorf("sheet %q from %q (%v), want %q from %q", d.Sheet.Name, d.Sheet.From, d.Sheet.Err, c.sheet, c.from)
			}
			got := assertSources(d)
			for _, a := range c.assertions {
				if !slices.Contains(got, a) {
					t.Errorf("no outcome for %q among %q", a, got)
				}
			}
			if want := map[string]string{SheetBlock: inqwire.SheetHost, SheetSpec: inqwire.SheetSpec, SheetDoc: inqwire.SheetDefault}[c.from]; d.Result.Sheet.From != want {
				t.Errorf("InqWire drew it in its %q sheet, want %q", d.Result.Sheet.From, want)
			}
			if c.sheet != "" && !strings.Contains(d.FitNote(), "style: "+c.sheet+" ("+c.from+")") {
				t.Errorf("the fit note does not say the sheet: %s", d.FitNote())
			}
		})
	}
}

// A sheet's fit is the block's when it names none; the block's own fit=
// wins over the sheet's (InqWire is handed the sheet without it).
func TestSheetFit(t *testing.T) {
	ctx := context.Background()
	files := map[string][]byte{
		"content.toml": []byte("[style]\nname = \"c\"\n[style.fit]\nfit = \"content\"\n"),
		"frame.toml":   []byte("[style]\nname = \"f\"\n[style.fit]\nfit = \"frame\"\n"),
	}
	doc := Doc{Files: files}
	for _, c := range []struct {
		kv   []model.KV
		want string
	}{
		{[]model.KV{kv("style", "content.toml")}, FitContent},
		{[]model.KV{kv("style", "frame.toml")}, FitFrame},
		{[]model.KV{kv("style", "content.toml"), kv("fit", "width")}, FitWidth},
		{nil, FitWidth},
	} {
		set, err := settingsOf(ctx, dotBlock("digraph { a -> b }", c.kv...), doc)
		if err != nil || set.Fit != c.want {
			t.Errorf("%v: fit %q (%v), want %q", c.kv, set.Fit, err, c.want)
		}
	}
	// fit=frame with a sheet saying content: the box it asks for is the
	// target, not the drawing's own size
	b := dotBlock("digraph { a -> b -> c }", kv("style", "content.toml"), kv("fit", "frame"), kv("height", "200pt"))
	d := Draw(ctx, b, doc, Room{W: 300, H: 600})
	if d.Err != nil {
		t.Fatal(d.Err)
	}
	if d.Target.Width != 300 || d.Target.Height != 200 {
		t.Errorf("target %+v, want the 300 × 200 pt box", d.Target)
	}
	if f := d.Result.Fit; f == nil || f.Width != 300 || f.Height != 200 {
		t.Errorf("InqWire fitted %+v, want the 300 × 200 pt box", f)
	}
}

// Sheet files come from the bundle, their extends chain too, and travel
// in the drawing's SVG with the house sheet; a document read back from
// its pictures has them, and its house sheet, again.
func TestSheetFilesKept(t *testing.T) {
	ctx := context.Background()
	files := map[string][]byte{
		"styles/guide.toml": []byte("[style]\nname = \"guide\"\nextends = \"styles/base.toml\"\n[rule.\"*\"]\nline-width = 3\n"),
		"styles/base.toml":  []byte("[style]\nname = \"base\"\n[style.asserts]\nall = [\"labels:horizontal\"]\n"),
		"styles/house.toml": []byte("[style]\nname = \"house\"\n"),
	}
	b := dotBlock("digraph { a -> b }", kv("style", "styles/guide.toml"))
	d := Draw(ctx, b, Doc{Files: files, Style: "styles/house.toml"}, Room{W: 300, H: 600})
	if d.Err != nil || d.Sheet.Err != nil {
		t.Fatal(d.Err, d.Sheet.Err)
	}
	if !slices.Contains(assertSources(d), "labels:horizontal") {
		t.Error("the extended sheet's assertion was not checked")
	}
	k, ok := Extract(d.SVG)
	if !ok || k.House != "styles/house.toml" || len(k.Sheets) != 3 || k.Block.Attr.Get("style") != "styles/guide.toml" {
		t.Fatalf("kept house %q, sheets %d, block %+v", k.House, len(k.Sheets), k.Block)
	}
	for n, data := range files {
		if string(k.Sheets[n]) != string(data) {
			t.Errorf("%s kept as %q", n, k.Sheets[n])
		}
	}
	bd := &bundle.Bundle{Doc: &model.Doc{Blocks: []*model.Block{{Kind: model.Para, Inlines: []model.Inline{{Kind: model.Image, URL: "a.svg"}}}}},
		Files: map[string][]byte{"a.svg": d.SVG}}
	if Restore(bd) != 1 {
		t.Fatal("not restored")
	}
	if bd.Meta.DiagramStyle != "styles/house.toml" || len(bd.Files) != 3 || bd.Files["a.svg"] != nil {
		t.Errorf("restored meta %q, files %d", bd.Meta.DiagramStyle, len(bd.Files))
	}
	if got := bd.DiagramFiles(func(n string) ([]byte, bool) { data, ok := bd.Files[n]; return data, ok }); len(got) != 3 {
		t.Errorf("the restored document names %q", got)
	}
}

// A spec's own sheet that cannot be used, and a block's that cannot be
// used over a spec's that can, leave the diagram drawn in none (InqWire
// does not look for the spec's own then); a DOT spec's own sheet file
// that is missing is the block's to say (the bundle does not follow
// it).
func TestSheetErrorsNoFallback(t *testing.T) {
	ctx := context.Background()
	harbour := string(fixture(t, "harbour.toml"))
	withOwn := func(name string) string { return strings.Replace(harbour, "[map]\n", "[map]\nstyle = \""+name+"\"\n", 1) }
	for _, c := range []struct {
		name string
		b    *model.Block
	}{
		{"own unknown", mapBlock(withOwn("nope"))},
		{"own missing", mapBlock(withOwn("gone.toml"))},
		{"dot own missing", dotBlock("digraph { style=\"gone.toml\"; a -> b }")},
		{"block bad over own good", mapBlock(withOwn("schematic"), kv("style", "nope"))},
	} {
		d := Draw(ctx, c.b, Doc{}, Room{W: 300, H: 600})
		if d.Err != nil || d.Result == nil {
			t.Errorf("%s: not drawn: %v", c.name, d.Err)
			continue
		}
		if d.Sheet.Err == nil {
			t.Errorf("%s: no sheet error", c.name)
		}
		for _, src := range assertSources(d) {
			if strings.HasPrefix(src, "angles-in") {
				t.Errorf("%s: drawn in the spec's sheet after all", c.name)
			}
		}
		if want := c.name != "dot own missing"; d.Sheet.Listed != want {
			t.Errorf("%s: listed %v", c.name, d.Sheet.Listed)
		}
	}
}

// A sheet that cannot be used leaves the diagram drawn without it, and
// says why: a file the bundle lacks (ErrNoFile: check's missing_asset),
// a name InqWire does not ship (the shipped named), a sheet that does
// not read (its place).
func TestSheetErrors(t *testing.T) {
	ctx := context.Background()
	files := map[string][]byte{
		"bad.toml":     []byte("[style]\nname = \"bad\"\n[rule.station]\nmarker = \"star\"\n"),
		"broken.toml":  []byte("[style\n"),
		"chained.toml": []byte("[style]\nextends = \"gone.toml\"\n"),
	}
	for _, c := range []struct {
		style string
		is    error
		says  []string
	}{
		{"nowhere.toml", ErrNoFile, nil},
		{"chained.toml", ErrNoFile, nil},
		{"pocket", iwstyle.ErrUnknown, []string{"pocket-guide", "schematic"}},
		{"bad.toml", nil, []string{"bad.toml, line 4, column 1, at rule.station.marker: wants one of"}},
		{"broken.toml", nil, []string{"broken.toml, line 1, column "}},
	} {
		d := Draw(ctx, mapBlock(string(fixture(t, "harbour.toml")), kv("style", c.style)), Doc{Files: files}, Room{W: 300, H: 600})
		if d.Err != nil || d.Result == nil {
			t.Fatalf("%s: not drawn: %v", c.style, d.Err)
		}
		if d.Sheet.Err == nil || d.Sheet.Sheet != nil {
			t.Errorf("%s: no error", c.style)
			continue
		}
		if c.is != nil && !errors.Is(d.Sheet.Err, c.is) {
			t.Errorf("%s: %v, want %v", c.style, d.Sheet.Err, c.is)
		}
		msg := SheetMessage(d.Sheet.Err)
		for _, w := range c.says {
			if !strings.Contains(msg, w) {
				t.Errorf("%s: %q does not say %q", c.style, msg, w)
			}
		}
		if !strings.Contains(d.FitNote(), "not used") {
			t.Errorf("%s: the fit note does not say it: %s", c.style, d.FitNote())
		}
	}
}

// A sheet that names the drawing's face prints in it; one that does not
// prints in the document's.
func TestSheetFont(t *testing.T) {
	ctx := context.Background()
	doc := Doc{Family: "House Face, serif"}
	d := Draw(ctx, dotBlock("digraph { a -> b }", kv("style", "technical")), doc, Room{W: 300, H: 300})
	if d.Err != nil || !strings.Contains(string(d.SVG), "DejaVu Sans") || strings.Contains(string(d.SVG), "House Face") {
		t.Errorf("technical: not in its own face (%v)", d.Err)
	}
	d = Draw(ctx, dotBlock("digraph { a -> b }", kv("style", "pocket-guide")), doc, Room{W: 300, H: 300})
	if d.Err != nil || !strings.Contains(string(d.SVG), "House Face") {
		t.Errorf("pocket-guide: not in the document's face (%v)", d.Err)
	}
}

// A sheet the spec names that cannot be used is InqWire's to say
// (style_unresolved): the diagram is drawn in none, never the house
// sheet, and the place where the sheet does not read is said.
func TestSpecSheetUnresolved(t *testing.T) {
	ctx := context.Background()
	harbour := strings.Replace(string(fixture(t, "harbour.toml")), "[map]\n", "[map]\nstyle = \"styles/odd.toml\"\n", 1)
	files := map[string][]byte{"styles/odd.toml": []byte("[style]\nname = \"odd\"\n\n[rule.station]\nmarker = \"star\"\n")}
	d := Draw(ctx, mapBlock(harbour), Doc{Files: files, Style: "pocket-guide"}, Room{W: 300, H: 600})
	if d.Err != nil {
		t.Fatal(d.Err)
	}
	if d.Sheet.From != SheetSpec || d.Sheet.Name != "styles/odd.toml" || d.Sheet.Err == nil || d.Result.Sheet.Sheet != nil {
		t.Fatalf("sheet %+v, InqWire's %+v", d.Sheet, d.Result.Sheet)
	}
	if msg := SheetMessage(d.Sheet.Err); !strings.Contains(msg, "styles/odd.toml, line 5, column 1, at rule.station.marker") {
		t.Errorf("said %q", msg)
	}
	n := 0
	for _, p := range d.Result.Problems {
		if p.Code == "style_unresolved" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("InqWire said style_unresolved %d times", n)
	}
}
