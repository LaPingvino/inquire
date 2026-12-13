package diagram

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LaPingvino/inqwire"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

func specBlock(file string) *model.Block {
	return &model.Block{Kind: model.Diagram, Attr: model.Attr{KV: []model.KV{{Key: "spec", Value: file}}}}
}

// areaNames are the names of the areas a drawing shows.
func areaNames(d *Drawn) string {
	var out []string
	for _, a := range d.Result.Areas {
		out = append(out, a.Name)
	}
	return strings.Join(out, ",")
}

// A map's GeoJSON is read from the bundle: beside its spec's file (else
// from the top), from the top for an inline spec; the drawing keeps it
// in its SVG, and a document read back from the picture has it again.
func TestAreaMapData(t *testing.T) {
	ctx := context.Background()
	spec, geo := fixture(t, "tiny.toml"), fixture(t, "tiny.geojson")
	other := []byte(strings.Replace(string(geo), "Gamma", "Delta", 1))
	room := Room{W: 300, H: 600}
	for _, c := range []struct {
		name  string
		b     *model.Block
		files map[string][]byte
		data  string // the data file read
		area  string // an area its data names
	}{
		{"inline", mapBlock(string(spec)), map[string][]byte{"tiny.geojson": geo}, "tiny.geojson", "Gamma"},
		{"beside its spec", specBlock("maps/tiny.toml"), map[string][]byte{"maps/tiny.toml": spec, "maps/tiny.geojson": geo, "tiny.geojson": other}, "maps/tiny.geojson", "Gamma"},
		{"from the top", specBlock("maps/tiny.toml"), map[string][]byte{"maps/tiny.toml": spec, "tiny.geojson": other}, "tiny.geojson", "Delta"},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := Draw(ctx, c.b, Doc{Files: c.files}, room)
			if d.Err != nil {
				t.Fatal(d.Err)
			}
			if len(d.Data) != 1 || string(d.Data[c.data]) != string(c.files[c.data]) {
				t.Errorf("data read: %d files, %q missing", len(d.Data), c.data)
			}
			if !strings.Contains(areaNames(d), c.area) {
				t.Errorf("areas %s, want %s among them", areaNames(d), c.area)
			}
			for _, o := range d.Result.Assertions {
				if !o.OK {
					t.Errorf("%s failed: %v", o.Source, o.Problems)
				}
			}
			k, ok := Extract(d.SVG)
			if !ok || string(k.Data[c.data]) != string(c.files[c.data]) || len(k.Sheets) != 0 {
				t.Fatalf("kept data %d, sheets %d", len(k.Data), len(k.Sheets))
			}
			bd := &bundle.Bundle{Doc: &model.Doc{Blocks: []*model.Block{{Kind: model.Para, Inlines: []model.Inline{{Kind: model.Image, URL: "a.svg"}}}}},
				Files: map[string][]byte{"a.svg": d.SVG}}
			if Restore(bd) != 1 || string(bd.Files[c.data]) != string(c.files[c.data]) {
				t.Fatalf("restored files %d", len(bd.Files))
			}
			again := Draw(ctx, bd.Doc.Blocks[0], Doc{Files: bd.Files}, room)
			if again.Err != nil || areaNames(again) != areaNames(d) {
				t.Errorf("drawn again from its picture: %v, areas %s", again.Err, areaNames(again))
			}
		})
	}
}

// A GeoJSON the bundle lacks is ErrNoFile, by the name first looked
// for (check says it as missing_asset, not diagram_unreadable), in Draw
// and Ask alike.
func TestAreaMapMissingData(t *testing.T) {
	ctx := context.Background()
	spec := fixture(t, "tiny.toml")
	for _, c := range []struct {
		b     *model.Block
		files map[string][]byte
		name  string
	}{
		{mapBlock(string(spec)), nil, "tiny.geojson"},
		{specBlock("maps/tiny.toml"), map[string][]byte{"maps/tiny.toml": spec}, "maps/tiny.geojson"},
	} {
		room := Room{W: 300, H: 600}
		d := Draw(ctx, c.b, Doc{Files: c.files}, room)
		var nf *NoFileError
		if !errors.As(d.Err, &nf) || nf.Name != c.name {
			t.Errorf("drawn: %v, want the missing %s", d.Err, c.name)
		}
		_, err := Ask(ctx, c.b, Doc{Files: c.files}, room, inqwire.AskOptions{})
		if !errors.As(err, &nf) || nf.Name != c.name {
			t.Errorf("asked: %v, want the missing %s", err, c.name)
		}
	}
}

// The cache takes a drawing, or an answer of Ask, only while the files
// it read are what the document has: an edited GeoJSON, or one added
// that was missing, is drawn again; unchanged files are not.
func TestCacheRedrawsEditedData(t *testing.T) {
	ctx := context.Background()
	spec, geo := fixture(t, "tiny.toml"), fixture(t, "tiny.geojson")
	b := mapBlock(string(spec))
	room := Room{W: 300, H: 600}
	c := &Cache{}
	defer c.Stop()
	missing := c.Draw(ctx, b, Doc{Files: map[string][]byte{}}, room)
	if !errors.Is(missing.Err, ErrNoFile) {
		t.Fatalf("drawn without its data: %v", missing.Err)
	}
	doc := Doc{Files: map[string][]byte{"tiny.geojson": geo}}
	d1 := c.Draw(ctx, b, doc, room)
	if d1 == missing || d1.Err != nil {
		t.Fatalf("its data added: drawn again %v, %v", d1 != missing, d1.Err)
	}
	if c.Draw(ctx, b, Doc{Files: map[string][]byte{"tiny.geojson": []byte(string(geo))}}, room) != d1 {
		t.Error("the same files (a copy) drawn again")
	}
	n1, err := c.Ask(ctx, b, doc, room, false)
	if err != nil {
		t.Fatal(err)
	}
	edited := Doc{Files: map[string][]byte{"tiny.geojson": []byte(strings.Replace(string(geo), "Gamma", "Delta", 1))}}
	d2 := c.Draw(ctx, b, edited, room)
	if d2 == d1 || !strings.Contains(areaNames(d2), "Delta") {
		t.Errorf("the edited GeoJSON not drawn again: areas %s", areaNames(d2))
	}
	if n2, err := c.Ask(ctx, b, edited, room, false); err != nil || n2 == n1 {
		t.Errorf("the edited GeoJSON's needs taken from the first: %v", err)
	}
	if c.prior(b, b, doc, room) != nil {
		t.Error("a drawing of the edited files offered as the prior for the first")
	}
}
