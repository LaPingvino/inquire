package bundle

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/model"
)

const diagramsDj = "# Maps\n\n" +
	"::: diagram {#mts spec=maps/mts.toml width=100% size=pocket style=styles/guide.toml}\n:::\n\n" +
	"``` inqwire {#flow caption=\"How a request is handled\"}\n[map]\ntitle = \"Request flow\"\n```\n\n" +
	"``` dot {#deps width=8cm fit=width style=technical}\ndigraph { parse -> check -> render }\n```\n\n" +
	"``` dot\ndigraph { a -> b }\n```\n\n" +
	"{.listing}\n```dot\ndigraph { shown -> as_text }\n```\n"

// The two forms of a diagram block read as diagram blocks, keep their
// spec and attributes, and go through .dj, .md and .inqs and back.
func TestDiagramBlocksRoundTrip(t *testing.T) {
	b, err := Parse(diagramsDj)
	if err != nil {
		t.Fatal(err)
	}
	check := func(what string, bs []*model.Block) {
		t.Helper()
		if len(bs) != 6 {
			t.Fatalf("%s: %d blocks, want 6", what, len(bs))
		}
		mts, flow, deps, plain, listing := bs[1], bs[2], bs[3], bs[4], bs[5]
		if mts.Kind != model.Diagram || mts.DiagramSpec() != "maps/mts.toml" || mts.ID() != "mts" ||
			mts.Attr.Get("size") != "pocket" || mts.Text != "" || mts.Attr.HasClass("diagram") || mts.Attr.Get("style") != "styles/guide.toml" {
			t.Errorf("%s: spec diagram %+v", what, mts)
		}
		if flow.Kind != model.Diagram || flow.Lang != "inqwire" || flow.Attr.Get("caption") != "How a request is handled" ||
			flow.Text != "[map]\ntitle = \"Request flow\"\n" || flow.DiagramFromFile() {
			t.Errorf("%s: inline map %+v", what, flow)
		}
		if deps.Kind != model.Diagram || deps.Lang != "dot" || deps.ID() != "deps" || deps.Attr.Get("width") != "8cm" || deps.Attr.Get("style") != "technical" {
			t.Errorf("%s: dot %+v", what, deps)
		}
		if plain.Kind != model.Diagram || plain.Lang != "dot" || !plain.Attr.Empty() {
			t.Errorf("%s: plain dot %+v", what, plain)
		}
		if listing.Kind != model.Code || listing.Lang != "dot" {
			t.Errorf("%s: a listing should stay code: %+v", what, listing)
		}
	}
	check(".dj", b.Doc.Blocks)
	if got := WriteIn(b.Doc.Blocks, Djot); got != diagramsDj {
		t.Errorf(".dj written back:\n%s\nwant\n%s", got, diagramsDj)
	}
	md := WriteIn(b.Doc.Blocks, Markdown)
	fromMD := ParseIn(md, Markdown, false)
	check(".md", fromMD.Blocks)
	if got := WriteIn(fromMD.Blocks, Djot); got != diagramsDj {
		t.Errorf(".dj through .md:\n%s\nmarkdown was:\n%s", got, md)
	}
	inqs := b.Inqs(Embedded)
	fromInqs, err := ParseInqs(inqs)
	if err != nil {
		t.Fatal(err)
	}
	check(".inqs", fromInqs.Doc.Blocks)
	if got := WriteIn(fromInqs.Doc.Blocks, Djot); got != diagramsDj {
		t.Errorf(".dj through .inqs:\n%s\ninqs was:\n%s", got, inqs)
	}
}

// The style sheets diagrams name (a block's style=, a spec's own: a map's, a DOT graph's;
// the document's diagram-style, and what they extend) are read beside a
// single file and written with it, like specs; the house sheet goes
// through the front matter in TOML and YAML.
func TestDiagramSheetsTravel(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"maps/m.toml":       "[map]\nstyle = \"styles/own.toml\"\n",
		"styles/own.toml":   "[style]\nname = \"own\"\n",
		"styles/guide.toml": "[style]\nextends = \"styles/base.toml\"\n",
		"styles/base.toml":  "[style]\nname = \"base\"\n",
		"styles/house.toml": "[style]\nname = \"house\"\n",
		"styles/dot.toml":   "[style]\nname = \"dot\"\n",
		"styles/file.toml":  "[style]\nname = \"file\"\n",
		"deps.dot":          "digraph { style = \"styles/file.toml\"; a -> b }\n",
		"deps.gv":           "digraph { style = \"styles/filegone.toml\"; a -> b }\n",
	}
	for n, text := range files {
		p := filepath.Join(dir, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	src := "+++\n[meta]\ndiagram-style = \"styles/house.toml\"\n+++\n\n" +
		"::: diagram {#m spec=maps/m.toml style=styles/guide.toml}\n:::\n\n" +
		"``` dot {#d style=styles/missing.toml}\ndigraph { a -> b }\n```\n\n" +
		"``` dot {#own}\ndigraph { style = \"styles/dot.toml\"; a -> b }\n```\n\n" +
		"``` dot {#gone}\ndigraph { graph [style = \"styles/gone.toml\"]; subgraph cluster_x { style = filled; a } }\n```\n\n" +
		"::: diagram {#deps spec=deps.dot}\n:::\n\n" +
		"::: diagram {#depsgone spec=deps.gv}\n:::\n"
	doc := filepath.Join(dir, "doc.dj")
	if err := os.WriteFile(doc, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := Load(doc)
	if err != nil {
		t.Fatal(err)
	}
	if b.Meta.DiagramStyle != "styles/house.toml" {
		t.Errorf("house sheet %q", b.Meta.DiagramStyle)
	}
	for n, text := range files {
		if string(b.Files[n]) != text {
			t.Errorf("%s not read beside the file: %q", n, b.Files[n])
		}
	}
	got := b.DiagramFiles(func(n string) ([]byte, bool) { data, ok := b.Files[n]; return data, ok })
	want := []string{"maps/m.toml", "styles/guide.toml", "styles/base.toml", "styles/own.toml", "styles/missing.toml", "styles/dot.toml", "styles/gone.toml", "deps.dot", "styles/file.toml", "deps.gv", "styles/filegone.toml", "styles/house.toml"}
	if !slices.Equal(got, want) {
		t.Errorf("diagram files %q, want %q", got, want)
	}
	out := filepath.Join(t.TempDir(), "copy.dj")
	if err := b.SaveAs(out, b.Form); err != nil {
		t.Fatal(err)
	}
	for n, text := range files {
		data, err := os.ReadFile(filepath.Join(filepath.Dir(out), filepath.FromSlash(n)))
		if err != nil || string(data) != text {
			t.Errorf("%s not written beside the copy: %q %v", n, data, err)
		}
	}
	md := filepath.Join(filepath.Dir(out), "copy.md")
	if err := b.SaveAs(md, b.Form); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(md); !strings.Contains(string(data), "diagram-style") {
		t.Errorf("the house sheet is not in the Markdown's front matter:\n%s", data)
	}
	back, err := Load(md)
	if err != nil || back.Meta.DiagramStyle != "styles/house.toml" {
		t.Errorf("read back from .md: %q %v", back.Meta.DiagramStyle, err)
	}
}

// A DOT graph's own style that is Graphviz's (filled, rounded, …) or a
// sheet InqWire ships names no file; one that names a file does.
func TestDiagramBlockFilesDOTStyle(t *testing.T) {
	none := func(string) ([]byte, bool) { return nil, false }
	for src, want := range map[string][]string{
		`digraph { style=filled; a -> b }`:                   nil,
		`digraph { graph [style="rounded,dashed"]; a -> b }`: nil,
		`digraph { style="pocket-guide"; a -> b }`:           nil,
		`digraph { style="styles/g.toml"; a -> b }`:          {"styles/g.toml"},
	} {
		bl := &model.Block{Kind: model.Diagram, Lang: model.DiagramDOT, Text: src}
		if got := DiagramBlockFiles(bl, none); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", src, got, want)
		}
	}
}

// A sheet file's extends is relative to its folder, then from the top
// (InqWire's rule): the files listed are those found, and one name, as
// InqWire first tried it, for a file that is nowhere.
func TestSheetFilesExtends(t *testing.T) {
	files := map[string][]byte{
		"styles/near.toml":  []byte("[style]\nextends = \"house.toml\"\n"),
		"styles/house.toml": []byte("[style]\nname = \"house\"\n"),
		"styles/top.toml":   []byte("[style]\nextends = \"common.toml\"\n"),
		"common.toml":       []byte("[style]\nname = \"common\"\n"),
		"styles/root.toml":  []byte("[style]\nextends = \"/common.toml\"\n"),
		"styles/lost.toml":  []byte("[style]\nextends = \"gone.toml\"\n"),
	}
	read := func(n string) ([]byte, bool) { data, ok := files[n]; return data, ok }
	for name, want := range map[string][]string{
		"styles/near.toml": {"styles/near.toml", "styles/house.toml"},
		"styles/top.toml":  {"styles/top.toml", "common.toml"},
		"styles/root.toml": {"styles/root.toml", "common.toml"},
		"styles/lost.toml": {"styles/lost.toml", "styles/gone.toml"},
		"nowhere.toml":     {"nowhere.toml"},
		"pocket-guide":     nil,
	} {
		if got := SheetFiles(name, read); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

// The data files a map's spec reads (its [areas] geojson) are named
// with its files: beside its spec's file, else from the top (the name
// first tried when neither has it), from the top for an inline spec;
// a spec that also names its own sheet still names it; a missing data
// file does not hide the ones after it. They are read beside a single
// file and written with it.
func TestDiagramDataFiles(t *testing.T) {
	areas := "[map]\nstyle = \"styles/own.toml\"\n[areas.one]\ngeojson = \"one.geojson\"\n[areas.two]\ngeojson = \"two.geojson\"\n"
	geo := `{"type":"FeatureCollection","features":[]}`
	for _, c := range []struct {
		name  string
		bl    *model.Block
		files map[string]string
		want  []string
	}{
		{"inline", &model.Block{Kind: model.Diagram, Lang: model.DiagramInqWire, Text: areas},
			map[string]string{"one.geojson": geo, "two.geojson": geo, "styles/own.toml": "[style]\n"},
			[]string{"styles/own.toml", "one.geojson", "two.geojson"}},
		{"beside its spec, else the top", diagramSpec("maps/z.toml"),
			map[string]string{"maps/z.toml": areas, "maps/one.geojson": geo, "two.geojson": geo, "styles/own.toml": "[style]\n"},
			[]string{"maps/z.toml", "styles/own.toml", "maps/one.geojson", "two.geojson"}},
		{"missing", diagramSpec("maps/z.toml"),
			map[string]string{"maps/z.toml": areas, "maps/two.geojson": geo},
			[]string{"maps/z.toml", "styles/own.toml", "maps/one.geojson", "maps/two.geojson"}},
	} {
		read := func(n string) ([]byte, bool) { s, ok := c.files[n]; return []byte(s), ok }
		if got := DiagramBlockFiles(c.bl, read); !slices.Equal(got, c.want) {
			t.Errorf("%s: named %q, want %q", c.name, got, c.want)
		}
	}

	dir := t.TempDir()
	for name, text := range map[string]string{
		"maps/z.toml": areas, "maps/one.geojson": geo, "two.geojson": geo, "styles/own.toml": "[style]\n",
		"doc.dj": "::: diagram {#z spec=maps/z.toml}\n:::\n",
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	b, err := Load(filepath.Join(dir, "doc.dj"))
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"maps/one.geojson", "two.geojson"} {
		if string(b.Files[n]) != geo {
			t.Errorf("%s not read with the document", n)
		}
	}
	out := t.TempDir()
	if err := b.SaveAs(filepath.Join(out, "doc.dj"), Single); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"maps/one.geojson", "two.geojson", "maps/z.toml", "styles/own.toml"} {
		if data, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(n))); err != nil || string(data) == "" {
			t.Errorf("%s not written with the document: %v", n, err)
		}
	}
}

func diagramSpec(name string) *model.Block {
	return &model.Block{Kind: model.Diagram, Attr: model.Attr{KV: []model.KV{{Key: "spec", Value: name}}}}
}
