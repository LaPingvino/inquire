package formats

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

func diagramDoc(t *testing.T) *bundle.Bundle {
	t.Helper()
	b, err := bundle.Parse("# Diagrams\n\n::: diagram {#harbour spec=maps/harbour.toml caption=\"The harbour\" style=styles/guide.toml}\n:::\n\n" +
		"``` dot {#flow caption=\"Flow\"}\ndigraph { Parse -> Check -> Render }\n```\n\nThe end.\n")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("../diagram/testdata/harbour.toml")
	if err != nil {
		t.Fatal(err)
	}
	b.Files["maps/harbour.toml"] = data
	b.Files["styles/guide.toml"] = []byte("[style]\nname = \"guide\"\nextends = \"schematic\"\n")
	b.Files["styles/house.toml"] = []byte("[style]\nname = \"house\"\n")
	b.Meta.DiagramStyle = "styles/house.toml"
	return b
}

func diagrams(b *bundle.Bundle) []*model.Block {
	var out []*model.Block
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
		if bl.Kind == model.Diagram {
			out = append(out, bl)
		}
		return true
	})
	return out
}

// Formats that keep an SVG as it is get each diagram as its SVG with the
// spec in it, and read it back as the diagram block; the others get a
// picture of it and say that the spec is lost.
func TestDiagramsThroughFormats(t *testing.T) {
	for _, f := range All() {
		if !f.CanWrite() || nativeDiagrams[f.Name] {
			continue
		}
		t.Run(f.Name, func(t *testing.T) {
			var losses []string
			var buf bytes.Buffer
			assets := map[string][]byte{}
			opt := Options{Warn: func(l string) { losses = append(losses, l) },
				WriteAsset: func(name string, data []byte) (string, error) { assets[name] = data; return "", nil },
				ReadAsset:  func(name string) ([]byte, bool) { d, ok := assets[name]; return d, ok }}
			if err := f.Write(diagramDoc(t), &buf, opt); err != nil {
				t.Fatal(err)
			}
			said := slices.Contains(losses, diagramLoss)
			if said == keepsDiagrams[f.Name] {
				t.Errorf("loss said %v (%v)", said, losses)
			}
			if !f.CanRead() {
				return
			}
			back, err := f.Read(bytes.NewReader(buf.Bytes()), int64(buf.Len()), opt)
			if err != nil && !keepsDiagrams[f.Name] {
				return // (LaTeX of class article is not read)
			}
			if err != nil {
				t.Fatal(err)
			}
			ds := diagrams(back)
			if !keepsDiagrams[f.Name] {
				if len(ds) > 0 {
					t.Errorf("%s reads %d diagrams back: it belongs in keepsDiagrams", f.Name, len(ds))
				}
				return
			}
			if len(ds) != 2 {
				t.Fatalf("%d diagram blocks read back, want 2:\n%s", len(ds), back.Content)
			}
			if ds[0].DiagramSpec() != "maps/harbour.toml" || ds[0].ID() != "harbour" || ds[0].Attr.Get("caption") != "The harbour" ||
				!bytes.Equal(back.Files["maps/harbour.toml"], diagramDoc(t).Files["maps/harbour.toml"]) {
				t.Errorf("the map: %+v", ds[0])
			}
			for _, n := range []string{"styles/guide.toml", "styles/house.toml"} {
				if !bytes.Equal(back.Files[n], diagramDoc(t).Files[n]) {
					t.Errorf("the style sheet %s is not read back: %q", n, back.Files[n])
				}
			}
			if ds[0].Attr.Get("style") != "styles/guide.toml" || back.Meta.DiagramStyle != "styles/house.toml" {
				t.Errorf("style= %q, the house sheet %q", ds[0].Attr.Get("style"), back.Meta.DiagramStyle)
			}
			if ds[1].Lang != "dot" || ds[1].ID() != "flow" || !strings.Contains(ds[1].Text, "Parse -> Check") {
				t.Errorf("the DOT diagram: %+v", ds[1])
			}
		})
	}
}
